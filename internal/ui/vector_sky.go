package ui

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/saanuregh/hapanel/internal/look"
)

func (p *Panel) motionShouldRun() bool {
	if p.resting || p.statsShown {
		return false
	}
	if p.sheet.open && p.sheet.data.Kind == look.SheetWeather {
		return true
	}
	return p.currentPage >= 0 && p.currentPage < len(p.pages) && p.pages[p.currentPage].page.Moving
}

func (p *Panel) currentMotionT(now time.Time) float32 {
	if p.headless {
		return p.motionT
	}
	if !p.motionShouldRun() {
		p.lastMotionTick = time.Time{}
		return p.motionT
	}
	if !p.lastMotionTick.IsZero() {
		dt := now.Sub(p.lastMotionTick).Seconds()
		if dt > 0 && dt < 1.0 {
			p.motionT += float32(dt)
		}
	}
	p.lastMotionTick = now
	return p.motionT
}

func (p *Panel) scheduleMotionPainter(pt *ui.Painter) {
	if p.headless || !p.motionShouldRun() {
		return
	}
	if p.lively {
		pt.AnimationFrameRate(30)
	} else {
		pt.RepaintAfter(200 * time.Millisecond)
	}
}

func posMod32(a, m float32) float32 {
	if m <= 0 {
		return 0
	}
	r := float32(math.Mod(float64(a), float64(m)))
	if r < 0 {
		r += m
	}
	return r
}

func paintWeatherSky(
	p *ui.Painter,
	r ui.Rect,
	scene look.WeatherScene,
	night bool,
	skyTop, skyBottom look.RGB,
	radius float32,
	motionT float32,
	rc *radialCache,
) {
	if r.W <= 1 || r.H <= 1 {
		return
	}
	x1, y1, w, h := r.X, r.Y, r.W, r.H
	t := motionT
	sunlit := scene == look.SceneClear || scene == look.ScenePartlyCloudy

	p.Clip(r, radius, func() {
		// Base 165-degree sky gradient.
		p.FillGradient(r, ui.LinearGradient{
			From:  rgbColor(skyTop),
			To:    rgbColor(skyBottom),
			Angle: 165,
		}, radius)

		// Sun or moon breathing glow.
		if sunlit {
			breath := float32(0.85 + 0.15*math.Sin(float64(t)*40.0*math.Pi/180.0))
			gcx := x1 + w - 100
			gcy := y1 + 40
			grad := 115 * breath
			gcol := look.RGB(0xffd36a)
			if night {
				gcol = 0xc9d4ff
			}
			gopa := uint8(56)
			if scene == look.SceneClear {
				gopa = 107
			}
			paintRadialGlow(p, gcx, gcy, grad, grad, gcol, gopa, 179.0/255.0, rc)
		}

		by := y1 + radius
		bh := max(float32(1), h-2*radius)

		// Twinkling stars on clear/partly-cloudy nights.
		if night && sunlit {
			for i := range 12 {
				sx := x1 + posMod32(float32(i*97+13), w)
				sy := by + posMod32(float32(i*41+7), bh*0.55)
				sr := float32(0.7)
				if i%3 == 0 {
					sr = 1.0
				}
				phase := float64(t)*float64(25+i*3)*math.Pi/180.0 + float64(i*40)*math.Pi/180.0
				opa := uint8(math.Round((0.25 + 0.5*math.Abs(math.Sin(phase))) * 255.0))
				p.Fill(ui.Rect{X: sx - sr, Y: sy - sr, W: 2 * sr, H: 2 * sr}, whiteAlpha(opa), sr)
			}
		}

		// Drifting clouds.
		if scene != look.SceneClear && scene != look.SceneFog && scene != look.SceneWindy {
			copa := uint8(31)
			if scene == look.ScenePartlyCloudy {
				copa = 20
			}
			for i := range 2 {
				span := w + 260
				cx := x1 + posMod32(t*(6+float32(i)*3)+float32(i)*170, span) - 200
				cy := by + (6 + float32(i)*30)
				cw := 220 - float32(i)*30
				ch := 70 - float32(i)*10
				paintRadialGlow(p, cx+cw*0.5, cy+ch*0.5, cw*0.5, ch*0.5, rgbBright, copa, 179.0/255.0, rc)
			}
		}

		// Fog bands.
		if scene == look.SceneFog {
			for i := range 3 {
				phase := float64(t)*float64(10+i*4)*math.Pi/180.0 + float64(i*70)*math.Pi/180.0
				fx := x1 + (-60 + 40*float32(math.Sin(phase)))
				fy := by + (14 + float32(i)*56)
				fw := w * 0.9
				fh := float32(46)
				paintRadialGlow(p, fx+fw*0.5, fy+fh*0.5, fw*0.5, fh*0.5, rgbBright, 18, 179.0/255.0, rc)
			}
		}

		// Rain streaks (2-point StrokePolyline draws maskless on GPU even with alpha).
		if scene == look.SceneRain || scene == look.ScenePouring || scene == look.SceneLightning {
			drops := 16
			if scene == look.SceneRain {
				drops = 10
			}
			dxSlant := float32(math.Sin(12.0 * math.Pi / 180.0))
			col := rgbAlpha(0x9ec9ff, 115)
			var seg [2][2]float32
			for i := range drops {
				speed := float32(0.9) + float32((i*7)%5)/10.0
				rx := x1 + posMod32(float32(i*79+11), w)
				ry := by + posMod32(t*160*speed+float32(i*37), bh+40) - 30
				rh := 14 + float32(i%3)*4
				if ry+rh < by || ry > by+bh {
					continue
				}
				seg[0] = [2]float32{rx, ry}
				seg[1] = [2]float32{rx - rh*dxSlant, ry + rh}
				p.StrokePolyline(seg[:], 1.4, col)
			}
		}

		// Snow flakes (analytic GPU circles; avoids full-sky MaskAtlas spill).
		if scene == look.SceneSnow {
			col := whiteAlpha(178)
			for i := range 12 {
				phase := float64(t)*50.0*math.Pi/180.0 + float64(i*30)*math.Pi/180.0
				sx := x1 + posMod32(float32(i*97), w) + 10*float32(math.Sin(phase))
				sy := by + posMod32(t*(18+float32(i%4)*6)+float32(i*29), bh+10) - 6
				sr := 1.5 + float32(i%3)*0.5
				if sy+sr < by || sy-sr > by+bh {
					continue
				}
				p.Fill(ui.Rect{X: sx - sr, Y: sy - sr, W: 2 * sr, H: 2 * sr}, col, sr)
			}
		}

		// Wind streaks (analytic GPU rounded bars; avoids full-sky MaskAtlas spill).
		if scene == look.SceneWindy {
			col := whiteAlpha(56)
			for i := range 4 {
				wx := x1 + posMod32(t*(90+float32(i)*20)+float32(i*120), w+160) - 120
				wy := by + bh*(float32(i)+0.5)/4.0
				wl := 70 + float32(i%3)*30
				p0x := max(x1, wx)
				p1x := min(x1+w, wx+wl)
				if p1x > p0x {
					p.Fill(ui.Rect{X: p0x, Y: wy - 0.75, W: p1x - p0x, H: 1.5}, col, 0.75)
				}
			}
		}

		// Lightning flash.
		if scene == look.SceneLightning {
			phase := posMod32(t, 6.5)
			var lopa uint8
			if phase < 0.12 {
				lopa = 41
			} else if phase < 0.20 {
				lopa = 13
			}
			if lopa > 0 {
				p.Fill(r, rgbAlpha(0xdfe6ff, lopa), radius)
			}
		}

		// Night dim overlay.
		if night {
			p.Fill(r, rgbAlpha(rgbScrim, 56), radius)
		}
	})
}
