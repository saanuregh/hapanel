// Package art decodes and shapes album art for the media card. Rounding and the
// left fade are baked into the pixels, stored in little-endian [B, G, R, A]
// order for LVGL LV_COLOR_FORMAT_ARGB8888.
package art

import (
	"bytes"
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"math"
)

// Shaped holds square album art ready for LVGL ARGB8888 rendering and a readable
// card tint derived from its average color.
type Shaped struct {
	Width  int
	Height int
	// BGRA stores straight-alpha pixels in little-endian [B, G, R, A] order
	// matching LVGL's LV_COLOR_FORMAT_ARGB8888.
	BGRA []byte
	// Tint is [R, G, B], darkened until card text (#f3f4f7) reaches 4.5:1 contrast.
	Tint [3]uint8
}

// textRGB is the card's text colour (#f3f4f7); the tint is darkened until this reads on it.
var textRGB = [3]uint8{0xf3, 0xf4, 0xf7}

const (
	minContrast = 4.5
	// maxSide is the largest side kept: the 124 px art box at 2.5x scale.
	maxSide = 320
)

// DecodeAndShape decodes JPEG or PNG image bytes and shapes them for the media card.
func DecodeAndShape(imgBytes []byte) (Shaped, bool) {
	img, _, err := image.Decode(bytes.NewReader(imgBytes))
	if err != nil {
		return Shaped{}, false
	}
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w <= 0 || h <= 0 {
		return Shaped{}, false
	}
	rgba := imageToStraightRGBA(img)
	shaped := ShapeRGBA(rgba, w, h)
	return shaped, shaped.Width > 0
}

func imageToStraightRGBA(img image.Image) []byte {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	rgba := make([]byte, w*h*4)
	if nrgba, ok := img.(*image.NRGBA); ok {
		for y := range h {
			srcOff := (b.Min.Y+y-nrgba.Rect.Min.Y)*nrgba.Stride + (b.Min.X-nrgba.Rect.Min.X)*4
			copy(rgba[y*w*4:(y+1)*w*4], nrgba.Pix[srcOff:srcOff+w*4])
		}
		return rgba
	}
	idx := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			rgba[idx] = c.R
			rgba[idx+1] = c.G
			rgba[idx+2] = c.B
			rgba[idx+3] = c.A
			idx += 4
		}
	}
	return rgba
}

// ShapeRGBA centre-crops straight RGBA8 pixels to a square no bigger than 320px,
// fades the left 60% linearly, anti-aliases the top-right and bottom-right corners,
// writes little-endian [B, G, R, A] output, and computes a WCAG >= 4.5:1 tint.
// Invalid dimensions or byte length return an empty Shaped.
func ShapeRGBA(rgba []byte, width, height int) Shaped {
	if width <= 0 || height <= 0 {
		return Shaped{}
	}
	// Overflow-safe length check: width * height * 4 == len(rgba).
	if len(rgba)%4 != 0 || (len(rgba)/4)/width != height || (len(rgba)/4)%width != 0 {
		return Shaped{}
	}
	sq, side := squareDownsample(rgba, width, height)
	fadeWidth := float32(0.6) * float32(side)
	radius := float32(side) * 20.0 / 124.0
	corner := int(math.Ceil(float64(radius)))

	out := make([]byte, side*side*4)
	var sums [3]uint64
	for y := range side {
		row := y * side * 4
		for x := range side {
			off := row + x*4
			r, g, b, a := sq[off], sq[off+1], sq[off+2], sq[off+3]
			sums[0] += uint64(r)
			sums[1] += uint64(g)
			sums[2] += uint64(b)

			factor := min((float32(x)+0.5)/fadeWidth, float32(1.0))
			if x+corner >= side && (y < corner || y+corner >= side) {
				centreX := float32(side) - radius
				var centreY float32
				if y < corner {
					centreY = radius
				} else {
					centreY = float32(side) - radius
				}
				dx := max(float32(x)+0.5-centreX, float32(0.0))
				var dy float32
				if y < corner {
					dy = max(centreY-(float32(y)+0.5), float32(0.0))
				} else {
					dy = max(float32(y)+0.5-centreY, float32(0.0))
				}
				dist := float32(math.Hypot(float64(dx), float64(dy)))
				edge := min(max(radius-dist+0.5, float32(0.0)), float32(1.0))
				factor *= edge
			}
			alpha := uint8(math.Round(float64(a) * float64(factor)))
			// LVGL LV_COLOR_FORMAT_ARGB8888 little-endian byte order: [B, G, R, A].
			out[off] = b
			out[off+1] = g
			out[off+2] = r
			out[off+3] = alpha
		}
	}
	count := uint64(side * side)
	avg := [3]uint8{
		uint8((sums[0] + count/2) / count),
		uint8((sums[1] + count/2) / count),
		uint8((sums[2] + count/2) / count),
	}
	return Shaped{
		Width:  side,
		Height: side,
		BGRA:   out,
		Tint:   readable(avg),
	}
}

func squareDownsample(rgba []byte, w, h int) ([]byte, int) {
	crop := min(w, h)
	left := (w - crop) / 2
	top := (h - crop) / 2
	side := min(crop, maxSide)
	out := make([]byte, side*side*4)
	span := func(i int) (int, int) {
		s0 := i * crop / side
		s1 := max((i+1)*crop/side, s0+1)
		return s0, s1
	}
	dst := 0
	for y := range side {
		y0, y1 := span(y)
		for x := range side {
			x0, x1 := span(x)
			var sums [4]uint32
			for sy := y0; sy < y1; sy++ {
				row := ((top+sy)*w + left) * 4
				for sx := x0; sx < x1; sx++ {
					off := row + sx*4
					sums[0] += uint32(rgba[off])
					sums[1] += uint32(rgba[off+1])
					sums[2] += uint32(rgba[off+2])
					sums[3] += uint32(rgba[off+3])
				}
			}
			count := uint32((y1 - y0) * (x1 - x0))
			out[dst] = uint8((sums[0] + count/2) / count)
			out[dst+1] = uint8((sums[1] + count/2) / count)
			out[dst+2] = uint8((sums[2] + count/2) / count)
			out[dst+3] = uint8((sums[3] + count/2) / count)
			dst += 4
		}
	}
	return out, side
}

// readable scales colour toward black in 10% steps until textRGB reaches minContrast on it.
func readable(colour [3]uint8) [3]uint8 {
	tint := colour
	scale := 1.0
	for contrast(textRGB, tint) < minContrast && tint != [3]uint8{0, 0, 0} {
		scale *= 0.9
		tint = [3]uint8{
			uint8(math.Round(float64(colour[0]) * scale)),
			uint8(math.Round(float64(colour[1]) * scale)),
			uint8(math.Round(float64(colour[2]) * scale)),
		}
	}
	return tint
}

func contrast(a, b [3]uint8) float64 {
	la, lb := luminance(a), luminance(b)
	return (max(la, lb) + 0.05) / (min(la, lb) + 0.05)
}

func luminance(c [3]uint8) float64 {
	lin := func(ch uint8) float64 {
		v := float64(ch) / 255.0
		if v <= 0.04045 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(c[0]) + 0.7152*lin(c[1]) + 0.0722*lin(c[2])
}
