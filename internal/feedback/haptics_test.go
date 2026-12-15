package feedback

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

func writeFeedbackTree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for rel, content := range files {
		full := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestDiscoverHaptics(t *testing.T) {
	// Verify MSB-first bitmap parsing on both 64-bit (live sr-f1 values) and 32-bit layouts.
	if !hasSysfsBit("107030000 0", 0x50, 64) {
		t.Error("hasSysfsBit(sr-f1 ff, FF_RUMBLE, 64) = false, want true")
	}
	if !hasSysfsBit("107030000 0", 0x60, 64) {
		t.Error("hasSysfsBit(sr-f1 ff, FF_GAIN, 64) = false, want true")
	}
	if hasSysfsBit("107030000 0", 0x00, 64) {
		t.Error("hasSysfsBit(sr-f1 ff, bit 0, 64) = true, want false")
	}
	if !hasSysfsBit("200001\n", 0x15, 64) {
		t.Error("hasSysfsBit(sr-f1 ev, EV_FF, 64) = false, want true")
	}
	// 32-bit layout: bit 0x50 (80) = word 2 from LSB, bit 16 (0x10000).
	if !hasSysfsBit("10000 0 0", 0x50, 32) {
		t.Error("hasSysfsBit(32-bit, FF_RUMBLE, 32) = false, want true")
	}
	if hasSysfsBit("10000 0", 0x50, 32) {
		t.Error("hasSysfsBit(short 32-bit, FF_RUMBLE, 32) = true, want false")
	}
	if hasSysfsBit("zzzz", 0, 64) {
		t.Error("hasSysfsBit(invalid hex) = true, want false")
	}

	// Missing sysfs yields silent no-op ("", nil).
	empty := t.TempDir()
	if got, err := DiscoverHaptics(empty); err != nil || got != "" {
		t.Fatalf("DiscoverHaptics(empty) = (%q, %v), want (\"\", nil)", got, err)
	}

	// Sorted discovery skips non-FF and non-rumble devices, picking the first matching writable node.
	tree := writeFeedbackTree(t, map[string]string{
		"sys/class/input/event0/device/capabilities/ev": "1",
		"sys/class/input/event0/device/capabilities/ff": "0",
		"dev/input/event0": "",

		"sys/class/input/event1/device/capabilities/ev": "200001",
		"sys/class/input/event1/device/capabilities/ff": "0",
		"dev/input/event1": "",

		"sys/class/input/event4/device/capabilities/ev": "200001",
		"sys/class/input/event4/device/capabilities/ff": "107030000 0",
		"dev/input/event4": "",

		"sys/class/input/event5/device/capabilities/ev": "200001",
		"sys/class/input/event5/device/capabilities/ff": "107030000 0",
		"dev/input/event5": "",
	})
	got, err := DiscoverHaptics(tree)
	if err != nil {
		t.Fatalf("DiscoverHaptics(tree) unexpected error: %v", err)
	}
	want := filepath.Join(tree, "dev/input/event4")
	if got != want {
		t.Errorf("DiscoverHaptics(tree) = %q, want %q", got, want)
	}

	// Matching sysfs device whose dev node is not writable O_RDWR returns an actionable error.
	ro := writeFeedbackTree(t, map[string]string{
		"sys/class/input/event4/device/capabilities/ev": "200001",
		"sys/class/input/event4/device/capabilities/ff": "107030000 0",
		"dev/input/event4": "",
	})
	devPath := filepath.Join(ro, "dev/input/event4")
	if err := os.Chmod(devPath, 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(devPath, 0o644) })
	if os.Geteuid() != 0 {
		_, err = DiscoverHaptics(ro)
		if err == nil || !strings.Contains(err.Error(), "input") {
			t.Errorf("DiscoverHaptics(ro) err = %v, want actionable error mentioning input group", err)
		}
	}
}

type uploadCall struct {
	id       int16
	strong   uint16
	weak     uint16
	lengthMS uint16
	assigned int16
}

type fakeFFDevice struct {
	mu         sync.Mutex
	maxEffects int
	nextID     int16
	uploads    []uploadCall
	plays      []int16
	stops      []int16
	removes    []int16
	closed     bool
	playErr    error
	onPlay     func(id int16)
	playSignal chan int16
}

func newFakeFFDevice(maxEffects int) *fakeFFDevice {
	return &fakeFFDevice{
		maxEffects: maxEffects,
		playSignal: make(chan int16, 64),
	}
}

func (d *fakeFFDevice) MaxEffects() int { return d.maxEffects }

func (d *fakeFFDevice) UploadRumble(id int16, strong, weak, lengthMS uint16) (int16, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	assigned := id
	if assigned < 0 {
		assigned = d.nextID
		d.nextID++
	}
	d.uploads = append(d.uploads, uploadCall{
		id:       id,
		strong:   strong,
		weak:     weak,
		lengthMS: lengthMS,
		assigned: assigned,
	})
	return assigned, nil
}

func (d *fakeFFDevice) Play(id int16) error {
	d.mu.Lock()
	err := d.playErr
	onPlay := d.onPlay
	if err == nil {
		d.plays = append(d.plays, id)
	}
	d.mu.Unlock()
	if err != nil {
		return err
	}
	select {
	case d.playSignal <- id:
	default:
	}
	if onPlay != nil {
		onPlay(id)
	}
	return nil
}

func (d *fakeFFDevice) Stop(id int16) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.stops = append(d.stops, id)
	return nil
}

func (d *fakeFFDevice) Remove(id int16) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.removes = append(d.removes, id)
	return nil
}

func (d *fakeFFDevice) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.closed = true
	return nil
}

func waitPlayID(t *testing.T, ch <-chan int16) int16 {
	t.Helper()
	select {
	case id := <-ch:
		return id
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for haptic play")
		return -1
	}
}

func TestHapticsWorkerAndErrorDoublePulse(t *testing.T) {
	t.Run("6-slot pre-upload, double pulse, preemption, priority, cleanup", func(t *testing.T) {
		dev := newFakeFFDevice(16)
		h, err := newHaptics(dev, 30*time.Millisecond)
		if err != nil {
			t.Fatalf("newHaptics: %v", err)
		}

		// Verify 6 pre-uploaded ERM slots with exact strong==weak magnitudes and durations.
		wantSpecs := []struct {
			mag uint16
			ms  uint16
		}{
			{0x6600, 18}, // CueTap
			{0x4C00, 15}, // CueTick
			{0xB300, 45}, // CueHold
			{0x7300, 22}, // CueConfirm
			{0xD900, 45}, // error1
			{0xD900, 65}, // error2
		}
		dev.mu.Lock()
		if len(dev.uploads) != len(wantSpecs) {
			t.Fatalf("uploads = %d, want %d", len(dev.uploads), len(wantSpecs))
		}
		for i, want := range wantSpecs {
			got := dev.uploads[i]
			if got.id != -1 || got.strong != want.mag || got.weak != want.mag || got.lengthMS != want.ms {
				t.Errorf("slot %d upload = %+v, want id=-1 mag=0x%x ms=%d", i, got, want.mag, want.ms)
			}
		}
		dev.mu.Unlock()

		// Single-pulse cue plays pre-uploaded slot with no extra uploads.
		h.Play(CueTap)
		if id := waitPlayID(t, dev.playSignal); id != 0 {
			t.Errorf("CueTap played id %d, want 0", id)
		}
		h.Play(CueConfirm)
		if id := waitPlayID(t, dev.playSignal); id != 3 {
			t.Errorf("CueConfirm played id %d, want 3", id)
		}

		// CueError fires both error1 (4) and error2 (5) separated by the gap.
		h.Play(CueError)
		if id := waitPlayID(t, dev.playSignal); id != 4 {
			t.Errorf("CueError pulse 1 played id %d, want 4", id)
		}
		if id := waitPlayID(t, dev.playSignal); id != 5 {
			t.Errorf("CueError pulse 2 played id %d, want 5", id)
		}

		// Preemptible gap: CueTap arriving right after pulse 1 cancels pulse 2.
		h.Play(CueError)
		if id := waitPlayID(t, dev.playSignal); id != 4 {
			t.Errorf("preempted CueError pulse 1 played id %d, want 4", id)
		}
		h.Play(CueTap)
		if id := waitPlayID(t, dev.playSignal); id != 0 {
			t.Errorf("preemption played id %d, want 0 (CueTap)", id)
		}

		// CueError priority: while worker is blocked in Play, CueError is not overwritten by CueTick.
		release := make(chan struct{})
		entered := make(chan struct{})
		dev.mu.Lock()
		dev.onPlay = func(id int16) {
			if id == 2 {
				close(entered)
				<-release
			}
		}
		dev.mu.Unlock()

		h.Play(CueHold)
		<-entered
		_ = waitPlayID(t, dev.playSignal)
		h.Play(CueError)
		h.Play(CueTick) // must NOT overwrite pending CueError
		dev.mu.Lock()
		dev.onPlay = nil
		dev.mu.Unlock()
		close(release)

		if id := waitPlayID(t, dev.playSignal); id != 4 {
			t.Errorf("after priority queue, played id %d, want 4 (CueError)", id)
		}
		if id := waitPlayID(t, dev.playSignal); id != 5 {
			t.Errorf("after priority queue, pulse 2 played id %d, want 5", id)
		}

		// Close stops active effect, removes all 6 uploaded IDs, and closes device.
		h.Close()
		h.Close() // idempotent

		dev.mu.Lock()
		defer dev.mu.Unlock()
		if !dev.closed {
			t.Error("Close did not close device")
		}
		if len(dev.stops) == 0 {
			t.Error("Close did not stop active effect")
		}
		if len(dev.removes) != 6 {
			t.Errorf("Close removed %d effects, want 6", len(dev.removes))
		}
	})

	t.Run("1-slot fallback when MaxEffects < 6", func(t *testing.T) {
		dev := newFakeFFDevice(1)
		h, err := newHaptics(dev, 5*time.Millisecond)
		if err != nil {
			t.Fatalf("newHaptics(1-slot): %v", err)
		}
		h.Play(CueHold)
		if id := waitPlayID(t, dev.playSignal); id != 0 {
			t.Errorf("1-slot CueHold played id %d, want 0", id)
		}
		h.Close()

		dev.mu.Lock()
		defer dev.mu.Unlock()
		if len(dev.uploads) < 2 {
			t.Fatalf("1-slot uploads = %d, want >= 2 (initial + update)", len(dev.uploads))
		}
		last := dev.uploads[len(dev.uploads)-1]
		if last.id != 0 || last.strong != 0xB300 || last.lengthMS != 45 {
			t.Errorf("1-slot update = %+v, want reused id=0 mag=0xB300 ms=45", last)
		}
		if len(dev.removes) != 1 || dev.removes[0] != 0 {
			t.Errorf("1-slot removes = %v, want [0]", dev.removes)
		}
	})

	t.Run("ENODEV logs once and disables", func(t *testing.T) {
		dev := newFakeFFDevice(16)
		dev.playErr = syscall.ENODEV
		h, err := newHaptics(dev, 5*time.Millisecond)
		if err != nil {
			t.Fatalf("newHaptics: %v", err)
		}
		var logs atomic.Int32
		h.logf = func(string, ...any) { logs.Add(1) }

		h.Play(CueTap)
		select {
		case <-h.done:
		case <-time.After(2 * time.Second):
			t.Fatal("worker did not disable/exit on ENODEV")
		}
		h.Play(CueTap)
		h.Close()

		if got := logs.Load(); got != 1 {
			t.Errorf("ENODEV log count = %d, want 1", got)
		}
	})
}
