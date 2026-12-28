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
	w, h         float32
	scale        float32
	pad          float32
	bwDIP, bhDIP float32
	sx, sy       float32 // relative to r.X, r.Y
	bmp          *ui.Bitmap
}

func paintCurve(p *ui.Painter, r ui.Rect, curve graph.Curve, st curveStyle, rc *radialCache) {
	var tmp curveCache
	paintCurveCached(p, r, curve, st, rc, &tmp)
}

func paintCurveCached(p *ui.Painter, r ui.Rect, curve graph.Curve, st curveStyle, rc *radialCache, cache *curveCache) {
	if len(curve.Segs) == 0 || r.W <= 1 || r.H <= 1 {
		return
	}
	scale := p.Scale()
	if scale <= 0 {
		scale = 1
	}
	if cache.bmp == nil || cache.w != r.W || cache.h != r.H || cache.scale != scale {
		var padX float32
		if st.drawNowDot {
			padX = 5.5
		}
		w := r.W - 2*padX
		h := r.H
		if w <= 1 || h <= 1 {
			return
		}
		sw := st.strokeWidth
		if sw <= 0 {
			sw = 2.0
		}
		pad := sw*0.5 + 2.0
		cache.bmp = rasterizeCurveBitmap(curve, st, padX, w, h, sw, pad, scale)
		bw, bh := cache.bmp.Size()
		cache.w = r.W
		cache.h = r.H
		cache.scale = scale
		cache.pad = pad
		cache.bwDIP = float32(bw) / scale
		cache.bhDIP = float32(bh) / scale
		cache.sx = padX + curve.StartX*w
		cache.sy = curve.StartY * h
	}
	if cache.bmp != nil {
		dst := ui.Rect{
			X: r.X - cache.pad,
			Y: r.Y - cache.pad,
			W: cache.bwDIP,
			H: cache.bhDIP,
		}
		p.Image(cache.bmp, dst, ui.FillBox)
	}
	if st.drawNowDot {
		sx := r.X + cache.sx
		sy := r.Y + cache.sy
		paintRadialGlow(p, sx, sy, 15, 15, 0xffd36a, 166, 179.0/255.0, rc)
		p.Fill(ui.Rect{X: sx - 5, Y: sy - 5, W: 10, H: 10}, colBright, 5)
	}
}

// rasterizeCurveBitmap pre-renders a static monotone cubic curve (area gradient
// fill + horizontal gradient stroke with round caps) into a tight premultiplied
// RGBA bitmap at physical pixel resolution. Caching this bitmap avoids per-frame
// path flattening, MaskAtlas growth/spills, and GPU texture re-uploads while
// scrolling or swiping pages.
func rasterizeCurveBitmap(curve graph.Curve, st curveStyle, padX, w, h, sw, pad, scale float32) *ui.Bitmap {
	bw := max(1, int(math.Ceil(float64((w+2*padX+2*pad)*scale))))
	bh := max(1, int(math.Ceil(float64((h+2*pad)*scale))))
	img := image.NewRGBA(image.Rect(0, 0, bw, bh))

	offX := float64((pad + padX) * scale)
	offY := float64(pad * scale)
	fw := float64(w * scale)
	fh := float64(h * scale)
	hw := float64(sw * 0.5 * scale)

	sx := offX + float64(curve.StartX)*fw
	sy := offY + float64(curve.StartY)*fh
	last := curve.Segs[len(curve.Segs)-1]
	ex := offX + float64(last.X)*fw
	ey := offY + float64(last.Y)*fh
	yBot := offY + fh

	xStart := max(0, int(math.Floor(sx-hw-1.5)))
	xEnd := min(bw-1, int(math.Ceil(ex+hw+1.5)))
	if xEnd < xStart {
		return ui.NewBitmap(img)
	}

	// 1. Sample exact y(x) per pixel column for the area gradient fill, and
	// flatten each cubic segment into ~2px polyline segments for exact
	// capsule-distance stroke rendering (artifact-free even on steep peaks).
	cols := xEnd - xStart + 1
	yAt := make([]float64, cols)
	inCurve := make([]bool, cols)
	yMin := min(sy, ey)

	pts := make([][2]float64, 0, len(curve.Segs)*8+1)
	pts = append(pts, [2]float64{sx, sy})
	pxa, pya := sx, sy
	for _, seg := range curve.Segs {
		c1x, c1y := offX+float64(seg.C1X)*fw, offY+float64(seg.C1Y)*fh
		c2x, c2y := offX+float64(seg.C2X)*fw, offY+float64(seg.C2Y)*fh
		pxb, pyb := offX+float64(seg.X)*fw, offY+float64(seg.Y)*fh
		approxLen := math.Hypot(c1x-pxa, c1y-pya) + math.Hypot(c2x-c1x, c2y-c1y) + math.Hypot(pxb-c2x, pyb-c2y)
		steps := max(2, int(math.Ceil(approxLen/2.0)))
		for k := 1; k <= steps; k++ {
			t := float64(k) / float64(steps)
			u := 1 - t
			qx := u*u*u*pxa + 3*u*u*t*c1x + 3*u*t*t*c2x + t*t*t*pxb
			qy := u*u*u*pya + 3*u*u*t*c1y + 3*u*t*t*c2y + t*t*t*pyb
			if qy < yMin {
				yMin = qy
			}
			pts = append(pts, [2]float64{qx, qy})
		}
		pxa, pya = pxb, pyb
	}

	if st.fillOpa > 0 {
		segIdx := 0
		xa, ya := sx, sy
		for i := range cols {
			px := float64(xStart+i) + 0.5
			if px < sx || px > ex {
				continue
			}
			for segIdx < len(curve.Segs)-1 {
				xb := offX + float64(curve.Segs[segIdx].X)*fw
				if px <= xb {
					break
				}
				xa = xb
				ya = offY + float64(curve.Segs[segIdx].Y)*fh
				segIdx++
			}
			seg := curve.Segs[segIdx]
			c1x := offX + float64(seg.C1X)*fw
			c1y := offY + float64(seg.C1Y)*fh
			c2x := offX + float64(seg.C2X)*fw
			c2y := offY + float64(seg.C2Y)*fh
			xb := offX + float64(seg.X)*fw
			yb := offY + float64(seg.Y)*fh

			var t float64
			if dx := xb - xa; dx > 1e-6 {
				t = min(max((px-xa)/dx, 0), 1)
				for range 2 {
					u := 1 - t
					xVal := u*u*u*xa + 3*u*u*t*c1x + 3*u*t*t*c2x + t*t*t*xb
					errX := xVal - px
					if math.Abs(errX) < 1e-4 {
						break
					}
					dxDt := 3*u*u*(c1x-xa) + 6*u*t*(c2x-c1x) + 3*t*t*(xb-c2x)
					if math.Abs(dxDt) < 1e-6 {
						break
					}
					t = min(max(t-errX/dxDt, 0), 1)
				}
			}
			u := 1 - t
			yc := u*u*u*ya + 3*u*u*t*c1y + 3*u*t*t*c2y + t*t*t*yb
			yAt[i] = yc
			inCurve[i] = true
			if yc < yMin {
				yMin = yc
			}
		}
	}

	// 2. Compute exact stroke alpha coverage via minimum distance to flattened
	// capsule segments (gives crisp round joins and round caps on all slopes).
	strokeAlpha := make([]float32, bw*bh)
	reach := hw + 1.0
	for k := 1; k < len(pts); k++ {
		ax, ay := pts[k-1][0], pts[k-1][1]
		bx, by := pts[k][0], pts[k][1]
		vx, vy := bx-ax, by-ay
		segLen2 := vx*vx + vy*vy

		minX := max(0, int(math.Floor(min(ax, bx)-reach)))
		maxX := min(bw-1, int(math.Ceil(max(ax, bx)+reach)))
		minY := max(0, int(math.Floor(min(ay, by)-reach)))
		maxY := min(bh-1, int(math.Ceil(max(ay, by)+reach)))

		for y := minY; y <= maxY; y++ {
			py := float64(y) + 0.5
			rowOff := y * bw
			for x := minX; x <= maxX; x++ {
				px := float64(x) + 0.5
				var d float64
				if segLen2 <= 1e-9 {
					d = math.Hypot(px-ax, py-ay)
				} else {
					proj := min(max(((px-ax)*vx+(py-ay)*vy)/segLen2, 0), 1)
					d = math.Hypot(px-(ax+proj*vx), py-(ay+proj*vy))
				}
				if cov := float32(min(max(hw+0.5-d, 0), 1)); cov > strokeAlpha[rowOff+x] {
					strokeAlpha[rowOff+x] = cov
				}
			}
		}
	}

	// 3. Composite stroke OVER vertical area fill into premultiplied RGBA.
	fillSpan := max(yBot-yMin, 1.0)
	strokeSpan := max((ex+hw)-(sx-hw), 1.0)

	fr := float64(uint8(st.fillCol>>16)) / 255.0
	fg := float64(uint8(st.fillCol>>8)) / 255.0
	fb := float64(uint8(st.fillCol)) / 255.0
	faMax := float64(st.fillOpa) / 255.0

	srA := float64(uint8(st.strokeA>>16)) / 255.0
	sgA := float64(uint8(st.strokeA>>8)) / 255.0
	sbA := float64(uint8(st.strokeA)) / 255.0
	srB := float64(uint8(st.strokeB>>16)) / 255.0
	sgB := float64(uint8(st.strokeB>>8)) / 255.0
	sbB := float64(uint8(st.strokeB)) / 255.0

	pix := img.Pix
	stride := img.Stride
	yMinRow := max(0, int(math.Floor(yMin-hw-1.5)))
	yMaxRow := min(bh-1, int(math.Ceil(yBot+hw+1.5)))

	for i := range cols {
		x := xStart + i
		px := float64(x) + 0.5
		colCov := min(max(px-sx+0.5, 0), 1) * min(max(ex-px+0.5, 0), 1)
		tX := min(max((px-(sx-hw))/strokeSpan, 0), 1)
		sr := srA + (srB-srA)*tX
		sg := sgA + (sgB-sgA)*tX
		sb := sbA + (sbB-sbA)*tX

		hasCurve := inCurve[i]
		yc := yAt[i]
		for y := yMinRow; y <= yMaxRow; y++ {
			sa := float64(strokeAlpha[y*bw+x])
			var fa float64
			if hasCurve && faMax > 0 && colCov > 0 {
				py := float64(y) + 0.5
				if py >= yc-0.5 && py <= yBot+0.5 {
					covTop := min(max(py-yc+0.5, 0), 1)
					covBot := min(max(yBot-py+0.5, 0), 1)
					tY := min(max((py-yMin)/fillSpan, 0), 1)
					fa = faMax * (1.0 - tY) * covTop * covBot * colCov
				}
			}
			if sa <= 0 && fa <= 0 {
				continue
			}
			invS := 1.0 - sa
			outA := sa + fa*invS
			outR := sr*sa + fr*fa*invS
			outG := sg*sa + fg*fa*invS
			outB := sb*sa + fb*fa*invS

			off := y*stride + x*4
			pix[off+0] = uint8(math.Round(min(max(outR, 0), 1) * 255))
			pix[off+1] = uint8(math.Round(min(max(outG, 0), 1) * 255))
			pix[off+2] = uint8(math.Round(min(max(outB, 0), 1) * 255))
			pix[off+3] = uint8(math.Round(min(max(outA, 0), 1) * 255))
		}
	}
	return ui.NewBitmap(img)
}

func paintAnalogClock(p *ui.Painter, r ui.Rect, ticks dashboard.ClockTicks, seconds bool, hour, minute, second int) {
	rad := min(r.W, r.H) * 0.5
	if rad <= 2 {
		return
	}
	cx := r.X + r.W*0.5
	cy := r.Y + r.H*0.5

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
		majorCol := whiteAlpha(0xb0)
		minorCol := whiteAlpha(0x50)
		for i := range marks {
			major := marks != 60 || (i%5) == 0
			ang := float64(i)*(2*math.Pi/float64(marks)) - math.Pi/2
			px := cx + float32(math.Cos(ang))*rad*0.84
			py := cy + float32(math.Sin(ang))*rad*0.84
			if major {
				p.Fill(ui.Rect{X: px - 2.5, Y: py - 2.5, W: 5, H: 5}, majorCol, 2.5)
			} else {
				p.Fill(ui.Rect{X: px - 1.25, Y: py - 1.25, W: 2.5, H: 2.5}, minorCol, 1.25)
			}
		}
	}

	// Hour hand (maskless GPU polyline).
	var hand [2][2]float32
	hand[0] = [2]float32{cx, cy}
	hAng := (float64(hour%12)+float64(minute)/60.0)/12.0*2*math.Pi - math.Pi/2
	hand[1] = [2]float32{cx + float32(math.Cos(hAng))*rad*0.50, cy + float32(math.Sin(hAng))*rad*0.50}
	p.StrokePolyline(hand[:], 5.0, colText)

	// Minute hand.
	mAng := float64(minute)/60.0*2*math.Pi - math.Pi/2
	hand[1] = [2]float32{cx + float32(math.Cos(mAng))*rad*0.72, cy + float32(math.Sin(mAng))*rad*0.72}
	p.StrokePolyline(hand[:], 3.5, colText)

	// Second hand.
	if seconds {
		sAng := float64(second)/60.0*2*math.Pi - math.Pi/2
		hand[1] = [2]float32{cx + float32(math.Cos(sAng))*rad*0.80, cy + float32(math.Sin(sAng))*rad*0.80}
		p.StrokePolyline(hand[:], 1.5, colWarn)
	}

	// Center hub (analytic circle).
	hubCol := colText
	if seconds {
		hubCol = colWarn
	}
	p.Fill(ui.Rect{X: cx - 4, Y: cy - 4, W: 8, H: 8}, hubCol, 4)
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
