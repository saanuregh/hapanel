package feedback

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestAudioLiveSetVolumeAndZeroWake(t *testing.T) {
	// Nil receiver is safe.
	var nilAudio *Audio
	nilAudio.SetVolume(60)

	// OpenAudio at volume 0 returns a live worker without touching ALSA on Play.
	liveMuted := OpenAudio("default", 0)
	if liveMuted == nil {
		t.Fatal("OpenAudio(default, 0) == nil, want non-nil")
	}
	liveMuted.Play(CueTap)
	if n := len(liveMuted.ch); n != 0 {
		t.Errorf("muted Play enqueued %d cues, want 0", n)
	}
	liveMuted.Close()

	var curTime atomic.Int64
	curTime.Store(time.Unix(1000, 0).UnixNano())
	clock := func() time.Time { return time.Unix(0, curTime.Load()) }

	t.Run("zero wake at 0, unmute at 60, clamp above 100, re-mute at 0", func(t *testing.T) {
		sink := newFakePCMSink()
		a := openAudio(sink, "default", 0, clock)
		defer a.Close()

		// Starting at 0% never wakes the worker or opens pcmSink.
		for range 5 {
			a.Play(CueTap)
		}
		time.Sleep(25 * time.Millisecond)
		sink.mu.Lock()
		if sink.openCalls != 0 {
			t.Fatalf("openCalls while muted at start = %d, want 0", sink.openCalls)
		}
		sink.mu.Unlock()
		if n := len(a.ch); n != 0 {
			t.Fatalf("queued cues while muted at start = %d, want 0", n)
		}

		// SetVolume(60) renders audible samples and opens pcmSink.
		a.SetVolume(60)
		a.Play(CueTap)
		st1 := <-sink.openDone
		waitClosedStream(t, st1)

		wantPeak60 := peakAbs(RenderTones(60)[CueTap])
		st1.mu.Lock()
		gotPeak60 := peakAbs(st1.samples)
		st1.mu.Unlock()
		if gotPeak60 == 0 || gotPeak60 != wantPeak60 {
			t.Errorf("peak@60 = %d, want %d", gotPeak60, wantPeak60)
		}

		// Redundant SetVolume(60) is a no-op and stays audible; >100 clamps to 100.
		a.SetVolume(60)
		a.SetVolume(150)
		curTime.Add(int64(time.Second))
		a.Play(CueTap)
		st2 := <-sink.openDone
		waitClosedStream(t, st2)

		wantPeak100 := peakAbs(RenderTones(100)[CueTap])
		st2.mu.Lock()
		gotPeak100 := peakAbs(st2.samples)
		st2.mu.Unlock()
		if gotPeak100 != wantPeak100 {
			t.Errorf("peak@150 (clamped to 100) = %d, want %d", gotPeak100, wantPeak100)
		}

		// SetVolume(0) stops opening pcmSink again with zero wakeup.
		a.SetVolume(0)
		sink.mu.Lock()
		opensBeforeMute := sink.openCalls
		sink.mu.Unlock()

		for range 5 {
			a.Play(CueTap)
		}
		time.Sleep(25 * time.Millisecond)
		sink.mu.Lock()
		opensAfterMute := sink.openCalls
		sink.mu.Unlock()
		if opensAfterMute != opensBeforeMute {
			t.Errorf("openCalls after SetVolume(0) = %d, want %d", opensAfterMute, opensBeforeMute)
		}
		if n := len(a.ch); n != 0 {
			t.Errorf("queued cues after SetVolume(0) = %d, want 0", n)
		}

		// Coordinator.SetVolume forwards to Audio.SetVolume via Player interface.
		var p Player = New(nil, a, false)
		p.SetVolume(40)
		curTime.Add(int64(time.Second))
		p.Play(CueTap)
		st3 := <-sink.openDone
		waitClosedStream(t, st3)

		wantPeak40 := peakAbs(RenderTones(40)[CueTap])
		st3.mu.Lock()
		gotPeak40 := peakAbs(st3.samples)
		st3.mu.Unlock()
		if gotPeak40 != wantPeak40 {
			t.Errorf("Coordinator.SetVolume(40) peak = %d, want %d", gotPeak40, wantPeak40)
		}
	})

	t.Run("mid-burst SetVolume takes effect on next queued cue", func(t *testing.T) {
		sink := newFakePCMSink()
		var a *Audio
		switched := false
		sink.nextHook = func(st *fakeStreamRecord) {
			st.onWrite = func(_ []int16, writeIdx int) {
				// Lead-in is 5 writes; trigger volume jump during first cue's audio.
				if writeIdx == 5 && !switched {
					switched = true
					a.SetVolume(100)
					a.Play(CueTap)
				}
			}
		}
		a = openAudio(sink, "default", 30, clock)
		defer a.Close()

		a.Play(CueTap)
		st := <-sink.openDone
		waitClosedStream(t, st)

		wantPeak30 := peakAbs(RenderTones(30)[CueTap])
		wantPeak100 := peakAbs(RenderTones(100)[CueTap])
		st.mu.Lock()
		gotPeak := peakAbs(st.samples)
		st.mu.Unlock()
		if gotPeak <= wantPeak30 || gotPeak < wantPeak100/2 {
			t.Errorf("mid-burst upgraded peak = %d, want near %d (> %d)", gotPeak, wantPeak100, wantPeak30)
		}
		sink.mu.Lock()
		if len(sink.streams) != 1 {
			t.Errorf("streams opened = %d, want 1", len(sink.streams))
		}
		sink.mu.Unlock()
	})

	t.Run("concurrent Play and SetVolume is race-free", func(t *testing.T) {
		sink := newFakePCMSink()
		a := openAudio(sink, "default", 0, clock)

		var wg sync.WaitGroup
		wg.Add(3)
		go func() {
			defer wg.Done()
			vols := []uint8{0, 20, 60, 100, 150, 0, 40}
			for i := range 80 {
				a.SetVolume(vols[i%len(vols)])
			}
		}()
		go func() {
			defer wg.Done()
			vols := []uint8{50, 0, 80, 0, 100}
			for i := range 80 {
				a.SetVolume(vols[i%len(vols)])
			}
		}()
		go func() {
			defer wg.Done()
			for i := range 200 {
				a.Play(Cue(i % int(cueCount)))
			}
		}()
		wg.Wait()
		a.Close()
	})
}
