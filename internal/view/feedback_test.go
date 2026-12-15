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
	cues   []feedback.Cue
	nights []bool
}

func (f *fakeFeedback) Play(c feedback.Cue) { f.cues = append(f.cues, c) }
func (f *fakeFeedback) SetNight(n bool)     { f.nights = append(f.nights, n) }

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
