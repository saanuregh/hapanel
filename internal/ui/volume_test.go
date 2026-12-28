package ui

import (
	"bytes"
	"testing"
	"time"

	"github.com/saanuregh/hapanel/internal/look"
	"github.com/saanuregh/hapanel/internal/sys"
	"github.com/saanuregh/hapanel/internal/view"
)

func TestStatsVolumeSliderNoPagerSwipeAndMute(t *testing.T) {
	p, err := New(432, 898, 1.0, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer p.Close()

	pages := []view.PageView{
		{Title: "Home"},
		{Title: "Rooms"},
	}
	tiles := []view.StatTileView{
		{Label: "CPU", Value: "12%", Tone: sys.StatToneGood},
		{Label: "RAM", Value: "44%", Tone: sys.StatTonePlain},
	}

	p.SetLayout(pages)
	for i, pg := range pages {
		p.UpdatePage(i, pg)
	}
	p.SetStats(tiles)
	p.SetAudioVolume(true, 40, false)
	p.ShowPage(len(pages)) // Stats page
	p.Advance(100)
	_ = p.PollEvents()

	// Stats page layout at 432x898 @ 1.0x:
	// strip=36, pad_top=4, hdr=34, gap=8, grid(1 row)=88, gap=8,
	// sound_section pad_top=12, sound_hdr=26, gap=8 => slider_box y=224..288 (center y=256), x=12..420 (w=408).
	const sliderY = int32(256)

	drag := func(fromX, toX int32, steps int) []view.Event {
		p.pointer(fromX, sliderY, true)
		p.Advance(15)
		for i := 1; i <= steps; i++ {
			x := fromX + ((toX - fromX) * int32(i) / int32(steps))
			p.pointer(x, sliderY, true)
			p.Advance(15)
		}
		p.pointer(toX, sliderY, false)
		p.Advance(500)
		return p.PollEvents()
	}

	// Horizontal drag right-to-left must NOT swipe pager off Stats and must emit EventVolumeSet (~31%).
	evs := drag(340, 140, 8)
	var gotSet bool
	var gotVol int
	for _, ev := range evs {
		if ev.Kind == view.EventPageChanged {
			t.Fatalf("right-to-left slider drag swiped pager to page %d", ev.Page)
		}
		if ev.Kind == view.EventVolumeSet {
			gotSet = true
			gotVol = ev.Index
		}
	}
	if !gotSet {
		t.Fatalf("right-to-left slider drag did not emit EventVolumeSet (events: %+v)", evs)
	}
	if gotVol < 27 || gotVol > 35 {
		t.Fatalf("right-to-left slider drag volume = %d, want ~31", gotVol)
	}

	// Horizontal drag left-to-right must NOT swipe pager and must emit EventVolumeSet (~85%).
	evs = drag(120, 360, 8)
	gotSet = false
	for _, ev := range evs {
		if ev.Kind == view.EventPageChanged {
			t.Fatalf("left-to-right slider drag swiped pager to page %d", ev.Page)
		}
		if ev.Kind == view.EventVolumeSet {
			gotSet = true
			gotVol = ev.Index
		}
	}
	if !gotSet {
		t.Fatalf("left-to-right slider drag did not emit EventVolumeSet (events: %+v)", evs)
	}
	if gotVol < 81 || gotVol > 89 {
		t.Fatalf("left-to-right slider drag volume = %d, want ~85", gotVol)
	}

	// Tapping inside the left 56 px icon zone (x=12..68) without dragging emits EventVolumeToggleMute.
	p.pointer(36, sliderY, true)
	p.Advance(20)
	p.pointer(36, sliderY, false)
	p.Advance(40)
	evs = p.PollEvents()
	var gotMute bool
	for _, ev := range evs {
		if ev.Kind == view.EventVolumeSet {
			t.Fatalf("icon tap unexpectedly emitted EventVolumeSet(%d)", ev.Index)
		}
		if ev.Kind == view.EventPageChanged {
			t.Fatalf("icon tap unexpectedly swiped pager to page %d", ev.Page)
		}
		if ev.Kind == view.EventVolumeToggleMute {
			gotMute = true
		}
	}
	if !gotMute {
		t.Fatalf("icon tap did not emit EventVolumeToggleMute (events: %+v)", evs)
	}

	// Starting in the icon zone and dragging past 8 px promotes to a smooth drag (EventVolumeSet, no mute toggle).
	evs = drag(36, 216, 6)
	gotSet = false
	for _, ev := range evs {
		if ev.Kind == view.EventVolumeToggleMute {
			t.Fatalf("drag starting in icon zone unexpectedly emitted EventVolumeToggleMute")
		}
		if ev.Kind == view.EventPageChanged {
			t.Fatalf("drag starting in icon zone unexpectedly swiped pager to page %d", ev.Page)
		}
		if ev.Kind == view.EventVolumeSet {
			gotSet = true
			gotVol = ev.Index
		}
	}
	if !gotSet || gotVol < 46 || gotVol > 54 {
		t.Fatalf("promoted drag from icon zone: gotSet=%v vol=%d, want ~50", gotSet, gotVol)
	}

	// Live SetAudioVolume updates while dragging must not overwrite the dragged visual until release.
	p.pointer(338, sliderY, true) // ~80%
	p.Advance(20)
	rgbDragBefore, err := p.CaptureRGB()
	if err != nil {
		t.Fatalf("CaptureRGB while dragging: %v", err)
	}
	p.SetAudioVolume(true, 15, false)
	p.Advance(20)
	rgbDragAfter, err := p.CaptureRGB()
	if err != nil {
		t.Fatalf("CaptureRGB after SetAudioVolume while dragging: %v", err)
	}
	sliderBandStart := 224 * 432 * 3
	sliderBandEnd := 288 * 432 * 3
	if !bytes.Equal(rgbDragBefore[sliderBandStart:sliderBandEnd], rgbDragAfter[sliderBandStart:sliderBandEnd]) {
		t.Fatalf("SetAudioVolume overwrote slider fill while user was actively dragging")
	}
	p.pointer(338, sliderY, false)
	p.Advance(40)
	_ = p.PollEvents()

	// Touch swipe across the volume slider must NOT swipe the pager off Stats.
	p.swipe(340, sliderY, 120, sliderY, 80*time.Millisecond)
	p.Advance(400)
	evs = p.PollEvents()
	gotSet = false
	for _, ev := range evs {
		if ev.Kind == view.EventPageChanged {
			t.Fatalf("touch swipe on slider swiped pager to page %d", ev.Page)
		}
		if ev.Kind == view.EventVolumeSet {
			gotSet = true
		}
	}
	if !gotSet {
		t.Fatalf("touch swipe on slider did not emit EventVolumeSet (events: %+v)", evs)
	}

	// Layout reload must preserve cached audio state on the recreated Stats page.
	p.SetAudioVolume(true, 65, true)
	p.Advance(40)
	rgbBeforeReload, err := p.CaptureRGB()
	if err != nil {
		t.Fatalf("CaptureRGB before reload: %v", err)
	}
	p.SetLayout(pages)
	for i, pg := range pages {
		p.UpdatePage(i, pg)
	}
	p.SetStats(tiles)
	p.ShowPage(len(pages))
	p.Advance(100)
	rgbAfterReload, err := p.CaptureRGB()
	if err != nil {
		t.Fatalf("CaptureRGB after reload: %v", err)
	}
	if !bytes.Equal(rgbBeforeReload[sliderBandStart:sliderBandEnd], rgbAfterReload[sliderBandStart:sliderBandEnd]) {
		t.Fatalf("layout reload did not preserve cached audio volume/night-muted state on Stats page")
	}
}

func TestVolumeHUDLayerOrderAndIdleCPU(t *testing.T) {
	p, err := New(432, 898, 1.0, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer p.Close()

	p.SetLayout([]view.PageView{{Title: "Home"}})
	p.UpdatePage(0, view.PageView{Title: "Home"})

	sheet := view.SheetView{
		Kind:         look.SheetLight,
		Name:         "Lamp",
		Value:        "71%",
		Accent:       0xffbe6b,
		On:           true,
		Available:    true,
		CanToggle:    true,
		Level:        0.71,
		LevelLabel:   "Brightness",
		PresetTarget: -1,
		SwatchTarget: -1,
	}
	p.SetSheet(true, sheet)
	p.Advance(300) // settle sheet open animation

	if anims := p.runningAnims(); anims != 0 {
		t.Fatalf("settled sheet anims = %d, want 0", anims)
	}
	if wait := p.stepOnce(); wait != lvNoTimer {
		t.Fatalf("settled sheet stepOnce = %#x, want lvNoTimer (%#x)", wait, lvNoTimer)
	}

	rgbSheetOnly, err := p.CaptureRGB()
	if err != nil {
		t.Fatalf("CaptureRGB sheet only: %v", err)
	}

	// Headless volume key helper emits EventVolumeStep (+1 / -1).
	_ = p.PollEvents()
	p.volumeKey(1)
	p.volumeKey(-1)
	evs := p.PollEvents()
	if len(evs) != 2 || evs[0].Kind != view.EventVolumeStep || evs[0].Index != 1 ||
		evs[1].Kind != view.EventVolumeStep || evs[1].Index != -1 {
		t.Fatalf("volumeKey events = %+v, want [+1, -1] EventVolumeStep", evs)
	}

	// Show HUD on lv_layer_top(): animates in over 140ms and renders above the open sheet.
	p.SetVolumeHUD(true, 60, false)
	p.Advance(40)
	if anims := p.runningAnims(); anims == 0 {
		t.Fatalf("expected active enter animation on volume HUD, got 0")
	}
	p.Advance(200)
	if anims := p.runningAnims(); anims != 0 {
		t.Fatalf("settled volume HUD anims = %d, want 0", anims)
	}

	rgbHUD, err := p.CaptureRGB()
	if err != nil {
		t.Fatalf("CaptureRGB with HUD: %v", err)
	}
	hudBandStart := 40 * 432 * 3
	hudBandEnd := 92 * 432 * 3
	if bytes.Equal(rgbSheetOnly[hudBandStart:hudBandEnd], rgbHUD[hudBandStart:hudBandEnd]) {
		t.Fatalf("expected volume HUD pixels in y=40..92 to render above open sheet")
	}

	// Refreshing the open sheet (which calls lv_obj_move_foreground) must NOT bury the HUD.
	p.SetSheet(true, sheet)
	p.Advance(40)
	rgbAfterSheetRefresh, err := p.CaptureRGB()
	if err != nil {
		t.Fatalf("CaptureRGB after sheet refresh: %v", err)
	}
	if !bytes.Equal(rgbHUD[hudBandStart:hudBandEnd], rgbAfterSheetRefresh[hudBandStart:hudBandEnd]) {
		t.Fatalf("SetSheet refresh buried or altered the volume HUD on lv_layer_top()")
	}

	// Showing offline status_pill shifts the HUD down to y = strip_h + 42 (78..122).
	p.SetStatus("Offline · retrying", "")
	p.Advance(40)
	rgbShifted, err := p.CaptureRGB()
	if err != nil {
		t.Fatalf("CaptureRGB shifted HUD: %v", err)
	}
	shiftedBandStart := 78 * 432 * 3
	shiftedBandEnd := 124 * 432 * 3
	if bytes.Equal(rgbHUD[shiftedBandStart:shiftedBandEnd], rgbShifted[shiftedBandStart:shiftedBandEnd]) {
		t.Fatalf("expected status pill to shift volume HUD down into y=78..124")
	}
	p.SetStatus("", "")
	p.Advance(40)

	// Night-muted HUD updates appearance distinctly.
	p.SetVolumeHUD(true, 60, true)
	p.Advance(40)
	rgbNightHUD, err := p.CaptureRGB()
	if err != nil {
		t.Fatalf("CaptureRGB night HUD: %v", err)
	}
	if bytes.Equal(rgbHUD[hudBandStart:hudBandEnd], rgbNightHUD[hudBandStart:hudBandEnd]) {
		t.Fatalf("expected night-muted HUD pixels to differ from day HUD")
	}

	// Hiding the HUD fades out over 150ms, returns to 0 running anims / lvNoTimer, and restores sheet pixels.
	p.SetVolumeHUD(false, 60, true)
	p.Advance(40)
	if anims := p.runningAnims(); anims == 0 {
		t.Fatalf("expected active fade-out animation on volume HUD, got 0")
	}
	p.Advance(250)
	if anims := p.runningAnims(); anims != 0 {
		t.Fatalf("hidden volume HUD anims = %d, want 0", anims)
	}
	if wait := p.stepOnce(); wait != lvNoTimer {
		t.Fatalf("hidden volume HUD stepOnce = %#x, want lvNoTimer (%#x)", wait, lvNoTimer)
	}
	rgbAfterHide, err := p.CaptureRGB()
	if err != nil {
		t.Fatalf("CaptureRGB after HUD hide: %v", err)
	}
	if !bytes.Equal(rgbSheetOnly, rgbAfterHide) {
		t.Fatalf("expected frame after hiding HUD to match initial sheet-only frame bit-for-bit")
	}
}
