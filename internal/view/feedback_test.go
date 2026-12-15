package view

import (
	"slices"
	"testing"
	"time"

	"github.com/saanuregh/hapanel/internal/dashboard"
	"github.com/saanuregh/hapanel/internal/feedback"
	"github.com/saanuregh/hapanel/internal/ha"
	"github.com/saanuregh/hapanel/internal/look"
)

type fakeFeedback struct {
	cues    []feedback.Cue
	nights  []bool
	volumes []uint8
}

func (f *fakeFeedback) Play(c feedback.Cue)    { f.cues = append(f.cues, c) }
func (f *fakeFeedback) SetNight(n bool)        { f.nights = append(f.nights, n) }
func (f *fakeFeedback) SetVolume(volume uint8) { f.volumes = append(f.volumes, volume) }

func (f *fakeFeedback) takeVolumes() []uint8 {
	out := f.volumes
	f.volumes = nil
	return out
}

func (f *fakeFeedback) takeCues() []feedback.Cue {
	out := f.cues
	f.cues = nil
	return out
}

func (f *fakeFeedback) lastNight(t *testing.T) bool {
	t.Helper()
	if len(f.nights) == 0 {
		t.Fatal("SetNight was never called")
	}
	return f.nights[len(f.nights)-1]
}

func TestControllerRainyNight(t *testing.T) {
	// 1. Offline startup at 2 AM initializes night=true and notifies feedback,
	// while keeping initial bright=true until idle dims.
	nightClock := time.Date(2026, time.November, 18, 2, 0, 0, 0, time.Local)
	fbNight := &fakeFeedback{}
	rNight := newFakeRenderer()
	cNight := NewController(
		rNight,
		make(chan ha.Command, 16),
		WithClock(func() time.Time { return nightClock }),
		WithFeedback(fbNight),
	)
	if !slices.Equal(fbNight.nights, []bool{true}) {
		t.Fatalf("2 AM startup SetNight = %v, want [true]", fbNight.nights)
	}
	if len(rNight.brightness) != 0 {
		t.Fatalf("2 AM startup should keep initial bright=true without SetBrightness call, got %v", rNight.brightness)
	}
	nightClock = nightClock.Add(61 * time.Second)
	cNight.Tick(nightClock)
	if !slices.Equal(rNight.brightness, []bool{false}) {
		t.Fatalf("2 AM idle should dim even without sun.sun, got brightness=%v", rNight.brightness)
	}

	// 2. Noon startup initializes night=false; rainy night sets visual SkyRain
	// while still marking controller night=true for feedback and idle dimming.
	fb := &fakeFeedback{}
	h := newHarness(t, WithFeedback(fb))
	if !slices.Equal(fb.nights, []bool{false}) {
		t.Fatalf("noon startup SetNight = %v, want [false]", fb.nights)
	}
	h.applyLayout(`{"views":[{"type":"sections","sections":[{"cards":[
		{"type":"weather-forecast","entity":"weather.home"}
	]}]}]}`)
	h.applyStates(
		ch("weather.home", st("rainy", map[string]any{"temperature": 18.0})),
		ch("sun.sun", st("below_horizon", map[string]any{"elevation": -20.0})),
	)
	rainTop, _, _ := look.SkyColors(look.SkyRain)
	if h.r.backdrop.Top != rainTop || h.r.backdrop.Night {
		t.Fatalf("rainy night backdrop should remain SkyRain: top=%x want=%x night=%v", h.r.backdrop.Top, rainTop, h.r.backdrop.Night)
	}
	if !fb.lastNight(t) {
		t.Fatalf("rainy night should call SetNight(true), got history %v", fb.nights)
	}
	h.advance(61 * time.Second)
	if !slices.Equal(h.r.brightness, []bool{false}) {
		t.Fatalf("rainy night idle should dim screen, got brightness=%v", h.r.brightness)
	}

	// 3. Returning to sunny daytime clears night and wakes brightness.
	h.applyStates(
		ch("weather.home", st("sunny", map[string]any{"temperature": 22.0})),
		ch("sun.sun", st("above_horizon", map[string]any{"elevation": 30.0})),
	)
	if fb.lastNight(t) {
		t.Fatalf("daytime should call SetNight(false), got history %v", fb.nights)
	}
	if !slices.Equal(h.r.brightness, []bool{false, true}) {
		t.Fatalf("daytime should restore brightness, got %v", h.r.brightness)
	}
}

func TestControllerFeedbackCues(t *testing.T) {
	fb := &fakeFeedback{}
	h := newHarness(t, WithFeedback(fb))
	h.applyLayout(`{"views":[
		{"title":"Home","type":"sections","sections":[{"cards":[
			{"type":"tile","entity":"light.desk","name":"Desk"},
			{"type":"tile","entity":"light.locked","name":"Locked","tap_action":{"action":"none"}},
			{"type":"tile","entity":"sensor.temp","name":"Temp"},
			{"type":"tile","entity":"script.goodnight","name":"Goodnight","tap_action":{"action":"perform-action","perform_action":"script.turn_on"}},
			{"type":"weather-forecast","entity":"weather.home"},
			{"type":"media-control","entity":"media_player.speaker"},
			{"type":"calendar","entities":["calendar.home"]},
			{"type":"todo-list","entity":"todo.list"},
			{"type":"tile","entity":"switch.pc","name":"PC"},
			{"type":"tile","entity":"switch.sock","name":"Socket"},
			{"type":"clock","show_seconds":false},
			{"type":"tile","entity":"fan.purifier","name":"Purifier"}
		]}]},
		{"title":"Office","cards":[{"type":"tile","entity":"light.hall","name":"Hall"}]}
	]}`)
	h.drainCmds()
	h.applyStates(
		ch("light.desk", st("on", map[string]any{"friendly_name": "Desk", "brightness": 128, "supported_color_modes": []any{"hs"}, "color_mode": "hs", "hs_color": []any{0.0, 100.0}})),
		ch("light.locked", namedSt("off", "Locked")),
		ch("sensor.temp", st("21", map[string]any{"friendly_name": "Temp", "unit_of_measurement": "°C"})),
		ch("script.goodnight", namedSt("off", "Goodnight")),
		ch("weather.home", st("sunny", map[string]any{"temperature": 22.0})),
		ch("media_player.speaker", st("playing", map[string]any{"friendly_name": "Speaker", "media_title": "Song"})),
		ch("calendar.home", namedSt("off", "Home")),
		ch("todo.list", namedSt("2", "Tasks")),
		ch("switch.pc", namedSt("off", "PC")),
		ch("switch.sock", namedSt("off", "Socket")),
		ch("fan.purifier", st("on", map[string]any{"friendly_name": "Purifier", "preset_modes": []any{"Auto", "Sleep"}, "preset_mode": "Auto", "percentage": 33})),
		ch("light.hall", namedSt("off", "Hall")),
	)
	h.c.Apply(ha.Update{Kind: ha.UpdateTodoItems, EntityID: "todo.list", Items: map[string]any{
		"items": []any{
			map[string]any{"uid": "u1", "summary": "Milk", "status": "needs_action"},
			map[string]any{"uid": "u2", "summary": "Bread", "status": "needs_action"},
			map[string]any{"uid": "u3", "summary": "Eggs", "status": "needs_action"},
		},
	}})

	assertCues := func(step string, want ...feedback.Cue) {
		t.Helper()
		got := fb.takeCues()
		if !slices.Equal(got, want) {
			t.Fatalf("%s: cues = %v, want %v", step, got, want)
		}
	}

	// 1. Explicit non-triggers.
	assertCues("initial setup")
	h.c.HandleEvent(Event{Kind: EventTouched})
	h.c.HandleEvent(Event{Kind: EventTap, Page: 0, Section: 0, Card: 1})   // TapActionNone
	h.c.HandleEvent(Event{Kind: EventTap, Page: 0, Section: 0, Card: 10})  // clock tap (no sheet)
	h.c.HandleEvent(Event{Kind: EventHold, Page: 0, Section: 0, Card: 10}) // clock hold (no sheet)
	h.c.HandleEvent(Event{Kind: EventSheetClosed})                         // no sheet open
	h.c.HandleEvent(Event{Kind: EventPageChanged, Page: 0})                // already on page 0
	h.c.HandleEvent(Event{Kind: EventPageChanged, Page: -1})               // clamps to 0
	h.c.HandleEvent(Event{Kind: EventCardAction, Page: 0, Section: 0, Card: 6, Name: "day", Value: "bad"})
	h.c.HandleEvent(Event{Kind: EventCardAction, Page: 0, Section: 0, Card: 6, Name: "day", Value: "99"})
	h.c.Apply(ha.Update{Kind: ha.UpdateConnection, Connection: ha.ConnectionState{Kind: ha.ConnectionRetrying, Seconds: 2}})
	assertCues("non-triggers")

	// 2. CueTap on action dispatch, blocked duplicate stays silent, fast completion (<250ms) stays silent.
	h.c.HandleEvent(Event{Kind: EventTap, Page: 0, Section: 0, Card: 0})
	assertCues("toggle tap", feedback.CueTap)
	id := h.drainCmds()[0].ActionID
	h.c.HandleEvent(Event{Kind: EventTap, Page: 0, Section: 0, Card: 0}) // blocked duplicate
	assertCues("blocked duplicate toggle")
	h.advance(100 * time.Millisecond)
	h.c.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: id, ActionOK: true})
	h.applyStates(ch("light.desk", st("off", map[string]any{"friendly_name": "Desk", "supported_color_modes": []any{"hs"}, "color_mode": "hs", "hs_color": []any{0.0, 100.0}})))
	assertCues("fast toggle completion")

	// Fast stateless TapActionCall (<250ms) also stays silent on completion.
	h.c.HandleEvent(Event{Kind: EventTap, Page: 0, Section: 0, Card: 3})
	assertCues("fast script call", feedback.CueTap)
	callID := h.drainCmds()[0].ActionID
	h.advance(100 * time.Millisecond)
	h.c.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: callID, ActionOK: true})
	assertCues("fast script completion")

	// 3. Direct tap sheet-opens fire CueTap (not CueHold); EventHold fires CueHold; EventSheetClosed fires CueTick.
	h.c.HandleEvent(Event{Kind: EventTap, Page: 0, Section: 0, Card: 2}) // sensor TapActionMoreInfo
	h.drainCmds()
	assertCues("TapActionMoreInfo", feedback.CueTap)
	h.c.HandleEvent(Event{Kind: EventSheetClosed})
	assertCues("close sensor sheet", feedback.CueTick)

	h.c.HandleEvent(Event{Kind: EventTap, Page: 0, Section: 0, Card: 4}) // non-tile weather tap -> held()
	assertCues("weather card tap", feedback.CueTap)
	h.c.HandleEvent(Event{Kind: EventSheetClosed})
	assertCues("close weather sheet", feedback.CueTick)

	h.c.HandleEvent(Event{Kind: EventHoldEntity, Name: "light.desk"})
	h.drainCmds()
	assertCues("EventHoldEntity", feedback.CueTap)
	h.c.HandleEvent(Event{Kind: EventSheetClosed})
	assertCues("close hold-entity sheet", feedback.CueTick)

	h.c.HandleEvent(Event{Kind: EventHold, Page: 0, Section: 0, Card: 0}) // hold tile
	h.drainCmds()
	assertCues("EventHold tile", feedback.CueHold)
	h.c.HandleEvent(Event{Kind: EventSheetLevel, Level: 0.5})
	h.c.HandleEvent(Event{Kind: EventSheetSwatch, Index: 1})
	h.c.HandleEvent(Event{Kind: EventSheetToggle})
	h.c.HandleEvent(Event{Kind: EventSheetToggle}) // blocked duplicate
	sheetCmds := h.drainCmds()
	assertCues("sheet controls", feedback.CueTap, feedback.CueTap, feedback.CueTap)
	for _, cmd := range sheetCmds {
		h.c.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: cmd.ActionID, ActionOK: true})
	}
	h.applyStates(ch("light.desk", st("on", map[string]any{"friendly_name": "Desk", "brightness": 128, "supported_color_modes": []any{"hs"}, "color_mode": "hs", "hs_color": []any{0.0, 100.0}})))
	assertCues("fast sheet control completions")
	h.c.HandleEvent(Event{Kind: EventSheetClosed})
	assertCues("close tile sheet", feedback.CueTick)

	h.c.HandleEvent(Event{Kind: EventHold, Page: 0, Section: 0, Card: 4}) // hold weather
	assertCues("EventHold weather", feedback.CueHold)
	h.c.HandleEvent(Event{Kind: EventSheetClosed})
	assertCues("close weather sheet after hold", feedback.CueTick)

	h.c.HandleEvent(Event{Kind: EventHold, Page: 0, Section: 0, Card: 11}) // hold fan for preset
	h.drainCmds()
	assertCues("EventHold fan", feedback.CueHold)
	h.c.HandleEvent(Event{Kind: EventSheetPreset, Index: 1})
	presetCmd := h.drainCmds()[0]
	assertCues("sheet preset", feedback.CueTap)
	h.c.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: presetCmd.ActionID, ActionOK: true})
	assertCues("fast preset completion")
	h.c.HandleEvent(Event{Kind: EventSheetClosed})
	assertCues("close fan sheet", feedback.CueTick)

	// 4. CueTick on page change and calendar nav; idle auto-return and idle sheet close stay silent.
	h.c.HandleEvent(Event{Kind: EventCardAction, Page: 0, Section: 0, Card: 6, Name: "month", Value: "1"})
	h.drainCmds()
	assertCues("calendar month", feedback.CueTick)
	h.c.HandleEvent(Event{Kind: EventCardAction, Page: 0, Section: 0, Card: 6, Name: "day", Value: "5"})
	assertCues("calendar valid day", feedback.CueTick)

	h.c.HandleEvent(Event{Kind: EventPageChanged, Page: 1})
	assertCues("page change 0->1", feedback.CueTick)
	h.c.HandleEvent(Event{Kind: EventPageChanged, Page: 1})
	assertCues("page change 1->1 no-op")
	h.c.HandleEvent(Event{Kind: EventHoldEntity, Name: "light.hall"})
	h.drainCmds()
	assertCues("open sheet before idle", feedback.CueTap)
	h.advance(61 * time.Second)
	if h.c.CurrentPage() != 0 || h.c.OpenSheet != nil {
		t.Fatalf("expected idle return to page 0 and closed sheet, got page=%d sheet=%v", h.c.CurrentPage(), h.c.OpenSheet)
	}
	assertCues("idle auto-return and sheet auto-close silent")

	// 5. Media and to-do taps.
	h.c.HandleEvent(Event{Kind: EventCardAction, Page: 0, Section: 0, Card: 5, Name: "media", Value: "media_play_pause"})
	h.c.HandleEvent(Event{Kind: EventCardAction, Page: 0, Section: 0, Card: 5, Name: "media", Value: "media_play_pause"}) // blocked duplicate
	mediaID := h.drainCmds()[0].ActionID
	assertCues("media play_pause + blocked dup", feedback.CueTap)
	h.c.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: mediaID, ActionOK: true})
	h.applyStates(ch("media_player.speaker", st("paused", map[string]any{"friendly_name": "Speaker", "media_title": "Song"})))
	assertCues("fast media completion")

	h.c.HandleEvent(Event{Kind: EventCardAction, Page: 0, Section: 0, Card: 7, Name: "done", Value: "u3"})
	h.c.HandleEvent(Event{Kind: EventCardAction, Page: 0, Section: 0, Card: 7, Name: "done", Value: "u3"}) // duplicate ticked
	todoFastID := h.drainCmds()[0].ActionID
	assertCues("todo done + dup", feedback.CueTap)
	h.c.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: todoFastID, ActionOK: true})
	h.c.Apply(ha.Update{Kind: ha.UpdateTodoItems, EntityID: "todo.list", Items: map[string]any{
		"items": []any{
			map[string]any{"uid": "u1", "summary": "Milk", "status": "needs_action"},
			map[string]any{"uid": "u2", "summary": "Bread", "status": "needs_action"},
		},
	}})
	assertCues("fast todo completion")

	// 6. CueConfirm across ALL 4 slow (phaseBusy >= 250ms) completion paths, deduped per batch.
	// Path A: completeActionResult (stateless TapActionCall).
	h.c.HandleEvent(Event{Kind: EventTap, Page: 0, Section: 0, Card: 3})
	slowCallID := h.drainCmds()[0].ActionID
	assertCues("slow script tap", feedback.CueTap)
	h.advance(250 * time.Millisecond)
	assertCues("busy transition silent")
	h.c.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: slowCallID, ActionOK: true})
	assertCues("slow completeActionResult confirm", feedback.CueConfirm)

	// Path B: noteEntityUpdated (two busy entities updated in one batch -> single CueConfirm).
	h.c.HandleEvent(Event{Kind: EventTap, Page: 0, Section: 0, Card: 8})
	pcID := h.drainCmds()[0].ActionID
	h.c.HandleEvent(Event{Kind: EventTap, Page: 0, Section: 0, Card: 9})
	sockID := h.drainCmds()[0].ActionID
	assertCues("two switch taps", feedback.CueTap, feedback.CueTap)
	h.advance(250 * time.Millisecond)
	h.c.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: pcID, ActionOK: true})
	h.c.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: sockID, ActionOK: true})
	assertCues("acks waiting for state silent")
	h.applyStates(
		ch("switch.pc", namedSt("on", "PC")),
		ch("switch.sock", namedSt("on", "Socket")),
	)
	assertCues("slow noteEntityUpdated batch confirm", feedback.CueConfirm)

	// Path C: noteTodoUpdated (two busy todo items completed in one update -> single CueConfirm).
	h.c.HandleEvent(Event{Kind: EventCardAction, Page: 0, Section: 0, Card: 7, Name: "done", Value: "u1"})
	t1 := h.drainCmds()[0].ActionID
	h.c.HandleEvent(Event{Kind: EventCardAction, Page: 0, Section: 0, Card: 7, Name: "done", Value: "u2"})
	t2 := h.drainCmds()[0].ActionID
	assertCues("two todo taps", feedback.CueTap, feedback.CueTap)
	h.advance(250 * time.Millisecond)
	h.c.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: t1, ActionOK: true})
	h.c.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: t2, ActionOK: true})
	h.c.Apply(ha.Update{Kind: ha.UpdateTodoItems, EntityID: "todo.list", Items: map[string]any{"items": []any{}}})
	assertCues("slow noteTodoUpdated batch confirm", feedback.CueConfirm)

	// Path D: tickActions grace expiry (two busy actions expiring on the same tick -> single CueConfirm).
	h.c.HandleEvent(Event{Kind: EventTap, Page: 0, Section: 0, Card: 8})
	pcID = h.drainCmds()[0].ActionID
	h.c.HandleEvent(Event{Kind: EventTap, Page: 0, Section: 0, Card: 9})
	sockID = h.drainCmds()[0].ActionID
	assertCues("two grace taps", feedback.CueTap, feedback.CueTap)
	h.advance(250 * time.Millisecond)
	h.c.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: pcID, ActionOK: true})
	h.c.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: sockID, ActionOK: true})
	h.advance(750 * time.Millisecond)
	assertCues("slow tickActions grace expiry batch confirm", feedback.CueConfirm)

	// 7. CueError paths: refusal, send fail, 8s timeout (batch dedup), disconnect (batch dedup).
	// Refusal (failTrackedAndFlush).
	h.c.HandleEvent(Event{Kind: EventTap, Page: 0, Section: 0, Card: 8})
	errID := h.drainCmds()[0].ActionID
	assertCues("refused tap", feedback.CueTap)
	h.c.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: errID, ActionOK: false, ActionErr: "Refused"})
	assertCues("refusal error", feedback.CueError)
	h.advance(2500 * time.Millisecond)
	assertCues("error auto-clear silent")

	// Timeout (two actions timing out on the same tick -> single CueError).
	h.c.HandleEvent(Event{Kind: EventTap, Page: 0, Section: 0, Card: 8})
	h.c.HandleEvent(Event{Kind: EventTap, Page: 0, Section: 0, Card: 9})
	h.drainCmds()
	assertCues("two timeout taps", feedback.CueTap, feedback.CueTap)
	h.advance(8 * time.Second)
	assertCues("batch timeout error", feedback.CueError)
	h.advance(2500 * time.Millisecond)
	assertCues("timeout auto-clear silent")

	// Disconnect (failAllActiveActions with two active actions -> single CueError).
	h.c.HandleEvent(Event{Kind: EventTap, Page: 0, Section: 0, Card: 8})
	h.c.HandleEvent(Event{Kind: EventTap, Page: 0, Section: 0, Card: 9})
	h.drainCmds()
	assertCues("two disconnect taps", feedback.CueTap, feedback.CueTap)
	h.c.Apply(ha.Update{Kind: ha.UpdateConnection, Connection: ha.ConnectionState{Kind: ha.ConnectionRetrying, Seconds: 3}})
	assertCues("batch disconnect error", feedback.CueError)
	// Second disconnect while only phaseError actions remain must stay silent.
	h.c.Apply(ha.Update{Kind: ha.UpdateConnection, Connection: ha.ConnectionState{Kind: ha.ConnectionConnecting}})
	assertCues("disconnect with already-errored actions silent")
	h.advance(2500 * time.Millisecond)

	// Send failure on full channel: fires CueError and NO CueTap (both tile tap and to-do done).
	fbFull := &fakeFeedback{}
	now := time.Date(2026, time.November, 18, 12, 0, 0, 0, time.Local)
	cFull := NewController(newFakeRenderer(), make(chan ha.Command), WithClock(func() time.Time { return now }), WithFeedback(fbFull))
	l, err := dashboard.ParseLayout([]byte(`{"views":[{"type":"sections","sections":[{"cards":[
		{"type":"tile","entity":"light.desk","name":"Desk"},
		{"type":"todo-list","entity":"todo.list"}
	]}]}]}`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	cFull.Apply(ha.Update{Kind: ha.UpdateLayout, Layout: &l})
	cFull.Apply(ha.Update{Kind: ha.UpdateTodoItems, EntityID: "todo.list", Items: map[string]any{
		"items": []any{map[string]any{"uid": "u1", "summary": "Milk", "status": "needs_action"}},
	}})
	fbFull.takeCues()
	cFull.HandleEvent(Event{Kind: EventTap, Page: 0, Section: 0, Card: 0})
	if got := fbFull.takeCues(); !slices.Equal(got, []feedback.Cue{feedback.CueError}) {
		t.Fatalf("full channel tile tap cues = %v, want [CueError]", got)
	}
	cFull.HandleEvent(Event{Kind: EventCardAction, Page: 0, Section: 0, Card: 1, Name: "done", Value: "u1"})
	if got := fbFull.takeCues(); !slices.Equal(got, []feedback.Cue{feedback.CueError}) {
		t.Fatalf("full channel todo done cues = %v, want [CueError]", got)
	}
}

func TestControllerVolumeControlsAndHUD(t *testing.T) {
	type savedVol struct {
		vol, unmute uint8
	}

	// 1. Disabled audio ignores all volume events cleanly and does not wake a dimmed screen.
	{
		fb := &fakeFeedback{}
		h := newHarness(t, WithFeedback(fb))
		if len(h.r.audioVolumeCalls) != 0 || len(h.r.volumeHUDCalls) != 0 || len(fb.volumes) != 0 {
			t.Fatalf("disabled audio emitted initial volume calls: audio=%+v hud=%+v fb=%v", h.r.audioVolumeCalls, h.r.volumeHUDCalls, fb.volumes)
		}
		h.applyStates(ch("sun.sun", st("below_horizon", map[string]any{"elevation": -20.0})))
		h.advance(61 * time.Second)
		if !slices.Equal(h.r.brightness, []bool{false}) {
			t.Fatalf("expected dimmed screen at night, got %v", h.r.brightness)
		}
		h.c.HandleEvent(Event{Kind: EventVolumeSet, Index: 50})
		h.c.HandleEvent(Event{Kind: EventVolumeStep, Index: 1})
		h.c.HandleEvent(Event{Kind: EventVolumeToggleMute})
		h.c.FlushState()
		if len(h.r.audioVolumeCalls) != 0 || len(h.r.volumeHUDCalls) != 0 || len(fb.volumes) != 0 || len(fb.cues) != 0 {
			t.Fatalf("disabled audio should ignore volume events: audio=%+v hud=%+v fbVol=%v cues=%v", h.r.audioVolumeCalls, h.r.volumeHUDCalls, fb.volumes, fb.cues)
		}
		if !slices.Equal(h.r.brightness, []bool{false}) {
			t.Fatalf("disabled audio should not wake dimmed screen, got brightness=%v", h.r.brightness)
		}
	}

	// 2. 2 AM startup with muteAtNight=true sets nightMuted=true; volume=0/unmute=0 falls back to 40;
	// nil feedback & save callbacks and >100 startup clamping work cleanly.
	{
		nightClock := time.Date(2026, time.November, 18, 2, 0, 0, 0, time.Local)
		fb := &fakeFeedback{}
		r := newFakeRenderer()
		var saved []savedVol
		c := NewController(r, make(chan ha.Command, 16), WithClock(func() time.Time { return nightClock }),
			WithFeedback(fb), WithAudioVolume(0, 0, true, func(v, u uint8) { saved = append(saved, savedVol{v, u}) }))
		if !slices.Equal(fb.takeVolumes(), []uint8{0}) || !slices.Equal(r.audioVolumeCalls, []audioVolumeCall{{true, 0, true}}) {
			t.Fatalf("2 AM startup mismatch: audio=%+v", r.audioVolumeCalls)
		}
		c.HandleEvent(Event{Kind: EventVolumeToggleMute})
		if !slices.Equal(saved, []savedVol{{40, 40}}) {
			t.Fatalf("unmute fallback save = %+v, want [{40 40}]", saved)
		}

		rNil := newFakeRenderer()
		cNil := NewController(rNil, nil, WithClock(func() time.Time { return nightClock }), WithAudioVolume(150, 200, false, nil))
		if !slices.Equal(rNil.audioVolumeCalls, []audioVolumeCall{{true, 100, false}}) {
			t.Fatalf("clamped startup SetAudioVolume = %+v", rNil.audioVolumeCalls)
		}
		cNil.HandleEvent(Event{Kind: EventVolumeStep, Index: -1})
		cNil.FlushState()
	}

	// 3. Full daytime/night lifecycle: Set, Step, HUD timeout & extension, FlushState, ToggleMute, night-mute sync.
	fb := &fakeFeedback{}
	var saved []savedVol
	h := newHarness(t, WithFeedback(fb), WithAudioVolume(40, 0, true, func(v, u uint8) { saved = append(saved, savedVol{v, u}) }))
	assertSaved := func(step string, want ...savedVol) {
		t.Helper()
		got := saved
		saved = nil
		if !slices.Equal(got, want) {
			t.Fatalf("%s: saved = %+v, want %+v", step, got, want)
		}
	}
	assertCues := func(step string, want ...feedback.Cue) {
		t.Helper()
		if got := fb.takeCues(); !slices.Equal(got, want) {
			t.Fatalf("%s: cues = %v, want %v", step, got, want)
		}
	}
	assertVols := func(step string, want ...uint8) {
		t.Helper()
		if got := fb.takeVolumes(); !slices.Equal(got, want) {
			t.Fatalf("%s: fb volumes = %v, want %v", step, got, want)
		}
	}
	assertHUD := func(step string, want ...volumeHUDCall) {
		t.Helper()
		got := h.r.volumeHUDCalls
		h.r.volumeHUDCalls = nil
		if !slices.Equal(got, want) {
			t.Fatalf("%s: HUD calls = %+v, want %+v", step, got, want)
		}
	}
	assertAudio := func(step string, want ...audioVolumeCall) {
		t.Helper()
		got := h.r.audioVolumeCalls
		h.r.audioVolumeCalls = nil
		if !slices.Equal(got, want) {
			t.Fatalf("%s: audio calls = %+v, want %+v", step, got, want)
		}
	}

	assertVols("startup", 40)
	assertAudio("startup", audioVolumeCall{true, 40, false})
	assertHUD("startup")
	assertSaved("startup")

	// EventVolumeSet: immediate save, preview CueTap, clamping 0..100, no HUD pop.
	h.c.HandleEvent(Event{Kind: EventVolumeSet, Index: 65})
	assertSaved("set 65", savedVol{65, 65})
	assertVols("set 65", 65)
	assertCues("set 65", feedback.CueTap)
	assertAudio("set 65", audioVolumeCall{true, 65, false})
	assertHUD("set 65")

	h.c.HandleEvent(Event{Kind: EventVolumeSet, Index: 140})
	assertSaved("set clamp high", savedVol{100, 100})
	h.c.HandleEvent(Event{Kind: EventVolumeSet, Index: -10})
	assertSaved("set clamp low", savedVol{0, 100})
	fb.takeVolumes()
	fb.takeCues()
	h.r.audioVolumeCalls = nil

	// EventVolumeToggleMute restores remembered unmuteVolume (100), then toggles 55 <-> 0.
	h.c.HandleEvent(Event{Kind: EventVolumeToggleMute})
	assertSaved("toggle unmute 100", savedVol{100, 100})
	assertCues("toggle unmute 100", feedback.CueTap)
	h.c.HandleEvent(Event{Kind: EventVolumeSet, Index: 55})
	saved = nil
	fb.takeCues()
	fb.takeVolumes()
	h.r.audioVolumeCalls = nil

	h.c.HandleEvent(Event{Kind: EventVolumeToggleMute})
	assertSaved("toggle mute 55->0", savedVol{0, 55})
	assertVols("toggle mute 55->0", 0)
	assertCues("toggle mute 55->0", feedback.CueTap)
	h.r.audioVolumeCalls = nil

	// Vol+ from 0 goes to 10 (never jumps to unmuteVolume 55), shows HUD, defers save.
	h.c.HandleEvent(Event{Kind: EventVolumeStep, Index: 1})
	assertVols("Vol+ from 0", 10)
	assertCues("Vol+ from 0", feedback.CueTap)
	assertSaved("Vol+ deferred")
	assertHUD("Vol+ shows HUD", volumeHUDCall{true, 10, false})

	// Advance 1000ms: HUD still active (500ms left), Scheduler.NextTimeout reports 500ms.
	h.advance(time.Second)
	if got := h.c.NextTimeout(h.now); got != 500*time.Millisecond {
		t.Fatalf("NextTimeout with HUD due in 500ms = %v, want 500ms", got)
	}
	assertSaved("before HUD hide")

	// Repeated press extends 1.5s HUD deadline forward to now + 1500ms.
	h.c.HandleEvent(Event{Kind: EventVolumeStep, Index: 1})
	fb.takeCues()
	fb.takeVolumes()
	assertHUD("second step HUD", volumeHUDCall{true, 20, false})
	h.advance(1499 * time.Millisecond)
	assertSaved("HUD extended not yet expired")
	h.advance(1 * time.Millisecond)
	assertSaved("deferred save on HUD hide", savedVol{20, 20})
	assertHUD("HUD hide", volumeHUDCall{false, 20, false})

	// Clamp at 100 and 0; unchanged step at 100 shows HUD without marking dirty; delta=0 is a no-op.
	h.c.HandleEvent(Event{Kind: EventVolumeSet, Index: 95})
	saved = nil
	fb.takeCues()
	h.c.HandleEvent(Event{Kind: EventVolumeStep, Index: 1}) // 95 -> 100
	h.advance(1500 * time.Millisecond)
	assertSaved("step clamp 95->100", savedVol{100, 100})
	h.r.volumeHUDCalls = nil
	fb.takeCues()
	h.c.HandleEvent(Event{Kind: EventVolumeStep, Index: 1}) // stays 100
	assertHUD("at-max step HUD", volumeHUDCall{true, 100, false})
	assertCues("at-max step cue", feedback.CueTap)
	h.advance(1500 * time.Millisecond)
	assertSaved("unchanged at-max step no save")
	h.r.volumeHUDCalls = nil

	h.c.HandleEvent(Event{Kind: EventVolumeSet, Index: 5})
	saved = nil
	h.c.HandleEvent(Event{Kind: EventVolumeStep, Index: -1}) // 5 -> 0, keeps unmuteVolume=5
	h.advance(1500 * time.Millisecond)
	assertSaved("step clamp 5->0", savedVol{0, 5})
	h.r.volumeHUDCalls = nil
	fb.takeCues()
	h.c.HandleEvent(Event{Kind: EventVolumeStep, Index: 0})
	assertHUD("delta=0 no HUD")
	assertCues("delta=0 no cue")

	// FlushState flushes dirty stepped volume on early exit and avoids duplicate save on HUD hide.
	h.c.HandleEvent(Event{Kind: EventVolumeStep, Index: 1}) // 0 -> 10
	assertSaved("step before FlushState")
	h.c.FlushState()
	assertSaved("FlushState", savedVol{10, 10})
	h.c.FlushState()
	h.advance(1500 * time.Millisecond)
	assertSaved("no double-save after FlushState")

	// Night-mute sync: entering night updates Stats, dimming wakes on EventVolumeStep,
	// HUD shows nightMuted=true, and daytime flip while HUD is visible updates both Stats & HUD.
	h.r.audioVolumeCalls = nil
	h.r.volumeHUDCalls = nil
	h.applyStates(ch("sun.sun", st("below_horizon", map[string]any{"elevation": -20.0})))
	assertAudio("enter night", audioVolumeCall{true, 10, true})
	h.advance(61 * time.Second)
	if len(h.r.brightness) == 0 || h.r.brightness[len(h.r.brightness)-1] != false {
		t.Fatalf("expected dimmed screen at night, got %v", h.r.brightness)
	}

	h.c.HandleEvent(Event{Kind: EventVolumeStep, Index: 1}) // 10 -> 20, wakes screen
	if h.r.brightness[len(h.r.brightness)-1] != true || !h.r.lively {
		t.Fatalf("EventVolumeStep should wake dimmed screen: bright=%v lively=%v", h.r.brightness, h.r.lively)
	}
	assertAudio("night step", audioVolumeCall{true, 20, true})
	assertHUD("night step HUD", volumeHUDCall{true, 20, true})

	h.applyStates(ch("sun.sun", st("above_horizon", map[string]any{"elevation": 30.0})))
	assertAudio("daytime flip", audioVolumeCall{true, 20, false})
	assertHUD("daytime flip HUD", volumeHUDCall{true, 20, false})

	// EventVolumeSet / EventVolumeToggleMute while HUD is visible update HUD and clear dirty.
	h.c.HandleEvent(Event{Kind: EventVolumeSet, Index: 35})
	assertHUD("set while HUD visible", volumeHUDCall{true, 35, false})
	assertSaved("set while HUD visible", savedVol{35, 35})
	h.c.HandleEvent(Event{Kind: EventVolumeToggleMute})
	assertHUD("mute while HUD visible", volumeHUDCall{true, 0, false})
	assertSaved("mute while HUD visible", savedVol{0, 35})
	h.advance(1500 * time.Millisecond)
	assertSaved("HUD hide after immediate save no double-save")
}
