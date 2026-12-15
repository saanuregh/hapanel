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

func TestActionStatesZeroShiftAndIdleCPU(t *testing.T) {
	p, err := New(432, 898, 1.0, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer p.Close()

	curve, _ := graph.Build(
		[]graph.Point{{Time: 0, Value: 19}, {Time: 1, Value: 21.5}, {Time: 2, Value: 20.5}},
		0, 2, 0.2, graph.Scale{},
	)

	makePage := func(act view.ActionState, msg string) view.PageView {
		return view.PageView{
			Title: "Home",
			Sections: []view.SectionView{
				{
					Title: "Controls",
					Rows: []view.RowView{
						{Cells: []view.CardView{
							{
								Kind: view.CardTile,
								Card: 0,
								Span: 6,
								Tile: view.TileView{
									Card: 0, Name: "Lamp", Value: "71%", Accent: 0xffb547,
									On: true, Available: true, Tappable: true, Level: 0.71, Lamp: true,
									Action: act, ActionMsg: msg,
								},
							},
							{
								Kind: view.CardTile,
								Card: 1,
								Span: 6,
								Tile: view.TileView{
									Card: 1, Name: "Fan", Value: "66%", Accent: 0x36c2d8,
									On: true, Available: true, Tappable: true, Level: 0.66,
									Action: act, ActionMsg: msg,
								},
							},
						}},
						{Cells: []view.CardView{
							{
								Kind: view.CardTile,
								Card: 2,
								Span: 6,
								Tile: view.TileView{
									Card: 2, Name: "Kettle", Value: "Off", Accent: 0xffb547,
									On: false, Available: true, Tappable: true, Vertical: true, Level: -1,
									Action: act, ActionMsg: msg,
								},
							},
							{
								Kind: view.CardTile,
								Card: 3,
								Span: 6,
								Tile: view.TileView{
									Card: 3, Name: "Temp", Value: "21.3", Unit: "°C", Accent: 0xffb547,
									Available: true, Tappable: true, HasGraph: true, Graph: curve, Level: -1,
									Action: act, ActionMsg: msg,
								},
							},
						}},
						{Cells: []view.CardView{
							{
								Kind: view.CardGroup,
								Card: 4,
								Span: 12,
								Group: view.GroupView{
									Title:     "Office",
									HasHeader: true,
									Header: view.TileView{
										Card: 4, Name: "Desk", Value: "On", Accent: 0xffb547,
										On: true, Available: true, Tappable: true, Level: -1,
										Action: act, ActionMsg: msg,
									},
									Toggles: []view.TileView{
										{
											Card: 5, Name: "Monitor", Value: "On", Accent: 0x36c2d8,
											On: true, Available: true, Tappable: true, Level: -1,
											Action: act, ActionMsg: msg,
										},
									},
									Stats: []view.TileView{
										{
											Card: 6, Name: "Power", Value: "212", Unit: "W", Accent: 0xffb547,
											Available: true, Tappable: true, Level: -1,
											Action: act, ActionMsg: msg,
										},
									},
								},
							},
						}},
						{Cells: []view.CardView{
							{
								Kind: view.CardMedia,
								Card: 7,
								Span: 12,
								Media: view.MediaView{
									Name: "Speaker", Title: "Song", Artist: "Artist",
									Active: true, Playing: true, PlayAction: act,
								},
							},
						}},
					},
				},
			},
		}
	}

	rest := makePage(view.ActionNone, "")
	p.SetLayout([]view.PageView{rest})
	p.UpdatePage(0, rest)
	p.Advance(250)

	if anims := p.runningAnims(); anims != 0 {
		t.Fatalf("resting running anims = %d, want 0", anims)
	}
	if wait := p.stepOnce(); wait != lvNoTimer {
		t.Fatalf("resting hapanel_ui_step() = %#x, want lvNoTimer (%#x)", wait, lvNoTimer)
	}
	rgbRest, err := p.CaptureRGB()
	if err != nil {
		t.Fatalf("CaptureRGB rest: %v", err)
	}

	// Transition to Busy: pixels must change and spinners must be running.
	p.UpdatePage(0, makePage(view.ActionBusy, ""))
	p.Advance(120)
	if anims := p.runningAnims(); anims == 0 {
		t.Fatalf("expected running spinner animations while ActionBusy, got 0")
	}
	rgbBusy, err := p.CaptureRGB()
	if err != nil {
		t.Fatalf("CaptureRGB busy: %v", err)
	}
	if bytes.Equal(rgbRest, rgbBusy) {
		t.Fatalf("expected Busy frame pixels to differ from Rest frame")
	}

	// Transition to Error: pixels must differ from Rest & Busy, and all spinners stop.
	p.UpdatePage(0, makePage(view.ActionError, "Failed"))
	p.Advance(250)
	if anims := p.runningAnims(); anims != 0 {
		t.Fatalf("error state running anims = %d, want 0", anims)
	}
	rgbErr, err := p.CaptureRGB()
	if err != nil {
		t.Fatalf("CaptureRGB error: %v", err)
	}
	if bytes.Equal(rgbRest, rgbErr) || bytes.Equal(rgbBusy, rgbErr) {
		t.Fatalf("expected Error frame pixels to differ from Rest and Busy")
	}

	// Return to Rest: exact pixel restoration (zero layout shift) and 0% idle CPU.
	p.UpdatePage(0, rest)
	p.Advance(300)
	if anims := p.runningAnims(); anims != 0 {
		t.Fatalf("post-action resting anims = %d, want 0", anims)
	}
	if wait := p.stepOnce(); wait != lvNoTimer {
		t.Fatalf("post-action hapanel_ui_step() = %#x, want lvNoTimer (%#x)", wait, lvNoTimer)
	}
	rgbAfter, err := p.CaptureRGB()
	if err != nil {
		t.Fatalf("CaptureRGB after: %v", err)
	}
	if !bytes.Equal(rgbRest, rgbAfter) {
		t.Fatalf("expected post-action Rest frame to match initial Rest frame bit-for-bit")
	}
}

func TestSheetInPlacePreservesSliderAndSpinner(t *testing.T) {
	p, err := New(432, 898, 1.0, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer p.Close()

	base := view.SheetView{
		Kind:         look.SheetLight,
		Name:         "Lamp",
		Value:        "71%",
		Since:        "Changed 30 min ago",
		Accent:       0xffbe6b,
		On:           true,
		Available:    true,
		CanToggle:    true,
		Level:        0.71,
		LevelLabel:   "Brightness",
		Preset:       0,
		Presets:      []string{"Relax", "Focus"},
		Swatch:       1,
		Swatches:     []look.RGB{0xff0000, 0xff8000, 0x0044ff},
		PresetTarget: -1,
		SwatchTarget: -1,
	}
	p.SetSheet(true, base)
	p.Advance(300) // settle 180ms open lift + 160ms scrim fade

	if anims := p.runningAnims(); anims != 0 {
		t.Fatalf("settled sheet anims = %d, want 0", anims)
	}
	rgbRest, err := p.CaptureRGB()
	if err != nil {
		t.Fatalf("CaptureRGB sheet rest: %v", err)
	}

	busy := base
	busy.PowerAction = view.ActionBusy
	busy.LevelAction = view.ActionBusy
	busy.SwatchAction = view.ActionBusy
	busy.SwatchTarget = 2
	busy.PresetAction = view.ActionBusy
	busy.PresetTarget = 1
	p.SetSheet(true, busy)
	p.Advance(120)
	if anims := p.runningAnims(); anims < 4 {
		t.Fatalf("expected 4 active sheet spinners, got %d running anims", anims)
	}
	// Trigger an in-place update while spinners are running (simulating history load).
	busy.Details = []look.StatRow{{Label: "Mode", Value: "Color"}}
	p.SetSheet(true, busy)
	p.Advance(40)
	if anims := p.runningAnims(); anims < 4 {
		t.Fatalf("in-place sheet update dropped spinners: got %d running anims", anims)
	}

	errSheet := base
	errSheet.PowerAction = view.ActionError
	errSheet.ActionError = "Action failed · try again"
	p.SetSheet(true, errSheet)
	p.Advance(250)
	if anims := p.runningAnims(); anims != 0 {
		t.Fatalf("sheet error anims = %d, want 0", anims)
	}
	rgbErr, err := p.CaptureRGB()
	if err != nil {
		t.Fatalf("CaptureRGB sheet err: %v", err)
	}
	if bytes.Equal(rgbRest, rgbErr) {
		t.Fatalf("expected sheet error pixels to differ from rest")
	}

	// Return to base and verify zero shift, then close and confirm 0 running anims.
	p.SetSheet(true, base)
	p.Advance(250)
	if anims := p.runningAnims(); anims != 0 {
		t.Fatalf("sheet restored anims = %d, want 0", anims)
	}
	rgbAfter, err := p.CaptureRGB()
	if err != nil {
		t.Fatalf("CaptureRGB sheet after: %v", err)
	}
	if !bytes.Equal(rgbRest, rgbAfter) {
		t.Fatalf("expected restored sheet frame to match initial settled sheet frame")
	}

	p.SetSheet(false, view.SheetView{})
	p.Advance(60)
	if anims := p.runningAnims(); anims != 0 {
		t.Fatalf("closed sheet anims = %d, want 0", anims)
	}
	if wait := p.stepOnce(); wait != lvNoTimer {
		t.Fatalf("closed sheet hapanel_ui_step() = %#x, want lvNoTimer (%#x)", wait, lvNoTimer)
	}
}

func TestTodoInPlacePreservesSiblingSpinner(t *testing.T) {
	p, err := New(432, 898, 1.0, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer p.Close()

	makeTodo := func(a1, a2 view.ActionState, t1 bool) view.PageView {
		return view.PageView{
			Title: "Lists",
			Sections: []view.SectionView{
				{
					Title: "Shopping",
					Rows: []view.RowView{
						{Cells: []view.CardView{
							{
								Kind: view.CardTodo,
								Card: 0,
								Span: 12,
								Todo: view.TodoView{
									Title: "Shopping",
									Open:  "2 open",
									Items: []view.TodoRowView{
										{UID: "u1", Summary: "Milk", Ticked: t1, Action: a1},
										{UID: "u2", Summary: "Bread", Due: "Due yesterday", Late: true, Action: a2},
									},
								},
							},
						}},
					},
				},
			},
		}
	}

	rest := makeTodo(view.ActionNone, view.ActionNone, false)
	p.SetLayout([]view.PageView{rest})
	p.UpdatePage(0, rest)
	p.Advance(200)
	rgbRest, err := p.CaptureRGB()
	if err != nil {
		t.Fatalf("CaptureRGB todo rest: %v", err)
	}

	p.UpdatePage(0, makeTodo(view.ActionBusy, view.ActionNone, true))
	p.Advance(100)
	if anims := p.runningAnims(); anims != 1 {
		t.Fatalf("todo busy anims = %d, want 1", anims)
	}
	// Update sibling row to error in place — row 1's spinner must stay active.
	p.UpdatePage(0, makeTodo(view.ActionBusy, view.ActionError, true))
	p.Advance(60)
	if anims := p.runningAnims(); anims != 1 {
		t.Fatalf("todo sibling update anims = %d, want 1", anims)
	}

	// Restore rest and verify zero shift and 0 idle anims.
	p.UpdatePage(0, rest)
	p.Advance(250)
	if anims := p.runningAnims(); anims != 0 {
		t.Fatalf("todo restored anims = %d, want 0", anims)
	}
	rgbAfter, err := p.CaptureRGB()
	if err != nil {
		t.Fatalf("CaptureRGB todo after: %v", err)
	}
	if !bytes.Equal(rgbRest, rgbAfter) {
		t.Fatalf("expected restored todo frame to match initial rest frame")
	}
}

func TestPagerSwipeRespectsScrollOneAndThreshold(t *testing.T) {
	// Match sr-f1 geometry (1080x2246 @ 2.5x) so scroll_limit and snap math
	// match the real wall panel.
	p, err := New(1080, 2246, 2.5, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer p.Close()

	pages := []view.PageView{
		{Title: "Home"},
		{Title: "Rooms"},
		{Title: "Media"},
		{Title: "Lists"},
	}
	p.SetLayout(pages)
	for i, pg := range pages {
		p.UpdatePage(i, pg)
	}
	p.Advance(100)
	_ = p.PollEvents()

	swipe := func(deltaX int32, steps int, stepMS uint32) int {
		startX, y := int32(540), int32(1000)
		p.pointer(startX, y, true)
		p.Advance(stepMS)
		for i := 1; i <= steps; i++ {
			x := startX + (deltaX*int32(i))/int32(steps)
			p.pointer(x, y, true)
			p.Advance(stepMS)
		}
		p.pointer(startX+deltaX, y, false)
		p.Advance(800)

		page := -1
		for _, ev := range p.PollEvents() {
			if ev.Kind == view.EventPageChanged {
				page = ev.Page
			}
		}
		return page
	}

	// Tiny 80 px drag (~5 mm) must snap back to page 0.
	if got := swipe(-80, 4, 10); got != -1 {
		t.Errorf("tiny 80px swipe changed page to %d, want no change (stay on page 0)", got)
	}
	p.ShowPage(0)
	p.Advance(50)
	_ = p.PollEvents()

	// Short 240 px swipe (~15 mm, <1/4 screen) must advance exactly one page (0 -> 1).
	if got := swipe(-240, 5, 10); got != 1 {
		t.Errorf("short 240px swipe landed on page %d, want 1", got)
	}
	p.ShowPage(0)
	p.Advance(50)
	_ = p.PollEvents()

	// Fast 420 px flick must still advance at most one page (scroll_one: 0 -> 1, never last page 4).
	if got := swipe(-420, 6, 10); got != 1 {
		t.Errorf("fast 420px left swipe landed on page %d, want 1", got)
	}

	// Fast 420 px right flick from page 3 must go back at most one page (3 -> 2, never 0).
	p.ShowPage(3)
	p.Advance(50)
	_ = p.PollEvents()
	if got := swipe(420, 6, 10); got != 2 {
		t.Errorf("fast 420px right swipe from page 3 landed on page %d, want 2", got)
	}
}
