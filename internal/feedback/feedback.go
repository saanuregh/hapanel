// Package feedback synthesizes haptic and speaker audio feedback cues.
package feedback

import (
	"fmt"
	"os"
	"sync/atomic"
)

// Cue identifies a semantic UI feedback event.
type Cue uint8

const (
	CueTap Cue = iota
	CueTick
	CueHold
	CueConfirm
	CueError
	cueCount
)

// Player plays semantic UI feedback cues and tracks night-mode muting and audio volume.
type Player interface {
	Play(Cue)
	SetNight(bool)
	SetVolume(volume uint8)
}

// Coordinator fans out cues to optional haptic and audio backends while
// respecting night-mode audio muting.
type Coordinator struct {
	haptics     *Haptics
	audio       *Audio
	muteAtNight bool
	night       atomic.Bool
}

// New creates a Coordinator wrapping optional haptic and audio backends.
// Either backend may be nil.
func New(haptics *Haptics, audio *Audio, muteAtNight bool) *Coordinator {
	return &Coordinator{
		haptics:     haptics,
		audio:       audio,
		muteAtNight: muteAtNight,
	}
}

// Play triggers the haptic backend (always, if present) and the audio backend
// (unless night muting is active).
func (c *Coordinator) Play(cue Cue) {
	if c == nil || cue >= cueCount {
		return
	}
	if c.haptics != nil {
		c.haptics.Play(cue)
	}
	if c.audio != nil && !(c.muteAtNight && c.night.Load()) {
		c.audio.Play(cue)
	}
}

// SetNight updates whether night mode is currently active.
func (c *Coordinator) SetNight(night bool) {
	if c == nil {
		return
	}
	c.night.Store(night)
}

// SetVolume updates the live audio output volume (0..100).
func (c *Coordinator) SetVolume(volume uint8) {
	if c == nil || c.audio == nil {
		return
	}
	c.audio.SetVolume(volume)
}

// Close shuts down both backends cleanly and waits for worker goroutines to exit.
func (c *Coordinator) Close() {
	if c == nil {
		return
	}
	if c.haptics != nil {
		c.haptics.Close()
	}
	if c.audio != nil {
		c.audio.Close()
	}
}

func isClosed(ch <-chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

func stderrLogf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format, args...)
}
