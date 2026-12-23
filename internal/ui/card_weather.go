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
	hasNowDot := len(w.CurveLabels) > 0
	curveMarks := shapeGraphMarks(w.CurveLabels, 13.5, 600, colBright)
	hourMarks := shapeGraphMarks(w.Hours, 12.5, 400, colMuted)
	var curveBuf curveCache

	ui.Box().Style(s.Width(innerW), s.Height(totalH)).PassThrough(true).Draw(func(pt *ui.Painter, r ui.Rect) {
		curveRect := ui.Rect{X: r.X, Y: r.Y + 16, W: r.W, H: curveH}
		paintCurveCached(pt, curveRect, curve, curveStyle{
			strokeA:     0xffe29a,
			strokeB:     0xffb35c,
			fillCol:     0xffd36a,
			fillOpa:     71,
			strokeWidth: 2.0,
			drawNowDot:  hasNowDot,
		}, &p.radial, &curveBuf)

		paintShapedGraphMarks(pt, r.X, r.W, r.Y+16, curveH, curveMarks, -20)
		paintShapedHourMarks(pt, r.X, r.W, r.Y+totalH-14, hourMarks)
	})
}

type shapedMark struct {
	x, y   float32
	layout *ui.TextLayout
	col    s.Color
}

func shapeGraphMarks(labels []look.GraphLabel, size float32, weight int, col s.Color) []shapedMark {
	if len(labels) == 0 {
		return nil
	}
	attr := s.Of(s.Font(fontFamilyText), s.FontSize(size), s.FontWeight(s.Weight(weight)))
	marks := make([]shapedMark, 0, len(labels))
	for _, gl := range labels {
		if gl.Text == "" {
			continue
		}
		marks = append(marks, shapedMark{
			x:      gl.X,
			y:      gl.Y,
			layout: ui.ShapeText(gl.Text, attr, 0),
			col:    col,
		})
	}
	return marks
}

func paintShapedGraphMarks(pt *ui.Painter, x0, areaW, curveTop, curveH float32, marks []shapedMark, yOff float32) {
	for _, m := range marks {
		lx := clampFloat(m.x*areaW-m.layout.Width*0.5, 0, max(float32(0), areaW-m.layout.Width))
		ly := max(float32(0), curveTop+m.y*curveH+yOff)
		pt.Text(m.layout, x0+lx, ly, m.col)
	}
}

func paintShapedHourMarks(pt *ui.Painter, x0, areaW, y float32, marks []shapedMark) {
	for _, m := range marks {
		lx := clampFloat(m.x*areaW-m.layout.Width*0.5, 0, max(float32(0), areaW-m.layout.Width))
		pt.Text(m.layout, x0+lx, y, m.col)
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
