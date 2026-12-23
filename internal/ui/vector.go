package ui

import (
	"image"
	"image/color"
	"math"

	"github.com/egoist/mygo/ui"
	"github.com/saanuregh/hapanel/internal/dashboard"
	"github.com/saanuregh/hapanel/internal/graph"
	"github.com/saanuregh/hapanel/internal/look"
	"github.com/saanuregh/hapanel/internal/view"
)

type radialKey struct {
	rgb      look.RGB
	opa      uint8
	stopFrac uint8
}

// radialCache caches 64x64 alpha-falloff bitmaps for circular and elliptical soft glows.
// On CPU rasterizers this hits MyGo's row-cached bilinear image scaler instead of per-pixel
// radial sqrt + affine transform paths (~4.5x faster on animated weather clouds).
type radialCache struct {
	items map[radialKey]*ui.Bitmap
}

func (rc *radialCache) get(rgb look.RGB, opa uint8, stopFrac float32) *ui.Bitmap {
	if opa == 0 {
		return nil
	}
	sf := uint8(math.Round(float64(clamp01(stopFrac)) * 255))
	key := radialKey{rgb: rgb & 0x00ffffff, opa: opa, stopFrac: sf}
	if rc.items == nil {
		rc.items = make(map[radialKey]*ui.Bitmap, 16)
	}
	if bmp, ok := rc.items[key]; ok {
		return bmp
	}
	if len(rc.items) >= 64 {
		clear(rc.items)
	}
	const size = 64
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	r := uint8(rgb >> 16)
	g := uint8(rgb >> 8)
	b := uint8(rgb)
	stop := float64(sf) / 255.0
	if stop <= 0.01 {
		stop = 1.0
	}
	half := float64(size) / 2.0
	for y := range size {
		dy := (float64(y) + 0.5 - half) / half
		for x := range size {
			dx := (float64(x) + 0.5 - half) / half
			t := math.Hypot(dx, dy) / stop
			var a uint8
			if t < 1.0 {
				a = uint8(math.Round(float64(opa) * (1.0 - t)))
			}
			img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: a})
		}
	}
	bmp := ui.NewBitmap(img)
	rc.items[key] = bmp
	return bmp
}

// paintBackdrop draws the 3-stop ambient sky gradient + top-right radial glow.
func paintBackdrop(p *ui.Painter, r ui.Rect, b view.BackdropView, rc *radialCache) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	const (
		stopMid = 89.0 / 255.0
		stopBot = 184.0 / 255.0
	)
	yMid := r.H * stopMid
	yBot := r.H * stopBot

	p.FillGradient(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: yMid + 1}, ui.LinearGradient{
		From:  rgbColor(b.Top),
		To:    rgbColor(b.Middle),
		Angle: 180,
	}, 0)
	p.FillGradient(ui.Rect{X: r.X, Y: r.Y + yMid, W: r.W, H: yBot - yMid + 1}, ui.LinearGradient{
		From:  rgbColor(b.Middle),
		To:    colBackground,
		Angle: 180,
	}, 0)

	// Top-right soft radial glow (only touches top-right corner, leaving lower cards untouched).
	rad := r.W * 0.55 * (179.0 / 255.0)
	paintRadialGlow(p, r.X+r.W*0.85, r.Y, rad, rad, b.Glow, 128, 1.0, rc)
}

type curveStyle struct {
	strokeA     look.RGB
	strokeB     look.RGB
	fillCol     look.RGB
	fillOpa     uint8
	strokeWidth float32
	drawNowDot  bool
}

type curveCache struct {
	rect   ui.Rect
	area   ui.Path
	line   ui.Path
	dot    ui.Path
	sx, sy float32
	valid  bool
}

func paintCurve(p *ui.Painter, r ui.Rect, curve graph.Curve, st curveStyle, rc *radialCache) {
	var tmp curveCache
	paintCurveCached(p, r, curve, st, rc, &tmp)
}

func paintCurveCached(p *ui.Painter, r ui.Rect, curve graph.Curve, st curveStyle, rc *radialCache, cache *curveCache) {
	if len(curve.Segs) == 0 || r.W <= 1 || r.H <= 1 {
		return
	}
	if !cache.valid || cache.rect != r {
		var padX float32
		if st.drawNowDot {
			padX = 5.5
		}
		x0 := r.X + padX
		y0 := r.Y
		w := r.W - 2*padX
		h := r.H
		if w <= 1 || h <= 1 {
			return
		}

		sx := x0 + curve.StartX*w
		sy := y0 + curve.StartY*h
		last := curve.Segs[len(curve.Segs)-1]
		ex := x0 + last.X*w

		cache.area.Reset()
		cache.line.Reset()
		cache.dot.Reset()
		cache.area.MoveTo(sx, y0+h)
		cache.area.LineTo(sx, sy)
		cache.line.MoveTo(sx, sy)

		for _, seg := range curve.Segs {
			c1x, c1y := x0+seg.C1X*w, y0+seg.C1Y*h
			c2x, c2y := x0+seg.C2X*w, y0+seg.C2Y*h
			px, py := x0+seg.X*w, y0+seg.Y*h
			cache.area.CubeTo(c1x, c1y, c2x, c2y, px, py)
			cache.line.CubeTo(c1x, c1y, c2x, c2y, px, py)
		}
		cache.area.LineTo(ex, y0+h)
		cache.area.Close()
		if st.drawNowDot {
			cache.dot.Circle(sx, sy, 5)
		}
		cache.rect = r
		cache.sx, cache.sy = sx, sy
		cache.valid = true
	}

	if st.fillOpa > 0 {
		p.FillPathGradient(&cache.area, ui.LinearGradient{
			From:  rgbAlpha(st.fillCol, st.fillOpa),
			To:    rgbAlpha(st.fillCol, 0),
			Angle: 180,
		})
	}

	sw := st.strokeWidth
	if sw <= 0 {
		sw = 2.0
	}
	if st.strokeA == st.strokeB {
		p.StrokePath(&cache.line, sw, rgbColor(st.strokeA))
	} else {
		p.StrokePathGradient(&cache.line, sw, ui.LinearGradient{
			From:  rgbColor(st.strokeA),
			To:    rgbColor(st.strokeB),
			Angle: 90,
		})
	}

	if st.drawNowDot {
		paintRadialGlow(p, cache.sx, cache.sy, 15, 15, 0xffd36a, 166, 179.0/255.0, rc)
		p.FillPath(&cache.dot, colBright)
	}
}

func paintAnalogClock(p *ui.Painter, r ui.Rect, ticks dashboard.ClockTicks, border, seconds bool, hour, minute, second int) {
	rad := min(r.W, r.H) * 0.5
	if rad <= 2 {
		return
	}
	cx := r.X + r.W*0.5
	cy := r.Y + r.H*0.5

	var dial ui.Path
	dial.Circle(cx, cy, rad-1)
	p.FillPath(&dial, whiteAlpha(0x08))
	if border {
		p.StrokePath(&dial, 2.0, whiteAlpha(0x30))
	}

	marks := 0
	switch ticks {
	case dashboard.ClockTicksMinute:
		marks = 60
	case dashboard.ClockTicksHour:
		marks = 12
	case dashboard.ClockTicksQuarter:
		marks = 4
	}
	if marks > 0 {
		var majorP, minorP ui.Path
		hasMinor := false
		for i := range marks {
			major := marks != 60 || (i%5) == 0
			ang := float64(i)*(2*math.Pi/float64(marks)) - math.Pi/2
			px := cx + float32(math.Cos(ang))*rad*0.84
			py := cy + float32(math.Sin(ang))*rad*0.84
			if major {
				majorP.Circle(px, py, 2.5)
			} else {
				minorP.Circle(px, py, 1.25)
				hasMinor = true
			}
		}
		p.FillPath(&majorP, whiteAlpha(0xb0))
		if hasMinor {
			p.FillPath(&minorP, whiteAlpha(0x50))
		}
	}

	// Hour hand.
	hAng := (float64(hour%12)+float64(minute)/60.0)/12.0*2*math.Pi - math.Pi/2
	var hp ui.Path
	hp.MoveTo(cx, cy)
	hp.LineTo(cx+float32(math.Cos(hAng))*rad*0.50, cy+float32(math.Sin(hAng))*rad*0.50)
	p.StrokePath(&hp, 5.0, colText)

	// Minute hand.
	mAng := float64(minute)/60.0*2*math.Pi - math.Pi/2
	var mp ui.Path
	mp.MoveTo(cx, cy)
	mp.LineTo(cx+float32(math.Cos(mAng))*rad*0.72, cy+float32(math.Sin(mAng))*rad*0.72)
	p.StrokePath(&mp, 3.5, colText)

	// Second hand.
	if seconds {
		sAng := float64(second)/60.0*2*math.Pi - math.Pi/2
		var sp ui.Path
		sp.MoveTo(cx, cy)
		sp.LineTo(cx+float32(math.Cos(sAng))*rad*0.80, cy+float32(math.Sin(sAng))*rad*0.80)
		p.StrokePath(&sp, 1.5, colWarn)
	}

	// Center hub.
	var hub ui.Path
	hub.Circle(cx, cy, 4.0)
	hubCol := colText
	if seconds {
		hubCol = colWarn
	}
	p.FillPath(&hub, hubCol)
}

func paintTileGlow(p *ui.Painter, r ui.Rect, col look.RGB, opa uint8, radius float32) {
	if opa == 0 {
		return
	}
	p.FillGradient(r, ui.LinearGradient{
		From:  rgbAlpha(col, opa),
		To:    rgbAlpha(col, 0),
		Angle: 135,
	}, radius)
}

func paintRadialGlow(p *ui.Painter, cx, cy, rx, ry float32, col look.RGB, opa uint8, stopFrac float32, rc *radialCache) {
	if opa == 0 || rx <= 0 || ry <= 0 || rc == nil {
		return
	}
	bmp := rc.get(col, opa, stopFrac)
	if bmp == nil {
		return
	}
	p.Image(bmp, ui.Rect{
		X: cx - rx,
		Y: cy - ry,
		W: rx * 2,
		H: ry * 2,
	}, ui.FillBox)
}
