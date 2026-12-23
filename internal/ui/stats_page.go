package ui

import (
	"fmt"
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/saanuregh/hapanel/internal/look"
	"github.com/saanuregh/hapanel/internal/sys"
	"github.com/saanuregh/hapanel/internal/view"
)

type volumeSliderState struct {
	dragging    bool
	pressInIcon bool
	pressX      float32
	draggedVol  int
}

func statToneColor(tone sys.StatTone) look.RGB {
	switch tone {
	case sys.StatToneGood:
		return rgbGood
	case sys.StatToneWarn:
		return rgbWarn
	case sys.StatToneBad:
		return rgbBad
	default:
		return rgbMuted
	}
}

func (p *Panel) buildStatsPage(pageW float32) {
	gridW := max(float32(20), pageW-2*marginLogical)
	colW := (gridW - gapLogical) / 2
	const tileH float32 = 88
	const pad float32 = 14
	const bsz float32 = 30

	ui.Column().Style(s.Width(pageW), s.Padding(4, marginLogical, marginLogical, marginLogical), s.Gap(gapLogical)).Children(func() {
		ui.Row().Style(s.Width(gridW), s.Height(34), s.Align(s.Center)).Children(func() {
			labelText("Panel stats", 20, 700, colText)
		})

		ui.Dynamic(func() {
			_ = p.statsVer.Get()
			if len(p.statsTiles) == 0 {
				return
			}
			rows := (len(p.statsTiles) + 1) / 2
			ui.Column().Style(s.Width(gridW), s.Gap(gapLogical)).Children(func() {
				for r := range rows {
					ui.Row().Style(s.Width(gridW), s.Gap(gapLogical)).Children(func() {
						for col := range 2 {
							idx := r*2 + col
							if idx >= len(p.statsTiles) {
								break
							}
							t := p.statsTiles[idx]
							lit := t.Tone != sys.StatTonePlain
							accent := statToneColor(t.Tone)

							card := styleCard(ui.Box().Key(fmt.Sprintf("st-%d", idx)).Style(s.Width(colW), s.Height(tileH)))
							card.Children(func() {
								bg := whiteAlpha(opaWell)
								icoCol := colMuted
								if lit {
									bg = rgbAlpha(accent, 56)
									icoCol = rgbColor(accent)
								}
								ui.Box().Style(
									s.Position(s.Absolute), s.Left(colW-bsz-12), s.Top(12),
									s.Width(bsz), s.Height(bsz), s.Radius(bsz/2),
									s.Background(bg), s.Align(s.Center), s.Justify(s.Center),
								).Children(func() {
									iconText(t.Glyph, 17, icoCol)
								})

								lw := max(float32(10), colW-pad-50)
								labelText(t.Label, 13.5, 500, colMuted).
									Style(s.Position(s.Absolute), s.Left(pad), s.Top(18), s.Width(lw), s.SingleLine(true))

								vw := max(float32(10), colW-2*pad)
								labelText(t.Value, 18, 600, colText).
									Style(s.Position(s.Absolute), s.Left(pad), s.Bottom(pad), s.Width(vw), s.SingleLine(true))
							})
						}
					})
				}
			})
		})

		// Keep the sound slider outside statsVer so 5s host stats refreshes never
		// tear down or interrupt an active volume drag.
		ui.Dynamic(func() {
			_ = p.audioVer.Get()
			if p.audioEnabled {
				p.buildSoundSection(gridW)
			}
		})
	})
}

func (p *Panel) buildSoundSection(gridW float32) {
	st := &p.volSlider
	shownVol := func() int {
		if st.dragging {
			return st.draggedVol
		}
		return p.audioVolume
	}

	calcVol := func(x float32) int {
		if gridW <= 1 {
			return 0
		}
		raw := clamp01(x / gridW)
		return clampVolume(int(math.Round(float64(raw) * 100)))
	}

	ui.Column().Style(s.Width(gridW), s.Padding(12, 0, 0, 0), s.Gap(gapLogical)).Children(func() {
		ui.Row().Style(s.Width(gridW), s.Height(26), s.Padding(0, 4), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
			labelText("SOUND", 12.5, 600, colMuted).Style(s.LetterSpacing(0.8))
			if p.audioNightMuted {
				labelText("Muted at night", 12.5, 600, colWarn)
			}
		})

		const pillH float32 = 64
		box := styleCard(ui.Box().Key("vol-slider").Style(s.Width(gridW), s.Height(pillH))).
			DragAxis(s.Horizontal)

		box.OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				if ev.Button != 0 {
					return
				}
				p.emit(view.Event{Kind: view.EventTouched})
				st.pressX = ev.X
				st.pressInIcon = ev.X < 56
				st.dragging = false
				if !st.pressInIcon {
					st.dragging = true
					st.draggedVol = calcVol(ev.X)
				}
				bump(&p.volSliderVer)
			case ui.PointerMove:
				if !st.dragging && !st.pressInIcon {
					return
				}
				if !st.dragging && math.Abs(float64(ev.X-st.pressX)) >= 8 {
					st.dragging = true
				}
				if st.dragging {
					st.draggedVol = calcVol(ev.X)
				}
				bump(&p.volSliderVer)
			case ui.PointerCancel:
				if !st.dragging && !st.pressInIcon {
					return
				}
				st.pressInIcon = false
				st.dragging = false
				bump(&p.volSliderVer)
			case ui.PointerRelease:
				if !st.dragging && !st.pressInIcon {
					return
				}
				tapMute := st.pressInIcon && !st.dragging
				st.pressInIcon = false
				if tapMute {
					bump(&p.volSliderVer)
					p.emit(view.Event{Kind: view.EventVolumeToggleMute})
				} else {
					vol := calcVol(ev.X)
					st.dragging = false
					st.draggedVol = vol
					p.audioVolume = vol
					bump(&p.volSliderVer)
					p.emit(view.Event{Kind: view.EventVolumeSet, Index: vol})
				}
			}
		})

		ui.Effect(func() {
			_ = p.volSliderVer.Get()
			box.Repaint()
		})

		nightMuted := p.audioNightMuted
		box.Draw(func(pt *ui.Painter, r ui.Rect) {
			shown := shownVol()
			if shown <= 0 {
				return
			}
			fillW := r.W * (float32(shown) / 100.0)
			if fillW <= 0.5 {
				return
			}
			rad := min(radiusLogical, fillW*0.5)
			col := rgbPrimary
			opaStart, opaEnd := uint8(115), uint8(205)
			if nightMuted {
				col = rgbMuted
				opaStart, opaEnd = 40, 84
			}
			paintFill := func() {
				pt.FillGradient(ui.Rect{X: r.X, Y: r.Y, W: fillW, H: r.H}, ui.LinearGradient{
					From:  rgbAlpha(col, opaStart),
					To:    rgbAlpha(col, opaEnd),
					Angle: 90,
				}, rad)
			}
			if fillW < 2*radiusLogical {
				pt.Clip(r, radiusLogical, paintFill)
			} else {
				paintFill()
			}
		})

		box.Children(func() {
			ui.Dynamic(func() {
				_ = p.volSliderVer.Get()
				shown := shownVol()
				txtCol := colMuted
				if shown > 0 {
					txtCol = colBright
				}
				pctText := "Muted"
				if shown > 0 {
					pctText = fmt.Sprintf("%d%%", shown)
				}
				wellOpa := opaLine
				if st.pressInIcon && !st.dragging {
					wellOpa = opaPressed
				}
				ui.Row().Style(s.Width(gridW), s.Height(pillH), s.Padding(0, 14), s.Align(s.Center), s.Gap(10)).PassThrough(true).Children(func() {
					ui.Box().Style(s.Width(38), s.Height(38), s.Radius(19), s.Background(whiteAlpha(wellOpa)), s.Align(s.Center), s.Justify(s.Center)).PassThrough(true).Children(func() {
						iconText(volumeGlyph(shown, nightMuted), 20, volumeIconColor(shown, nightMuted))
					})
					labelText("Volume", 16, 600, txtCol).Style(s.Grow(1))
					labelText(pctText, 16, 600, txtCol).Style(s.NoWrap(true))
				})
			})
		})
	})
}
