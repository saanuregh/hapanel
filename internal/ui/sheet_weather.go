package ui

import (
	"github.com/egoist/mygo/ui"
	"github.com/saanuregh/hapanel/internal/view"
)

func (p *Panel) buildSheetWeather(c *ui.Context, width float32, s view.SheetView) {
	w := s.Weather
	const pad float32 = 12
	const curveH float32 = 70
	const hcH float32 = curveH + 32
	skyH := hcH + 2*pad

	// Animated weather sky + 70px 24h temperature curve.
	ui.Box(c.Key("weather-sky")).Size(width, skyH).Radius(radiusLogical).Clip().Draw(func(pt *ui.Painter, r ui.Rect) {
		motionT := p.currentMotionT(pt.Now())
		paintWeatherSky(pt, r, w.Scene, w.Night, w.SkyTop, w.SkyBottom, radiusLogical, motionT, &p.radial)

		innerX := r.X + pad
		innerY := r.Y + pad
		innerW := max(float32(10), r.W-2*pad)

		if w.HasCurve && len(w.Curve.Segs) > 0 {
			cr := ui.Rect{X: innerX, Y: innerY + 16, W: innerW, H: curveH}
			paintCurve(pt, cr, w.Curve, curveStyle{
				strokeA:     0xffe29a,
				strokeB:     0xffb35c,
				fillCol:     0xffd36a,
				fillOpa:     71,
				strokeWidth: 2.0,
				drawNowDot:  len(w.CurveLabels) > 0,
			}, &p.radial)
			paintGraphMarks(pt, innerX, innerW, innerY+16, curveH, w.CurveLabels, 13.5, 600, colBright, -20)
		}
		paintHourMarks(pt, innerX, innerW, innerY+hcH-13, w.Hours, 12.5, 400, colMuted)

		p.scheduleMotionPainter(pt)
	})

	// Hourly forecast strip.
	if len(s.Hourly) > 0 {
		const barMax float32 = 28
		const barW float32 = 6
		ui.Row(c).Width(width).Children(func() {
			for _, hr := range s.Hourly {
				ui.Column(c).Grow(1).AlignItems(ui.Center).Gap(4).Children(func() {
					labelText(c, hr.Time, 12.5, 400, colMuted).NoWrap()
					ui.Box(c).Height(24).Center().Children(func() {
						iconText(c, hr.Icon, 20, rgbColor(hr.IconColor))
					})
					labelText(c, hr.Temperature, 16, 600, colText).NoWrap()

					rh := barMax * clamp01(hr.RainChance)
					ui.Box(c).Size(barW, barMax).Children(func() {
						if rh >= 1 {
							ui.Box(c).Absolute().Left(0).Top(barMax-rh).Size(barW, rh).
								Radius(barW / 2).Background(colRainBar)
						}
					})
				})
			}
		})
	}

	// 7-day forecast rows.
	if len(s.Daily) > 0 {
		const (
			rowH  float32 = 42
			gap   float32 = 10
			wDay  float32 = 64
			wIco  float32 = 28
			wRain float32 = 44
			wTemp float32 = 38
			barH  float32 = 5
		)
		barW := max(float32(24), width-wDay-wIco-wRain-2*wTemp-5*gap)

		ui.Column(c).Width(width).Children(func() {
			for _, d := range s.Daily {
				from := clamp01(d.From)
				to := max(from, clamp01(d.To))
				ui.Row(c).Size(width, rowH).AlignItems(ui.Center).Gap(gap).Children(func() {
					labelText(c, d.Label, 16, 500, colText).Width(wDay).SingleLine()
					iconText(c, d.Icon, 22, rgbColor(d.IconColor)).Width(wIco).TextAlign(ui.Center)
					labelText(c, d.Rain, 13.5, 500, colRain).Width(wRain).SingleLine()
					labelText(c, d.Low, 16, 500, colMuted).Width(wTemp).TextAlign(ui.End).SingleLine()

					ui.Box(c).Size(barW, barH).Grow(1).Radius(barH / 2).Background(whiteAlpha(opaBorder)).
						Draw(func(pt *ui.Painter, r ui.Rect) {
							sx := r.X + r.W*from
							sw := max(barH, r.W*(to-from))
							pt.FillGradient(ui.Rect{X: sx, Y: r.Y, W: sw, H: r.H}, ui.LinearGradient{
								From:  rgbColor(0x7cc4ff),
								To:    rgbColor(0xffb35c),
								Angle: 90,
							}, barH/2)
						})

					labelText(c, d.High, 16, 600, colText).Width(wTemp).SingleLine()
				})
			}
		})
	}
}
