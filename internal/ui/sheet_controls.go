package ui

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/saanuregh/hapanel/internal/look"
	"github.com/saanuregh/hapanel/internal/view"
)

func (p *Panel) buildSheetButtons(width float32, s view.SheetView) {
	if len(s.Swatches) > 0 {
		p.buildSheetSwatches(width, s)
	}
	if len(s.Presets) > 0 {
		p.buildSheetPresets(width, s)
	}
	if s.CanToggle {
		p.buildSheetPower(width, s)
	}
}

func (p *Panel) buildSheetSlider(width float32) {
	const h float32 = 64
	currentLevel := func() float32 {
		if p.sheet.sliderPressing || p.sheet.sliderPending {
			return p.sheet.sliderDragged
		}
		if p.sheet.data.On {
			return clamp01(p.sheet.data.Level)
		}
		return 0
	}

	calcLevel := func(x float32) float32 {
		if width <= 1 {
			return 0
		}
		raw := clamp01(x / width)
		steps := p.sheet.data.LevelSteps
		if steps > 0 {
			return float32(math.Round(float64(raw)*float64(steps))) / float32(steps)
		}
		return raw
	}

	box := ui.Box().Key("sheet-slider").Style(
		style.Width(width), style.Height(h), style.Radius(22),
		style.Background(whiteAlpha(opaWell)),
		style.BorderWidth(func() float32 {
			_ = p.sheetVer.Get()
			if p.sheet.data.LevelAction == view.ActionError {
				return 1.5
			}
			return 0
		}),
		style.BorderColor(func() style.Color {
			_ = p.sheetVer.Get()
			if p.sheet.data.LevelAction == view.ActionError {
				return rgbAlpha(rgbBad, opaErrBdr)
			}
			return style.Color{}
		}),
	).DragAxis(style.Horizontal)

	box.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button != 0 {
				return
			}
			p.sheet.sliderPressing = true
			p.sheet.sliderPending = false
			p.sheet.sliderDragged = calcLevel(ev.X)
			bump(&p.sheetSliderVer)
			p.emit(view.Event{Kind: view.EventTouched})
		case ui.PointerMove:
			if !p.sheet.sliderPressing {
				return
			}
			p.sheet.sliderDragged = calcLevel(ev.X)
			bump(&p.sheetSliderVer)
		case ui.PointerCancel:
			if !p.sheet.sliderPressing {
				return
			}
			p.sheet.sliderPressing = false
			p.sheet.sliderPending = false
			bump(&p.sheetSliderVer)
		case ui.PointerRelease:
			if !p.sheet.sliderPressing {
				return
			}
			finalLvl := calcLevel(ev.X)
			p.sheet.sliderPressing = false
			p.sheet.sliderPending = true
			p.sheet.sliderDragged = finalLvl
			bump(&p.sheetSliderVer)
			p.emit(view.Event{Kind: view.EventSheetLevel, Level: finalLvl})
		}
	})

	ui.Effect(func() {
		_ = p.sheetVer.Get()
		_ = p.sheetSliderVer.Get()
		box.Repaint()
	})

	box.Draw(func(pt *ui.Painter, r ui.Rect) {
		s := p.sheet.data
		shown := currentLevel()
		if shown > 0.001 {
			fillW := r.W * shown
			rad := min(float32(22), fillW*0.5)
			paintFill := func() {
				pt.FillGradient(ui.Rect{X: r.X, Y: r.Y, W: fillW, H: r.H}, ui.LinearGradient{
					From:  rgbAlpha(s.Accent, 115),
					To:    rgbAlpha(s.Accent, 242),
					Angle: 90,
				}, rad)
			}
			// Only push a rounded clip when fillW < 2*22 so the narrow pill stays
			// inside the outer 22px corners without forcing a nested GPU clip mask.
			if fillW < 44 {
				pt.Clip(r, 22, paintFill)
			} else {
				paintFill()
			}
		}
		if s.LevelSteps > 0 && s.LevelSteps <= 10 {
			const tw, th float32 = 2, 16
			for i := 1; i < s.LevelSteps; i++ {
				tx := r.X + (r.W*float32(i))/float32(s.LevelSteps) - tw/2
				ty := r.Y + (r.H-th)/2
				pt.Fill(ui.Rect{X: tx, Y: ty, W: tw, H: th}, whiteAlpha(opaHandle), tw/2)
			}
		}
	})

	box.Children(func() {
		ui.Row().Style(style.Width(width), style.Height(h), style.Padding(0, 20), style.Align(style.Center), style.Gap(10)).PassThrough(true).Children(func() {
			ui.Dynamic(func() {
				_ = p.sheetVer.Get()
				s := p.sheet.data
				glyph := mdiFan
				if s.Kind == look.SheetLight {
					glyph = mdiBrightness
				}
				icoBox := ui.Box().Style(style.Width(22), style.Height(22), style.Align(style.Center), style.Justify(style.Center)).PassThrough(true)
				switch s.LevelAction {
				case view.ActionBusy:
					p.drawBusySpinner(icoBox, 22, 2.5, colBright)
				case view.ActionError:
					icoBox.Children(func() { iconText(mdiError, 22, colBad) })
				default:
					icoBox.Children(func() { iconText(glyph, 22, colBright) })
				}
			})
			ui.Text(func() string {
				_ = p.sheetVer.Get()
				return p.sheet.data.LevelLabel
			}).Style(style.Font(fontFamilyText), style.FontSize(16), style.FontWeight(600), style.TextColor(colBright), style.Grow(1), style.SingleLine(true))
			ui.Text(func() string {
				_ = p.sheetVer.Get()
				_ = p.sheetSliderVer.Get()
				return fmt.Sprintf("%d%%", int(math.Round(float64(currentLevel())*100)))
			}).Style(style.Font(fontFamilyText), style.FontSize(16), style.FontWeight(600), style.TextColor(colBright), style.NoWrap(true))
		})
	})
}

func swatchSpinnerColor(rgb look.RGB) style.Color {
	r := float32((rgb >> 16) & 0xff)
	g := float32((rgb >> 8) & 0xff)
	b := float32(rgb & 0xff)
	if 0.299*r+0.587*g+0.114*b > 155 {
		return colOnAccent
	}
	return colBright
}

func (p *Panel) buildSheetSwatches(width float32, s view.SheetView) {
	count := len(s.Swatches)
	rows := (count + 8) / 9
	cols := (count + rows - 1) / rows
	const sz float32 = 34
	const rowGap float32 = 12
	cell := width / float32(cols)

	ui.Column().Style(style.Width(width), style.Gap(rowGap)).Children(func() {
		for r := range rows {
			ui.Row().Style(style.Width(width), style.Height(sz)).Children(func() {
				for col := range cols {
					idx := r*cols + col
					if idx >= count {
						ui.Box().Style(style.Width(cell), style.Height(sz))
						continue
					}
					swCol := s.Swatches[idx]
					swIdx := idx
					ui.Box().Style(style.Width(cell), style.Height(sz), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
						dotAttrs := []style.Attr{
							style.Width(sz), style.Height(sz), style.Radius(sz / 2),
							style.Background(rgbColor(swCol)),
							style.Align(style.Center), style.Justify(style.Center),
							style.Pressed(style.Opacity(0.7)),
						}
						if s.SwatchAction == view.ActionError && s.SwatchTarget == swIdx {
							dotAttrs = append(dotAttrs, style.BorderWidth(3), style.BorderColor(colBad))
						} else if swIdx == s.Swatch {
							dotAttrs = append(dotAttrs, style.BorderWidth(3), style.BorderColor(colBright))
						}
						dot := ui.Box().Key(fmt.Sprintf("sw-%d", swIdx)).Style(dotAttrs...)
						dot.OnClick(func() {
							p.emit(view.Event{Kind: view.EventSheetSwatch, Index: swIdx})
						})
						if s.SwatchAction == view.ActionBusy && s.SwatchTarget == swIdx {
							p.drawBusySpinner(dot, 20, 2.4, swatchSpinnerColor(swCol))
						}
					})
				}
			})
		}
	})
}

func (p *Panel) buildSheetPresets(width float32, s view.SheetView) {
	const h float32 = 40
	ui.Row().Style(style.Width(width), style.Height(h), style.Gap(8)).Children(func() {
		for i, name := range s.Presets {
			presetIdx := i
			sel := i == s.Preset
			busy := s.PresetAction == view.ActionBusy && s.PresetTarget == i
			isErr := s.PresetAction == view.ActionError && s.PresetTarget == i

			pillAttrs := []style.Attr{
				style.Grow(1), style.Height(h), style.Radius(h / 2),
				style.Align(style.Center), style.Justify(style.Center),
			}
			switch {
			case isErr:
				pillAttrs = append(pillAttrs,
					style.Background(rgbAlpha(rgbBad, 0x28)),
					style.BorderWidth(1), style.BorderColor(rgbAlpha(rgbBad, opaErrBdr)),
				)
			case sel:
				pillAttrs = append(pillAttrs,
					style.Background(rgbAlpha(s.Accent, 64)),
					style.BorderWidth(1), style.BorderColor(rgbAlpha(s.Accent, 153)),
					style.Pressed(style.Opacity(0.7)),
				)
			default:
				pillAttrs = append(pillAttrs,
					style.Background(whiteAlpha(opaWell)),
					pressedCardStyle(hairlineW),
				)
			}

			pill := ui.Box().Key(fmt.Sprintf("preset-%d", i)).Style(pillAttrs...)
			pill.OnClick(func() {
				p.emit(view.Event{Kind: view.EventSheetPreset, Index: presetIdx})
			})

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
				pill.Children(func() { labelText(name, 16, 600, tcol).Style(style.SingleLine(true)) })
			}
		}
	})
}

func (p *Panel) buildSheetPower(width float32, s view.SheetView) {
	const sz float32 = 64
	isErr := s.PowerAction == view.ActionError
	fg := colText
	if s.On {
		fg = colOnAccent
	}

	ui.Row().Style(style.Width(width), style.Height(sz), style.Justify(style.Center), style.Align(style.Center)).Children(func() {
		btnAttrs := []style.Attr{
			style.Width(sz), style.Height(sz), style.Radius(sz / 2),
			style.Align(style.Center), style.Justify(style.Center),
		}
		switch {
		case isErr:
			btnAttrs = append(btnAttrs,
				style.Background(rgbAlpha(rgbBad, 0x28)),
				style.BorderWidth(2), style.BorderColor(colBad),
			)
		case s.On:
			btnAttrs = append(btnAttrs,
				style.Background(rgbColor(s.Accent)),
				style.Pressed(style.Opacity(0.7)),
			)
		default:
			btnAttrs = append(btnAttrs,
				style.Background(whiteAlpha(opaLine)),
				pressedCardStyle(hairlineW),
			)
		}

		btn := ui.Box().Key("sheet-power").Style(btnAttrs...)
		btn.OnClick(func() {
			p.emit(view.Event{Kind: view.EventSheetToggle})
		})

		switch s.PowerAction {
		case view.ActionBusy:
			p.drawBusySpinner(btn, 28, 2.8, fg)
		case view.ActionError:
			btn.Children(func() { iconText(mdiError, 28, colErrorText) })
		default:
			btn.Children(func() { iconText(mdiPower, 28, fg) })
		}
	})
}
