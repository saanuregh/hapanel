package feedback

import (
	"errors"
	"fmt"
	"math/bits"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	evFF     = 0x15
	ffRumble = 0x50
)

const (
	slotTap = iota
	slotTick
	slotHold
	slotConfirm
	slotError1
	slotError2
	slotCount
)

const (
	// Play returns asynchronously while the kernel runs error1 (45 ms), so wait
	// 45 ms + 55 ms for a distinct 55 ms silent gap on ERM motors.
	errorPulseGap  = 55 * time.Millisecond
	errorPulseWait = 45*time.Millisecond + errorPulseGap
)

type rumbleSpec struct {
	magnitude uint16
	lengthMS  uint16
}

var slotSpecs = [slotCount]rumbleSpec{
	slotTap:     {magnitude: 0x6600, lengthMS: 18},
	slotTick:    {magnitude: 0x4C00, lengthMS: 15},
	slotHold:    {magnitude: 0xB300, lengthMS: 45},
	slotConfirm: {magnitude: 0x7300, lengthMS: 22},
	slotError1:  {magnitude: 0xD900, lengthMS: 45},
	slotError2:  {magnitude: 0xD900, lengthMS: 65},
}

// ffDevice abstracts Linux evdev force-feedback ioctls/writes for deterministic tests.
type ffDevice interface {
	MaxEffects() int
	UploadRumble(id int16, strong, weak uint16, lengthMS uint16) (int16, error)
	Play(id int16) error
	Stop(id int16) error
	Remove(id int16) error
	Close() error
}

// hasSysfsBit parses a Linux sysfs bitmap (MSB-first space-separated hex words)
// and reports whether bit is set for an unsigned-long width of wordBits.
func hasSysfsBit(raw string, bit, wordBits int) bool {
	if bit < 0 || wordBits <= 0 || wordBits > 64 {
		return false
	}
	words := strings.Fields(raw)
	wordIdx := bit / wordBits
	if wordIdx >= len(words) {
		return false
	}
	v, err := strconv.ParseUint(words[len(words)-1-wordIdx], 16, 64)
	if err != nil {
		return false
	}
	return (v & (uint64(1) << uint(bit%wordBits))) != 0
}

func isEventNode(name string) bool {
	if !strings.HasPrefix(name, "event") || len(name) == len("event") {
		return false
	}
	for i := len("event"); i < len(name); i++ {
		if name[i] < '0' || name[i] > '9' {
			return false
		}
	}
	return true
}

// DiscoverHaptics scans <root>/sys/class/input/event* sorted by name for the
// first device exposing EV_FF and FF_RUMBLE whose /dev/input/eventN node opens
// O_RDWR|O_CLOEXEC. Returns ("", nil) if no FF_RUMBLE device exists, or an
// actionable error if one exists in sysfs but cannot be opened read-write.
func DiscoverHaptics(root string) (string, error) {
	sysDir := filepath.Join(root, "sys", "class", "input")
	entries, err := os.ReadDir(sysDir)
	if err != nil {
		return "", nil
	}

	var firstUnopenable string
	var firstErr error
	for _, entry := range entries {
		name := entry.Name()
		if !isEventNode(name) {
			continue
		}
		capDir := filepath.Join(sysDir, name, "device", "capabilities")
		evRaw, err := os.ReadFile(filepath.Join(capDir, "ev"))
		if err != nil || !hasSysfsBit(string(evRaw), evFF, bits.UintSize) {
			continue
		}
		ffRaw, err := os.ReadFile(filepath.Join(capDir, "ff"))
		if err != nil || !hasSysfsBit(string(ffRaw), ffRumble, bits.UintSize) {
			continue
		}

		devPath := filepath.Join(root, "dev", "input", name)
		fd, err := syscall.Open(devPath, syscall.O_RDWR|syscall.O_CLOEXEC, 0)
		if err == nil {
			_ = syscall.Close(fd)
			return devPath, nil
		}
		if firstUnopenable == "" {
			firstUnopenable = devPath
			firstErr = err
		}
	}

	if firstUnopenable != "" {
		return "", fmt.Errorf(
			"haptics device %s is not openable read-write (%v; add the user to the `input` group and allow `char-input rw`)",
			firstUnopenable,
			firstErr,
		)
	}
	return "", nil
}

// Haptics drives a Linux evdev force-feedback device on a dedicated worker goroutine.
type Haptics struct {
	dev        ffDevice
	errorWait  time.Duration
	singleSlot bool
	slotIDs    [slotCount]int16
	reusedID   int16
	reusedSlot int
	logf       func(format string, args ...any)

	mu       sync.Mutex
	hasCue   bool
	pending  Cue
	closed   bool
	disabled bool

	notify chan struct{}
	stop   chan struct{}
	done   chan struct{}
	once   sync.Once
}

// OpenHaptics opens an evdev force-feedback device, pre-uploads rumble slots,
// and starts the non-blocking worker goroutine.
func OpenHaptics(path string) (*Haptics, error) {
	dev, err := openLinuxFFDevice(path)
	if err != nil {
		return nil, err
	}
	return newHaptics(dev, errorPulseWait)
}

func newHaptics(dev ffDevice, errorWait time.Duration) (*Haptics, error) {
	maxEffects := dev.MaxEffects()
	if maxEffects < 1 {
		_ = dev.Close()
		return nil, fmt.Errorf("haptics device reports %d effect slots (need at least 1)", maxEffects)
	}

	h := &Haptics{
		dev:       dev,
		errorWait: errorWait,
		reusedID:  -1,
		logf:      stderrLogf,
		notify:    make(chan struct{}, 1),
		stop:      make(chan struct{}),
		done:      make(chan struct{}),
	}

	if maxEffects >= slotCount {
		for i, spec := range slotSpecs {
			id, err := dev.UploadRumble(-1, spec.magnitude, spec.magnitude, spec.lengthMS)
			if err != nil {
				for _, prev := range h.slotIDs[:i] {
					_ = dev.Remove(prev)
				}
				_ = dev.Close()
				return nil, fmt.Errorf("uploading haptics slot %d: %w", i, err)
			}
			h.slotIDs[i] = id
		}
	} else {
		spec := slotSpecs[slotTap]
		id, err := dev.UploadRumble(-1, spec.magnitude, spec.magnitude, spec.lengthMS)
		if err != nil {
			_ = dev.Close()
			return nil, fmt.Errorf("uploading haptics fallback slot: %w", err)
		}
		h.singleSlot = true
		h.reusedID = id
		h.reusedSlot = slotTap
	}

	go h.run()
	return h, nil
}

// Play queues a haptic cue without blocking. Latest cue wins, except a pending
// CueError is never overwritten by a non-error cue.
func (h *Haptics) Play(cue Cue) {
	if h == nil || cue >= cueCount {
		return
	}
	h.mu.Lock()
	if h.closed || h.disabled {
		h.mu.Unlock()
		return
	}
	if !h.hasCue || h.pending != CueError || cue == CueError {
		h.pending = cue
		h.hasCue = true
		select {
		case h.notify <- struct{}{}:
		default:
		}
	}
	h.mu.Unlock()
}

// Close stops any active effect, removes all uploaded slots, closes the device,
// and waits for the worker goroutine to exit.
func (h *Haptics) Close() {
	if h == nil {
		return
	}
	h.once.Do(func() {
		h.mu.Lock()
		h.closed = true
		h.hasCue = false
		h.mu.Unlock()
		close(h.stop)
		<-h.done
	})
}

func (h *Haptics) popPending() (Cue, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.hasCue || h.closed || h.disabled {
		return 0, false
	}
	cue := h.pending
	h.hasCue = false
	// Drain notify under mu so only a subsequent Play can preempt CueError's wait.
	select {
	case <-h.notify:
	default:
	}
	return cue, true
}

func (h *Haptics) handleError(err error) bool {
	if !errors.Is(err, syscall.ENODEV) {
		return true
	}
	h.mu.Lock()
	h.disabled = true
	h.hasCue = false
	h.mu.Unlock()
	h.logf("hapanel: haptics device disconnected, disabling: %v\n", err)
	return false
}

func (h *Haptics) playSlot(slot int, activeID *int16) bool {
	var id int16
	if h.singleSlot {
		if h.reusedSlot != slot {
			spec := slotSpecs[slot]
			newID, err := h.dev.UploadRumble(h.reusedID, spec.magnitude, spec.magnitude, spec.lengthMS)
			if err != nil {
				return h.handleError(err)
			}
			h.reusedID = newID
			h.reusedSlot = slot
		}
		id = h.reusedID
	} else {
		id = h.slotIDs[slot]
	}

	if err := h.dev.Play(id); err != nil {
		return h.handleError(err)
	}
	*activeID = id
	return true
}

func (h *Haptics) run() {
	var activeID int16 = -1
	defer func() {
		if activeID >= 0 {
			_ = h.dev.Stop(activeID)
		}
		if h.singleSlot {
			_ = h.dev.Remove(h.reusedID)
		} else {
			for _, id := range h.slotIDs {
				_ = h.dev.Remove(id)
			}
		}
		_ = h.dev.Close()
		close(h.done)
	}()

	for {
		cue, ok := h.popPending()
		if !ok {
			select {
			case <-h.stop:
				return
			case <-h.notify:
				continue
			}
		}
		if isClosed(h.stop) {
			return
		}

		if cue != CueError {
			if !h.playSlot(int(cue), &activeID) {
				return
			}
			continue
		}

		if !h.playSlot(slotError1, &activeID) {
			return
		}
		timer := time.NewTimer(h.errorWait)
		select {
		case <-h.stop:
			timer.Stop()
			return
		case <-h.notify:
			timer.Stop()
			if activeID >= 0 {
				_ = h.dev.Stop(activeID)
			}
			continue
		case <-timer.C:
		}
		if isClosed(h.stop) {
			return
		}
		if !h.playSlot(slotError2, &activeID) {
			return
		}
	}
}
