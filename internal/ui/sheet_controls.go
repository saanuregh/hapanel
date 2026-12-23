package ui

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/ui"
	"github.com/saanuregh/hapanel/internal/look"
	"github.com/saanuregh/hapanel/internal/view"
)

func (p *Panel) buildSheetControls(c *ui.Context, width float32, s view.SheetView) {
	wantSlider := s.Kind == look.SheetLight || s.Kind == look.SheetFan
	wantSwatches := len(s.Swatches) > 0
	wantPresets := len(s.Presets) > 0
	if !wantSlider && !wantSwatches && !wantPresets && !s.CanToggle {
		return
	}
	if wantSlider {
		p.buildSheetSlider(c, width, s)
	}
	if wantSwatches {
		p.buildSheetSwatches(c, width, s)
	}
	if wantPresets {
		p.buildSheetPresets(c, width, s)
	}
	if s.CanToggle {
		p.buildSheetPower(c, width, s)
	}
}

func (p *Panel) buildSheetSlider(c *ui.Context, width float32, s view.SheetView) {
	const h float32 = 64
	restVal := float32(0)
	if s.On {
		restVal = clamp01(s.Level)
	}
	shown := restVal
	if p.sheet.sliderPressing {
		shown = p.sheet.sliderDragged
	}

	steps := s.LevelSteps
	calcLevel := func(x float32) float32 {
		if width <= 1 {
			return 0
		}
		raw := clamp01(x / width)
		if steps > 0 {
			return float32(math.Round(float64(raw)*float64(steps))) / float32(steps)
		}
		return raw
	}

	box := ui.Box(c.Key("sheet-slider")).Size(width, h).Radius(22).Background(whiteAlpha(opaWell)).Clip()
	if s.LevelAction == view.ActionError {
		box.Border(1.5, rgbAlpha(rgbBad, opaErrBdr))
	}

	box.HandleInput(func(ev ui.InputEvent) bool {
		switch ev.Kind {
		case ui.InputPointerDown:
			if ev.Button != 0 {
				return false
			}
			p.sheet.sliderPressing = true
			p.sheet.sliderDragged = calcLevel(ev.X)
			p.emit(view.Event{Kind: view.EventTouched})
			return true
		case ui.InputPointerMove:
			if !p.sheet.sliderPressing {
				return false
			}
			p.sheet.sliderDragged = calcLevel(ev.X)
			return true
		case ui.InputPointerUp:
			if !p.sheet.sliderPressing {
				return false
			}
			finalLvl := calcLevel(ev.X)
			p.sheet.sliderPressing = false
			p.sheet.sliderDragged = finalLvl
			p.emit(view.Event{Kind: view.EventSheetLevel, Level: finalLvl})
			return true
		}
		return false
	})

	accent := s.Accent
	box.Draw(func(pt *ui.Painter, r ui.Rect) {
		if shown > 0.001 {
			fillW := r.W * shown
			rad := min(float32(22), fillW*0.5)
			pt.FillGradient(ui.Rect{X: r.X, Y: r.Y, W: fillW, H: r.H}, ui.LinearGradient{
				From:  rgbAlpha(accent, 115),
				To:    rgbAlpha(accent, 242),
				Angle: 90,
			}, rad)
		}
		if steps > 0 && steps <= 10 {
			const tw, th float32 = 2, 16
			for i := 1; i < steps; i++ {
				tx := r.X + (r.W*float32(i))/float32(steps) - tw/2
				ty := r.Y + (r.H-th)/2
				pt.Fill(ui.Rect{X: tx, Y: ty, W: tw, H: th}, whiteAlpha(opaHandle), tw/2)
			}
		}
	})

	glyph := mdiFan
	if s.Kind == look.SheetLight {
		glyph = mdiBrightness
	}
	pctText := fmt.Sprintf("%d%%", int(math.Round(float64(shown)*100)))

	box.Children(func() {
		ui.Row(c).Size(width, h).Padding(0, 20).AlignItems(ui.Center).Gap(10).PassThrough().Children(func() {
			icoBox := ui.Box(c).Size(22, 22).Center().PassThrough()
			switch s.LevelAction {
			case view.ActionBusy:
				p.drawBusySpinner(icoBox, 22, 2.5, colBright)
			case view.ActionError:
				icoBox.Children(func() { iconText(c, mdiError, 22, colBad) })
			default:
				icoBox.Children(func() { iconText(c, glyph, 22, colBright) })
			}
			labelText(c, s.LevelLabel, 16, 600, colBright).Grow(1).SingleLine()
			labelText(c, pctText, 16, 600, colBright).NoWrap()
		})
	})
}

func swatchSpinnerColor(rgb look.RGB) ui.Color {
	r := float32((rgb >> 16) & 0xff)
	g := float32((rgb >> 8) & 0xff)
	b := float32(rgb & 0xff)
	if 0.299*r+0.587*g+0.114*b > 155 {
		return colOnAccent
	}
	return colBright
}

func (p *Panel) buildSheetSwatches(c *ui.Context, width float32, s view.SheetView) {
	count := len(s.Swatches)
	rows := (count + 8) / 9
	cols := (count + rows - 1) / rows
	const sz float32 = 34
	const rowGap float32 = 12
	cell := width / float32(cols)

	ui.Column(c).Width(width).Gap(rowGap).Children(func() {
		for r := range rows {
			ui.Row(c).Size(width, sz).Children(func() {
				for col := range cols {
					idx := r*cols + col
					if idx >= count {
						ui.Box(c).Size(cell, sz)
						continue
					}
					swCol := s.Swatches[idx]
					ui.Box(c).Size(cell, sz).Center().Children(func() {
						dot := ui.Box(c.Key(fmt.Sprintf("sw-%d", idx))).
							Size(sz, sz).Radius(sz / 2).Background(rgbColor(swCol)).Center()
						if dot.Clicked() {
							p.emit(view.Event{Kind: view.EventSheetSwatch, Index: idx})
						}
						if dot.Pressed() {
							dot.Opacity(0.7)
						}
						if s.SwatchAction == view.ActionError && s.SwatchTarget == idx {
							dot.Border(3, colBad)
						} else if idx == s.Swatch {
							dot.Border(3, colBright)
						}
						if s.SwatchAction == view.ActionBusy && s.SwatchTarget == idx {
							p.drawBusySpinner(dot, 20, 2.4, swatchSpinnerColor(swCol))
						}
					})
				}
			})
		}
	})
}

func (p *Panel) buildSheetPresets(c *ui.Context, width float32, s view.SheetView) {
	const h float32 = 40
	ui.Row(c).Size(width, h).Gap(8).Children(func() {
		for i, name := range s.Presets {
			sel := i == s.Preset
			busy := s.PresetAction == view.ActionBusy && s.PresetTarget == i
			isErr := s.PresetAction == view.ActionError && s.PresetTarget == i

			pill := ui.Box(c.Key(fmt.Sprintf("preset-%d", i))).
				Grow(1).Height(h).Radius(h / 2).Center()
			if pill.Clicked() {
				p.emit(view.Event{Kind: view.EventSheetPreset, Index: i})
			}

			switch {
			case isErr:
				pill.Background(rgbAlpha(rgbBad, 0x28)).Border(1, rgbAlpha(rgbBad, opaErrBdr))
			case sel:
				pill.Background(rgbAlpha(s.Accent, 64)).Border(1, rgbAlpha(s.Accent, 153))
				if pill.Pressed() {
					pill.Opacity(0.7)
				}
			default:
				if pill.Pressed() {
					pill.Background(whiteAlpha(opaPressed)).Border(hairlineW, whiteAlpha(opaPressedBdr))
				} else {
					pill.Background(whiteAlpha(opaWell))
				}
			}

			if busy {
				spCol := colText
				if sel {
					spCol = rgbColor(s.Accent)
				}
				p.drawBusySpinner(pill, 18, 2.3, spCol)
			} else {
				tcol := colText
				if sel {
					tcol = rgbColor(mixRGB(s.Accent, rgbBright, 0.4))
				}
				pill.Children(func() { labelText(c, name, 16, 600, tcol).SingleLine() })
			}
		}
	})
}

func (p *Panel) buildSheetPower(c *ui.Context, width float32, s view.SheetView) {
	const sz float32 = 64
	isErr := s.PowerAction == view.ActionError
	fg := colText
	if s.On {
		fg = colOnAccent
	}

	ui.Row(c).Size(width, sz).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
		btn := ui.Box(c.Key("sheet-power")).Size(sz, sz).Radius(sz / 2).Center()
		if btn.Clicked() {
			p.emit(view.Event{Kind: view.EventSheetToggle})
		}
		switch {
		case isErr:
			btn.Background(rgbAlpha(rgbBad, 0x28)).Border(2, colBad)
		case s.On:
			btn.Background(rgbColor(s.Accent))
			if btn.Pressed() {
				btn.Opacity(0.7)
			}
		default:
			if btn.Pressed() {
				btn.Background(whiteAlpha(opaPressed)).Border(hairlineW, whiteAlpha(opaPressedBdr))
			} else {
				btn.Background(whiteAlpha(opaLine))
			}
		}

		switch s.PowerAction {
		case view.ActionBusy:
			p.drawBusySpinner(btn, 28, 2.8, fg)
		case view.ActionError:
			btn.Children(func() { iconText(c, mdiError, 28, colErrorText) })
		default:
			btn.Children(func() { iconText(c, mdiPower, 28, fg) })
		}
	})
}
