package ui

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/saanuregh/hapanel/internal/view"
)

func (p *Panel) buildSheetWeather(width float32, s view.SheetView) {
	w := s.Weather
	const pad float32 = 12
	const curveH float32 = 70
	const hcH float32 = curveH + 32
	skyH := hcH + 2*pad

	// Pre-shape static temperature & hour labels and cache the curve paths so
	// animated sky frames avoid per-frame text shaping and cubic path rebuilds.
	hasCurve := w.HasCurve && len(w.Curve.Segs) > 0
	hasNowDot := len(w.CurveLabels) > 0
	curveMarks := shapeGraphMarks(w.CurveLabels, 13.5, 600, colBright)
	hourMarks := shapeGraphMarks(w.Hours, 12.5, 400, colMuted)
	var curveBuf curveCache

	// Animated weather sky + 70px 24h temperature curve.
	// paintWeatherSky applies its own rounded clip, so avoid Overflow(Clip) here
	// (nesting two identical rounded clips forces a per-frame GPU clip mask).
	skyBox := ui.Box().Key("weather-sky").Style(style.Width(width), style.Height(skyH), style.Radius(radiusLogical))
	skyBox.Draw(func(pt *ui.Painter, r ui.Rect) {
		motionT := p.currentMotionT(pt.Now())
		paintWeatherSky(pt, r, w.Scene, w.Night, w.SkyTop, w.SkyBottom, radiusLogical, motionT, &p.radial)

		innerX := r.X + pad
		innerY := r.Y + pad
		innerW := max(float32(10), r.W-2*pad)

		if hasCurve {
			cr := ui.Rect{X: innerX, Y: innerY + 16, W: innerW, H: curveH}
			paintCurveCached(pt, cr, w.Curve, curveStyle{
				strokeA:     0xffe29a,
				strokeB:     0xffb35c,
				fillCol:     0xffd36a,
				fillOpa:     71,
				strokeWidth: 2.0,
				drawNowDot:  hasNowDot,
			}, &p.radial, &curveBuf)
			paintShapedGraphMarks(pt, innerX, innerW, innerY+16, curveH, curveMarks, -20)
		}
		paintShapedHourMarks(pt, innerX, innerW, innerY+hcH-13, hourMarks)

		p.scheduleMotionPainter(pt)
	})
	ui.Effect(func() {
		_ = p.motionVer.Get()
		skyBox.Repaint()
	})

	// Hourly forecast strip.
	if len(s.Hourly) > 0 {
		const barMax float32 = 28
		const barW float32 = 6
		ui.Row().Style(style.Width(width)).Children(func() {
			for _, hr := range s.Hourly {
				ui.Column().Style(style.Grow(1), style.Align(style.Center), style.Gap(4)).Children(func() {
					labelText(hr.Time, 12.5, 400, colMuted).Style(style.NoWrap(true))
					ui.Box().Style(style.Height(24), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
						iconText(hr.Icon, 20, rgbColor(hr.IconColor))
					})
					labelText(hr.Temperature, 16, 600, colText).Style(style.NoWrap(true))

					rh := barMax * clamp01(hr.RainChance)
					ui.Box().Style(style.Width(barW), style.Height(barMax)).Children(func() {
						if rh >= 1 {
							ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(barMax-rh), style.Width(barW), style.Height(rh), style.Radius(barW/2), style.Background(colRainBar))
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

		ui.Column().Style(style.Width(width)).Children(func() {
			for _, d := range s.Daily {
				from := clamp01(d.From)
				to := max(from, clamp01(d.To))
				ui.Row().Style(style.Width(width), style.Height(rowH), style.Align(style.Center), style.Gap(gap)).Children(func() {
					labelText(d.Label, 16, 500, colText).Style(style.Width(wDay), style.SingleLine(true))
					iconText(d.Icon, 22, rgbColor(d.IconColor)).Style(style.Width(wIco), style.TextAlign(style.Center))
					labelText(d.Rain, 13.5, 500, colRain).Style(style.Width(wRain), style.SingleLine(true))
					labelText(d.Low, 16, 500, colMuted).Style(style.Width(wTemp), style.TextAlign(style.End), style.SingleLine(true))

					ui.Box().Style(style.Width(barW), style.Height(barH), style.Grow(1), style.Radius(barH/2), style.Background(whiteAlpha(opaBorder))).
						Draw(func(pt *ui.Painter, r ui.Rect) {
							sx := r.X + r.W*from
							sw := max(barH, r.W*(to-from))
							pt.FillGradient(ui.Rect{X: sx, Y: r.Y, W: sw, H: r.H}, ui.LinearGradient{
								From:  rgbColor(0x7cc4ff),
								To:    rgbColor(0xffb35c),
								Angle: 90,
							}, barH/2)
						})

					labelText(d.High, 16, 600, colText).Style(style.Width(wTemp), style.SingleLine(true))
				})
			}
		})
	}
}
