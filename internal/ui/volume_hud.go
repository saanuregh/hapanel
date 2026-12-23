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

var (
	hudEnterAnim = ui.Animation{Duration: hudEnterDuration, Ease: ui.EaseOut}
	hudExitAnim  = ui.Animation{Duration: hudExitDuration, Ease: ui.EaseOut}
)

type volumeHUDState struct {
	visible    bool
	shown      bool // true while entering, steady visible, or fading out
	fadingOut  bool
	volume     int
	nightMuted bool
	opaAnim    *ui.Animated
	yAnim      *ui.Animated
}

func (p *Panel) updateVolumeHUD(visible bool, volume uint8, nightMuted bool) bool {
	vol := clampVolume(int(volume))
	h := &p.volHUD

	if visible {
		wasShown := h.shown
		wasFading := h.fadingOut
		h.volume = vol
		h.nightMuted = nightMuted
		h.visible = true
		h.shown = true
		h.fadingOut = false
		if !wasShown {
			h.opaAnim = nil
			h.yAnim = nil
			return true
		}
		if wasFading && h.opaAnim != nil && h.yAnim != nil {
			h.opaAnim.Animate(1, hudEnterAnim)
			h.yAnim.Jump(-8)
			h.yAnim.Animate(0, hudEnterAnim)
		}
		return false
	}

	if !h.shown || h.fadingOut {
		return false
	}
	h.visible = false
	if h.opaAnim != nil && h.opaAnim.Peek() <= 0.001 {
		h.shown = false
		h.fadingOut = false
		h.opaAnim = nil
		h.yAnim = nil
		return true
	}
	h.fadingOut = true
	if h.opaAnim != nil {
		h.opaAnim.Animate(0, hudExitAnim)
	}
	return false
}

func (h *volumeHUDState) animating() bool {
	if !h.shown {
		return false
	}
	if h.opaAnim != nil && !h.opaAnim.Settled() {
		return true
	}
	if h.yAnim != nil && !h.yAnim.Settled() {
		return true
	}
	return false
}

func (p *Panel) buildVolumeHUDOverlay(sizeReader ui.Reader[ui.Size]) {
	ui.Dynamic(func() {
		_ = p.hudOpenVer.Get()
		h := &p.volHUD
		if !h.shown {
			return
		}
		winW, _ := p.resolveSize(sizeReader)

		opaAnim := ui.NewAnimated(0, hudEnterAnim)
		yAnim := ui.NewAnimated(-8, hudEnterAnim)
		h.opaAnim = opaAnim
		h.yAnim = yAnim
		ui.OnCleanup(func() {
			if h.opaAnim == opaAnim {
				h.opaAnim = nil
			}
			if h.yAnim == yAnim {
				h.yAnim = nil
			}
		})
		if h.fadingOut {
			opaAnim.Jump(0)
			yAnim.Jump(0)
		} else {
			opaAnim.Set(1)
			yAnim.Set(0)
		}

		// Unmount the overlay once the exit fade reaches 0 without polling OnFrame.
		ui.Watch(func() bool {
			return opaAnim.Settled()
		}, func(settled, _ bool) {
			if settled && h.fadingOut && opaAnim.Peek() <= 0.001 {
				h.shown = false
				h.fadingOut = false
				bump(&p.hudOpenVer)
			}
		})

		const hudW float32 = 252
		const hudH float32 = 44

		ui.Overlay(func() {
			ui.Row().Key("volume-hud").
				Style(
					s.Position(s.Absolute),
					s.Left((winW-hudW)/2),
					s.Top(func() float32 {
						_ = p.statusVer.Get()
						if p.status != "" {
							return stripLogical + 42
						}
						return stripLogical + 8
					}),
					s.Width(hudW), s.Height(hudH), s.Radius(22),
					s.Background(rgbAlpha(rgbSheet, 242)),
					s.BorderWidth(1),
					s.BorderColor(func() s.Color {
						_ = p.hudVer.Get()
						if h.nightMuted {
							return rgbAlpha(rgbWarn, 102)
						}
						return whiteAlpha(opaBorder)
					}),
					s.Padding(0, 14), s.Gap(10), s.Align(s.Center),
					ui.LivePose(ui.AnimatedPose{Y: yAnim}),
					ui.LiveOpacity(opaAnim),
				).PassThrough(true).Children(func() {
				ui.Dynamic(func() {
					_ = p.hudVer.Get()
					vol := h.volume
					nightMuted := h.nightMuted
					fillCol := colPrimary
					pctCol := colMuted
					if vol > 0 {
						pctCol = colText
					}
					if nightMuted {
						fillCol = rgbAlpha(rgbWarn, 160)
						pctCol = colWarn
					}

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
	})
}
