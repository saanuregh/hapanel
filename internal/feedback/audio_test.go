package feedback

import (
	"errors"
	"math"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func peakAbs(samples []int16) int {
	peak := 0
	for _, s := range samples {
		v := int(s)
		if v < 0 {
			v = -v
		}
		if v > peak {
			peak = v
		}
	}
	return peak
}

func TestRenderTones(t *testing.T) {
	tones100 := RenderTones(100)
	tones50 := RenderTones(50)
	tones40 := RenderTones(40)
	tones0 := RenderTones(0)

	wantBase := [cueCount]float64{
		CueTap:     0.80,
		CueTick:    0.50,
		CueHold:    0.80,
		CueConfirm: 0.75,
		CueError:   0.95,
	}

	totalBytes := 0
	for c := Cue(0); c < cueCount; c++ {
		pcm := tones100[c]
		if len(pcm) == 0 {
			t.Fatalf("cue %d rendered empty", c)
		}
		totalBytes += len(pcm) * 2
		if pcm[0] != 0 || pcm[len(pcm)-1] != 0 {
			t.Errorf("cue %d endpoints = (%d, %d), want (0, 0)", c, pcm[0], pcm[len(pcm)-1])
		}

		// Peak at volume=100 matches base peak * 32767.
		gotPeak100 := float64(peakAbs(pcm)) / 32767.0
		if math.Abs(gotPeak100-wantBase[c]) > 0.02 {
			t.Errorf("cue %d peak@100 = %.3f, want %.3f", c, gotPeak100, wantBase[c])
		}

		// Quadratic curve: volume=50 -> 0.25x, volume=40 -> 0.16x.
		gotPeak50 := float64(peakAbs(tones50[c])) / 32767.0
		if math.Abs(gotPeak50-wantBase[c]*0.25) > 0.01 {
			t.Errorf("cue %d peak@50 = %.3f, want %.3f", c, gotPeak50, wantBase[c]*0.25)
		}
		gotPeak40 := float64(peakAbs(tones40[c])) / 32767.0
		if math.Abs(gotPeak40-wantBase[c]*0.16) > 0.01 {
			t.Errorf("cue %d peak@40 = %.3f, want %.3f", c, gotPeak40, wantBase[c]*0.16)
		}

		if p := peakAbs(tones0[c]); p != 0 {
			t.Errorf("cue %d peak@0 = %d, want 0", c, p)
		}
	}

	if totalBytes < 20_000 || totalBytes > 50_000 {
		t.Errorf("total tone RAM = %d bytes, want ~35 KB", totalBytes)
	}

	// Verify CueError has a silent gap between tone 1 (70ms) and tone 2 (95ms).
	errPCM := tones100[CueError]
	gapStart := 70 * audioSampleRate / 1000
	gapEnd := (70 + 25) * audioSampleRate / 1000
	if gapEnd >= len(errPCM) {
		t.Fatalf("CueError too short: %d samples", len(errPCM))
	}
	if p := peakAbs(errPCM[gapStart+24 : gapEnd-24]); p != 0 {
		t.Errorf("CueError mid-gap peak = %d, want 0", p)
	}
}

type fakeStreamRecord struct {
	mu       sync.Mutex
	samples  []int16
	drained  bool
	dropped  bool
	closed   bool
	onWrite  func(chunk []int16, writeIndex int)
	writeErr error
	writes   int
}

func (s *fakeStreamRecord) Write(samples []int16) error {
	s.mu.Lock()
	idx := s.writes
	s.writes++
	s.samples = append(s.samples, samples...)
	cb := s.onWrite
	err := s.writeErr
	s.mu.Unlock()
	if cb != nil {
		cb(samples, idx)
	}
	return err
}

func (s *fakeStreamRecord) Drain() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.drained = true
	return nil
}

func (s *fakeStreamRecord) Drop() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dropped = true
	return nil
}

func (s *fakeStreamRecord) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	return nil
}

type fakePCMSink struct {
	mu        sync.Mutex
	openErr   error
	openCalls int
	streams   []*fakeStreamRecord
	openDone  chan *fakeStreamRecord
	nextHook  func(*fakeStreamRecord)
}

func newFakePCMSink() *fakePCMSink {
	return &fakePCMSink{openDone: make(chan *fakeStreamRecord, 16)}
}

func (s *fakePCMSink) Open(string) (pcmStream, error) {
	s.mu.Lock()
	s.openCalls++
	err := s.openErr
	hook := s.nextHook
	s.nextHook = nil
	if err != nil {
		s.mu.Unlock()
		return nil, err
	}
	st := &fakeStreamRecord{}
	if hook != nil {
		hook(st)
	}
	s.streams = append(s.streams, st)
	s.mu.Unlock()
	select {
	case s.openDone <- st:
	default:
	}
	return st, nil
}

func waitClosedStream(t *testing.T, st *fakeStreamRecord) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		st.mu.Lock()
		closed := st.closed
		st.mu.Unlock()
		if closed {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatal("timed out waiting for stream close")
}

func firstNonZero(samples []int16) int {
	for i, s := range samples {
		if s != 0 {
			return i
		}
	}
	return -1
}

func trailingZeros(samples []int16) int {
	n := 0
	for i := len(samples) - 1; i >= 0 && samples[i] == 0; i-- {
		n++
	}
	return n
}

func TestAudioBurstMixerAndLifecycle(t *testing.T) {
	a0 := OpenAudio("default", 0)
	if a0 == nil {
		t.Fatal("OpenAudio(volume=0) == nil, want live *Audio")
	}
	a0.Close()

	// Build simple deterministic tones to verify exact lead-in, mixing, saturation, and tail.
	var tones [cueCount][]int16
	tones[CueTap] = make([]int16, 480)
	tones[CueHold] = make([]int16, 480)
	for i := range tones[CueTap] {
		tones[CueTap][i] = 20000
		tones[CueHold][i] = 20000
	}

	var curTime atomic.Int64
	curTime.Store(time.Unix(1000, 0).UnixNano())
	clock := func() time.Time { return time.Unix(0, curTime.Load()) }

	t.Run("cold lead-in, warm reopen, cold again, drain on normal close", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			sink := newFakePCMSink()
			a := newAudio(sink, "default", tones, clock)
			defer a.Close()

			// 1) First burst: cold -> 2160 zero lead-in + 480 tone + 5760 tail, Drain + Close.
			a.Play(CueTap)
			st1 := <-sink.openDone
			waitClosedStream(t, st1)
			// The worker records the close time only after closing the stream.
			synctest.Wait()

			st1.mu.Lock()
			if !st1.drained || st1.dropped || !st1.closed {
				t.Errorf("st1 lifecycle = (drained=%v dropped=%v closed=%v), want (true, false, true)", st1.drained, st1.dropped, st1.closed)
			}
			if idx := firstNonZero(st1.samples); idx != 2160 {
				t.Errorf("cold burst firstNonZero = %d, want 2160 (45ms)", idx)
			}
			if tz := trailingZeros(st1.samples); tz < 5760 {
				t.Errorf("cold burst trailingZeros = %d, want >= 5760 (120ms)", tz)
			}
			st1.mu.Unlock()

			// 2) Warm burst (2s later <= 4s): 0 lead-in.
			curTime.Add(int64(2 * time.Second))
			a.Play(CueTap)
			st2 := <-sink.openDone
			waitClosedStream(t, st2)
			synctest.Wait()

			st2.mu.Lock()
			if idx := firstNonZero(st2.samples); idx != 0 {
				t.Errorf("warm burst firstNonZero = %d, want 0", idx)
			}
			st2.mu.Unlock()

			// 3) Cold again (5s later > 4s): 2160 zero lead-in again.
			curTime.Add(int64(5 * time.Second))
			a.Play(CueTap)
			st3 := <-sink.openDone
			waitClosedStream(t, st3)

			st3.mu.Lock()
			if idx := firstNonZero(st3.samples); idx != 2160 {
				t.Errorf("re-cold burst firstNonZero = %d, want 2160", idx)
			}
			st3.mu.Unlock()
		})
	})

	t.Run("live additive mixing with int16 saturation clamp", func(t *testing.T) {
		// Longer tone (960 frames = 2 chunks) so a second cue overlaps chunk 2.
		var mixTones [cueCount][]int16
		mixTones[CueTap] = make([]int16, 960)
		mixTones[CueHold] = make([]int16, 480)
		for i := range mixTones[CueTap] {
			if i%2 == 0 {
				mixTones[CueTap][i] = 25000
			} else {
				mixTones[CueTap][i] = -25000
			}
		}
		for i := range mixTones[CueHold] {
			if i%2 == 0 {
				mixTones[CueHold][i] = 25000
			} else {
				mixTones[CueHold][i] = -25000
			}
		}

		sink := newFakePCMSink()
		var a *Audio
		queuedSecond := false
		sink.nextHook = func(st *fakeStreamRecord) {
			st.onWrite = func(_ []int16, writeIdx int) {
				// Lead-in is 5 writes (4*480 + 240); writeIdx == 5 is first tone chunk.
				if writeIdx == 5 && !queuedSecond {
					queuedSecond = true
					a.Play(CueHold)
				}
			}
		}
		a = newAudio(sink, "default", mixTones, clock)
		defer a.Close()

		a.Play(CueTap)
		st := <-sink.openDone
		waitClosedStream(t, st)

		st.mu.Lock()
		defer st.mu.Unlock()
		// Chunk 1 of tone at 2160..2639 has 25000; chunk 2 at 2640..3119 has 25000+25000 clamped to MaxInt16.
		if got := st.samples[2160]; got != 25000 {
			t.Errorf("first tone chunk sample = %d, want 25000", got)
		}
		if got := st.samples[2640]; got != math.MaxInt16 {
			t.Errorf("mixed positive saturated sample = %d, want %d (MaxInt16)", got, math.MaxInt16)
		}
		if got := st.samples[2641]; got != math.MinInt16 {
			t.Errorf("mixed negative saturated sample = %d, want %d (MinInt16)", got, math.MinInt16)
		}
		sink.mu.Lock()
		if len(sink.streams) != 1 {
			t.Errorf("streams opened = %d, want 1 (mixed into same burst)", len(sink.streams))
		}
		sink.mu.Unlock()
	})

	t.Run("Close calls Drop and Close, never Drain", func(t *testing.T) {
		sink := newFakePCMSink()
		started := make(chan struct{})
		release := make(chan struct{})
		sink.nextHook = func(st *fakeStreamRecord) {
			st.onWrite = func(_ []int16, writeIdx int) {
				if writeIdx == 0 {
					close(started)
					<-release
				}
			}
		}
		a := newAudio(sink, "default", tones, clock)
		a.Play(CueTap)
		st := <-sink.openDone
		<-started

		closeDone := make(chan struct{})
		go func() {
			a.Close()
			close(closeDone)
		}()
		<-a.stop
		close(release)

		select {
		case <-closeDone:
		case <-time.After(2 * time.Second):
			t.Fatal("Audio.Close hung")
		}

		st.mu.Lock()
		defer st.mu.Unlock()
		if !st.dropped || st.drained || !st.closed {
			t.Errorf("shutdown stream = (drained=%v dropped=%v closed=%v), want (false, true, true)", st.drained, st.dropped, st.closed)
		}
	})

	t.Run("open failure logs once per transition with 5s backoff", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			sink := newFakePCMSink()
			sink.openErr = errors.New("pipewire starting")
			a := newAudio(sink, "default", tones, clock)
			defer a.Close()

			var logs atomic.Int32
			a.logf = func(string, ...any) { logs.Add(1) }

			// First cue triggers open failure and logs once.
			a.Play(CueTap)
			synctest.Wait()
			if logs.Load() != 1 {
				t.Fatalf("initial failure logs = %d, want 1", logs.Load())
			}

			// Cues within 5s backoff are dropped without extra logs or Open calls.
			curTime.Add(int64(2 * time.Second))
			a.Play(CueTap)
			synctest.Wait()
			sink.mu.Lock()
			callsDuringBackoff := sink.openCalls
			sink.mu.Unlock()
			if logs.Load() != 1 || callsDuringBackoff != 1 {
				t.Errorf("during backoff: logs=%d openCalls=%d, want (1, 1)", logs.Load(), callsDuringBackoff)
			}

			// After 5s backoff expires, still failing -> no second log on same failure streak.
			curTime.Add(int64(4 * time.Second))
			a.Play(CueTap)
			synctest.Wait()
			if logs.Load() != 1 {
				t.Errorf("logs on continued failure = %d, want 1", logs.Load())
			}

			// After another 5s, open succeeds -> resets failure state.
			curTime.Add(int64(6 * time.Second))
			sink.mu.Lock()
			sink.openErr = nil
			sink.mu.Unlock()
			a.Play(CueTap)
			st := <-sink.openDone
			waitClosedStream(t, st)

			// Next failure is a new transition -> logs once more (total 2).
			sink.mu.Lock()
			sink.openErr = errors.New("pipewire restarted")
			sink.mu.Unlock()
			a.Play(CueTap)
			synctest.Wait()
			if logs.Load() != 2 {
				t.Errorf("logs after recovery + second failure = %d, want 2", logs.Load())
			}
		})
	})

	t.Run("write failure applies 5s backoff and logs once per transition", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			sink := newFakePCMSink()
			sink.nextHook = func(st *fakeStreamRecord) {
				st.writeErr = errors.New("broken pipe")
			}
			a := newAudio(sink, "default", tones, clock)
			defer a.Close()

			var logs atomic.Int32
			a.logf = func(string, ...any) { logs.Add(1) }

			// First cue opens, fails Write, drops/closes, and logs once.
			a.Play(CueTap)
			st1 := <-sink.openDone
			waitClosedStream(t, st1)
			// The worker closes the stream before it logs and starts the backoff.
			synctest.Wait()
			if logs.Load() != 1 {
				t.Fatalf("first write failure logs = %d, want 1", logs.Load())
			}

			// Cues within 5s backoff do not re-open or log again.
			curTime.Add(int64(2 * time.Second))
			a.Play(CueTap)
			synctest.Wait()
			sink.mu.Lock()
			callsDuringBackoff := sink.openCalls
			sink.mu.Unlock()
			if logs.Load() != 1 || callsDuringBackoff != 1 {
				t.Errorf("during write backoff: logs=%d openCalls=%d, want (1, 1)", logs.Load(), callsDuringBackoff)
			}

			// After 5s backoff, write succeeds -> recovers and clears failure state.
			curTime.Add(int64(4 * time.Second))
			sink.mu.Lock()
			sink.nextHook = nil
			sink.mu.Unlock()
			a.Play(CueTap)
			st2 := <-sink.openDone
			waitClosedStream(t, st2)
			if logs.Load() != 1 {
				t.Errorf("logs after recovery = %d, want 1", logs.Load())
			}
		})
	})
}

func TestCoordinatorNightMute(t *testing.T) {
	// Nil-safe coordinator does not panic.
	nilCoord := New(nil, nil, true)
	nilCoord.SetNight(true)
	nilCoord.Play(CueTap)
	nilCoord.Close()

	// Verify Player interface compliance.
	var _ Player = nilCoord
	nilCoord.SetVolume(50)
	var typedNilCoord *Coordinator
	typedNilCoord.SetVolume(50)

	dev := newFakeFFDevice(16)
	h, err := newHaptics(dev, 5*time.Millisecond)
	if err != nil {
		t.Fatalf("newHaptics: %v", err)
	}
	sink := newFakePCMSink()
	var tones [cueCount][]int16
	tones[CueTap] = []int16{0, 1000, 0}
	a := newAudio(sink, "default", tones, time.Now)

	coord := New(h, a, true)
	defer coord.Close()

	// Night + muteAtNight=true -> haptics fires, audio NEVER wakes.
	coord.SetNight(true)
	coord.Play(CueTap)
	if id := waitPlayID(t, dev.playSignal); id != 0 {
		t.Errorf("night CueTap haptic id = %d, want 0", id)
	}
	time.Sleep(30 * time.Millisecond)
	sink.mu.Lock()
	if len(sink.streams) != 0 {
		t.Errorf("audio opened %d times while muted at night, want 0", len(sink.streams))
	}
	sink.mu.Unlock()

	// Day -> both haptics and audio fire.
	coord.SetNight(false)
	coord.Play(CueTap)
	if id := waitPlayID(t, dev.playSignal); id != 0 {
		t.Errorf("day CueTap haptic id = %d, want 0", id)
	}
	st := <-sink.openDone
	waitClosedStream(t, st)

	// muteAtNight=false plays audio even at night.
	sink2 := newFakePCMSink()
	a2 := newAudio(sink2, "default", tones, time.Now)
	coord2 := New(nil, a2, false)
	defer coord2.Close()
	coord2.SetNight(true)
	coord2.Play(CueTap)
	st2 := <-sink2.openDone
	waitClosedStream(t, st2)
}
