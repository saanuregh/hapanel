// Package sys provides Linux host integrations: backlight dimming, battery
// discovery/reading, host stats sampling, and systemd sd_notify/watchdog support.
package sys

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	fadeSteps        uint32 = 20
	fadeStepInterval        = 50 * time.Millisecond
)

func readSysFile(dir, name string) (string, bool) {
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return "", false
	}
	return string(b), true
}

func maxBrightness(dir string) (uint32, bool) {
	raw, ok := readSysFile(dir, "max_brightness")
	if !ok {
		return 0, false
	}
	v, err := strconv.ParseUint(strings.TrimSpace(raw), 10, 32)
	if err != nil || v == 0 {
		return 0, false
	}
	return uint32(v), true
}

// DiscoverBacklight scans <root>/sys/class/backlight/* sorted by name for the
// first valid device whose brightness file is writable. Returns an error with
// an actionable hint if a backlight exists but none can be written.
func DiscoverBacklight(root string) (string, error) {
	dir := filepath.Join(root, "sys", "class", "backlight")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", nil
	}

	var firstUnwritable string
	for _, entry := range entries {
		p := filepath.Join(dir, entry.Name())
		if _, ok := maxBrightness(p); !ok {
			continue
		}
		brightness := filepath.Join(p, "brightness")
		f, err := os.OpenFile(brightness, os.O_WRONLY, 0)
		if err == nil {
			_ = f.Close()
			return p, nil
		}
		if firstUnwritable == "" {
			firstUnwritable = brightness
		}
	}
	if firstUnwritable != "" {
		return "", fmt.Errorf(
			"backlight %s is not writable (add the user to the `video` group and install contrib/99-hapanel-backlight.rules)",
			firstUnwritable,
		)
	}
	return "", nil
}

// TargetLevel converts a 0..=100 percentage to a hardware level, clamping
// non-zero percentages to at least 1 so low-max_brightness panels never turn
// completely off unless percent == 0.
func TargetLevel(max uint32, percent uint8) uint32 {
	if percent == 0 || max == 0 {
		return 0
	}
	p := percent
	if p > 100 {
		p = 100
	}
	scaled := uint32(math.Round(float64(max) * float64(p) / 100.0))
	if scaled < 1 {
		return 1
	}
	if scaled > max {
		return max
	}
	return scaled
}

// Fade returns the levels written on the way from from to to, ending exactly at to.
func Fade(from, to, steps uint32) []uint32 {
	out := make([]uint32, 0, steps)
	for i := uint32(1); i <= steps; i++ {
		t := float64(i) / float64(steps)
		level := uint32(math.Round(float64(from) + (float64(to)-float64(from))*t))
		out = append(out, level)
	}
	return out
}

// Backlight controls a Linux backlight directory (/sys/class/backlight/<name>).
type Backlight struct {
	dir          string
	max          uint32
	stepInterval time.Duration

	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
}

// OpenBacklight returns nil when dir has no readable max_brightness > 0.
func OpenBacklight(dir string) *Backlight {
	max, ok := maxBrightness(dir)
	if !ok {
		return nil
	}
	return &Backlight{
		dir:          dir,
		max:          max,
		stepInterval: fadeStepInterval,
	}
}

// Max returns the device's max_brightness value.
func (b *Backlight) Max() uint32 {
	return b.max
}

// Close cancels any in-flight fade goroutine and waits for it to exit.
func (b *Backlight) Close() {
	b.mu.Lock()
	cancel, done := b.cancel, b.done
	b.cancel, b.done = nil, nil
	b.mu.Unlock()
	if cancel != nil {
		cancel()
		<-done
	}
}

// FadeTo fades to percent (0..=100) of the maximum from the current level.
func (b *Backlight) FadeTo(percent uint8) {
	b.Close()

	to := TargetLevel(b.max, percent)
	raw, ok := readSysFile(b.dir, "actual_brightness")
	if !ok {
		raw, ok = readSysFile(b.dir, "brightness")
	}
	var from uint32
	hasFrom := false
	if ok {
		if v, err := strconv.ParseUint(strings.TrimSpace(raw), 10, 32); err == nil {
			from = uint32(v)
			hasFrom = true
		}
	}
	if hasFrom && from == to {
		return
	}
	if !hasFrom {
		from = to
	}

	levels := Fade(from, to, fadeSteps)
	file := filepath.Join(b.dir, "brightness")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})

	b.mu.Lock()
	b.cancel = cancel
	b.done = done
	b.mu.Unlock()

	go func() {
		defer close(done)
		ticker := time.NewTicker(b.stepInterval)
		defer ticker.Stop()

		for _, level := range levels {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := os.WriteFile(file, []byte(strconv.FormatUint(uint64(level), 10)), 0o644); err != nil {
					fmt.Fprintf(os.Stderr, "hapanel: setting the backlight in %s: %v\n", file, err)
					return
				}
			}
		}
	}()
}
