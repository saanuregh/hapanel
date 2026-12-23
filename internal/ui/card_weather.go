package ui

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/saanuregh/hapanel/internal/look"
	"github.com/saanuregh/hapanel/internal/view"
)

func (p *Panel) buildWeatherCard(page, section, cardIdx int, width float32, w view.WeatherView) {
	const padX float32 = 14
	innerW := max(float32(20), width-2*padX)
	narrow := width < 300

	card := styleCard(ui.Column().Key(fmt.Sprintf("weather-%d-%d-%d", page, section, cardIdx)).
		Style(s.Width(width), s.Padding(10, padX, 12, padX), s.Gap(2), s.Overflow(s.Clip), pressedCardStyle(hairlineW)))

	openWeather := func() {
		p.emit(view.Event{Kind: view.EventHold, Page: page, Section: section, Card: cardIdx})
	}
	handleTapHold(card, true, true, openWeather, openWeather)

	card.Children(func() {
		// Top row: temp + unit, 50x50 condition icon, right column (condition & rain).
		ui.Row().Style(s.Width(innerW), s.Align(s.Center), s.Gap(8)).PassThrough(true).Children(func() {
			ui.Row().Style(s.Align(s.Start)).PassThrough(true).Children(func() {
				labelText(w.Temperature, 46, 600, colBright).Style(s.LetterSpacing(-2), s.SingleLine(true))
				labelText(w.Unit, 18, 500, colText).Style(s.Padding(8, 0, 0, 0), s.SingleLine(true))
			})

			ui.Box().Style(s.Width(50), s.Height(50), s.Align(s.Center), s.Justify(s.Center)).PassThrough(true).Children(func() {
				iconText(w.Icon, 40, rgbColor(w.IconColor))
			})

			ui.Column().Style(s.Grow(1), s.Justify(s.Center), s.Align(s.End), s.Gap(4)).PassThrough(true).Children(func() {
				if !narrow {
					labelText(w.Condition, 18, 600, colBright).Style(s.Width(s.Fill), s.TextAlign(s.End), s.SingleLine(true))
				}
				if w.Rain != "" {
					ui.Row().Style(s.Justify(s.End), s.Align(s.Center), s.Gap(5)).PassThrough(true).Children(func() {
						iconText(mdiUmbrella, 17, colRainText)
						labelText(w.Rain, 16, 600, colRainText).Style(s.SingleLine(true))
					})
				}
			})
		})

		if narrow {
			labelText(w.Condition, 18, 600, colBright).Style(s.Width(innerW), s.SingleLine(true))
		}

		labelText(w.Detail, 13.5, 400, colMuted).Style(s.Width(innerW), s.SingleLine(true))

		if w.HasCurve && len(w.Curve.Segs) > 0 {
			const curveH float32 = 38
			const totalH float32 = curveH + 32
			p.buildWeatherCurveBox(innerW, curveH, totalH, w)
		}
	})
}

func (p *Panel) buildWeatherCurveBox(innerW, curveH, totalH float32, w view.WeatherView) {
	curve := w.Curve
	curveLabels := w.CurveLabels
	hours := w.Hours

	ui.Box().Style(s.Width(innerW), s.Height(totalH)).PassThrough(true).Draw(func(pt *ui.Painter, r ui.Rect) {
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

func paintGraphMarks(pt *ui.Painter, x0, areaW, curveTop, curveH float32, labels []look.GraphLabel, size float32, weight int, col s.Color, yOff float32) {
	for _, gl := range labels {
		if gl.Text == "" {
			continue
		}
		sp := ui.Span{Text: gl.Text, Style: s.Of(s.Font(fontFamilyText), s.FontSize(size), s.FontWeight(s.Weight(weight)), s.TextColor(col))}
		tw := ui.ShapeText(sp.Text, sp.Style, 0).Width
		lx := clampFloat(gl.X*areaW-tw*0.5, 0, max(float32(0), areaW-tw))
		ly := max(float32(0), curveTop+gl.Y*curveH+yOff)
		pt.RichText(x0+lx, ly, 0, sp)
	}
}

func paintHourMarks(pt *ui.Painter, x0, areaW, y float32, labels []look.GraphLabel, size float32, weight int, col s.Color) {
	for _, hl := range labels {
		if hl.Text == "" {
			continue
		}
		sp := ui.Span{Text: hl.Text, Style: s.Of(s.Font(fontFamilyText), s.FontSize(size), s.FontWeight(s.Weight(weight)), s.TextColor(col))}
		tw := ui.ShapeText(sp.Text, sp.Style, 0).Width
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
