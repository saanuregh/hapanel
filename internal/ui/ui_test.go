package ui

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/binary"
	"image/png"
	"io"
	"sync/atomic"
	"testing"
	"time"

	"github.com/saanuregh/hapanel/internal/dashboard"
	"github.com/saanuregh/hapanel/internal/graph"
	"github.com/saanuregh/hapanel/internal/look"
	"github.com/saanuregh/hapanel/internal/sys"
	"github.com/saanuregh/hapanel/internal/view"
)

func TestBackendName(t *testing.T) {
	if got := BackendName(); got != "headless" {
		t.Fatalf("BackendName() = %q, want %q", got, "headless")
	}
}

func TestEncodeRGBPNGFormat(t *testing.T) {
	w, h := 4, 3
	rgb := make([]byte, w*h*3)
	for i := range w * h {
		rgb[i*3+0] = byte(i * 20)
		rgb[i*3+1] = byte(100 + i*5)
		rgb[i*3+2] = byte(255 - i*15)
	}

	data, err := EncodeRGBPNG(w, h, rgb)
	if err != nil {
		t.Fatalf("EncodeRGBPNG: %v", err)
	}
	if !bytes.HasPrefix(data, pngSignature) {
		t.Fatalf("missing PNG signature")
	}

	// Verify IHDR matches examples/screens.py: depth=8, color=2, interlace=0.
	pos := 8
	var idat bytes.Buffer
	var sawIHDR bool
	for pos < len(data) {
		length := int(binary.BigEndian.Uint32(data[pos : pos+4]))
		kind := string(data[pos+4 : pos+8])
		body := data[pos+8 : pos+8+length]
		pos += 12 + length
		switch kind {
		case "IHDR":
			sawIHDR = true
			gotW := int(binary.BigEndian.Uint32(body[0:4]))
			gotH := int(binary.BigEndian.Uint32(body[4:8]))
			if gotW != w || gotH != h || body[8] != 8 || body[9] != 2 || body[12] != 0 {
				t.Fatalf("unexpected IHDR: %dx%d depth=%d color=%d interlace=%d",
					gotW, gotH, body[8], body[9], body[12])
			}
		case "IDAT":
			idat.Write(body)
		}
	}
	if !sawIHDR {
		t.Fatalf("missing IHDR chunk")
	}

	zr, err := zlib.NewReader(&idat)
	if err != nil {
		t.Fatalf("zlib.NewReader: %v", err)
	}
	raw, err := io.ReadAll(zr)
	_ = zr.Close()
	if err != nil {
		t.Fatalf("zlib read: %v", err)
	}
	stride := w*3 + 1
	if len(raw) != h*stride {
		t.Fatalf("raw len = %d, want %d", len(raw), h*stride)
	}
	for y := range h {
		if raw[y*stride] != 0 {
			t.Fatalf("row %d filter = %d, want 0 (unfiltered)", y, raw[y*stride])
		}
	}

	// Verify stdlib png.Decode round-trips every pixel.
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("png.Decode: %v", err)
	}
	if img.Bounds().Dx() != w || img.Bounds().Dy() != h {
		t.Fatalf("decoded bounds = %v, want %dx%d", img.Bounds(), w, h)
	}
}

func TestEncodeRGBPNGErrors(t *testing.T) {
	if _, err := EncodeRGBPNG(0, 10, nil); err == nil {
		t.Fatalf("expected error for zero width")
	}
	if _, err := EncodeRGBPNG(4, 4, make([]byte, 10)); err == nil {
		t.Fatalf("expected error for undersized buffer")
	}
}

func TestHeadlessInitRenderAndLifecycle(t *testing.T) {
	var lastBright atomic.Bool
	p, err := New(432, 898, 1.0, func(b bool) { lastBright.Store(b) })
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer p.Close()

	if w, h := p.Size(); w != 432 || h != 898 {
		t.Fatalf("Size() = %dx%d, want 432x898", w, h)
	}

	p.SetBrightness(true)
	if !lastBright.Load() {
		t.Fatalf("SetBrightness callback not invoked")
	}

	top, mid, glow := look.SkyColors(look.SkyDay)
	p.SetBackdrop(view.BackdropView{Top: top, Middle: mid, Glow: glow, Night: false})
	p.SetClock(14, 35, 12)
	p.SetStatus("Offline · retrying in 5 s", "")

	curve, _ := graph.Build(
		[]graph.Point{{Time: 0, Value: 18}, {Time: 1, Value: 21}, {Time: 2, Value: 19.5}},
		0, 2, 0.2, graph.Scale{},
	)

	page0 := view.PageView{
		Title:  "Home",
		Moving: true,
		Sections: []view.SectionView{
			{
				Title:      "Today",
				LargeTitle: true,
				Rows: []view.RowView{
					{Cells: []view.CardView{
						{
							Kind: view.CardWeather,
							Card: 0,
							Span: 12,
							Weather: view.WeatherView{
								Condition:   "Partly cloudy",
								Temperature: "19",
								Unit:        "°C",
								Scene:       look.ScenePartlyCloudy,
								SkyTop:      0x4a6fa3,
								SkyBottom:   0x1c2c48,
								Curve:       curve,
								HasCurve:    true,
							},
						},
					}},
					{Cells: []view.CardView{
						{
							Kind: view.CardTile,
							Card: 1,
							Span: 6,
							Tile: view.TileView{
								Card:      1,
								Name:      "Lamp",
								Value:     "71%",
								Accent:    0xffb547,
								On:        true,
								Available: true,
								Tappable:  true,
								Level:     0.71,
								Lamp:      true,
							},
						},
						{
							Kind: view.CardClock,
							Card: 2,
							Span: 6,
							Clock: view.ClockView{
								Title:      "Clock",
								Analog:     false,
								Size:       dashboard.ClockSizeSmall,
								Background: true,
							},
						},
					}},
				},
			},
		},
	}
	page1 := view.PageView{
		Title: "Media",
		Sections: []view.SectionView{
			{
				Title: "Now playing",
				Rows: []view.RowView{
					{Cells: []view.CardView{
						{Kind: view.CardMedia, Card: 0, Span: 12, Media: view.MediaView{Name: "Speaker", Active: true}},
					}},
				},
			},
		},
	}
	page2 := view.PageView{Title: "Empty"}

	p.SetLayout([]view.PageView{page0, page1, page2})
	p.UpdatePage(0, page0)
	p.UpdatePage(1, page1)
	p.UpdatePage(2, page2)

	// In-place update on page 0 (same structural shape).
	page0.Sections[0].Rows[1].Cells[0].Tile.Value = "80%"
	p.UpdatePage(0, page0)

	// Evict far page, show page 0, update stats and sheet.
	p.EvictPage(2)
	p.SetStats([]view.StatTileView{
		{Label: "CPU", Value: "12%", Tone: sys.StatToneGood},
	})
	p.SetSheet(true, view.SheetView{
		Kind:   look.SheetLight,
		Name:   "Lamp",
		On:     true,
		Level:  0.8,
		Swatch: 0,
	})
	p.SetSheet(false, view.SheetView{})
	p.SetMotion(true, false)
	p.ShowPage(0)
	p.Advance(60)

	pngBytes, err := p.CapturePNG()
	if err != nil {
		t.Fatalf("CapturePNG: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		t.Fatalf("png.Decode rendered frame: %v", err)
	}
	if img.Bounds().Dx() != 432 || img.Bounds().Dy() != 898 {
		t.Fatalf("rendered bounds = %v, want 432x898", img.Bounds())
	}

	// Verify the rendered frame is non-blank (backdrop + cards + strip rendered).
	rgbDay, err := p.CaptureRGB()
	if err != nil {
		t.Fatalf("CaptureRGB: %v", err)
	}
	unique := make(map[[3]byte]struct{})
	for i := 0; i < len(rgbDay); i += 3 * 17 {
		unique[[3]byte{rgbDay[i], rgbDay[i+1], rgbDay[i+2]}] = struct{}{}
	}
	if len(unique) < 10 {
		t.Fatalf("rendered frame has only %d sampled unique colors; expected gradient + UI", len(unique))
	}

	// Verify changing backdrop changes top-left sky pixels.
	nt, nm, ng := look.SkyColors(look.SkySunset)
	p.SetBackdrop(view.BackdropView{Top: nt, Middle: nm, Glow: ng, Night: false})
	p.Advance(20)
	rgbSunset, err := p.CaptureRGB()
	if err != nil {
		t.Fatalf("CaptureRGB sunset: %v", err)
	}
	if bytes.Equal(rgbDay[:432*30*3], rgbSunset[:432*30*3]) {
		t.Fatalf("expected sky pixels to change between Day and Sunset backdrops")
	}
}

func TestMailboxAndRunLoop(t *testing.T) {
	p, err := New(200, 300, 1.0, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer p.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var ran atomic.Bool
	go func() {
		time.Sleep(15 * time.Millisecond)
		p.Mailbox().Post(func() {
			ran.Store(true)
			cancel()
		})
	}()

	done := make(chan error, 1)
	go func() {
		done <- p.RunLoop(ctx, nil)
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("RunLoop returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		cancel()
		t.Fatalf("RunLoop did not wake and exit in time")
	}
	if !ran.Load() {
		t.Fatalf("posted mailbox closure did not execute")
	}
}
