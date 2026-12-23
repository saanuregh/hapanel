package ui

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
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

func (p *Panel) hudTransition() (alpha, ty float32, done bool) {
	h := &p.volHUD
	if !h.shown {
		return 0, 0, true
	}
	elapsed := p.animNow().Sub(h.animStart)
	if h.fadingOut {
		if elapsed >= hudExitDuration {
			return 0, 0, true
		}
		t := ui.EaseOut(clamp01(float32(elapsed) / float32(hudExitDuration)))
		return h.fromAlpha * (1 - t), 0, false
	}
	if elapsed < hudEnterDuration {
		t := ui.EaseOut(clamp01(float32(elapsed) / float32(hudEnterDuration)))
		return t, -8 * (1 - t), false
	}
	return 1, 0, false
}

func (p *Panel) buildVolumeHUDOverlay(sizeReader ui.Reader[ui.Size]) {
	ui.Dynamic(func() {
		_ = p.hudVer.Get()
		h := &p.volHUD
		if !h.shown {
			return
		}
		if h.fadingOut && p.animNow().Sub(h.animStart) >= hudExitDuration {
			h.shown = false
			h.fadingOut = false
			return
		}
		winW, _ := p.resolveSize(sizeReader)

		if !p.headless && h.animating(p.animNow()) {
			ui.OnFrame(func(ui.Frame) bool {
				now := p.animNow()
				if h.fadingOut && now.Sub(h.animStart) >= hudExitDuration {
					h.shown = false
					h.fadingOut = false
					bump(&p.hudVer)
					return false
				}
				bump(&p.hudAnimVer)
				return h.animating(now)
			})
		}

		y := stripLogical + 8
		if p.status != "" {
			y = stripLogical + 42
		}
		const hudW float32 = 252
		const hudH float32 = 44

		vol := h.volume
		nightMuted := h.nightMuted
		bdrCol := whiteAlpha(opaBorder)
		fillCol := colPrimary
		pctCol := colMuted
		if vol > 0 {
			pctCol = colText
		}
		if nightMuted {
			bdrCol = rgbAlpha(rgbWarn, 102)
			fillCol = rgbAlpha(rgbWarn, 160)
			pctCol = colWarn
		}

		ui.Overlay(func() {
			ui.Row().Key("volume-hud").
				Style(
					s.Position(s.Absolute),
					s.Left((winW-hudW)/2),
					s.Top(y),
					s.Width(hudW), s.Height(hudH), s.Radius(22),
					s.Background(rgbAlpha(rgbSheet, 242)),
					s.BorderWidth(1), s.BorderColor(bdrCol),
					s.Padding(0, 14), s.Gap(10), s.Align(s.Center),
					ui.LivePose(func() s.Transform {
						_ = p.hudAnimVer.Get()
						_, ty, _ := p.hudTransition()
						return s.Transform{Y: ty}
					}),
					ui.LiveOpacity(func() float32 {
						_ = p.hudAnimVer.Get()
						alpha, _, _ := p.hudTransition()
						return alpha
					}),
				).PassThrough(true).Children(func() {
				iconText(volumeGlyph(vol, nightMuted), 20, volumeIconColor(vol, nightMuted))

				ui.Box().Style(s.Grow(1), s.Height(6), s.Radius(3), s.Background(whiteAlpha(opaTrack))).PassThrough(true).
					Draw(func(pt *ui.Painter, r ui.Rect) {
						if vol <= 0 {
							return
						}
						fw := r.W * float32(vol) / 100.0
						if fw >= 1 {
							pt.Fill(ui.Rect{X: r.X, Y: r.Y, W: fw, H: r.H}, fillCol, 3)
						}
					})

				if nightMuted {
					iconText(mdiNight, 15, colWarn)
				}
				labelText(fmt.Sprintf("%d%%", vol), 13.5, 600, pctCol).
					Style(s.Width(38), s.TextAlign(s.End), s.NoWrap(true))
			})
		})
	})
}
