package ui

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/saanuregh/hapanel/internal/look"
	"github.com/saanuregh/hapanel/internal/view"
)

func (p *Panel) buildWeatherCard(c *ui.Context, page, section, cardIdx int, width float32, w view.WeatherView) {
	const padX float32 = 14
	innerW := max(float32(20), width-2*padX)
	narrow := width < 300

	card := styleCard(ui.Column(c.Key(fmt.Sprintf("weather-%d-%d-%d", page, section, cardIdx))).
		Width(width).Padding(10, padX, 12, padX).Gap(2).Clip())

	openWeather := func() {
		p.emit(view.Event{Kind: view.EventHold, Page: page, Section: section, Card: cardIdx})
	}
	pressed := handleTapHold(c, card, true, true, openWeather, openWeather)
	if pressed {
		card.Background(whiteAlpha(opaPressed)).Border(hairlineW, whiteAlpha(opaPressedBdr))
	}

	card.Children(func() {
		// Top row: temp + unit, 50x50 condition icon, right column (condition & rain).
		ui.Row(c).Width(innerW).AlignItems(ui.Center).Gap(8).PassThrough().Children(func() {
			ui.Row(c).AlignItems(ui.Start).PassThrough().Children(func() {
				labelText(c, w.Temperature, 46, 600, colBright).LetterSpacing(-2).SingleLine()
				labelText(c, w.Unit, 18, 500, colText).Padding(8, 0, 0, 0).SingleLine()
			})

			ui.Box(c).Size(50, 50).Center().PassThrough().Children(func() {
				iconText(c, w.Icon, 40, rgbColor(w.IconColor))
			})

			ui.Column(c).Grow(1).Justify(ui.Center).AlignItems(ui.End).Gap(4).PassThrough().Children(func() {
				if !narrow {
					labelText(c, w.Condition, 18, 600, colBright).FillWidth().TextAlign(ui.End).SingleLine()
				}
				if w.Rain != "" {
					ui.Row(c).Justify(ui.End).AlignItems(ui.Center).Gap(5).PassThrough().Children(func() {
						iconText(c, mdiUmbrella, 17, colRainText)
						labelText(c, w.Rain, 16, 600, colRainText).SingleLine()
					})
				}
			})
		})

		if narrow {
			labelText(c, w.Condition, 18, 600, colBright).Width(innerW).SingleLine()
		}

		labelText(c, w.Detail, 13.5, 400, colMuted).Width(innerW).SingleLine()

		if w.HasCurve && len(w.Curve.Segs) > 0 {
			const curveH float32 = 38
			const totalH float32 = curveH + 32
			p.buildWeatherCurveBox(c, innerW, curveH, totalH, w)
		}
	})
}

func (p *Panel) buildWeatherCurveBox(c *ui.Context, innerW, curveH, totalH float32, w view.WeatherView) {
	curve := w.Curve
	curveLabels := w.CurveLabels
	hours := w.Hours

	ui.Box(c).Size(innerW, totalH).PassThrough().Draw(func(pt *ui.Painter, r ui.Rect) {
		curveRect := ui.Rect{X: r.X, Y: r.Y + 16, W: r.W, H: curveH}
		paintCurve(pt, curveRect, curve, curveStyle{
			strokeA:     0xffe29a,
			strokeB:     0xffb35c,
			fillCol:     0xffd36a,
			fillOpa:     71,
			strokeWidth: 2.0,
			drawNowDot:  len(curveLabels) > 0,
		}, &p.radial)

		paintGraphMarks(pt, r.X, r.W, r.Y+16, curveH, curveLabels, 13.5, 600, colBright, -20)
		paintHourMarks(pt, r.X, r.W, r.Y+totalH-14, hours, 12.5, 400, colMuted)
	})
}

func paintGraphMarks(pt *ui.Painter, x0, areaW, curveTop, curveH float32, labels []look.GraphLabel, size float32, weight int, col ui.Color, yOff float32) {
	for _, gl := range labels {
		if gl.Text == "" {
			continue
		}
		sp := ui.Span{Text: gl.Text, Font: fontFamilyText, Size: size, Weight: weight, Color: col}
		tw, _ := pt.MeasureText(0, sp)
		lx := clampFloat(gl.X*areaW-tw*0.5, 0, max(float32(0), areaW-tw))
		ly := max(float32(0), curveTop+gl.Y*curveH+yOff)
		pt.RichText(x0+lx, ly, 0, sp)
	}
}

func paintHourMarks(pt *ui.Painter, x0, areaW, y float32, labels []look.GraphLabel, size float32, weight int, col ui.Color) {
	for _, hl := range labels {
		if hl.Text == "" {
			continue
		}
		sp := ui.Span{Text: hl.Text, Font: fontFamilyText, Size: size, Weight: weight, Color: col}
		tw, _ := pt.MeasureText(0, sp)
		lx := clampFloat(hl.X*areaW-tw*0.5, 0, max(float32(0), areaW-tw))
		pt.RichText(x0+lx, y, 0, sp)
	}
}

func clampFloat(v, lo, hi float32) float32 {
	if hi < lo {
		return lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
