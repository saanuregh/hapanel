package ui

import (
	"bytes"
	"log"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/saanuregh/hapanel/internal/art"
	"github.com/saanuregh/hapanel/internal/dashboard"
	"github.com/saanuregh/hapanel/internal/graph"
	"github.com/saanuregh/hapanel/internal/ha"
	"github.com/saanuregh/hapanel/internal/look"
	"github.com/saanuregh/hapanel/internal/sys"
	"github.com/saanuregh/hapanel/internal/view"
)

func TestStartupBeforeLayoutHidesStats(t *testing.T) {
	p, err := New(432, 898, 1.0, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer p.Close()

	// Matches boot sequence: NewController calls SetStatsEnabled(true) + SetStatus("Connecting…")
	// before HA delivers a layout. No Stats page or dots should render yet.
	p.SetStatsEnabled(true)
	p.SetAudioVolume(true, 40, false)
	p.SetStatus("Connecting…", "")
	p.Advance(60)

	if got := p.totalPages(); got != 0 {
		t.Fatalf("totalPages() before SetLayout = %d, want 0", got)
	}
	rgbBefore, err := p.CaptureRGB()
	if err != nil {
		t.Fatalf("CaptureRGB before layout: %v", err)
	}

	// Once SetLayout arrives (even empty), stats page becomes available.
	p.SetLayout(nil)
	p.Advance(60)
	if got := p.totalPages(); got != 1 {
		t.Fatalf("totalPages() after empty SetLayout = %d, want 1", got)
	}
	rgbAfter, err := p.CaptureRGB()
	if err != nil {
		t.Fatalf("CaptureRGB after layout: %v", err)
	}
	if bytes.Equal(rgbBefore, rgbAfter) {
		t.Fatalf("expected frame after SetLayout to differ from clean Connecting startup frame")
	}
}

func TestSheetScrimClickDoesNotLeakToCardBehind(t *testing.T) {
	p, err := New(432, 898, 1.0, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer p.Close()

	// Place a tappable tile near the top of page 0 (y ~ 50..130), directly behind
	// the dark scrim area when a compact switch sheet is open at the bottom.
	pg := view.PageView{
		Title: "Home",
		Sections: []view.SectionView{
			{
				Rows: []view.RowView{
					{Cells: []view.CardView{
						{
							Kind: view.CardTile,
							Card: 0,
							Span: 12,
							Tile: view.TileView{
								Card:      0,
								Name:      "Desk Lamp",
								Value:     "On",
								Accent:    0xffb547,
								On:        true,
								Available: true,
								Tappable:  true,
								Level:     -1,
							},
						},
					}},
				},
			},
		},
	}
	p.SetLayout([]view.PageView{pg})
	p.UpdatePage(0, pg)
	p.SetSheet(true, view.SheetView{
		Kind:         look.SheetSwitch,
		Name:         "Desk Lamp",
		Value:        "On",
		On:           true,
		Available:    true,
		CanToggle:    true,
		PresetTarget: -1,
		SwatchTarget: -1,
	})
	p.Advance(300)
	_ = p.PollEvents()

	// Tap the scrim at (200, 90) — directly over the Desk Lamp tile underneath.
	p.pointer(200, 90, true)
	p.Advance(20)
	// Sheet must still be open on press-down (closes on click release, matching LVGL).
	if !p.sheet.open {
		t.Fatalf("sheet closed on pointer down instead of click release")
	}
	p.pointer(200, 90, false)
	p.Advance(40)

	evs := p.PollEvents()
	var gotClose, gotTap bool
	for _, ev := range evs {
		switch ev.Kind {
		case view.EventSheetClosed:
			gotClose = true
		case view.EventTap:
			gotTap = true
		}
	}
	if !gotClose {
		t.Fatalf("tapping sheet scrim did not emit EventSheetClosed (events: %+v)", evs)
	}
	if gotTap {
		t.Fatalf("tapping sheet scrim leaked EventTap to tile underneath (events: %+v)", evs)
	}
}

func TestSheetInPlaceUpdatePreservesActiveSliderDrag(t *testing.T) {
	p, err := New(432, 898, 1.0, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer p.Close()

	base := view.SheetView{
		Kind:         look.SheetLight,
		Name:         "Lamp",
		Value:        "50%",
		Since:        "Changed 5 min ago",
		Accent:       0xffbe6b,
		On:           true,
		Available:    true,
		CanToggle:    true,
		Level:        0.50,
		LevelLabel:   "Brightness",
		PresetTarget: -1,
		SwatchTarget: -1,
	}
	p.SetSheet(true, base)
	p.Advance(300)
	_ = p.PollEvents()

	r, ok := p.ensureHeadless().Find("Brightness")
	if !ok {
		t.Fatalf("could not find Brightness label inside sheet slider")
	}
	sliderY := int32(r.Y + r.H/2)
	p.pointer(100, sliderY, true)
	p.Advance(20)
	if !p.sheet.sliderPressing {
		t.Fatalf("expected sheet slider to be actively pressing at y=%d", sliderY)
	}

	// Simulate an in-place HA update arriving mid-drag (e.g. "Since" tick or history load).
	updated := base
	updated.Since = "Changed 6 min ago"
	updated.Level = 0.20
	p.SetSheet(true, updated)
	p.Advance(20)

	if !p.sheet.sliderPressing {
		t.Fatalf("in-place SetSheet update killed active slider drag")
	}

	// Continue drag to ~80% and release.
	p.pointer(340, sliderY, true)
	p.Advance(20)
	p.pointer(340, sliderY, false)
	p.Advance(40)

	evs := p.PollEvents()
	var gotLevel bool
	var lvl float32
	for _, ev := range evs {
		if ev.Kind == view.EventSheetLevel {
			gotLevel = true
			lvl = ev.Level
		}
	}
	if !gotLevel || lvl < 0.70 || lvl > 0.90 {
		t.Fatalf("mid-drag sheet update broke EventSheetLevel: got=%v lvl=%.2f (events: %+v)", gotLevel, lvl, evs)
	}
}

func TestStatsRefreshPreservesActiveVolumeDrag(t *testing.T) {
	p, err := New(432, 898, 1.0, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer p.Close()

	p.SetLayout([]view.PageView{{Title: "Home"}})
	p.SetStats([]view.StatTileView{
		{Label: "CPU", Value: "12%", Tone: sys.StatToneGood},
		{Label: "RAM", Value: "44%", Tone: sys.StatTonePlain},
	})
	p.SetAudioVolume(true, 40, false)
	p.ShowPage(1) // Stats page
	p.Advance(100)
	_ = p.PollEvents()

	const sliderY = int32(256)
	p.pointer(120, sliderY, true)
	p.Advance(20)
	if !p.volSlider.dragging {
		t.Fatalf("expected volume slider to be dragging at y=%d", sliderY)
	}

	// Simulate a 5s host stats tick mid-drag.
	p.SetStats([]view.StatTileView{
		{Label: "CPU", Value: "19%", Tone: sys.StatToneGood},
		{Label: "RAM", Value: "45%", Tone: sys.StatTonePlain},
	})
	p.Advance(20)

	if !p.volSlider.dragging {
		t.Fatalf("SetStats mid-drag tore down volume slider")
	}

	p.pointer(340, sliderY, true)
	p.Advance(20)
	p.pointer(340, sliderY, false)
	p.Advance(40)

	evs := p.PollEvents()
	var gotSet bool
	var vol int
	for _, ev := range evs {
		if ev.Kind == view.EventVolumeSet {
			gotSet = true
			vol = ev.Index
		}
	}
	if !gotSet || vol < 75 || vol > 85 {
		t.Fatalf("SetStats mid-drag broke EventVolumeSet: got=%v vol=%d (events: %+v)", gotSet, vol, evs)
	}
}

func TestMediaProgressUpdatePreservesButtonClick(t *testing.T) {
	p, err := New(432, 898, 1.0, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer p.Close()

	makePage := func(pos float32) view.PageView {
		return view.PageView{
			Title: "Media",
			Sections: []view.SectionView{
				{
					Rows: []view.RowView{
						{Cells: []view.CardView{
							{
								Kind: view.CardMedia,
								Card: 0,
								Span: 12,
								Media: view.MediaView{
									Name:     "Speaker",
									Title:    "Track",
									Artist:   "Artist",
									Active:   true,
									Playing:  true,
									Position: pos,
								},
							},
						}},
					},
				},
			},
		}
	}
	p.SetLayout([]view.PageView{makePage(0.20)})
	p.UpdatePage(0, makePage(0.20))
	p.Advance(60)
	_ = p.PollEvents()

	// Media card starts at y = strip(36) + margin(12) = 48, height = 124;
	// transport row is at left = margin(12)+6 = 18, top = 48 + 124 - 16 - 44 = 112 (center y = 134);
	// play button is 2nd 48px button: x = 18 + 48 + 24 = 90.
	p.pointer(90, 134, true)
	p.Advance(20)

	// 1-second media progress tick arrives while finger is pressed on Play/Pause.
	p.UpdatePage(0, makePage(0.22))
	p.Advance(20)

	p.pointer(90, 134, false)
	p.Advance(40)

	evs := p.PollEvents()
	var gotPlay bool
	for _, ev := range evs {
		if ev.Kind == view.EventCardAction && ev.Name == "media" && ev.Value == "media_play_pause" {
			gotPlay = true
		}
	}
	if !gotPlay {
		t.Fatalf("media progress update mid-press swallowed play/pause click (events: %+v)", evs)
	}
}

func TestScheduleCtrlTickDrainsZeroTimeout(t *testing.T) {
	p, err := New(432, 898, 1.0, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer p.Close()

	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	ctrl := view.NewController(p, nil, view.WithClock(func() time.Time { return now }))
	p.ctrl = ctrl
	p.Advance(0) // initializes p.uiCtx in headless tester

	// Jump clock past the 1s clock deadline so ctrl.NextTimeout(now) returns 0.
	p.epoch = now.Add(2 * time.Second)
	p.virtualMS = 0
	now = p.epoch

	p.scheduleCtrlTick()
	if p.cancelCtrlTimer == nil {
		t.Fatalf("scheduleCtrlTick dropped timer chain when NextTimeout returned 0")
	}
}

func TestHiDPIPagerSwipeHasNoPathSpill(t *testing.T) {
	var logBuf bytes.Buffer
	prevOut := log.Writer()
	log.SetOutput(&logBuf)
	defer log.SetOutput(prevOut)

	p, err := New(1080, 2246, 2.5, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer p.Close()

	curve, ok := graph.Build([]graph.Point{
		{Time: 0, Value: 10},
		{Time: 1, Value: 14},
		{Time: 2, Value: 11},
		{Time: 3, Value: 16},
		{Time: 4, Value: 12},
	}, 0, 4, 0.1, graph.Scale{})
	if !ok {
		t.Fatalf("graph.Build failed")
	}

	page0 := view.PageView{
		Title: "Home",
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
								Temperature: "11.4",
								Unit:        "°C",
								Condition:   "Partly cloudy",
								Detail:      "Humidity 81%",
								HasCurve:    true,
								Curve:       curve,
								CurveLabels: []look.GraphLabel{{Text: "10°", X: 0, Y: 0.5}},
							},
						},
					}},
					{Cells: []view.CardView{
						{
							Kind: view.CardClock,
							Card: 1,
							Span: 6,
							Clock: view.ClockView{
								Analog:     true,
								Border:     true,
								Background: true,
								Ticks:      dashboard.ClockTicksQuarter,
								Size:       dashboard.ClockSizeMedium,
							},
						},
						{
							Kind: view.CardTile,
							Card: 2,
							Span: 6,
							Tile: view.TileView{
								Card:      2,
								Name:      "Living temp",
								Value:     "21.3",
								Unit:      "°C",
								Accent:    0xffa540,
								Available: true,
								HasGraph:  true,
								Graph:     curve,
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
				Rows: []view.RowView{
					{Cells: []view.CardView{
						{
							Kind: view.CardMedia,
							Card: 0,
							Span: 12,
							Media: view.MediaView{
								Active:   true,
								Playing:  true,
								Title:    "Track",
								Artist:   "Artist",
								Position: 0.4,
							},
						},
					}},
				},
			},
		},
	}

	p.SetLayout([]view.PageView{page0, page1})
	p.UpdatePage(0, page0)
	p.UpdatePage(1, page1)
	p.Advance(100)

	tr := p.ensureHeadless()
	tr.Frame()

	x := float32(360)
	tr.FingerDown(ui.Point{X: x, Y: 450})
	tr.Frame()
	for range 16 {
		x -= 13.7
		tr.FingerMove(ui.Point{X: x, Y: 450})
		tr.Frame()
	}
	tr.FingerUp(ui.Point{X: x, Y: 450})
	for range 30 {
		tr.Frame()
	}

	if strings.Contains(logBuf.String(), "drawing paths on the CPU") {
		t.Fatalf("HiDPI pager swipe triggered CPU pathSpill:\n%s", logBuf.String())
	}
	if p.currentPage != 1 {
		t.Fatalf("expected swipe to advance to page 1, got page %d", p.currentPage)
	}
}

func TestFastMultiPageSwipeBuildsIncomingPagesImmediately(t *testing.T) {
	p, err := New(1080, 2246, 2.5, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer p.Close()

	now := time.Date(2026, 4, 15, 19, 30, 0, 0, time.UTC)
	ctrl := view.NewController(p, nil, view.WithClock(func() time.Time { return now }))
	p.ctrl = ctrl

	layout := dashboard.Layout{
		Pages: []dashboard.Page{
			{Title: "Page 0", Sections: []dashboard.Section{{Cards: []dashboard.Card{{Kind: dashboard.CardTile, Tile: &dashboard.Tile{EntityID: "light.p0"}}}}}},
			{Title: "Page 1", Sections: []dashboard.Section{{Cards: []dashboard.Card{{Kind: dashboard.CardTile, Tile: &dashboard.Tile{EntityID: "light.p1"}}}}}},
			{Title: "Page 2", Sections: []dashboard.Section{{Cards: []dashboard.Card{{Kind: dashboard.CardTile, Tile: &dashboard.Tile{EntityID: "light.p2"}}}}}},
			{Title: "Page 3", Sections: []dashboard.Section{{Cards: []dashboard.Card{{Kind: dashboard.CardTile, Tile: &dashboard.Tile{EntityID: "light.p3"}}}}}},
		},
	}
	ctrl.Apply(ha.Update{Kind: ha.UpdateLayout, Layout: &layout})
	p.Advance(60)

	// Controller initially builds only neighbors [0, 1].
	if !p.pages[0].built || !p.pages[1].built || p.pages[2].built || p.pages[3].built {
		t.Fatalf("unexpected initial built flags: %v %v %v %v",
			p.pages[0].built, p.pages[1].built, p.pages[2].built, p.pages[3].built)
	}

	// Rapid swipe 1 (0 -> 1) with only 40ms settle (well before 400ms spring ends):
	// page 1 must commit immediately on lift so page 2 is already built before swipe 2.
	p.swipe(800, 1000, 300, 1000, 50*time.Millisecond)
	p.Advance(40)
	if p.currentPage != 1 {
		t.Fatalf("after fast swipe 1: currentPage = %d, want 1", p.currentPage)
	}
	if !p.pages[2].built {
		t.Fatalf("after fast swipe 1: page 2 not built yet (would appear blank on fast follow-up swipe)")
	}

	// Rapid swipe 2 (1 -> 2) mid-glide (~160ms into the 400ms spring, before settling):
	// page 3 must be built immediately, and page 0 stays built.
	p.Advance(120)
	p.swipe(800, 1000, 300, 1000, 50*time.Millisecond)
	p.Advance(40)
	if p.currentPage != 2 {
		t.Fatalf("after fast swipe 2: currentPage = %d, want 2", p.currentPage)
	}
	if !p.pages[3].built {
		t.Fatalf("after fast swipe 2: page 3 not built yet (would appear blank on fast follow-up swipe)")
	}
	if !p.pages[0].built {
		t.Fatalf("after fast swipe 2: page 0 was blanked by eviction")
	}
}

func TestStatsPreSampledWhenAdjacentToStats(t *testing.T) {
	p, err := New(1080, 2246, 2.5, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer p.Close()

	now := time.Date(2026, 4, 15, 19, 30, 0, 0, time.UTC)
	ctrl := view.NewController(p, nil,
		view.WithClock(func() time.Time { return now }),
		view.WithStats(true, "", ""),
	)
	p.ctrl = ctrl

	layout := dashboard.Layout{
		Pages: []dashboard.Page{
			{Title: "Page 0", Sections: []dashboard.Section{{Cards: []dashboard.Card{{Kind: dashboard.CardTile, Tile: &dashboard.Tile{EntityID: "light.p0"}}}}}},
			{Title: "Page 1", Sections: []dashboard.Section{{Cards: []dashboard.Card{{Kind: dashboard.CardTile, Tile: &dashboard.Tile{EntityID: "light.p1"}}}}}},
		},
	}
	ctrl.Apply(ha.Update{Kind: ha.UpdateLayout, Layout: &layout})
	p.Advance(60)

	if len(p.statsTiles) != 0 {
		t.Fatalf("expected statsTiles empty while on page 0 (not adjacent to stats), got %d", len(p.statsTiles))
	}

	// Swipe to Page 1 (adjacent to Stats): stats tiles must be pre-sampled
	// immediately so dragging into Stats never flashes an empty tile grid.
	p.swipe(800, 1000, 300, 1000, 50*time.Millisecond)
	p.Advance(40)
	if p.currentPage != 1 {
		t.Fatalf("currentPage = %d, want 1", p.currentPage)
	}
	if len(p.statsTiles) == 0 {
		t.Fatalf("expected statsTiles to be pre-sampled when reaching page adjacent to Stats")
	}
	if ctrl.StatsShown() {
		t.Fatalf("stats polling should remain off until Stats page is active")
	}
}

func TestSheetSliderHoldsReleasedLevelUntilConfirmationOrError(t *testing.T) {
	p, err := New(432, 898, 1.0, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer p.Close()

	base := view.SheetView{
		Kind:         look.SheetLight,
		Name:         "Lamp",
		Value:        "50%",
		Since:        "Changed 5 min ago",
		Accent:       0xffbe6b,
		On:           true,
		Available:    true,
		CanToggle:    true,
		Level:        0.50,
		LevelLabel:   "Brightness",
		PresetTarget: -1,
		SwatchTarget: -1,
	}
	p.SetSheet(true, base)
	p.Advance(300)
	_ = p.PollEvents()

	r, ok := p.ensureHeadless().Find("Brightness")
	if !ok {
		t.Fatalf("could not find Brightness label inside sheet slider")
	}
	sliderY := int32(r.Y + r.H/2)

	// Drag to ~80% and release.
	p.pointer(100, sliderY, true)
	p.Advance(20)
	p.pointer(340, sliderY, true)
	p.Advance(20)
	p.pointer(340, sliderY, false)
	p.Advance(20)

	if !p.sheet.sliderPending {
		t.Fatalf("expected sliderPending=true after release until HA confirms")
	}

	// Simulate busy round-trip with stale Level=0.50: must keep holding released value.
	busy := base
	busy.LevelAction = view.ActionBusy
	p.SetSheet(true, busy)
	p.Advance(20)
	if !p.sheet.sliderPending {
		t.Fatalf("busy refresh with stale level cleared sliderPending (would snap back to 50%%)")
	}
	if _, foundStale := p.ensureHeadless().Find("50%"); foundStale {
		t.Fatalf("big readout snapped back to stale 50%% while waiting for HA confirmation")
	}

	// HA confirms new level: sliderPending must clear.
	confirmed := base
	confirmed.Level = 0.80
	confirmed.Value = "80%"
	p.SetSheet(true, confirmed)
	p.Advance(20)
	if p.sheet.sliderPending {
		t.Fatalf("confirmed level update did not clear sliderPending")
	}

	// Drag again and simulate error rollback: sliderPending must clear immediately.
	p.pointer(100, sliderY, true)
	p.Advance(20)
	p.pointer(100, sliderY, false)
	p.Advance(20)
	if !p.sheet.sliderPending {
		t.Fatalf("expected sliderPending=true after second release")
	}
	errored := confirmed
	errored.LevelAction = view.ActionError
	p.SetSheet(true, errored)
	p.Advance(20)
	if p.sheet.sliderPending {
		t.Fatalf("error rollback did not clear sliderPending")
	}
}

func TestVolumeHUDReEntryDuringExitDoesNotJumpY(t *testing.T) {
	p, err := New(432, 898, 1.0, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer p.Close()

	p.SetVolumeHUD(true, 50, false)
	p.Advance(220) // settle enter animation at y=0, opa=1
	if p.volHUD.yAnim == nil || p.volHUD.yAnim.Peek() != 0 {
		t.Fatalf("expected settled HUD yAnim=0, got %v", p.volHUD.yAnim)
	}

	// Start exit fade and interrupt partway through with a new volume step.
	p.SetVolumeHUD(false, 50, false)
	p.Advance(60)
	p.SetVolumeHUD(true, 60, false)
	if p.volHUD.fadingOut {
		t.Fatalf("expected fadingOut=false after HUD re-entry")
	}
	if y := p.volHUD.yAnim.Peek(); y < -0.5 {
		t.Fatalf("re-entering HUD during exit fade jumped y to %.2f, want smooth stay at 0", y)
	}
}

func TestCloseSheetFromUIResetsEntityKeyAndScrollSynchronously(t *testing.T) {
	p, err := New(432, 898, 1.0, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer p.Close()

	s := view.SheetView{
		Kind:         look.SheetSwitch,
		Name:         "Kettle",
		Value:        "On",
		On:           true,
		Available:    true,
		CanToggle:    true,
		PresetTarget: -1,
		SwatchTarget: -1,
	}
	p.SetSheet(true, s)
	p.Advance(60)
	p.sheet.sliderPending = true

	// Close directly from UI without Controller round-trip.
	p.closeSheetFromUI()
	if p.sheet.open || p.sheet.entityKey != "" || p.sheet.sliderPending {
		t.Fatalf("closeSheetFromUI left stale state: open=%v key=%q pending=%v",
			p.sheet.open, p.sheet.entityKey, p.sheet.sliderPending)
	}
	if structureChanged, _ := p.updateSheetState(true, s); !structureChanged {
		t.Fatalf("reopening same sheet after closeSheetFromUI should report structureChanged=true")
	}
}

func TestVolumeHUDHideBeforeMountUnmountsCleanly(t *testing.T) {
	p, err := New(432, 898, 1.0, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer p.Close()

	// Show and hide before the first frame mounts opaAnim.
	p.SetVolumeHUD(true, 50, false)
	p.SetVolumeHUD(false, 50, false)
	if p.volHUD.shown || p.volHUD.fadingOut {
		t.Fatalf("expected immediate unmount before mount, got shown=%v fadingOut=%v",
			p.volHUD.shown, p.volHUD.fadingOut)
	}
	p.Advance(200)
	if p.volHUD.shown || p.volHUD.fadingOut {
		t.Fatalf("HUD remained mounted after advance: shown=%v fadingOut=%v",
			p.volHUD.shown, p.volHUD.fadingOut)
	}
}

func TestSetSheetSkipsRebuildWhenDataUnchanged(t *testing.T) {
	p, err := New(432, 898, 1.0, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer p.Close()

	s := view.SheetView{
		Kind:         look.SheetLight,
		Name:         "Lamp",
		Value:        "50%",
		Since:        "Changed 5 min ago",
		Accent:       0xffbe6b,
		On:           true,
		Available:    true,
		CanToggle:    true,
		Level:        0.50,
		LevelLabel:   "Brightness",
		PresetTarget: -1,
		SwatchTarget: -1,
	}
	p.SetSheet(true, s)
	p.Advance(200)

	verBefore := p.sheetVer.Peek()
	openBefore := p.sheetOpenVer.Peek()

	// Identical 60s refreshAll() push must not bump sheetVer or sheetOpenVer.
	p.SetSheet(true, s)
	if p.sheetVer.Peek() != verBefore || p.sheetOpenVer.Peek() != openBefore {
		t.Fatalf("identical SetSheet bumped signals: ver %d->%d open %d->%d",
			verBefore, p.sheetVer.Peek(), openBefore, p.sheetOpenVer.Peek())
	}

	// Real change must bump sheetVer without bumping sheetOpenVer.
	s.Value = "60%"
	s.Level = 0.60
	p.SetSheet(true, s)
	if p.sheetVer.Peek() != verBefore+1 || p.sheetOpenVer.Peek() != openBefore {
		t.Fatalf("updated SetSheet signals: ver %d->%d open %d->%d",
			verBefore, p.sheetVer.Peek(), openBefore, p.sheetOpenVer.Peek())
	}
}

func TestSetClockOnlyBumpsMinuteSignalOnMinuteChange(t *testing.T) {
	p, err := New(432, 898, 1.0, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer p.Close()

	p.SetClock(10, 30, 1)
	minV := p.clockMinVer.Peek()
	secV := p.clockVer.Peek()

	// Same minute, next second: only clockVer bumps.
	p.SetClock(10, 30, 2)
	if p.clockMinVer.Peek() != minV {
		t.Fatalf("clockMinVer bumped on second-only tick: %d -> %d", minV, p.clockMinVer.Peek())
	}
	if p.clockVer.Peek() != secV+1 {
		t.Fatalf("clockVer did not bump on second tick: %d -> %d", secV, p.clockVer.Peek())
	}

	// Next minute: both bump.
	p.SetClock(10, 31, 0)
	if p.clockMinVer.Peek() != minV+1 || p.clockVer.Peek() != secV+2 {
		t.Fatalf("minute tick did not bump both signals: min %d->%d sec %d->%d",
			minV, p.clockMinVer.Peek(), secV, p.clockVer.Peek())
	}
}

func TestUpdatePageMediaPositionFastPathAvoidsFullRebuild(t *testing.T) {
	p, err := New(432, 898, 1.0, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer p.Close()

	artBuf := make([]byte, 124*124*4)
	makePage := func(pos float32) view.PageView {
		return view.PageView{
			Title: "Media",
			Sections: []view.SectionView{{
				Rows: []view.RowView{{
					Cells: []view.CardView{{
						Kind: view.CardMedia,
						Span: 12,
						Card: 0,
						Media: view.MediaView{
							Active:   true,
							Playing:  true,
							Title:    "Track",
							Artist:   "Artist",
							HasArt:   true,
							ArtGen:   42,
							Art:      art.Shaped{Width: 124, Height: 124, BGRA: artBuf},
							Position: pos,
						},
					}},
				}},
			}},
		}
	}

	p.SetLayout([]view.PageView{makePage(0.25)})
	p.Advance(40)

	cs := p.pages[0].cards[0]
	ver0 := cs.ver.Peek()
	pos0 := cs.mediaPosVer.Peek()

	// Position-only 1s tick must use the mediaPosVer fast path, never rebuilding the card.
	p.UpdatePage(0, makePage(0.26))
	if cs.ver.Peek() != ver0 {
		t.Fatalf("position-only media tick bumped full card ver: %d -> %d", ver0, cs.ver.Peek())
	}
	if cs.mediaPosVer.Peek() != pos0+1 {
		t.Fatalf("position-only media tick did not bump mediaPosVer: %d -> %d", pos0, cs.mediaPosVer.Peek())
	}
}
