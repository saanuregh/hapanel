package view

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/saanuregh/hapanel/internal/dashboard"
	"github.com/saanuregh/hapanel/internal/ha"
	"github.com/saanuregh/hapanel/internal/look"
)

type audioVolumeCall struct {
	enabled    bool
	volume     uint8
	nightMuted bool
}

type volumeHUDCall struct {
	visible    bool
	volume     uint8
	nightMuted bool
}

type fakeRenderer struct {
	status, message   string
	backdrop          BackdropView
	hour, minute, sec int
	statsEnabled      bool
	stats             []StatTileView
	statsCalls        int
	pages             []PageView
	updateCalls       map[int]int
	evicted           []int
	shownPage, kept   int
	sheetOpen         bool
	sheet             SheetView
	lively, resting   bool
	brightness        []bool
	audioVolumeCalls  []audioVolumeCall
	volumeHUDCalls    []volumeHUDCall
}

func newFakeRenderer() *fakeRenderer { return &fakeRenderer{updateCalls: make(map[int]int)} }

func (r *fakeRenderer) SetStatus(s, m string)           { r.status, r.message = s, m }
func (r *fakeRenderer) SetBackdrop(b BackdropView)      { r.backdrop = b }
func (r *fakeRenderer) SetClock(h, m, s int)            { r.hour, r.minute, r.sec = h, m, s }
func (r *fakeRenderer) SetStatsEnabled(e bool)          { r.statsEnabled = e }
func (r *fakeRenderer) SetStats(t []StatTileView)       { r.stats = slices.Clone(t); r.statsCalls++ }
func (r *fakeRenderer) SetLayout(p []PageView)          { r.pages = slices.Clone(p) }
func (r *fakeRenderer) ShowPage(p int)                  { r.shownPage = p }
func (r *fakeRenderer) KeepPage(c int)                  { r.kept = c }
func (r *fakeRenderer) SetSheet(open bool, s SheetView) { r.sheetOpen, r.sheet = open, s }
func (r *fakeRenderer) SetMotion(l, rest bool)          { r.lively, r.resting = l, rest }
func (r *fakeRenderer) SetBrightness(b bool)            { r.brightness = append(r.brightness, b) }
func (r *fakeRenderer) SetAudioVolume(enabled bool, volume uint8, nightMuted bool) {
	r.audioVolumeCalls = append(r.audioVolumeCalls, audioVolumeCall{enabled: enabled, volume: volume, nightMuted: nightMuted})
}
func (r *fakeRenderer) SetVolumeHUD(visible bool, volume uint8, nightMuted bool) {
	r.volumeHUDCalls = append(r.volumeHUDCalls, volumeHUDCall{visible: visible, volume: volume, nightMuted: nightMuted})
}
func (r *fakeRenderer) UpdatePage(p int, v PageView) {
	if p >= 0 && p < len(r.pages) {
		r.pages[p] = v
	}
	r.updateCalls[p]++
}
func (r *fakeRenderer) SetPageMoving(p int, m bool) {
	if p >= 0 && p < len(r.pages) {
		r.pages[p].Moving = m
	}
}
func (r *fakeRenderer) EvictPage(p int) {
	r.evicted = append(r.evicted, p)
	if p >= 0 && p < len(r.pages) {
		r.pages[p].Sections = nil
	}
}

type testHarness struct {
	t    *testing.T
	r    *fakeRenderer
	c    *Controller
	cmds chan ha.Command
	now  time.Time
}

func newHarness(t *testing.T, opts ...Option) *testHarness {
	t.Helper()
	h := &testHarness{
		t: t, r: newFakeRenderer(), cmds: make(chan ha.Command, 16),
		now: time.Date(2026, time.November, 18, 12, 0, 0, 0, time.Local),
	}
	h.c = NewController(h.r, h.cmds, append([]Option{WithClock(func() time.Time { return h.now })}, opts...)...)
	return h
}

func (h *testHarness) advance(d time.Duration) { h.now = h.now.Add(d); h.c.Tick(h.now) }

func (h *testHarness) applyLayout(raw string) {
	h.t.Helper()
	l, err := dashboard.ParseLayout([]byte(raw))
	if err != nil {
		h.t.Fatalf("parse layout: %v", err)
	}
	h.c.Apply(ha.Update{Kind: ha.UpdateLayout, Layout: &l})
}

func (h *testHarness) applyStates(ch ...ha.EntityChange) {
	h.c.Apply(ha.Update{Kind: ha.UpdateStates, States: ch})
}

func ch(id string, s *ha.EntityState) ha.EntityChange { return ha.EntityChange{EntityID: id, State: s} }
func st(s string, attrs map[string]any) *ha.EntityState {
	if attrs == nil {
		attrs = map[string]any{}
	}
	return &ha.EntityState{State: s, Attributes: attrs}
}

func namedSt(s, name string) *ha.EntityState { return st(s, map[string]any{"friendly_name": name}) }

func (h *testHarness) drainCmds() []ha.Command {
	var out []ha.Command
	for {
		select {
		case cmd := <-h.cmds:
			out = append(out, cmd)
		default:
			return out
		}
	}
}

func pageCards(r *fakeRenderer, page, sec int) []CardView {
	var out []CardView
	for _, row := range r.pages[page].Sections[sec].Rows {
		out = append(out, row.Cells...)
	}
	return out
}

func pageTiles(r *fakeRenderer, page, sec int) []TileView {
	var out []TileView
	for _, c := range pageCards(r, page, sec) {
		if c.Kind == CardTile {
			out = append(out, c.Tile)
		}
	}
	return out
}

func makePNG(w, h int, c color.RGBA) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func TestTapStatesGenerationAndUnits(t *testing.T) {
	h := newHarness(t)
	h.applyLayout(`{"views":[{"cards":[{"type":"tile","entity":"light.desk"},{"type":"tile","entity":"light.kitchen"},{"type":"tile","entity":"sensor.outside","name":"Outside"},{"type":"tile","entity":"sensor.inside"},{"type":"tile","entity":"sensor.attic"}]}]}`)
	h.applyStates(
		ch("light.desk", namedSt("off", "Desk")),
		ch("light.kitchen", namedSt("on", "Kitchen")),
		ch("sensor.outside", st("21", map[string]any{"unit_of_measurement": "°C"})),
		ch("sensor.inside", st("unavailable", map[string]any{"unit_of_measurement": "°C"})),
		ch("sensor.attic", st("unknown", map[string]any{"unit_of_measurement": "°C"})),
	)
	tiles := pageTiles(h.r, 0, 0)
	if len(tiles) != 5 || tiles[1].Name != "Kitchen" || !tiles[1].On {
		t.Fatalf("unexpected tiles: %+v", tiles)
	}
	if tiles[2].Value != "21" || tiles[2].Unit != "°C" || tiles[3].Value != "Unavailable" || tiles[3].Unit != "" || tiles[4].Value != "Unknown" {
		t.Fatalf("unexpected value/unit split: %+v", tiles[2:])
	}

	h.c.HandleEvent(Event{Kind: EventTap, Page: 0, Section: 0, Card: 1})
	cmds := h.drainCmds()
	if len(cmds) != 1 || cmds[0].Kind != ha.CommandTap || cmds[0].Generation != 1 || cmds[0].Card != 1 {
		t.Fatalf("unexpected tap cmd: %+v", cmds)
	}

	h.applyLayout(`{"views":[{"cards":[{"type":"tile","entity":"light.kitchen"}]}]}`)
	h.c.HandleEvent(Event{Kind: EventTap, Page: 0, Section: 0, Card: 0})
	if cmds = h.drainCmds(); len(cmds) != 1 || cmds[0].Generation != 2 {
		t.Fatalf("expected generation 2, got %+v", cmds)
	}
}

func TestClockAndStatusAndLayoutError(t *testing.T) {
	h := newHarness(t)
	if h.r.hour != 12 || h.r.minute != 0 || h.r.sec != 0 {
		t.Fatalf("initial clock = %02d:%02d:%02d", h.r.hour, h.r.minute, h.r.sec)
	}
	h.c.SetClock(func() time.Time { return time.Date(2026, 11, 25, 7, 5, 3, 0, time.Local) })
	h.advance(time.Second)
	if h.r.hour != 7 || h.r.minute != 5 || h.r.sec != 3 {
		t.Fatalf("clock did not follow SetClock: %02d:%02d:%02d", h.r.hour, h.r.minute, h.r.sec)
	}

	h.c.Apply(ha.Update{Kind: ha.UpdateConnection, Connection: ha.ConnectionState{Kind: ha.ConnectionRetrying, Seconds: 5}})
	if h.r.status != "Offline · retrying in 5 s" {
		t.Fatalf("status = %q", h.r.status)
	}
	h.c.Apply(ha.Update{Kind: ha.UpdateLayout, LayoutErr: &dashboard.LayoutError{Kind: dashboard.LayoutErrorNoViews}})
	if !strings.Contains(h.r.message, "no views") || len(h.r.pages) != 0 {
		t.Fatalf("layout error state: msg=%q pages=%d", h.r.message, len(h.r.pages))
	}
}

func TestPagesStatsPollingIdleRestAndNightBrightness(t *testing.T) {
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "proc"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "proc/stat"), []byte("cpu  100 0 100 800 0 0 0 0\n"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "proc/meminfo"), []byte("MemTotal: 1048576 kB\nMemAvailable: 524288 kB\n"), 0o644)

	var watchdogs int
	h := newHarness(t, WithStats(true, root, ""), WithWatchdog(5*time.Second, func() { watchdogs++ }))
	h.applyLayout(`{"views":[
		{"title":"Home","cards":[{"type":"weather-forecast","entity":"weather.home"},{"type":"tile","entity":"fan.purifier"}]},
		{"title":"Office","cards":[{"type":"tile","entity":"light.hall","name":"Hall"}]}
	]}`)
	h.applyStates(
		ch("sun.sun", st("above_horizon", map[string]any{"elevation": 30.0, "rising": false})),
		ch("fan.purifier", st("on", map[string]any{"percentage": 50})),
	)
	if h.c.PageCount() != 3 || h.r.statsCalls != 0 {
		t.Fatalf("pages=%d statsCalls=%d", h.c.PageCount(), h.r.statsCalls)
	}

	h.c.ShowPage(9)
	if h.c.CurrentPage() != 2 || !h.c.StatsShown() || h.r.statsCalls != 1 {
		t.Fatalf("stats page: cur=%d shown=%v calls=%d", h.c.CurrentPage(), h.c.StatsShown(), h.r.statsCalls)
	}
	_ = os.WriteFile(filepath.Join(root, "proc/stat"), []byte("cpu  200 0 100 900 0 0 0 0\n"), 0o644)
	h.advance(time.Second)
	if h.r.statsCalls != 2 || h.r.stats[0].Value != "50%" {
		t.Fatalf("1s CPU delta: calls=%d cpu=%q", h.r.statsCalls, h.r.stats[0].Value)
	}
	h.advance(4 * time.Second)
	if watchdogs != 1 {
		t.Fatalf("expected 1 watchdog at 5s, got %d", watchdogs)
	}

	h.c.ShowPage(1)
	h.advance(50 * time.Second)
	h.c.HandleEvent(Event{Kind: EventTap, Page: 1, Section: 0, Card: 0})
	h.advance(50 * time.Second)
	if h.c.CurrentPage() != 1 || !h.r.lively {
		t.Fatalf("idle fired too early after tap: page=%d lively=%v", h.c.CurrentPage(), h.r.lively)
	}
	h.advance(11 * time.Second)
	if h.c.CurrentPage() != 0 || h.r.lively || len(h.r.brightness) != 0 {
		t.Fatalf("idle by day: page=%d lively=%v bright=%v", h.c.CurrentPage(), h.r.lively, h.r.brightness)
	}

	h.applyStates(ch("sun.sun", st("below_horizon", map[string]any{"elevation": -20.0})))
	if !slices.Equal(h.r.brightness, []bool{false}) {
		t.Fatalf("night idle dim: %v", h.r.brightness)
	}
	h.c.ShowPage(0)
	if !slices.Equal(h.r.brightness, []bool{false, true}) || !h.r.lively || h.r.resting {
		t.Fatalf("touch wake: bright=%v lively=%v resting=%v", h.r.brightness, h.r.lively, h.r.resting)
	}
	h.advance(61 * time.Second)
	if !slices.Equal(h.r.brightness, []bool{false, true, false}) || h.r.resting {
		t.Fatalf("night re-dim: bright=%v resting=%v", h.r.brightness, h.r.resting)
	}
	h.advance(120 * time.Second)
	if !h.r.resting {
		t.Fatalf("expected resting after 180s")
	}

	h.c.SetStatsEnabled(false)
	if h.c.PageCount() != 2 || h.r.statsEnabled {
		t.Fatalf("stats disable: count=%d enabled=%v", h.c.PageCount(), h.r.statsEnabled)
	}
}

func TestStatsPreSampledWhenAdjacentWithoutPolling(t *testing.T) {
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "proc"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "proc/stat"), []byte("cpu  100 0 100 800 0 0 0 0\n"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "proc/meminfo"), []byte("MemTotal: 1048576 kB\nMemAvailable: 524288 kB\n"), 0o644)

	h := newHarness(t, WithStats(true, root, ""))
	h.applyLayout(`{"views":[
		{"title":"Home","cards":[{"type":"tile","entity":"light.a"}]},
		{"title":"Office","cards":[{"type":"tile","entity":"light.b"}]}
	]}`)

	if h.c.CurrentPage() != 0 || h.r.statsCalls != 0 {
		t.Fatalf("on page 0: page=%d statsCalls=%d", h.c.CurrentPage(), h.r.statsCalls)
	}

	// Moving to page 1 (adjacent to Stats) pre-samples stats once without starting polling.
	h.c.ShowPage(1)
	if h.c.StatsShown() || h.r.statsCalls != 1 || len(h.r.stats) == 0 {
		t.Fatalf("on adjacent page: shown=%v calls=%d tiles=%d", h.c.StatsShown(), h.r.statsCalls, len(h.r.stats))
	}
	h.advance(10 * time.Second)
	if h.r.statsCalls != 1 {
		t.Fatalf("stats polled while merely adjacent to Stats: calls=%d", h.r.statsCalls)
	}

	// Entering Stats starts polling and computes the 1s CPU delta cleanly.
	h.c.ShowPage(2)
	if !h.c.StatsShown() {
		t.Fatalf("expected StatsShown=true on stats page")
	}
	_ = os.WriteFile(filepath.Join(root, "proc/stat"), []byte("cpu  200 0 100 900 0 0 0 0\n"), 0o644)
	h.advance(time.Second)
	if h.r.stats[0].Value != "50%" {
		t.Fatalf("1s CPU delta after pre-sample: cpu=%q, want 50%%", h.r.stats[0].Value)
	}
}

func TestSheetsAndControlsAndSensorTap(t *testing.T) {
	h := newHarness(t)
	h.applyLayout(`{"views":[{"cards":[{"type":"tile","entity":"light.neon","name":"Neon"},{"type":"tile","entity":"fan.purifier"},{"type":"tile","entity":"sensor.temp","features":[{"type":"trend-graph"}]}]}]}`)
	now := float64(h.now.Unix())
	h.applyStates(
		ch("light.neon", st("on", map[string]any{"brightness": 128, "supported_color_modes": []any{"hs"}, "color_mode": "hs", "hs_color": []any{0.0, 100.0}})),
		ch("fan.purifier", st("on", map[string]any{"friendly_name": "Purifier", "preset_modes": []any{"Auto", "Sleep"}, "preset_mode": "Auto", "percentage": 33, "percentage_step": 33.3})),
		ch("sensor.temp", st("22", map[string]any{"friendly_name": "Hall", "unit_of_measurement": "°C", "device_class": "temperature"})),
	)
	h.c.Apply(ha.Update{Kind: ha.UpdateHistory, History: []ha.EntityHistory{{
		EntityID: "sensor.temp",
		Points:   []ha.Point{{Time: now - 20*3600, State: "20"}, {Time: now - 3600, State: "22"}},
	}}})
	if !pageTiles(h.r, 0, 0)[2].HasGraph {
		t.Fatalf("expected sensor trend graph")
	}

	h.c.HandleEvent(Event{Kind: EventHold, Page: 0, Section: 0, Card: 0})
	if !h.r.sheetOpen || h.r.sheet.Kind != look.SheetLight || !h.r.sheet.Loading || h.r.sheet.Swatch != 0 {
		t.Fatalf("light sheet: open=%v kind=%v loading=%v swatch=%d", h.r.sheetOpen, h.r.sheet.Kind, h.r.sheet.Loading, h.r.sheet.Swatch)
	}
	if cmds := h.drainCmds(); len(cmds) != 1 || cmds[0].Kind != ha.CommandHistory || cmds[0].Hours != 24 {
		t.Fatalf("expected 24h history cmd: %+v", cmds)
	}
	h.c.Apply(ha.Update{Kind: ha.UpdateHistory, History: []ha.EntityHistory{{
		EntityID: "light.neon", Points: []ha.Point{{Time: now - 3600, State: "on"}},
	}}})
	if h.r.sheet.Loading || len(h.r.sheet.Timeline) != 1 {
		t.Fatalf("light timeline: loading=%v len=%d", h.r.sheet.Loading, len(h.r.sheet.Timeline))
	}
	h.c.HandleEvent(Event{Kind: EventSheetLevel, Level: 0.5})
	h.c.HandleEvent(Event{Kind: EventSheetSwatch, Index: 1})
	h.c.HandleEvent(Event{Kind: EventSheetLevel, Level: 0})
	cmds := h.drainCmds()
	if len(cmds) != 3 || cmds[0].Data["brightness_pct"] != 50 || cmds[1].Service != "turn_on" || cmds[2].Service != "turn_off" {
		t.Fatalf("light controls: %+v", cmds)
	}

	h.c.HandleEvent(Event{Kind: EventHold, Page: 0, Section: 0, Card: 1})
	h.drainCmds()
	h.c.HandleEvent(Event{Kind: EventSheetPreset, Index: 1})
	h.c.HandleEvent(Event{Kind: EventSheetLevel, Level: 0.66})
	h.c.HandleEvent(Event{Kind: EventSheetToggle})
	cmds = h.drainCmds()
	if len(cmds) != 3 || cmds[0].Data["preset_mode"] != "Sleep" || cmds[1].Data["percentage"] != 66 || cmds[2].Service != "toggle" {
		t.Fatalf("fan controls: %+v", cmds)
	}

	h.c.HandleEvent(Event{Kind: EventSheetClosed})
	if h.r.sheetOpen {
		t.Fatalf("EventSheetClosed should clear renderer sheetOpen")
	}
	h.c.HandleEvent(Event{Kind: EventSheetToggle})
	if len(h.drainCmds()) != 0 {
		t.Fatalf("closed sheet should not send commands")
	}

	h.c.HandleEvent(Event{Kind: EventTap, Page: 0, Section: 0, Card: 2})
	if !h.r.sheetOpen || h.r.sheet.Kind != look.SheetHistory {
		t.Fatalf("sensor tap should open History sheet, got open=%v kind=%v", h.r.sheetOpen, h.r.sheet.Kind)
	}
	h.c.HandleEvent(Event{Kind: EventHoldEntity, Name: "light.neon"})
	if !h.r.sheetOpen || h.r.sheet.Kind != look.SheetLight {
		t.Fatalf("hold entity should open Light sheet")
	}
}

func TestWeatherDistributionClockAndGroupCards(t *testing.T) {
	h := newHarness(t)
	h.applyLayout(`{"views":[{"type":"sections","sections":[{"cards":[
		{"type":"heading","heading":"Power","heading_style":"title"},{"type":"weather-forecast","entity":"weather.home"},
		{"type":"distribution","entities":["sensor.pc","sensor.desk"]},
		{"type":"clock","show_seconds":true,"date_format":["weekday-long","day-numeric","month-short","year-numeric"]}
	]}]}]}`)
	h.applyStates(
		ch("sensor.pc", st("300", map[string]any{"unit_of_measurement": "W", "friendly_name": "Power PC"})),
		ch("sensor.desk", st("100", map[string]any{"unit_of_measurement": "W", "friendly_name": "Power Desk"})),
		ch("weather.home", st("sunny", map[string]any{"temperature": 21.5, "temperature_unit": "°C"})),
		ch("sun.sun", st("above_horizon", map[string]any{"elevation": 4.0, "rising": false})),
	)
	h.c.Apply(ha.Update{Kind: ha.UpdateForecast, EntityID: "weather.home", ForecastKind: dashboard.ForecastDaily, Forecast: map[string]any{
		"type": "daily", "forecast": []any{map[string]any{"datetime": h.now.Format(time.RFC3339), "condition": "rainy", "temperature": 24.0, "templow": 15.0}},
	}})
	sec := h.r.pages[0].Sections[0]
	if sec.Title != "Power" || sec.Subtitle != "400 W" {
		t.Fatalf("section = %q / %q", sec.Title, sec.Subtitle)
	}
	cards := pageCards(h.r, 0, 0)
	if cards[0].Weather.Temperature != "21.5" || !strings.Contains(cards[0].Weather.Detail, "H 24°") {
		t.Fatalf("weather card: %+v", cards[0].Weather)
	}
	if len(cards[1].Distribution.Segments) != 2 || cards[1].Distribution.Segments[0].Name != "PC" || cards[1].Distribution.Segments[0].Fraction != 0.75 {
		t.Fatalf("distribution: %+v", cards[1].Distribution.Segments)
	}
	if !cards[2].Clock.Seconds || !strings.Contains(cards[2].Clock.Date, "2026") {
		t.Fatalf("clock: %+v", cards[2].Clock)
	}
	if sunsetTop, _, _ := look.SkyColors(look.SkySunset); h.r.backdrop.Top != sunsetTop {
		t.Fatalf("expected sunset sky, got %x", h.r.backdrop.Top)
	}
	h.c.HandleEvent(Event{Kind: EventHold, Page: 0, Section: 0, Card: 0})
	if h.r.sheet.Kind != look.SheetWeather || len(h.r.sheet.Daily) != 1 {
		t.Fatalf("weather sheet: kind=%v daily=%d", h.r.sheet.Kind, len(h.r.sheet.Daily))
	}

	h.applyLayout(`{"views":[{"type":"sections","sections":[{"cards":[
		{"type":"grid","columns":2,"cards":[{"type":"tile","entity":"switch.pc","name":"PC"},{"type":"sensor","entity":"sensor.pc_power","name":"Draw"},{"type":"tile","entity":"sensor.v","name":"Voltage"},{"type":"tile","entity":"switch.sock","name":"Socket 1"}]},
		{"type":"vertical-stack","cards":[{"type":"tile","entity":"fan.purifier","name":"Purifier"},{"type":"horizontal-stack","cards":[{"type":"tile","entity":"sensor.pm25","features":[{"type":"trend-graph"}]},{"type":"tile","entity":"sensor.hum","features":[{"type":"trend-graph"}]}]}]}
	]}]}]}`)
	h.applyStates(
		ch("switch.pc", namedSt("on", "PC")),
		ch("sensor.pc_power", st("294.2", map[string]any{"unit_of_measurement": "W"})),
		ch("fan.purifier", st("on", map[string]any{"percentage": 33})),
	)
	cards = pageCards(h.r, 0, 0)
	g0, g1 := cards[0].Group, cards[1].Group
	if !g0.HasHeader || g0.Header.Value != "" || !g0.HasHeadline || g0.Headline.Value != "294" || g0.Headline.Unit != " W" ||
		len(g0.Stats) != 1 || len(g0.Toggles) != 1 {
		t.Fatalf("group 0: %+v", g0)
	}
	if !g1.HasHeader || g1.HasHeadline || !g1.StatGraphs || len(g1.Stats) != 2 || g1.Header.Value != "33%" {
		t.Fatalf("group 1: %+v", g1)
	}
}

func TestTileColorsHumidityCurveAndRowBreaking(t *testing.T) {
	h := newHarness(t)
	h.applyLayout(`{"views":[{"type":"sections","sections":[{"cards":[{"type":"tile","entity":"switch.pc","color":"deep-purple"},{"type":"tile","entity":"sensor.hum","color":"#ff0000","features":[{"type":"trend-graph"}]},{"type":"tile","entity":"sensor.a","vertical":true,"grid_options":{"columns":4}},{"type":"tile","entity":"sensor.b","vertical":true,"grid_options":{"columns":4}},{"type":"tile","entity":"sensor.c","vertical":true,"grid_options":{"columns":4}}]}]}]}`)
	if len(h.r.pages[0].Sections[0].Rows) != 2 || len(h.r.pages[0].Sections[0].Rows[1].Cells) != 3 {
		t.Fatalf("expected 2 rows (2+3), got %d rows", len(h.r.pages[0].Sections[0].Rows))
	}
	now := float64(h.now.Unix())
	h.applyStates(ch("switch.pc", namedSt("on", "PC")), ch("sensor.hum", st("69", map[string]any{"unit_of_measurement": "%"})))
	h.c.Apply(ha.Update{Kind: ha.UpdateHistory, History: []ha.EntityHistory{{
		EntityID: "sensor.hum", Points: []ha.Point{{Time: now - 20*3600, State: "68"}, {Time: now - 3600, State: "69"}},
	}}})
	tiles := pageTiles(h.r, 0, 0)
	if tiles[0].Accent != 0x6e41ab || tiles[1].Accent != 0xff0000 {
		t.Fatalf("active tile accents: %x %x", tiles[0].Accent, tiles[1].Accent)
	}
	if !tiles[1].HasGraph || tiles[1].Graph.StartY < 0.4 || tiles[1].Graph.StartY > 0.6 {
		t.Fatalf("humidity curve not near middle: %+v", tiles[1].Graph)
	}
	h.applyStates(ch("switch.pc", namedSt("off", "PC")))
	if pageTiles(h.r, 0, 0)[0].Accent == 0x6e41ab {
		t.Fatalf("off switch should not keep configured color")
	}
}

func TestMediaArtProgressAndIdleCollapse(t *testing.T) {
	h := newHarness(t)
	h.applyLayout(`{"views":[
		{"type":"sections","sections":[{"cards":[{"type":"media-control","entity":"media_player.speaker"}]}]},
		{"cards":[{"type":"tile","entity":"light.desk"}]}
	]}`)
	playing := func(state string, pos, dur float64, pic string) *ha.EntityState {
		return st(state, map[string]any{
			"friendly_name": "Speaker", "media_title": "A Song", "media_artist": "A Band",
			"media_duration": dur, "media_position": pos,
			"media_position_updated_at": h.now.UTC().Format(time.RFC3339),
			"entity_picture":            pic,
		})
	}
	h.applyStates(ch("media_player.speaker", namedSt("idle", "Speaker")))
	if pageCards(h.r, 0, 0)[0].Media.Active {
		t.Fatalf("idle player should be inactive")
	}
	pic1 := "/api/media_player_proxy/media_player.speaker?cache=1"
	h.applyStates(ch("media_player.speaker", playing("playing", 30, 120, pic1)))
	m := pageCards(h.r, 0, 0)[0].Media
	if !m.Active || !m.Playing || math.Abs(float64(m.Position)-0.25) > 0.01 {
		t.Fatalf("playing media: %+v", m)
	}
	h.advance(time.Second)
	if pageCards(h.r, 0, 0)[0].Media.Position <= m.Position {
		t.Fatalf("progress did not advance")
	}
	h.c.ShowPage(1)
	if h.c.sched.mediaActive {
		t.Fatalf("media progress timer should stop on another page")
	}
	h.c.ShowPage(0)

	h.c.Apply(ha.Update{Kind: ha.UpdateArt, EntityID: "media_player.speaker", ArtURL: "/old", ArtBytes: makePNG(8, 6, color.RGBA{250, 250, 250, 255})})
	if pageCards(h.r, 0, 0)[0].Media.HasArt {
		t.Fatalf("stale art should be dropped")
	}
	h.c.Apply(ha.Update{Kind: ha.UpdateArt, EntityID: "media_player.speaker", ArtURL: pic1, ArtBytes: makePNG(8, 6, color.RGBA{250, 250, 250, 255})})
	m = pageCards(h.r, 0, 0)[0].Media
	if !m.HasArt || m.Art.Width != 6 || m.Art.Height != 6 || m.Tint.R() >= 140 {
		t.Fatalf("shaped art/tint: has=%v %dx%d tint=%x", m.HasArt, m.Art.Width, m.Art.Height, m.Tint)
	}
	h.c.Apply(ha.Update{Kind: ha.UpdateArt, EntityID: "media_player.speaker", ArtURL: pic1, ArtBytes: []byte("broken")})
	if pageCards(h.r, 0, 0)[0].Media.HasArt {
		t.Fatalf("broken art should fall back")
	}
	h.c.HandleEvent(Event{Kind: EventCardAction, Page: 0, Section: 0, Card: 0, Name: "media", Value: "media_play_pause"})
	if cmds := h.drainCmds(); len(cmds) != 1 || cmds[0].Service != "media_play_pause" {
		t.Fatalf("media action: %+v", cmds)
	}
}

func TestCalendarAndTodoCards(t *testing.T) {
	h := newHarness(t)
	h.applyLayout(`{"views":[
		{"type":"sections","sections":[{"cards":[
			{"type":"calendar","entities":["calendar.home","calendar.work"]},
			{"type":"todo-list","entity":"todo.list"}
		]}]},
		{"cards":[{"type":"tile","entity":"light.desk"}]}
	]}`)
	if cmds := h.drainCmds(); len(cmds) != 1 || cmds[0].Kind != ha.CommandCalendarWindow || !strings.HasPrefix(cmds[0].Start, "2026-11-01") {
		t.Fatalf("initial calendar window: %+v", cmds)
	}
	h.applyStates(ch("calendar.home", namedSt("off", "Home")), ch("calendar.work", namedSt("off", "Work")), ch("todo.list", namedSt("2", "Shopping")))
	h.c.Apply(ha.Update{Kind: ha.UpdateCalendarEvents, EntityID: "calendar.home", Events: map[string]any{"events": []any{
		map[string]any{"start": "2026-11-18", "end": "2026-11-19", "summary": "Dentist"},
		map[string]any{"start": "2026-11-20", "end": "2026-11-21", "summary": "Dinner"},
	}}})
	h.c.Apply(ha.Update{Kind: ha.UpdateCalendarEvents, EntityID: "calendar.work", Events: map[string]any{"events": []any{
		map[string]any{"start": "2026-11-18", "end": "2026-11-19", "summary": "Standup"},
	}}})

	cal := pageCards(h.r, 0, 0)[0].Calendar
	if len(cal.Days) != 35 || cal.Month != "November 2026" || !strings.HasPrefix(cal.Heading, "TODAY · ") ||
		len(cal.Days[17].Dots) != 2 || len(cal.Events) != 2 || len(cal.Upcoming) != 1 {
		t.Fatalf("calendar: month=%q days=%d heading=%q events=%d up=%d", cal.Month, len(cal.Days), cal.Heading, len(cal.Events), len(cal.Upcoming))
	}

	h.c.HandleEvent(Event{Kind: EventCardAction, Page: 0, Section: 0, Card: 0, Name: "month", Value: "1"})
	if pageCards(h.r, 0, 0)[0].Calendar.Month != "December 2026" {
		t.Fatalf("expected December 2026")
	}
	h.advance(60 * time.Second)
	if pageCards(h.r, 0, 0)[0].Calendar.Month != "December 2026" {
		t.Fatalf("60s refresh should preserve month")
	}
	h.c.ShowPage(1)
	if pageCards(h.r, 0, 0)[0].Calendar.Month != "November 2026" {
		t.Fatalf("page change should reset calendar to today")
	}

	h.c.ShowPage(0)
	h.drainCmds()
	h.c.Apply(ha.Update{Kind: ha.UpdateTodoItems, EntityID: "todo.list", Items: map[string]any{
		"items": []any{
			map[string]any{"uid": "1", "summary": "Milk", "status": "needs_action"},
			map[string]any{"uid": "2", "summary": "Bills", "status": "needs_action", "due": "2026-11-17"},
			map[string]any{"uid": "3", "summary": "Old", "status": "completed"},
		},
	}})
	td := pageCards(h.r, 0, 0)[1].Todo
	if td.Title != "Shopping" || td.Open != "2 open" || len(td.Items) != 2 || !td.Items[1].Late {
		t.Fatalf("todo: %+v", td)
	}
	h.c.HandleEvent(Event{Kind: EventCardAction, Page: 0, Section: 0, Card: 1, Name: "done", Value: "1"})
	h.c.HandleEvent(Event{Kind: EventCardAction, Page: 0, Section: 0, Card: 1, Name: "done", Value: "1"})
	if cmds := h.drainCmds(); len(cmds) != 1 || cmds[0].Service != "update_item" {
		t.Fatalf("tick should send once: %+v", cmds)
	}
	if !pageCards(h.r, 0, 0)[1].Todo.Items[0].Ticked || pageCards(h.r, 0, 0)[1].Todo.Open != "1 open" {
		t.Fatalf("optimistic tick not shown")
	}
	h.advance(60 * time.Second)
	if pageCards(h.r, 0, 0)[1].Todo.Items[0].Ticked {
		t.Fatalf("expired tick should revert to open")
	}
}

func TestNeighborLazyRefreshEvictionDiffAndCrossRowShortening(t *testing.T) {
	h := newHarness(t)
	h.applyLayout(`{"views":[{"title":"P0","cards":[{"type":"tile","entity":"sensor.t"},{"type":"tile","entity":"light.desk"},{"type":"tile","entity":"sensor.h"}]},{"title":"P1","cards":[{"type":"tile","entity":"light.b","name":"B"}]},{"title":"P2","cards":[{"type":"tile","entity":"fan.c","name":"C"}]},{"title":"P3","cards":[{"type":"tile","entity":"light.d","name":"D"}]}]}`)
	h.applyStates(
		ch("sensor.t", namedSt("21", "Purifier Temperature")),
		ch("sensor.h", namedSt("60", "Purifier Humidity")),
		ch("light.desk", namedSt("on", "Desk")),
		ch("light.b", namedSt("on", "B")),
		ch("fan.c", st("on", map[string]any{"percentage": 50})),
	)

	tiles := pageTiles(h.r, 0, 0)
	if tiles[0].Name != "Temperature" || tiles[1].Name != "Desk" || tiles[2].Name != "Humidity" {
		t.Fatalf("shortened names: %q %q %q", tiles[0].Name, tiles[1].Name, tiles[2].Name)
	}
	h.applyStates(ch("sensor.t", namedSt("21", "Kitchen Temperature")))
	tiles = pageTiles(h.r, 0, 0)
	if tiles[0].Name != "Kitchen Temperature" || tiles[2].Name != "Purifier Humidity" {
		t.Fatalf("re-shortened names: %q %q", tiles[0].Name, tiles[2].Name)
	}
	if h.r.updateCalls[2] != 0 || !h.r.pages[2].Moving || h.r.pages[2].Title != "P2" {
		t.Fatalf("page 2 state: calls=%d moving=%v title=%q", h.r.updateCalls[2], h.r.pages[2].Moving, h.r.pages[2].Title)
	}
	before := h.r.updateCalls[1]
	h.applyStates(ch("light.b", namedSt("on", "B")))
	if h.r.updateCalls[1] != before {
		t.Fatalf("unchanged page should skip UpdatePage: before=%d after=%d", before, h.r.updateCalls[1])
	}

	h.c.ShowPage(2)
	if !pageTiles(h.r, 2, 0)[0].On || !slices.Contains(h.r.evicted, 0) {
		t.Fatalf("show page 2: on=%v evicted=%v", pageTiles(h.r, 2, 0)[0].On, h.r.evicted)
	}

	// Non-blocking send drops when channel is full.
	full := make(chan ha.Command)
	c2 := NewController(newFakeRenderer(), full)
	raw, _ := json.Marshal(map[string]any{"views": []any{map[string]any{"cards": []any{map[string]any{"type": "tile", "entity": "light.a"}}}}})
	l, _ := dashboard.ParseLayout(raw)
	c2.Apply(ha.Update{Kind: ha.UpdateLayout, Layout: &l})
	c2.HandleEvent(Event{Kind: EventTap, Page: 0, Section: 0, Card: 0})
}

func TestActionFastNoFlash(t *testing.T) {
	h := newHarness(t)
	h.applyLayout(`{"views":[{"cards":[
		{"type":"tile","entity":"light.desk","name":"Desk"},
		{"type":"tile","entity":"light.locked","name":"Locked","tap_action":{"action":"none"}}
	]}]}`)
	h.applyStates(
		ch("light.desk", namedSt("off", "Desk")),
		ch("light.locked", namedSt("off", "Locked")),
	)

	// TapActionNone sends no command and leaves the action timer disarmed.
	h.c.HandleEvent(Event{Kind: EventTap, Page: 0, Section: 0, Card: 1})
	if cmds := h.drainCmds(); len(cmds) != 0 {
		t.Fatalf("TapActionNone should send 0 commands, got %+v", cmds)
	}
	if h.c.sched.actionActive {
		t.Fatalf("TapActionNone should not arm action timer")
	}

	// Fast ack -> state within 250ms never enters ActionBusy and disarms scheduler.
	updatesBefore := h.r.updateCalls[0]
	h.c.HandleEvent(Event{Kind: EventTap, Page: 0, Section: 0, Card: 0})
	cmds := h.drainCmds()
	if len(cmds) != 1 || cmds[0].Kind != ha.CommandTap || cmds[0].ActionID == 0 {
		t.Fatalf("expected tracked tap cmd, got %+v", cmds)
	}
	if pageTiles(h.r, 0, 0)[0].Action != ActionNone || h.r.updateCalls[0] != updatesBefore {
		t.Fatalf("t=0 should not flash or redraw: action=%v calls=%d/%d", pageTiles(h.r, 0, 0)[0].Action, h.r.updateCalls[0], updatesBefore)
	}
	h.advance(100 * time.Millisecond)
	if pageTiles(h.r, 0, 0)[0].Action != ActionNone {
		t.Fatalf("t=100ms should stay ActionNone, got %v", pageTiles(h.r, 0, 0)[0].Action)
	}
	h.c.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: cmds[0].ActionID, ActionOK: true})
	h.advance(50 * time.Millisecond)
	h.applyStates(ch("light.desk", namedSt("on", "Desk")))
	if tile := pageTiles(h.r, 0, 0)[0]; tile.Action != ActionNone || !tile.On {
		t.Fatalf("after fast state: action=%v on=%v", tile.Action, tile.On)
	}
	if h.c.sched.actionActive {
		t.Fatalf("action timer should disarm when no actions remain")
	}
	h.advance(300 * time.Millisecond)
	if pageTiles(h.r, 0, 0)[0].Action != ActionNone {
		t.Fatalf("completed fast action should never flash busy")
	}

	// Reverse order: UpdateStates arrives before UpdateActionResult within 250ms.
	h.c.HandleEvent(Event{Kind: EventTap, Page: 0, Section: 0, Card: 0})
	cmds = h.drainCmds()
	if len(cmds) != 1 || cmds[0].ActionID == 0 {
		t.Fatalf("expected second tracked tap cmd, got %+v", cmds)
	}
	h.advance(60 * time.Millisecond)
	h.applyStates(ch("light.desk", namedSt("off", "Desk")))
	h.advance(40 * time.Millisecond)
	h.c.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: cmds[0].ActionID, ActionOK: true})
	if pageTiles(h.r, 0, 0)[0].Action != ActionNone || h.c.sched.actionActive {
		t.Fatalf("reverse fast order should complete immediately: action=%v active=%v", pageTiles(h.r, 0, 0)[0].Action, h.c.sched.actionActive)
	}
}

func TestActionBusyAndConfirmGrace(t *testing.T) {
	h := newHarness(t)
	h.applyLayout(`{"views":[{"type":"sections","sections":[{"cards":[
		{"type":"tile","entity":"light.desk","name":"Desk"},
		{"type":"grid","columns":2,"cards":[
			{"type":"tile","entity":"switch.pc","name":"PC"},
			{"type":"tile","entity":"switch.sock","name":"Socket"}
		]},
		{"type":"media-control","entity":"media_player.speaker"},
		{"type":"todo-list","entity":"todo.list"}
	]}]}]}`)
	h.applyStates(
		ch("light.desk", namedSt("off", "Desk")),
		ch("switch.pc", namedSt("off", "PC")),
		ch("switch.sock", namedSt("off", "Socket")),
		ch("media_player.speaker", st("paused", map[string]any{"friendly_name": "Speaker", "media_title": "Song"})),
		ch("todo.list", namedSt("2", "Tasks")),
	)
	h.c.Apply(ha.Update{Kind: ha.UpdateTodoItems, EntityID: "todo.list", Items: map[string]any{
		"items": []any{
			map[string]any{"uid": "u1", "summary": "First", "status": "needs_action"},
			map[string]any{"uid": "u2", "summary": "Second", "status": "needs_action"},
		},
	}})

	// 1. Tile toggle: promotes at 250ms, stays busy through 750ms grace after ack, then clears silently.
	h.c.HandleEvent(Event{Kind: EventTap, Page: 0, Section: 0, Card: 0})
	id := h.drainCmds()[0].ActionID
	h.advance(249 * time.Millisecond)
	if pageTiles(h.r, 0, 0)[0].Action != ActionNone {
		t.Fatalf("should stay ActionNone at 249ms")
	}
	h.advance(1 * time.Millisecond)
	if pageTiles(h.r, 0, 0)[0].Action != ActionBusy {
		t.Fatalf("should promote to ActionBusy at 250ms, got %v", pageTiles(h.r, 0, 0)[0].Action)
	}
	h.advance(50 * time.Millisecond)
	h.c.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: id, ActionOK: true})
	h.advance(749 * time.Millisecond)
	if pageTiles(h.r, 0, 0)[0].Action != ActionBusy {
		t.Fatalf("should stay ActionBusy during 750ms confirmation grace")
	}
	h.advance(1 * time.Millisecond)
	if tile := pageTiles(h.r, 0, 0)[0]; tile.Action != ActionNone || tile.ActionMsg != "" {
		t.Fatalf("grace expiry should clear silently as success, got action=%v msg=%q", tile.Action, tile.ActionMsg)
	}
	if h.c.sched.actionActive {
		t.Fatalf("scheduler should disarm after grace expiry")
	}

	// 2. Tile toggle clears early when UpdateStates arrives inside confirmation grace.
	h.c.HandleEvent(Event{Kind: EventTap, Page: 0, Section: 0, Card: 0})
	id = h.drainCmds()[0].ActionID
	h.advance(250 * time.Millisecond)
	h.c.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: id, ActionOK: true})
	h.advance(100 * time.Millisecond)
	h.applyStates(ch("light.desk", namedSt("on", "Desk")))
	if pageTiles(h.r, 0, 0)[0].Action != ActionNone || h.c.sched.actionActive {
		t.Fatalf("UpdateStates inside grace should clear immediately")
	}

	// 3. Group card header & toggle + media play_pause project busy correctly.
	h.c.HandleEvent(Event{Kind: EventTap, Page: 0, Section: 0, Card: 1})
	gHeaderID := h.drainCmds()[0].ActionID
	h.c.HandleEvent(Event{Kind: EventTap, Page: 0, Section: 0, Card: 2})
	gToggleID := h.drainCmds()[0].ActionID
	h.c.HandleEvent(Event{Kind: EventCardAction, Page: 0, Section: 0, Card: 3, Name: "media", Value: "media_play_pause"})
	mediaID := h.drainCmds()[0].ActionID
	h.advance(250 * time.Millisecond)
	cards := pageCards(h.r, 0, 0)
	if cards[1].Group.Header.Action != ActionBusy || cards[1].Group.Toggles[0].Action != ActionBusy {
		t.Fatalf("group actions not busy: header=%v toggle=%v", cards[1].Group.Header.Action, cards[1].Group.Toggles[0].Action)
	}
	if cards[2].Media.PlayAction != ActionBusy || cards[2].Media.PrevAction != ActionNone || cards[2].Media.NextAction != ActionNone {
		t.Fatalf("media play_pause busy mismatch: %+v", cards[2].Media)
	}
	h.c.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: gHeaderID, ActionOK: true})
	h.c.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: gToggleID, ActionOK: true})
	h.c.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: mediaID, ActionOK: true})
	h.applyStates(
		ch("switch.pc", namedSt("on", "PC")),
		ch("switch.sock", namedSt("on", "Socket")),
		ch("media_player.speaker", st("playing", map[string]any{"friendly_name": "Speaker", "media_title": "Song"})),
	)
	cards = pageCards(h.r, 0, 0)
	if cards[1].Group.Header.Action != ActionNone || cards[1].Group.Toggles[0].Action != ActionNone || cards[2].Media.PlayAction != ActionNone {
		t.Fatalf("expected group and media actions cleared")
	}

	// 4. To-do item uses 1000ms grace and clears early when UpdateTodoItems removes its UID (preserving sibling tick).
	h.c.HandleEvent(Event{Kind: EventCardAction, Page: 0, Section: 0, Card: 4, Name: "done", Value: "u1"})
	todoID1 := h.drainCmds()[0].ActionID
	h.c.HandleEvent(Event{Kind: EventCardAction, Page: 0, Section: 0, Card: 4, Name: "done", Value: "u2"})
	todoID2 := h.drainCmds()[0].ActionID
	h.advance(250 * time.Millisecond)
	td := pageCards(h.r, 0, 0)[3].Todo
	if td.Items[0].Action != ActionBusy || td.Items[1].Action != ActionBusy {
		t.Fatalf("expected both todo items busy: %+v", td.Items)
	}
	h.c.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: todoID1, ActionOK: true})
	h.c.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: todoID2, ActionOK: true})
	// UpdateTodoItems removes u1 while u2 stays open: u2 must retain Ticked and ActionBusy.
	h.c.Apply(ha.Update{Kind: ha.UpdateTodoItems, EntityID: "todo.list", Items: map[string]any{
		"items": []any{
			map[string]any{"uid": "u1", "summary": "First", "status": "completed"},
			map[string]any{"uid": "u2", "summary": "Second", "status": "needs_action"},
		},
	}})
	td = pageCards(h.r, 0, 0)[3].Todo
	if len(td.Items) != 1 || td.Items[0].UID != "u2" || !td.Items[0].Ticked || td.Items[0].Action != ActionBusy {
		t.Fatalf("sibling u2 should stay ticked and busy: %+v", td.Items)
	}
	h.advance(900 * time.Millisecond)
	if pageCards(h.r, 0, 0)[3].Todo.Items[0].Action != ActionBusy {
		t.Fatalf("todo grace should last 1000ms (still busy at 900ms)")
	}
	h.advance(100 * time.Millisecond)
	if pageCards(h.r, 0, 0)[3].Todo.Items[0].Action != ActionNone || h.c.sched.actionActive {
		t.Fatalf("todo grace should clear silently at 1000ms")
	}
}

func TestActionStatelessClearsOnAck(t *testing.T) {
	h := newHarness(t)
	h.applyLayout(`{"views":[{"type":"sections","sections":[{"cards":[
		{"type":"tile","entity":"script.goodnight","name":"Goodnight","tap_action":{"action":"perform-action","perform_action":"script.turn_on"}},
		{"type":"media-control","entity":"media_player.speaker"},
		{"type":"tile","entity":"light.neon","name":"Neon"},
		{"type":"tile","entity":"fan.purifier","name":"Purifier"},
		{"type":"weather-forecast","entity":"weather.home"}
	]}]}]}`)
	h.applyStates(
		ch("script.goodnight", namedSt("off", "Goodnight")),
		ch("media_player.speaker", st("playing", map[string]any{"friendly_name": "Speaker", "media_title": "Song"})),
		ch("light.neon", st("on", map[string]any{"brightness": 128, "supported_color_modes": []any{"hs"}, "color_mode": "hs", "hs_color": []any{0.0, 100.0}})),
		ch("fan.purifier", st("on", map[string]any{"friendly_name": "Purifier", "preset_modes": []any{"Auto", "Sleep"}, "preset_mode": "Auto", "percentage": 33})),
		ch("weather.home", st("sunny", map[string]any{"temperature": 21.5, "temperature_unit": "°C"})),
	)

	// Weather sheet initializes PresetTarget and SwatchTarget to -1.
	h.c.HandleEvent(Event{Kind: EventHold, Page: 0, Section: 0, Card: 4})
	if h.r.sheet.PresetTarget != -1 || h.r.sheet.SwatchTarget != -1 {
		t.Fatalf("weather sheet targets = (%d, %d), want (-1, -1)", h.r.sheet.PresetTarget, h.r.sheet.SwatchTarget)
	}
	h.c.HandleEvent(Event{Kind: EventSheetClosed})

	// 1. TapActionCall tile clears immediately on ack without waiting for state change.
	h.c.HandleEvent(Event{Kind: EventTap, Page: 0, Section: 0, Card: 0})
	callID := h.drainCmds()[0].ActionID
	h.advance(250 * time.Millisecond)
	if pageTiles(h.r, 0, 0)[0].Action != ActionBusy {
		t.Fatalf("TapActionCall should be busy at 250ms")
	}
	h.c.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: callID, ActionOK: true})
	if pageTiles(h.r, 0, 0)[0].Action != ActionNone || h.c.sched.actionActive {
		t.Fatalf("TapActionCall should clear immediately on ack")
	}

	// 2. Media prev/next skip buttons clear immediately on ack.
	h.c.HandleEvent(Event{Kind: EventCardAction, Page: 0, Section: 0, Card: 1, Name: "media", Value: "media_next_track"})
	nextID := h.drainCmds()[0].ActionID
	h.c.HandleEvent(Event{Kind: EventCardAction, Page: 0, Section: 0, Card: 1, Name: "media", Value: "media_previous_track"})
	prevID := h.drainCmds()[0].ActionID
	h.advance(250 * time.Millisecond)
	m := pageCards(h.r, 0, 0)[1].Media
	if m.NextAction != ActionBusy || m.PrevAction != ActionBusy || m.PlayAction != ActionNone {
		t.Fatalf("media skip busy mismatch: %+v", m)
	}
	h.c.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: nextID, ActionOK: true})
	h.c.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: prevID, ActionOK: true})
	m = pageCards(h.r, 0, 0)[1].Media
	if m.NextAction != ActionNone || m.PrevAction != ActionNone || h.c.sched.actionActive {
		t.Fatalf("media skip should clear immediately on ack: %+v", m)
	}

	// 3. Light sheet level & swatch clear immediately on ack and track SwatchTarget.
	h.c.HandleEvent(Event{Kind: EventHold, Page: 0, Section: 0, Card: 2})
	h.drainCmds()
	if h.r.sheet.PresetTarget != -1 || h.r.sheet.SwatchTarget != -1 {
		t.Fatalf("entity sheet targets = (%d, %d), want (-1, -1)", h.r.sheet.PresetTarget, h.r.sheet.SwatchTarget)
	}
	h.c.HandleEvent(Event{Kind: EventSheetLevel, Level: 0.75})
	lvlID := h.drainCmds()[0].ActionID
	h.c.HandleEvent(Event{Kind: EventSheetSwatch, Index: 2})
	swID := h.drainCmds()[0].ActionID
	h.advance(250 * time.Millisecond)
	if h.r.sheet.LevelAction != ActionBusy || h.r.sheet.SwatchAction != ActionBusy || h.r.sheet.SwatchTarget != 2 {
		t.Fatalf("light sheet busy state mismatch: lvl=%v sw=%v target=%d", h.r.sheet.LevelAction, h.r.sheet.SwatchAction, h.r.sheet.SwatchTarget)
	}
	h.c.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: lvlID, ActionOK: true})
	h.c.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: swID, ActionOK: true})
	if h.r.sheet.LevelAction != ActionNone || h.r.sheet.SwatchAction != ActionNone || h.r.sheet.SwatchTarget != -1 || h.c.sched.actionActive {
		t.Fatalf("light sheet actions should clear immediately on ack: %+v", h.r.sheet)
	}

	// 4. Fan sheet preset clears immediately on ack and tracks PresetTarget.
	h.c.HandleEvent(Event{Kind: EventHold, Page: 0, Section: 0, Card: 3})
	h.drainCmds()
	h.c.HandleEvent(Event{Kind: EventSheetPreset, Index: 1})
	presetID := h.drainCmds()[0].ActionID
	h.advance(250 * time.Millisecond)
	if h.r.sheet.PresetAction != ActionBusy || h.r.sheet.PresetTarget != 1 {
		t.Fatalf("fan preset busy mismatch: action=%v target=%d", h.r.sheet.PresetAction, h.r.sheet.PresetTarget)
	}
	h.c.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: presetID, ActionOK: true})
	if h.r.sheet.PresetAction != ActionNone || h.r.sheet.PresetTarget != -1 || h.c.sched.actionActive {
		t.Fatalf("fan preset should clear immediately on ack: action=%v target=%d", h.r.sheet.PresetAction, h.r.sheet.PresetTarget)
	}
}

func TestActionErrorRollbackAndAutoClear(t *testing.T) {
	h := newHarness(t)
	h.applyLayout(`{"views":[{"type":"sections","sections":[{"cards":[
		{"type":"tile","entity":"light.desk","name":"Desk"},
		{"type":"todo-list","entity":"todo.list"}
	]}]}]}`)
	h.applyStates(
		ch("light.desk", st("on", map[string]any{"friendly_name": "Desk", "brightness": 128})),
		ch("todo.list", namedSt("2", "Tasks")),
	)
	h.c.Apply(ha.Update{Kind: ha.UpdateTodoItems, EntityID: "todo.list", Items: map[string]any{
		"items": []any{
			map[string]any{"uid": "u1", "summary": "Milk", "status": "needs_action"},
			map[string]any{"uid": "u2", "summary": "Bread", "status": "needs_action"},
		},
	}})

	// 1. Tile error maps generic reason -> "Failed", auto-clears at +2500ms.
	h.c.HandleEvent(Event{Kind: EventTap, Page: 0, Section: 0, Card: 0})
	id := h.drainCmds()[0].ActionID
	h.c.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: id, ActionOK: false, ActionErr: "home_assistant_error"})
	tile := pageTiles(h.r, 0, 0)[0]
	if tile.Action != ActionError || tile.ActionMsg != "Failed" {
		t.Fatalf("tile error = (%v, %q), want (ActionError, Failed)", tile.Action, tile.ActionMsg)
	}
	h.advance(2499 * time.Millisecond)
	if pageTiles(h.r, 0, 0)[0].Action != ActionError {
		t.Fatalf("tile error cleared too early at 2499ms")
	}
	h.advance(1 * time.Millisecond)
	tile = pageTiles(h.r, 0, 0)[0]
	if tile.Action != ActionNone || tile.ActionMsg != "" || h.c.sched.actionActive {
		t.Fatalf("tile error should auto-clear at 2500ms: action=%v msg=%q active=%v", tile.Action, tile.ActionMsg, h.c.sched.actionActive)
	}

	// Offline/Disconnected/Auth failed all map to "Offline".
	for _, reason := range []string{"Offline", "Disconnected", "Auth failed"} {
		h.c.HandleEvent(Event{Kind: EventTap, Page: 0, Section: 0, Card: 0})
		id = h.drainCmds()[0].ActionID
		h.c.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: id, ActionOK: false, ActionErr: reason})
		if got := pageTiles(h.r, 0, 0)[0].ActionMsg; got != "Offline" {
			t.Fatalf("reason %q mapped to %q, want Offline", reason, got)
		}
		h.advance(2500 * time.Millisecond)
	}

	// 2. To-do failure rolls back ONLY the failed UID and preserves sibling ticked item.
	h.c.HandleEvent(Event{Kind: EventCardAction, Page: 0, Section: 0, Card: 1, Name: "done", Value: "u1"})
	id1 := h.drainCmds()[0].ActionID
	h.c.HandleEvent(Event{Kind: EventCardAction, Page: 0, Section: 0, Card: 1, Name: "done", Value: "u2"})
	id2 := h.drainCmds()[0].ActionID
	h.c.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: id1, ActionOK: false, ActionErr: "Refused"})
	td := pageCards(h.r, 0, 0)[1].Todo
	if td.Items[0].Ticked || td.Items[0].Action != ActionError {
		t.Fatalf("failed todo u1 should roll back and show error: %+v", td.Items[0])
	}
	if !td.Items[1].Ticked || td.Items[1].Action == ActionError || td.Open != "1 open" {
		t.Fatalf("sibling todo u2 must stay ticked: items=%+v open=%q", td.Items, td.Open)
	}
	h.c.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: id2, ActionOK: true})
	h.advance(2500 * time.Millisecond)
	td = pageCards(h.r, 0, 0)[1].Todo
	if td.Items[0].Action != ActionNone || !td.Items[1].Ticked {
		t.Fatalf("after u1 error auto-clear: %+v", td.Items)
	}

	// 3. Sheet slider failure resets to authoritative HA state and sets ActionError, auto-clearing at +2500ms.
	h.c.HandleEvent(Event{Kind: EventHold, Page: 0, Section: 0, Card: 0})
	h.drainCmds()
	authLevel := h.r.sheet.Level
	h.c.HandleEvent(Event{Kind: EventSheetLevel, Level: 0.9})
	lvlID := h.drainCmds()[0].ActionID
	h.c.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: lvlID, ActionOK: false, ActionErr: "home_assistant_error"})
	if h.r.sheet.LevelAction != ActionError || h.r.sheet.ActionError != "Action failed · try again" || h.r.sheet.Level != authLevel {
		t.Fatalf("sheet error rollback mismatch: action=%v err=%q level=%v want=%v", h.r.sheet.LevelAction, h.r.sheet.ActionError, h.r.sheet.Level, authLevel)
	}
	h.advance(2500 * time.Millisecond)
	if h.r.sheet.LevelAction != ActionNone || h.r.sheet.ActionError != "" {
		t.Fatalf("sheet error should auto-clear at 2500ms: action=%v err=%q", h.r.sheet.LevelAction, h.r.sheet.ActionError)
	}

	// 4. Dropped command on full channel immediately fails tile & rolls back to-do tick.
	now := time.Date(2026, time.November, 18, 12, 0, 0, 0, time.Local)
	r2 := newFakeRenderer()
	c2 := NewController(r2, make(chan ha.Command), WithClock(func() time.Time { return now }))
	l, err := dashboard.ParseLayout([]byte(`{"views":[{"type":"sections","sections":[{"cards":[
		{"type":"tile","entity":"light.desk","name":"Desk"},
		{"type":"todo-list","entity":"todo.list"}
	]}]}]}`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	c2.Apply(ha.Update{Kind: ha.UpdateLayout, Layout: &l})
	c2.Apply(ha.Update{Kind: ha.UpdateTodoItems, EntityID: "todo.list", Items: map[string]any{
		"items": []any{map[string]any{"uid": "u1", "summary": "Milk", "status": "needs_action"}},
	}})
	c2.HandleEvent(Event{Kind: EventTap, Page: 0, Section: 0, Card: 0})
	if got := pageTiles(r2, 0, 0)[0]; got.Action != ActionError || got.ActionMsg != "Failed" {
		t.Fatalf("full channel tap should immediately fail: action=%v msg=%q", got.Action, got.ActionMsg)
	}
	c2.HandleEvent(Event{Kind: EventCardAction, Page: 0, Section: 0, Card: 1, Name: "done", Value: "u1"})
	if got := pageCards(r2, 0, 0)[1].Todo.Items[0]; got.Ticked || got.Action != ActionError {
		t.Fatalf("full channel todo should immediately roll back and error: %+v", got)
	}
}

func TestActionSupersedeAndToggleGuard(t *testing.T) {
	h := newHarness(t)
	h.applyLayout(`{"views":[{"type":"sections","sections":[{"cards":[
		{"type":"tile","entity":"light.desk","name":"Desk"},
		{"type":"tile","entity":"script.scene","name":"Scene","tap_action":{"action":"call-service","service":"script.turn_on"}},
		{"type":"media-control","entity":"media_player.speaker"}
	]}]}]}`)
	h.applyStates(
		ch("light.desk", st("on", map[string]any{"friendly_name": "Desk", "brightness": 128, "supported_color_modes": []any{"hs"}, "color_mode": "hs", "hs_color": []any{0.0, 100.0}})),
		ch("script.scene", namedSt("off", "Scene")),
		ch("media_player.speaker", st("playing", map[string]any{"friendly_name": "Speaker", "media_title": "Song"})),
	)

	// 1. Toggle ignores taps while queued or busy, but tapping during phaseError clears error and retries.
	h.c.HandleEvent(Event{Kind: EventTap, Page: 0, Section: 0, Card: 0})
	cmds := h.drainCmds()
	if len(cmds) != 1 {
		t.Fatalf("expected 1 initial tap cmd, got %d", len(cmds))
	}
	id1 := cmds[0].ActionID
	h.c.HandleEvent(Event{Kind: EventTap, Page: 0, Section: 0, Card: 0}) // while queued
	if cmds = h.drainCmds(); len(cmds) != 0 {
		t.Fatalf("bounce tap while queued should be ignored, got %+v", cmds)
	}
	h.advance(250 * time.Millisecond)
	h.c.HandleEvent(Event{Kind: EventTap, Page: 0, Section: 0, Card: 0}) // while busy
	if cmds = h.drainCmds(); len(cmds) != 0 {
		t.Fatalf("bounce tap while busy should be ignored, got %+v", cmds)
	}
	// Fail id1, then tap immediately while in phaseError.
	h.c.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: id1, ActionOK: false, ActionErr: "Refused"})
	if pageTiles(h.r, 0, 0)[0].Action != ActionError {
		t.Fatalf("expected ActionError before retry")
	}
	h.c.HandleEvent(Event{Kind: EventTap, Page: 0, Section: 0, Card: 0})
	cmds = h.drainCmds()
	if len(cmds) != 1 || cmds[0].ActionID == id1 {
		t.Fatalf("retry during error should send fresh ActionID, got %+v", cmds)
	}
	if pageTiles(h.r, 0, 0)[0].Action != ActionNone {
		t.Fatalf("retry during error should clear ActionError immediately, got %v", pageTiles(h.r, 0, 0)[0].Action)
	}
	h.c.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: cmds[0].ActionID, ActionOK: true})
	h.applyStates(ch("light.desk", st("off", map[string]any{"friendly_name": "Desk"})))

	// 2. Media play_pause bounce guard vs media_next_track supersede.
	h.c.HandleEvent(Event{Kind: EventCardAction, Page: 0, Section: 0, Card: 2, Name: "media", Value: "media_play_pause"})
	h.c.HandleEvent(Event{Kind: EventCardAction, Page: 0, Section: 0, Card: 2, Name: "media", Value: "media_play_pause"})
	if cmds = h.drainCmds(); len(cmds) != 1 {
		t.Fatalf("media_play_pause should guard double-tap, got %+v", cmds)
	}
	playID := cmds[0].ActionID
	h.c.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: playID, ActionOK: true})
	h.applyStates(ch("media_player.speaker", st("paused", map[string]any{"friendly_name": "Speaker", "media_title": "Song"})))

	h.c.HandleEvent(Event{Kind: EventCardAction, Page: 0, Section: 0, Card: 2, Name: "media", Value: "media_next_track"})
	skip1 := h.drainCmds()[0].ActionID
	h.advance(250 * time.Millisecond)
	h.c.HandleEvent(Event{Kind: EventCardAction, Page: 0, Section: 0, Card: 2, Name: "media", Value: "media_next_track"})
	skip2 := h.drainCmds()[0].ActionID
	if skip2 == skip1 {
		t.Fatalf("superseding media_next_track should allocate new ActionID")
	}
	// Stale failure for skip1 must be ignored.
	h.c.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: skip1, ActionOK: false, ActionErr: "Refused"})
	if pageCards(h.r, 0, 0)[2].Media.NextAction != ActionNone {
		t.Fatalf("stale skip1 error should be ignored, got %v", pageCards(h.r, 0, 0)[2].Media.NextAction)
	}
	h.c.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: skip2, ActionOK: true})

	// 3. TapActionCall supersedes and ignores stale result.
	h.c.HandleEvent(Event{Kind: EventTap, Page: 0, Section: 0, Card: 1})
	call1 := h.drainCmds()[0].ActionID
	h.c.HandleEvent(Event{Kind: EventTap, Page: 0, Section: 0, Card: 1})
	call2 := h.drainCmds()[0].ActionID
	if call2 == call1 {
		t.Fatalf("TapActionCall should supersede")
	}
	h.c.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: call1, ActionOK: false, ActionErr: "Refused"})
	if pageTiles(h.r, 0, 0)[1].Action != ActionNone {
		t.Fatalf("stale call1 error should be ignored")
	}
	h.c.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: call2, ActionOK: true})

	// 4. Sheet power toggle guards bounce; sheet level & swatch supersede and ignore stale results.
	h.c.HandleEvent(Event{Kind: EventHold, Page: 0, Section: 0, Card: 0})
	h.drainCmds()
	h.c.HandleEvent(Event{Kind: EventSheetToggle})
	h.c.HandleEvent(Event{Kind: EventSheetToggle})
	if cmds = h.drainCmds(); len(cmds) != 1 {
		t.Fatalf("EventSheetToggle should guard double-tap, got %+v", cmds)
	}
	h.c.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: cmds[0].ActionID, ActionOK: true})
	h.applyStates(ch("light.desk", st("on", map[string]any{"friendly_name": "Desk", "brightness": 128, "supported_color_modes": []any{"hs"}, "color_mode": "hs", "hs_color": []any{0.0, 100.0}})))

	h.c.HandleEvent(Event{Kind: EventSheetLevel, Level: 0.3})
	lvl1 := h.drainCmds()[0].ActionID
	h.advance(250 * time.Millisecond)
	if h.r.sheet.LevelAction != ActionBusy {
		t.Fatalf("expected sheet level busy before supersede")
	}
	h.c.HandleEvent(Event{Kind: EventSheetLevel, Level: 0.8})
	lvl2 := h.drainCmds()[0].ActionID
	if lvl2 == lvl1 || h.r.sheet.LevelAction != ActionNone {
		t.Fatalf("superseding level should reset busy to queued: id=%d/%d action=%v", lvl1, lvl2, h.r.sheet.LevelAction)
	}
	h.c.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: lvl1, ActionOK: false, ActionErr: "Refused"})
	if h.r.sheet.LevelAction != ActionNone || h.r.sheet.ActionError != "" {
		t.Fatalf("stale sheet level error should be ignored")
	}
	h.c.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: lvl2, ActionOK: true})

	h.c.HandleEvent(Event{Kind: EventSheetSwatch, Index: 0})
	sw1 := h.drainCmds()[0].ActionID
	h.c.HandleEvent(Event{Kind: EventSheetSwatch, Index: 3})
	sw2 := h.drainCmds()[0].ActionID
	h.advance(250 * time.Millisecond)
	if h.r.sheet.SwatchAction != ActionBusy || h.r.sheet.SwatchTarget != 3 {
		t.Fatalf("superseded swatch target mismatch: action=%v target=%d", h.r.sheet.SwatchAction, h.r.sheet.SwatchTarget)
	}
	h.c.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: sw1, ActionOK: false, ActionErr: "Refused"})
	if h.r.sheet.SwatchAction != ActionBusy || h.r.sheet.SwatchTarget != 3 {
		t.Fatalf("stale swatch error should be ignored")
	}
	h.c.Apply(ha.Update{Kind: ha.UpdateActionResult, ActionID: sw2, ActionOK: true})
}

func TestActionDisconnectAndTimeout(t *testing.T) {
	h := newHarness(t)
	h.applyLayout(`{"views":[{"type":"sections","sections":[{"cards":[
		{"type":"tile","entity":"light.desk","name":"Desk"},
		{"type":"todo-list","entity":"todo.list"}
	]}]}]}`)
	h.applyStates(
		ch("light.desk", st("on", map[string]any{"friendly_name": "Desk", "brightness": 128})),
		ch("todo.list", namedSt("1", "Tasks")),
	)
	h.c.Apply(ha.Update{Kind: ha.UpdateTodoItems, EntityID: "todo.list", Items: map[string]any{
		"items": []any{map[string]any{"uid": "u1", "summary": "Milk", "status": "needs_action"}},
	}})

	// 1. Hard 8s timeout while !ackReceived transitions tile and sheet to ActionError ("Timed out") and auto-clears at +2.5s.
	h.c.HandleEvent(Event{Kind: EventTap, Page: 0, Section: 0, Card: 0})
	h.drainCmds()
	h.c.HandleEvent(Event{Kind: EventHold, Page: 0, Section: 0, Card: 0})
	h.drainCmds()
	h.c.HandleEvent(Event{Kind: EventSheetToggle})
	h.drainCmds()

	h.advance(250 * time.Millisecond)
	if pageTiles(h.r, 0, 0)[0].Action != ActionBusy || h.r.sheet.PowerAction != ActionBusy {
		t.Fatalf("expected busy at 250ms: tile=%v sheet=%v", pageTiles(h.r, 0, 0)[0].Action, h.r.sheet.PowerAction)
	}
	h.advance(7749 * time.Millisecond)
	if pageTiles(h.r, 0, 0)[0].Action != ActionBusy || h.r.sheet.PowerAction != ActionBusy {
		t.Fatalf("should stay busy at 7999ms")
	}
	h.advance(1 * time.Millisecond)
	tile := pageTiles(h.r, 0, 0)[0]
	if tile.Action != ActionError || tile.ActionMsg != "Timed out" {
		t.Fatalf("tile timeout = (%v, %q), want (ActionError, Timed out)", tile.Action, tile.ActionMsg)
	}
	if h.r.sheet.PowerAction != ActionError || h.r.sheet.ActionError != "Timed out" {
		t.Fatalf("sheet timeout = (%v, %q), want (ActionError, Timed out)", h.r.sheet.PowerAction, h.r.sheet.ActionError)
	}
	h.advance(2500 * time.Millisecond)
	if pageTiles(h.r, 0, 0)[0].Action != ActionNone || h.r.sheet.PowerAction != ActionNone || h.r.sheet.ActionError != "" || h.c.sched.actionActive {
		t.Fatalf("timeout error should auto-clear at +2500ms")
	}

	// 2. Non-connected UpdateConnection immediately fails all active actions with "Offline" and rolls back to-do ticks.
	for _, connKind := range []ha.ConnectionKind{ha.ConnectionRetrying, ha.ConnectionAuthFailed, ha.ConnectionConnecting} {
		h.c.HandleEvent(Event{Kind: EventTap, Page: 0, Section: 0, Card: 0})
		h.c.HandleEvent(Event{Kind: EventCardAction, Page: 0, Section: 0, Card: 1, Name: "done", Value: "u1"})
		h.c.HandleEvent(Event{Kind: EventSheetToggle})
		h.drainCmds()

		h.c.Apply(ha.Update{Kind: ha.UpdateConnection, Connection: ha.ConnectionState{Kind: connKind, Seconds: 3}})
		if got := pageTiles(h.r, 0, 0)[0]; got.Action != ActionError || got.ActionMsg != "Offline" {
			t.Fatalf("connKind=%v tile = (%v, %q), want Offline", connKind, got.Action, got.ActionMsg)
		}
		if got := pageCards(h.r, 0, 0)[1].Todo.Items[0]; got.Ticked || got.Action != ActionError {
			t.Fatalf("connKind=%v todo should roll back and error: %+v", connKind, got)
		}
		if h.r.sheet.PowerAction != ActionError || h.r.sheet.ActionError != "Offline" {
			t.Fatalf("connKind=%v sheet = (%v, %q), want Offline", connKind, h.r.sheet.PowerAction, h.r.sheet.ActionError)
		}
		h.advance(2500 * time.Millisecond)
	}

	// 3. Layout update clears scopeCard actions.
	h.c.HandleEvent(Event{Kind: EventTap, Page: 0, Section: 0, Card: 0})
	h.drainCmds()
	h.advance(250 * time.Millisecond)
	if pageTiles(h.r, 0, 0)[0].Action != ActionBusy {
		t.Fatalf("expected busy before layout change")
	}
	h.applyLayout(`{"views":[{"type":"sections","sections":[{"cards":[{"type":"tile","entity":"light.desk","name":"Desk"}]}]}]}`)
	if pageTiles(h.r, 0, 0)[0].Action != ActionNone || h.c.sched.actionActive {
		t.Fatalf("applyLayout should clear scopeCard actions: action=%v active=%v", pageTiles(h.r, 0, 0)[0].Action, h.c.sched.actionActive)
	}
}
