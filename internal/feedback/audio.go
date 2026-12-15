package feedback

import (
	"math"
	"sync"
	"sync/atomic"
	"time"
)

const (
	audioChunkFrames    = 480  // 10 ms at 48 kHz
	audioColdLeadFrames = 2160 // 45 ms cold-wake silence to absorb amp unmute
	audioTailFrames     = 5760 // 120 ms trailing silence (> 1 4096-frame 51-qcom period)
	audioWarmWindow     = 4 * time.Second
	audioOpenBackoff    = 5 * time.Second
	audioLatencyUS      = 40000 // 40 ms
)

// pcmStream abstracts an open ALSA playback stream for deterministic tests.
type pcmStream interface {
	Write(samples []int16) error
	Drain() error
	Drop() error
	Close() error
}

// pcmSink opens a playback stream for a named ALSA device.
type pcmSink interface {
	Open(device string) (pcmStream, error)
}

// toneSet holds one pre-rendered PCM buffer per semantic cue.
type toneSet [cueCount][]int16

// Audio plays pre-rendered PCM feedback tones on an open-on-demand burst mixer.
type Audio struct {
	sink   pcmSink
	device string
	volMu  sync.Mutex
	vol    uint8 // guarded by volMu
	tones  atomic.Pointer[toneSet]
	now    func() time.Time
	logf   func(format string, args ...any)

	ch   chan Cue
	stop chan struct{}
	done chan struct{}
	once sync.Once
}

// OpenAudio creates an open-on-demand audio worker for the given ALSA device
// and master volume (0..100). Always returns a live *Audio (even when volume == 0)
// so live SetVolume calls can unmute without reopening the worker; while muted,
// Play returns immediately without waking the worker or audio device.
func OpenAudio(device string, volume uint8) *Audio {
	return openAudio(alsaPCMSink{}, device, volume, time.Now)
}

func openAudio(sink pcmSink, device string, volume uint8, now func() time.Time) *Audio {
	if device == "" {
		device = "default"
	}
	if volume > 100 {
		volume = 100
	}
	var ts *toneSet
	if volume > 0 {
		rendered := toneSet(RenderTones(volume))
		ts = &rendered
	}
	return newAudioWithState(sink, device, volume, ts, now)
}

func newAudio(sink pcmSink, device string, tones [cueCount][]int16, now func() time.Time) *Audio {
	ts := toneSet(tones)
	return newAudioWithState(sink, device, 100, &ts, now)
}

func newAudioWithState(sink pcmSink, device string, volume uint8, tones *toneSet, now func() time.Time) *Audio {
	a := &Audio{
		sink:   sink,
		device: device,
		now:    now,
		logf:   stderrLogf,
		ch:     make(chan Cue, 16),
		stop:   make(chan struct{}),
		done:   make(chan struct{}),
	}
	if volume > 0 && tones != nil {
		a.vol = volume
		a.tones.Store(tones)
	}
	go a.run()
	return a
}

// SetVolume updates the live audio output volume (0..100) without blocking active
// playback. In-flight voices finish cleanly; newly queued cues use the new level.
func (a *Audio) SetVolume(volume uint8) {
	if a == nil {
		return
	}
	if volume > 100 {
		volume = 100
	}
	a.volMu.Lock()
	defer a.volMu.Unlock()
	if volume == a.vol {
		return
	}
	a.vol = volume
	if volume == 0 {
		a.tones.Store(nil)
		return
	}
	ts := toneSet(RenderTones(volume))
	a.tones.Store(&ts)
}

// Play enqueues a cue for audio playback without blocking.
func (a *Audio) Play(cue Cue) {
	if a == nil || cue >= cueCount || a.tones.Load() == nil || isClosed(a.stop) {
		return
	}
	select {
	case a.ch <- cue:
	default:
	}
}

// Close aborts any in-progress burst with Drop()+Close() and waits for the
// worker goroutine to exit.
func (a *Audio) Close() {
	if a == nil {
		return
	}
	a.once.Do(func() {
		close(a.stop)
		<-a.done
	})
}

type activeVoice struct {
	pcm []int16
	pos int
}

func (a *Audio) run() {
	defer close(a.done)

	var lastClosed time.Time
	var retryAfter time.Time
	loggedErr := false

	for {
		var firstCue Cue
		select {
		case <-a.stop:
			return
		case firstCue = <-a.ch:
		}
		if isClosed(a.stop) {
			return
		}
		if firstCue >= cueCount {
			continue
		}
		ts := a.tones.Load()
		if ts == nil || len(ts[firstCue]) == 0 {
			continue
		}

		now := a.now()
		if !retryAfter.IsZero() && now.Before(retryAfter) {
			continue
		}

		stream, err := a.sink.Open(a.device)
		if err != nil {
			if !loggedErr {
				a.logf("hapanel: opening audio device %q: %v\n", a.device, err)
				loggedErr = true
			}
			retryAfter = now.Add(audioOpenBackoff)
			continue
		}

		cold := lastClosed.IsZero() || now.Sub(lastClosed) > audioWarmWindow
		aborted, writeErr := a.runBurst(stream, firstCue, ts, cold)
		if aborted || writeErr != nil {
			_ = stream.Drop()
			_ = stream.Close()
			if aborted {
				return
			}
			if !loggedErr {
				a.logf("hapanel: writing audio to %q: %v\n", a.device, writeErr)
				loggedErr = true
			}
			retryAfter = a.now().Add(audioOpenBackoff)
			lastClosed = time.Time{}
			continue
		}
		_ = stream.Drain()
		_ = stream.Close()
		loggedErr = false
		retryAfter = time.Time{}
		lastClosed = a.now()
	}
}

func (a *Audio) runBurst(stream pcmStream, firstCue Cue, firstTones *toneSet, cold bool) (aborted bool, writeErr error) {
	var chunk [audioChunkFrames]int16

	if cold {
		for rem := audioColdLeadFrames; rem > 0; {
			if isClosed(a.stop) {
				return true, nil
			}
			n := min(audioChunkFrames, rem)
			if err := stream.Write(chunk[:n]); err != nil {
				return false, err
			}
			rem -= n
		}
	}

	voices := []activeVoice{{pcm: firstTones[firstCue]}}
	tailWritten := 0

	for {
		if isClosed(a.stop) {
			return true, nil
		}

		// Non-blockingly drain queued cues so rapid taps mix live on the open stream.
	drain:
		for {
			select {
			case c := <-a.ch:
				cur := a.tones.Load()
				if c < cueCount && cur != nil && len(cur[c]) > 0 {
					voices = append(voices, activeVoice{pcm: cur[c]})
					tailWritten = 0
				}
			default:
				break drain
			}
		}

		if len(voices) == 0 {
			if tailWritten >= audioTailFrames {
				return isClosed(a.stop), nil
			}
			clear(chunk[:])
			n := min(audioChunkFrames, audioTailFrames-tailWritten)
			if err := stream.Write(chunk[:n]); err != nil {
				return false, err
			}
			tailWritten += n
			continue
		}

		var mix [audioChunkFrames]int32
		kept := voices[:0]
		for _, v := range voices {
			n := min(audioChunkFrames, len(v.pcm)-v.pos)
			for i := range n {
				mix[i] += int32(v.pcm[v.pos+i])
			}
			v.pos += n
			if v.pos < len(v.pcm) {
				kept = append(kept, v)
			}
		}
		voices = kept

		for i := range audioChunkFrames {
			s := mix[i]
			if s > math.MaxInt16 {
				s = math.MaxInt16
			} else if s < math.MinInt16 {
				s = math.MinInt16
			}
			chunk[i] = int16(s)
		}

		if err := stream.Write(chunk[:]); err != nil {
			return false, err
		}
	}
}
