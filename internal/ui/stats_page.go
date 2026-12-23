package ui

import (
	"fmt"
	"math"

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

func (p *Panel) buildStatsPage(c *ui.Context, pageW float32) {
	gridW := max(float32(20), pageW-2*marginLogical)
	colW := (gridW - gapLogical) / 2
	const tileH float32 = 88
	const pad float32 = 14
	const bsz float32 = 30

	ui.Column(c).Width(pageW).Padding(4, marginLogical, marginLogical, marginLogical).Gap(gapLogical).Children(func() {
		ui.Row(c).Size(gridW, 34).AlignItems(ui.Center).Children(func() {
			labelText(c, "Panel stats", 20, 700, colText)
		})

		if len(p.statsTiles) > 0 {
			rows := (len(p.statsTiles) + 1) / 2
			ui.Column(c).Width(gridW).Gap(gapLogical).Children(func() {
				for r := range rows {
					ui.Row(c).Width(gridW).Gap(gapLogical).Children(func() {
						for col := range 2 {
							idx := r*2 + col
							if idx >= len(p.statsTiles) {
								break
							}
							t := p.statsTiles[idx]
							lit := t.Tone != sys.StatTonePlain
							accent := statToneColor(t.Tone)

							card := styleCard(ui.Box(c.Key(fmt.Sprintf("st-%d", idx))).Size(colW, tileH))
							card.Children(func() {
								bubble := ui.Box(c).Absolute().Left(colW-bsz-12).Top(12).
									Size(bsz, bsz).Radius(bsz / 2).Center()
								if lit {
									bubble.Background(rgbAlpha(accent, 56)).Children(func() {
										iconText(c, t.Glyph, 17, rgbColor(accent))
									})
								} else {
									bubble.Background(whiteAlpha(opaWell)).Children(func() {
										iconText(c, t.Glyph, 17, colMuted)
									})
								}

								lw := max(float32(10), colW-pad-50)
								labelText(c, t.Label, 13.5, 500, colMuted).
									Absolute().Left(pad).Top(18).Width(lw).SingleLine()

								vw := max(float32(10), colW-2*pad)
								labelText(c, t.Value, 18, 600, colText).
									Absolute().Left(pad).Bottom(pad).Width(vw).SingleLine()
							})
						}
					})
				}
			})
		}

		if p.audioEnabled {
			p.buildSoundSection(c, gridW)
		}
	})
}

func (p *Panel) buildSoundSection(c *ui.Context, gridW float32) {
	st := &p.volSlider
	shown := p.audioVolume
	if st.dragging {
		shown = st.draggedVol
	}

	calcVol := func(x float32) int {
		if gridW <= 1 {
			return 0
		}
		raw := clamp01(x / gridW)
		return clampVolume(int(math.Round(float64(raw) * 100)))
	}

	ui.Column(c).Width(gridW).Padding(12, 0, 0, 0).Gap(gapLogical).Children(func() {
		ui.Row(c).Size(gridW, 26).Padding(0, 4).Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
			labelText(c, "SOUND", 12.5, 600, colMuted).LetterSpacing(0.8)
			if p.audioNightMuted {
				labelText(c, "Muted at night", 12.5, 600, colWarn)
			}
		})

		const pillH float32 = 64
		box := styleCard(ui.Box(c.Key("vol-slider")).Size(gridW, pillH).Clip())

		box.HandleInput(func(ev ui.InputEvent) bool {
			switch ev.Kind {
			case ui.InputPointerDown:
				if ev.Button != 0 {
					return false
				}
				p.emit(view.Event{Kind: view.EventTouched})
				st.pressX = ev.X
				st.pressInIcon = ev.X < 56
				st.dragging = false
				if !st.pressInIcon {
					st.dragging = true
					st.draggedVol = calcVol(ev.X)
				}
				return true
			case ui.InputPointerMove:
				if !st.dragging && !st.pressInIcon {
					return false
				}
				if !st.dragging && math.Abs(float64(ev.X-st.pressX)) >= 8 {
					st.dragging = true
				}
				if st.dragging {
					st.draggedVol = calcVol(ev.X)
				}
				return true
			case ui.InputPointerUp:
				if !st.dragging && !st.pressInIcon {
					return false
				}
				tapMute := st.pressInIcon && !st.dragging
				st.pressInIcon = false
				if tapMute {
					p.emit(view.Event{Kind: view.EventVolumeToggleMute})
				} else {
					vol := calcVol(ev.X)
					st.dragging = false
					st.draggedVol = vol
					p.audioVolume = vol
					p.emit(view.Event{Kind: view.EventVolumeSet, Index: vol})
				}
				return true
			}
			return false
		})

		nightMuted := p.audioNightMuted
		box.Draw(func(pt *ui.Painter, r ui.Rect) {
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
			pt.FillGradient(ui.Rect{X: r.X, Y: r.Y, W: fillW, H: r.H}, ui.LinearGradient{
				From:  rgbAlpha(col, opaStart),
				To:    rgbAlpha(col, opaEnd),
				Angle: 90,
			}, rad)
		})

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

		box.Children(func() {
			ui.Row(c).Size(gridW, pillH).Padding(0, 14).AlignItems(ui.Center).Gap(10).PassThrough().Children(func() {
				ui.Box(c).Size(38, 38).Radius(19).Background(whiteAlpha(wellOpa)).Center().PassThrough().Children(func() {
					iconText(c, volumeGlyph(shown, nightMuted), 20, volumeIconColor(shown, nightMuted))
				})
				labelText(c, "Volume", 16, 600, txtCol).Grow(1)
				labelText(c, pctText, 16, 600, txtCol).NoWrap()
			})
		})
	})
}
