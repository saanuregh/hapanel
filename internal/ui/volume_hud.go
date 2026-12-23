package ui

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	hudEnterDuration = 140 * time.Millisecond
	hudExitDuration  = 150 * time.Millisecond
)

type volumeHUDState struct {
	visible    bool
	shown      bool // true while entering, steady visible, or fading out
	fadingOut  bool
	volume     int
	nightMuted bool
	animStart  time.Time
	fromAlpha  float32
}

func (p *Panel) updateVolumeHUD(visible bool, volume uint8, nightMuted bool) {
	vol := clampVolume(int(volume))
	now := p.animNow()
	h := &p.volHUD

	if visible {
		enter := !h.shown || h.fadingOut
		h.volume = vol
		h.nightMuted = nightMuted
		h.visible = true
		h.shown = true
		h.fadingOut = false
		if enter {
			h.animStart = now
			h.fromAlpha = 0
		}
		return
	}

	if !h.shown || h.fadingOut {
		return
	}
	curAlpha := h.currentAlpha(now)
	h.visible = false
	if curAlpha <= 0.001 {
		h.shown = false
		h.fadingOut = false
		return
	}
	h.fadingOut = true
	h.animStart = now
	h.fromAlpha = curAlpha
}

func (h *volumeHUDState) currentAlpha(now time.Time) float32 {
	if !h.shown {
		return 0
	}
	elapsed := now.Sub(h.animStart)
	if h.fadingOut {
		if elapsed >= hudExitDuration {
			return 0
		}
		t := ui.EaseOut(clamp01(float32(elapsed) / float32(hudExitDuration)))
		return h.fromAlpha * (1 - t)
	}
	if elapsed >= hudEnterDuration {
		return 1
	}
	return ui.EaseOut(clamp01(float32(elapsed) / float32(hudEnterDuration)))
}

func (h *volumeHUDState) animating(now time.Time) bool {
	if !h.shown {
		return false
	}
	elapsed := now.Sub(h.animStart)
	if h.fadingOut {
		return elapsed < hudExitDuration
	}
	return elapsed < hudEnterDuration
}

func (p *Panel) buildVolumeHUDOverlay(c *ui.Context, winW float32) {
	h := &p.volHUD
	if !h.shown {
		return
	}
	now := p.animNow()
	elapsed := now.Sub(h.animStart)

	var alpha, ty float32
	if h.fadingOut {
		if elapsed >= hudExitDuration {
			h.shown = false
			h.fadingOut = false
			return
		}
		t := ui.EaseOut(clamp01(float32(elapsed) / float32(hudExitDuration)))
		alpha = h.fromAlpha * (1 - t)
		if !p.headless {
			c.AnimationFrame()
		}
	} else {
		if elapsed < hudEnterDuration {
			t := ui.EaseOut(clamp01(float32(elapsed) / float32(hudEnterDuration)))
			alpha = t
			ty = -8 * (1 - t)
			if !p.headless {
				c.AnimationFrame()
			}
		} else {
			alpha = 1
		}
	}

	y := stripLogical + 8
	if p.status != "" {
		y = stripLogical + 42
	}
	const hudW float32 = 252
	const hudH float32 = 44

	bdrCol := whiteAlpha(opaBorder)
	fillCol := colPrimary
	pctCol := colMuted
	if h.volume > 0 {
		pctCol = colText
	}
	if h.nightMuted {
		bdrCol = rgbAlpha(rgbWarn, 102)
		fillCol = rgbAlpha(rgbWarn, 160)
		pctCol = colWarn
	}

	ui.Overlay(c, func() {
		ui.Row(c.Key("volume-hud")).
			Absolute().Left((winW-hudW)/2).Top(y+ty).Size(hudW, hudH).
			Radius(22).Background(rgbAlpha(rgbSheet, 242)).Border(1, bdrCol).
			Padding(0, 14).Gap(10).AlignItems(ui.Center).
			Opacity(alpha).PassThrough().Children(func() {
			iconText(c, volumeGlyph(h.volume, h.nightMuted), 20, volumeIconColor(h.volume, h.nightMuted))

			ui.Box(c).Grow(1).Height(6).Radius(3).Background(whiteAlpha(opaTrack)).PassThrough().
				Draw(func(pt *ui.Painter, r ui.Rect) {
					if h.volume <= 0 {
						return
					}
					fw := r.W * float32(h.volume) / 100.0
					if fw >= 1 {
						pt.Fill(ui.Rect{X: r.X, Y: r.Y, W: fw, H: r.H}, fillCol, 3)
					}
				})

			if h.nightMuted {
				iconText(c, mdiNight, 15, colWarn)
			}
			labelText(c, fmt.Sprintf("%d%%", h.volume), 13.5, 600, pctCol).
				Width(38).TextAlign(ui.End).NoWrap()
		})
	})
}
