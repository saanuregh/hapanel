package art

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func solidRGBA(side int, rgb [3]uint8) []byte {
	out := make([]byte, side*side*4)
	for i := 0; i < len(out); i += 4 {
		out[i] = rgb[0]
		out[i+1] = rgb[1]
		out[i+2] = rgb[2]
		out[i+3] = 255
	}
	return out
}

func alphaAt(s Shaped, x, y int) uint8 {
	return s.BGRA[(y*s.Width+x)*4+3]
}

func TestCropsToCentredSquareAndOutputsBGRA(t *testing.T) {
	var rgba []byte
	for range 2 {
		for x := range 4 {
			rgba = append(rgba, uint8(x*10), 40, 80, 255)
		}
	}
	shaped := ShapeRGBA(rgba, 4, 2)
	if shaped.Width != 2 || shaped.Height != 2 {
		t.Fatalf("size = %dx%d, want 2x2", shaped.Width, shaped.Height)
	}
	// BGRA byte order: [B, G, R, A]
	if shaped.BGRA[0] != 80 || shaped.BGRA[1] != 40 || shaped.BGRA[2] != 10 {
		t.Fatalf("pixel 0 BGRA = %v, want [80 40 10 _]", shaped.BGRA[:4])
	}
	if shaped.BGRA[4] != 80 || shaped.BGRA[5] != 40 || shaped.BGRA[6] != 20 {
		t.Fatalf("pixel 1 BGRA = %v, want [80 40 20 _]", shaped.BGRA[4:8])
	}
}

func TestFadesLeftAndKeepsRightOpaque(t *testing.T) {
	shaped := ShapeRGBA(solidRGBA(124, [3]uint8{200, 100, 50}), 124, 124)
	for y := range 124 {
		if a := alphaAt(shaped, 0, y); a > 3 {
			t.Fatalf("alpha(0, %d) = %d, want <= 3", y, a)
		}
	}
	r := 20
	for y := r; y < 124-r; y++ {
		for x := 75; x < 124; x++ {
			if a := alphaAt(shaped, x, y); a != 255 {
				t.Fatalf("alpha(%d, %d) = %d, want 255", x, y, a)
			}
		}
	}
}

func TestCutsRightCorners(t *testing.T) {
	shaped := ShapeRGBA(solidRGBA(124, [3]uint8{200, 100, 50}), 124, 124)
	if a := alphaAt(shaped, 123, 0); a != 0 {
		t.Fatalf("top-right corner alpha = %d, want 0", a)
	}
	if a := alphaAt(shaped, 123, 123); a != 0 {
		t.Fatalf("bottom-right corner alpha = %d, want 0", a)
	}
	if a := alphaAt(shaped, 123, 62); a != 255 {
		t.Fatalf("mid-right alpha = %d, want 255", a)
	}
}

func TestTintContrastAndPreservation(t *testing.T) {
	light := ShapeRGBA(solidRGBA(8, [3]uint8{255, 255, 255}), 8, 8)
	if c := contrast(textRGB, light.Tint); c < minContrast {
		t.Fatalf("contrast = %v, want >= %v (tint=%v)", c, minContrast, light.Tint)
	}
	dark := ShapeRGBA(solidRGBA(8, [3]uint8{0x20, 0x30, 0x40}), 8, 8)
	if dark.Tint != [3]uint8{0x20, 0x30, 0x40} {
		t.Fatalf("dark tint = %v, want [32 48 64]", dark.Tint)
	}
}

func TestLargeArtDownsampledToMaxSide(t *testing.T) {
	side := 800
	rgba := make([]byte, side*side*4)
	for y := range side {
		for x := range side {
			var v uint8
			if (x < 400) == (y < 400) {
				v = 200
			}
			off := (y*side + x) * 4
			rgba[off] = v
			rgba[off+1] = v
			rgba[off+2] = v
			rgba[off+3] = 255
		}
	}
	shaped := ShapeRGBA(rgba, side, side)
	if shaped.Width != maxSide || shaped.Height != maxSide {
		t.Fatalf("size = %dx%d, want %dx%d", shaped.Width, shaped.Height, maxSide, maxSide)
	}
	red := func(x, y int) uint8 { return shaped.BGRA[(y*shaped.Width+x)*4+2] }
	if red(80, 80) != 200 || red(240, 80) != 0 || red(240, 240) != 200 {
		t.Fatalf("checkerboard = (%d, %d, %d), want (200, 0, 200)", red(80, 80), red(240, 80), red(240, 240))
	}
	if shaped.Tint != [3]uint8{100, 100, 100} {
		t.Fatalf("tint = %v, want [100 100 100]", shaped.Tint)
	}
}

func TestWrongLengthAndDecodePNG(t *testing.T) {
	empty := ShapeRGBA(make([]byte, 7), 2, 2)
	if empty.Width != 0 || empty.Height != 0 || len(empty.BGRA) != 0 || empty.Tint != ([3]uint8{}) {
		t.Fatalf("expected empty Shaped, got %+v", empty)
	}

	img := image.NewNRGBA(image.Rect(0, 0, 10, 6))
	for y := range 6 {
		for x := range 10 {
			img.SetNRGBA(x, y, color.NRGBA{R: 0x20, G: 0x40, B: 0x60, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	shaped, ok := DecodeAndShape(buf.Bytes())
	if !ok || shaped.Width != 6 || shaped.Height != 6 {
		t.Fatalf("DecodeAndShape = (%dx%d, %v), want (6x6, true)", shaped.Width, shaped.Height, ok)
	}
	if shaped.Tint != [3]uint8{0x20, 0x40, 0x60} {
		t.Fatalf("decoded tint = %v, want [32 64 96]", shaped.Tint)
	}
	if _, ok := DecodeAndShape([]byte("not an image")); ok {
		t.Fatal("expected false for invalid image bytes")
	}
}
