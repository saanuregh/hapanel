package view

import (
	"time"

	"github.com/saanuregh/hapanel/internal/feedback"
)

const (
	defaultUnmuteVolume uint8 = 40
	volumeStep                = 10
)

type volumeState struct {
	enabled        bool
	volume         uint8
	unmuteVolume   uint8
	muteAtNight    bool
	lastNightMuted bool
	hudVisible     bool
	dirty          bool
	onSave         func(vol, unmute uint8)
}

// WithAudioVolume enables live speaker volume controls, night-mute UI sync,
// and persistence through save.
func WithAudioVolume(volume, unmuteVolume uint8, muteAtNight bool, save func(vol, unmute uint8)) Option {
	return func(c *Controller) {
		vol := clampVolume(int(volume))
		unmute := clampVolume(int(unmuteVolume))
		if unmute == 0 {
			if vol > 0 {
				unmute = vol
			} else {
				unmute = defaultUnmuteVolume
			}
		}
		c.volume = volumeState{
			enabled:      true,
			volume:       vol,
			unmuteVolume: unmute,
			muteAtNight:  muteAtNight,
			onSave:       save,
		}
	}
}

func clampVolume(raw int) uint8 {
	if raw < 0 {
		return 0
	}
	if raw > 100 {
		return 100
	}
	return uint8(raw)
}

func (c *Controller) initAudioVolume() {
	if !c.volume.enabled {
		return
	}
	c.setFeedbackVolume(c.volume.volume)
	nightMuted := c.audioNightMuted()
	c.volume.lastNightMuted = nightMuted
	c.renderer.SetAudioVolume(true, c.volume.volume, nightMuted)
}

func (c *Controller) audioNightMuted() bool {
	return c.volume.enabled && c.volume.muteAtNight && c.night
}

func (c *Controller) syncAudioNight() {
	if !c.volume.enabled {
		return
	}
	nightMuted := c.audioNightMuted()
	if nightMuted == c.volume.lastNightMuted {
		return
	}
	c.volume.lastNightMuted = nightMuted
	c.renderer.SetAudioVolume(true, c.volume.volume, nightMuted)
	if c.volume.hudVisible {
		c.renderer.SetVolumeHUD(true, c.volume.volume, nightMuted)
	}
}

func (c *Controller) setFeedbackVolume(vol uint8) {
	if c.feedback != nil {
		c.feedback.SetVolume(vol)
	}
}

func (c *Controller) saveVolumeNow() {
	if c.volume.onSave != nil {
		c.volume.onSave(c.volume.volume, c.volume.unmuteVolume)
	}
}

func (c *Controller) handleVolumeEvent(ev Event, now time.Time) {
	if !c.volume.enabled {
		return
	}
	c.touched(now)
	switch ev.Kind {
	case EventVolumeSet:
		c.setAudioVolume(ev.Index)
	case EventVolumeStep:
		c.stepAudioVolume(ev.Index, now)
	case EventVolumeToggleMute:
		c.toggleAudioMute()
	}
}

func (c *Controller) setAudioVolume(raw int) {
	vol := clampVolume(raw)
	c.volume.volume = vol
	if vol > 0 {
		c.volume.unmuteVolume = vol
	}
	c.setFeedbackVolume(vol)
	nightMuted := c.audioNightMuted()
	c.renderer.SetAudioVolume(true, vol, nightMuted)
	if c.volume.hudVisible {
		c.renderer.SetVolumeHUD(true, vol, nightMuted)
	}
	c.volume.dirty = false
	c.saveVolumeNow()
	c.play(feedback.CueTap)
}

func (c *Controller) stepAudioVolume(delta int, now time.Time) {
	if delta == 0 {
		return
	}
	step := volumeStep
	if delta < 0 {
		step = -volumeStep
	}
	// Stepping up from 0 advances by one step (to 10%) rather than jumping to unmuteVolume.
	vol := clampVolume(int(c.volume.volume) + step)
	nightMuted := c.audioNightMuted()
	if vol != c.volume.volume {
		c.volume.volume = vol
		if vol > 0 {
			c.volume.unmuteVolume = vol
		}
		c.setFeedbackVolume(vol)
		c.volume.dirty = true
		c.renderer.SetAudioVolume(true, vol, nightMuted)
	}
	c.volume.hudVisible = true
	c.sched.SetVolumeHUD(true, now)
	c.renderer.SetVolumeHUD(true, c.volume.volume, nightMuted)
	c.play(feedback.CueTap)
}

func (c *Controller) toggleAudioMute() {
	if c.volume.volume > 0 {
		c.volume.unmuteVolume = c.volume.volume
		c.setAudioVolume(0)
		return
	}
	next := c.volume.unmuteVolume
	if next == 0 {
		next = defaultUnmuteVolume
	}
	c.setAudioVolume(int(next))
}

func (c *Controller) hideVolumeHUD() {
	c.volume.hudVisible = false
	c.renderer.SetVolumeHUD(false, c.volume.volume, c.audioNightMuted())
	c.FlushState()
}

// FlushState persists any deferred volume state before shutdown or after HUD hide.
func (c *Controller) FlushState() {
	if !c.volume.dirty {
		return
	}
	c.volume.dirty = false
	c.saveVolumeNow()
}
