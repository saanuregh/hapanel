package dashboard

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func loadFixture(t *testing.T, name string) []byte {
	t.Helper()
	path := filepath.Join("..", "..", "tests", "dashboards", name)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixture %s: %v", path, err)
	}
	return data
}

func mustParse(t *testing.T, raw string) Layout {
	t.Helper()
	layout, err := ParseLayout([]byte(raw))
	if err != nil {
		t.Fatalf("ParseLayout failed: %v", err)
	}
	return layout
}

func tileCard(entityID, name string, action TapAction) Card {
	return Card{
		Kind: CardTile,
		Tile: &Tile{
			EntityID: entityID,
			Name:     name,
			Action:   action,
		},
	}
}

func sectionIDs(s Section) []string {
	var ids []string
	for _, c := range s.Cards {
		ids = append(ids, c.EntityIDs()...)
	}
	return ids
}

func sectionActions(t *testing.T, s Section) []TapAction {
	t.Helper()
	out := make([]TapAction, len(s.Cards))
	for i, c := range s.Cards {
		if c.Kind != CardTile || c.Tile == nil {
			t.Fatalf("card %d is not a tile: %+v", i, c)
		}
		out[i] = c.Tile.Action
	}
	return out
}

type placeTuple struct {
	cols    float32
	newRow  bool
	endsRow bool
}

func pagePlaces(l Layout) []placeTuple {
	var out []placeTuple
	for _, s := range l.Pages[0].Sections {
		for _, p := range s.Places {
			out = append(out, placeTuple{p.Columns, p.NewRow, p.EndsRow})
		}
	}
	return out
}

func assertLayoutError(t *testing.T, err error, wantKind LayoutErrorKind) {
	t.Helper()
	var le *LayoutError
	if !errors.As(err, &le) {
		t.Fatalf("expected *LayoutError(%d), got %T (%v)", wantKind, err, err)
	}
	if le.Kind != wantKind {
		t.Fatalf("expected LayoutErrorKind %d, got %d (%v)", wantKind, le.Kind, le)
	}
}

func TestMasonryViewIsOneUntitledSection(t *testing.T) {
	layout, err := ParseLayout(loadFixture(t, "masonry.json"))
	if err != nil {
		t.Fatalf("ParseLayout(masonry.json): %v", err)
	}
	want := []Section{{
		Title:      "",
		LargeTitle: false,
		Cards: []Card{
			tileCard("light.kitchen", "Kitchen", TapAction{Kind: TapActionToggle}),
			tileCard("switch.fan_plug", "", TapAction{Kind: TapActionToggle}),
			tileCard("light.bedroom", "", TapAction{Kind: TapActionToggle}),
			{Kind: CardWeather, Weather: &WeatherCard{EntityID: "weather.home"}},
			tileCard("sensor.temperature", "", TapAction{Kind: TapActionMoreInfo}),
		},
		Places: []Place{
			NewPlace(Columns, false, false),
			NewPlace(Columns, false, false),
			NewPlace(Columns, false, false),
			NewPlace(Columns, false, false),
			NewPlace(Columns, false, false),
		},
	}}
	if !reflect.DeepEqual(layout.Pages[0].Sections, want) {
		t.Fatalf("sections mismatch:\ngot:  %+v\nwant: %+v", layout.Pages[0].Sections, want)
	}
}

func TestSectionsViewSplitsOnHeadingsAndDropsEmptySections(t *testing.T) {
	layout, err := ParseLayout(loadFixture(t, "sections.json"))
	if err != nil {
		t.Fatalf("ParseLayout(sections.json): %v", err)
	}
	secs := layout.Pages[0].Sections
	if len(secs) != 3 {
		t.Fatalf("expected 3 sections, got %d", len(secs))
	}
	gotTitles := []string{secs[0].Title, secs[1].Title, secs[2].Title}
	wantTitles := []string{"Lights", "Climate", ""}
	if !reflect.DeepEqual(gotTitles, wantTitles) {
		t.Fatalf("titles: got %v, want %v", gotTitles, wantTitles)
	}
	gotLarge := []bool{secs[0].LargeTitle, secs[1].LargeTitle, secs[2].LargeTitle}
	wantLarge := []bool{true, false, false}
	if !reflect.DeepEqual(gotLarge, wantLarge) {
		t.Fatalf("largeTitle: got %v, want %v", gotLarge, wantLarge)
	}
	if !reflect.DeepEqual(sectionIDs(secs[0]), []string{"light.lamp", "light.ceiling"}) {
		t.Fatalf("section 0 ids: %v", sectionIDs(secs[0]))
	}
	if !reflect.DeepEqual(sectionIDs(secs[1]), []string{"climate.hall"}) {
		t.Fatalf("section 1 ids: %v", sectionIDs(secs[1]))
	}
	if !reflect.DeepEqual(sectionIDs(secs[2]), []string{"fan.office"}) {
		t.Fatalf("section 2 ids: %v", sectionIDs(secs[2]))
	}
}

func TestContainersFlattenIntoCurrentSection(t *testing.T) {
	layout, err := ParseLayout(loadFixture(t, "nested.json"))
	if err != nil {
		t.Fatalf("ParseLayout(nested.json): %v", err)
	}
	if len(layout.Pages[0].Sections) != 1 {
		t.Fatalf("expected 1 section, got %d", len(layout.Pages[0].Sections))
	}
	wantIDs := []string{"light.a", "switch.b", "input_boolean.c", "automation.d", "light.e"}
	if got := sectionIDs(layout.Pages[0].Sections[0]); !reflect.DeepEqual(got, wantIDs) {
		t.Fatalf("ids: got %v, want %v", got, wantIDs)
	}
	for i, a := range sectionActions(t, layout.Pages[0].Sections[0]) {
		if a.Kind != TapActionToggle {
			t.Fatalf("card %d action: got %+v, want Toggle", i, a)
		}
	}
}

func TestEntitiesCardReadsStringsAndObjectsAndSkipsRows(t *testing.T) {
	layout, err := ParseLayout(loadFixture(t, "entities_card.json"))
	if err != nil {
		t.Fatalf("ParseLayout(entities_card.json): %v", err)
	}
	want := []Card{
		tileCard("light.hall", "", TapAction{Kind: TapActionToggle}),
		tileCard("switch.heater", "Heater", TapAction{Kind: TapActionToggle}),
		tileCard("sensor.humidity", "", TapAction{Kind: TapActionToggle}),
	}
	if got := layout.Pages[0].Sections[0].Cards; !reflect.DeepEqual(got, want) {
		t.Fatalf("cards mismatch:\ngot:  %+v\nwant: %+v", got, want)
	}
}

func TestTapActions(t *testing.T) {
	layout, err := ParseLayout(loadFixture(t, "tap_actions.json"))
	if err != nil {
		t.Fatalf("ParseLayout(tap_actions.json): %v", err)
	}
	want := []TapAction{
		{Kind: TapActionToggle},
		{
			Kind:    TapActionCall,
			Domain:  "scene",
			Service: "turn_on",
			Target:  map[string]any{"entity_id": "scene.movie"},
			Data:    map[string]any{"transition": float64(2)},
		},
		{
			Kind:    TapActionCall,
			Domain:  "script",
			Service: "turn_on",
			Target:  map[string]any{},
			Data:    map[string]any{"entity_id": "script.c"},
		},
		{Kind: TapActionNone},
		{Kind: TapActionMoreInfo},
		{Kind: TapActionNone},
		{
			Kind:    TapActionCall,
			Domain:  "light",
			Service: "toggle",
			Target:  map[string]any{},
			Data:    map[string]any{},
		},
		{Kind: TapActionNone},
	}
	if got := sectionActions(t, layout.Pages[0].Sections[0]); !reflect.DeepEqual(got, want) {
		t.Fatalf("actions mismatch:\ngot:  %+v\nwant: %+v", got, want)
	}
}

func TestHeadingAfterTilesStartsNewSection(t *testing.T) {
	layout := mustParse(t, `{"views": [{"type": "sections", "sections": [{"cards": [
		{"type": "tile", "entity": "light.a"},
		{"type": "heading", "heading": "Lights"},
		{"type": "tile", "entity": "light.b"}
	]}]}]}`)
	secs := layout.Pages[0].Sections
	if len(secs) != 2 {
		t.Fatalf("expected 2 sections, got %d", len(secs))
	}
	if secs[0].Title != "" || secs[1].Title != "Lights" {
		t.Fatalf("titles: got %q, %q", secs[0].Title, secs[1].Title)
	}
	if !reflect.DeepEqual(sectionIDs(secs[0]), []string{"light.a"}) {
		t.Fatalf("section 0: %v", sectionIDs(secs[0]))
	}
	if !reflect.DeepEqual(sectionIDs(secs[1]), []string{"light.b"}) {
		t.Fatalf("section 1: %v", sectionIDs(secs[1]))
	}
}

func TestEntityIDsNotShapedLikeHAIDsAreSkipped(t *testing.T) {
	bad := []any{
		"light",
		"light.",
		".desk",
		"light.desk.lamp",
		"Light.desk",
		"light.Desk",
		"light.de-sk",
		"light.de sk",
		"_light.desk",
		"light_.desk",
		"light._desk",
		"light.desk_",
		"",
	}
	var cards []any
	for _, id := range bad {
		cards = append(cards, map[string]any{"type": "tile", "entity": id})
	}
	cards = append(cards,
		map[string]any{"type": "entities", "entities": bad},
		map[string]any{"type": "tile", "entity": "light.desk_2"},
		map[string]any{"type": "entities", "entities": []any{"switch.fan", map[string]any{"entity": "x.Y"}}},
	)
	layout, err := ParseLayoutValue(map[string]any{
		"views": []any{map[string]any{"cards": cards}},
	})
	if err != nil {
		t.Fatalf("ParseLayoutValue: %v", err)
	}
	want := []string{"light.desk_2", "switch.fan"}
	if got := sectionIDs(layout.Pages[0].Sections[0]); !reflect.DeepEqual(got, want) {
		t.Fatalf("ids: got %v, want %v", got, want)
	}
}

func TestConfirmationMakesActionDoNothing(t *testing.T) {
	run := func(extra map[string]any) TapAction {
		tap := map[string]any{
			"action":         "perform-action",
			"perform_action": "lock.unlock",
		}
		for k, v := range extra {
			tap[k] = v
		}
		layout, err := ParseLayoutValue(map[string]any{
			"views": []any{map[string]any{
				"cards": []any{map[string]any{
					"type":       "tile",
					"entity":     "lock.door",
					"tap_action": tap,
				}},
			}},
		})
		if err != nil {
			t.Fatalf("ParseLayoutValue: %v", err)
		}
		return sectionActions(t, layout.Pages[0].Sections[0])[0]
	}

	if got := run(map[string]any{"confirmation": true}); got.Kind != TapActionNone {
		t.Fatalf("confirmation=true: got %+v", got)
	}
	if got := run(map[string]any{"confirmation": map[string]any{"text": "Sure?"}}); got.Kind != TapActionNone {
		t.Fatalf("confirmation=object: got %+v", got)
	}
	if got := run(map[string]any{"action": "toggle", "confirmation": true}); got.Kind != TapActionNone {
		t.Fatalf("toggle+confirmation=true: got %+v", got)
	}
	if got := run(map[string]any{"confirmation": false}); got.Kind != TapActionCall {
		t.Fatalf("confirmation=false: got %+v", got)
	}
	if got := run(nil); got.Kind != TapActionCall {
		t.Fatalf("no confirmation: got %+v", got)
	}
}

func TestStrategyDashboardIsAnError(t *testing.T) {
	_, err := ParseLayout(loadFixture(t, "strategy.json"))
	assertLayoutError(t, err, LayoutErrorStrategy)
}

func TestEveryViewIsAPageInOrder(t *testing.T) {
	layout := mustParse(t, `{"views": [
		{"title": "Home", "cards": [{"type": "tile", "entity": "light.a"}]},
		42,
		{"type": "sections", "sections": [{"cards": [
			{"type": "tile", "entity": "switch.b"},
			{"type": "tile", "entity": "light.a"}
		]}]},
		{"title": "Empty", "cards": []}
	]}`)
	if len(layout.Pages) != 3 {
		t.Fatalf("expected 3 pages, got %d", len(layout.Pages))
	}
	if !reflect.DeepEqual(sectionIDs(layout.Pages[0].Sections[0]), []string{"light.a"}) {
		t.Fatalf("page 0: %v", sectionIDs(layout.Pages[0].Sections[0]))
	}
	if !reflect.DeepEqual(sectionIDs(layout.Pages[1].Sections[0]), []string{"switch.b", "light.a"}) {
		t.Fatalf("page 1: %v", sectionIDs(layout.Pages[1].Sections[0]))
	}
	if len(layout.Pages[2].Sections) != 0 {
		t.Fatalf("page 2 expected empty sections, got %d", len(layout.Pages[2].Sections))
	}
	gotTitles := []string{layout.Pages[0].Title, layout.Pages[1].Title, layout.Pages[2].Title}
	if !reflect.DeepEqual(gotTitles, []string{"Home", "", "Empty"}) {
		t.Fatalf("titles: %v", gotTitles)
	}
	if !reflect.DeepEqual(layout.EntityIDs(), []string{"light.a", "switch.b"}) {
		t.Fatalf("EntityIDs: %v", layout.EntityIDs())
	}
}

func TestMissingOrEmptyViewsIsAnError(t *testing.T) {
	_, err := ParseLayout(loadFixture(t, "no_views.json"))
	assertLayoutError(t, err, LayoutErrorNoViews)

	for _, raw := range []string{`{}`, `"junk"`, `{"views": [42]}`} {
		_, err := ParseLayout([]byte(raw))
		assertLayoutError(t, err, LayoutErrorNoViews)
	}
}

func TestEntityIDsSortedAndDeduplicated(t *testing.T) {
	makeSec := func(cards ...Card) Section {
		places := make([]Place, len(cards))
		for i := range places {
			places[i] = NewPlace(Columns, false, false)
		}
		return Section{Cards: cards, Places: places}
	}
	layout := Layout{
		Pages: []Page{
			{Sections: []Section{makeSec(
				tileCard("switch.b", "", TapAction{Kind: TapActionNone}),
				tileCard("light.a", "", TapAction{Kind: TapActionNone}),
			)}},
			{Sections: []Section{makeSec(
				tileCard("switch.b", "", TapAction{Kind: TapActionToggle}),
			)}},
		},
	}
	if got := layout.EntityIDs(); !reflect.DeepEqual(got, []string{"light.a", "switch.b"}) {
		t.Fatalf("EntityIDs: %v", got)
	}
}

func TestPanelDashboardCardsWithTheirOptions(t *testing.T) {
	layout := mustParse(t, `{"views": [{"type": "sections", "sections": [{"cards": [
		{"type": "heading", "heading": "Climate"},
		{"type": "weather-forecast", "entity": "weather.home", "forecast_type": "hourly",
		 "show_current": false, "forecast_slots": 7, "name": "Outside"},
		{"type": "tile", "entity": "sensor.temp", "icon": "mdi:thermometer",
		 "features": [{"type": "trend-graph"}]},
		{"type": "tile", "entity": "sensor.temp", "features": [{"type": "trend-graph", "hours_to_show": 48}]},
		{"type": "sensor", "entity": "sensor.pm25", "hours_to_show": 6},
		{"type": "sensor", "entity": "sensor.co2", "graph": "none"},
		{"type": "distribution", "entities": [
			"sensor.pc", {"entity": "sensor.desk", "name": "Desk"}, "bad id", {"name": "x"}
		]},
		{"type": "distribution", "entities": []},
		{"type": "tile", "entity": "light.a", "tap_action": {"action": "more-info"}}
	]}]}]}`)
	cards := layout.Pages[0].Sections[0].Cards
	if len(cards) != 7 {
		t.Fatalf("expected 7 cards, got %d", len(cards))
	}
	wantWeather := Card{Kind: CardWeather, Weather: &WeatherCard{EntityID: "weather.home", Name: "Outside"}}
	if !reflect.DeepEqual(cards[0], wantWeather) {
		t.Fatalf("card 0: got %+v, want %+v", cards[0], wantWeather)
	}
	if cards[1].Kind != CardTile || cards[1].Tile.Icon != "mdi:thermometer" || cards[1].Tile.TrendHours != 24 {
		t.Fatalf("card 1: %+v", cards[1].Tile)
	}
	wantDist := Card{
		Kind: CardDistribution,
		Distribution: &Distribution{
			Entities: []DistributionEntity{
				{EntityID: "sensor.pc"},
				{EntityID: "sensor.desk", Name: "Desk"},
			},
		},
	}
	if !reflect.DeepEqual(cards[5], wantDist) {
		t.Fatalf("card 5: got %+v, want %+v", cards[5], wantDist)
	}
	wantTrends := []TrendReq{
		{EntityID: "sensor.pm25", Hours: 6},
		{EntityID: "sensor.temp", Hours: 48},
	}
	if got := layout.Trends(); !reflect.DeepEqual(got, wantTrends) {
		t.Fatalf("Trends: got %+v, want %+v", got, wantTrends)
	}
	wantForecasts := []ForecastReq{
		{EntityID: "weather.home", Kind: ForecastDaily},
		{EntityID: "weather.home", Kind: ForecastHourly},
	}
	if got := layout.Forecasts(); !reflect.DeepEqual(got, wantForecasts) {
		t.Fatalf("Forecasts: got %+v, want %+v", got, wantForecasts)
	}
	wantIDs := []string{
		"light.a",
		"sensor.co2",
		"sensor.desk",
		"sensor.pc",
		"sensor.pm25",
		"sensor.temp",
		"sun.sun",
		"weather.home",
	}
	if got := layout.EntityIDs(); !reflect.DeepEqual(got, wantIDs) {
		t.Fatalf("EntityIDs: got %v, want %v", got, wantIDs)
	}
	if cards[6].Kind != CardTile || cards[6].Tile.Action.Kind != TapActionMoreInfo {
		t.Fatalf("card 6 action: %+v", cards[6].Tile)
	}
}

func TestClockCardsKeepTheirOptions(t *testing.T) {
	layout := mustParse(t, `{ "views": [{ "cards": [
		{ "type": "clock", "clock_size": "medium", "show_seconds": true,
		  "date_format": ["weekday-long", "day-numeric"] },
		{ "type": "clock", "clock_style": "analog", "time_format": "12", "no_background": true,
		  "analog_options": { "ticks": "quarter", "border": true } }
	]}]}`)
	cards := layout.Pages[0].Sections[0].Cards
	wantFirst := Card{
		Kind: CardClock,
		Clock: &ClockCard{
			Title:       "",
			Analog:      false,
			Size:        ClockSizeMedium,
			ShowSeconds: true,
			TwelveHour:  false,
			Background:  true,
			DateFormat:  []string{"weekday-long", "day-numeric"},
			Ticks:       ClockTicksHour,
			Border:      false,
		},
	}
	if !reflect.DeepEqual(cards[0], wantFirst) {
		t.Fatalf("clock 0: got %+v, want %+v", cards[0].Clock, wantFirst.Clock)
	}
	analog := cards[1].Clock
	if cards[1].Kind != CardClock || !analog.Analog || !analog.TwelveHour || analog.Background || !analog.Border {
		t.Fatalf("clock 1 flags: %+v", analog)
	}
	if analog.Size != ClockSizeSmall || analog.Ticks != ClockTicksQuarter {
		t.Fatalf("clock 1 size/ticks: %v %v", analog.Size, analog.Ticks)
	}
	if len(layout.EntityIDs()) != 0 {
		t.Fatalf("expected no entity IDs, got %v", layout.EntityIDs())
	}
}

func TestSectionsCardsTakeHAWidths(t *testing.T) {
	layout := mustParse(t, `{ "views": [{ "type": "sections", "sections": [{ "cards": [
		{ "type": "clock", "clock_size": "medium", "grid_options": { "columns": "full" } },
		{ "type": "tile", "entity": "light.a" },
		{ "type": "tile", "entity": "light.b", "grid_options": { "columns": 4 } },
		{ "type": "tile", "entity": "sensor.t", "vertical": true, "grid_options": { "columns": 4 } },
		{ "type": "weather-forecast", "entity": "weather.home" },
		{ "type": "distribution", "entities": ["sensor.p"], "grid_options": { "columns": 1 } },
		{ "type": "clock" },
		{ "type": "tile", "entity": "light.c", "features_position": "inline",
		  "features": [{ "type": "light-brightness" }] }
	]}]}]}`)
	gotPlaces := pagePlaces(layout)
	wantWidths := []float32{12, 6, 6, 4, 12, 3, 6, 12}
	if len(gotPlaces) != len(wantWidths) {
		t.Fatalf("expected %d places, got %d", len(wantWidths), len(gotPlaces))
	}
	for i, w := range wantWidths {
		if gotPlaces[i].cols != w || gotPlaces[i].newRow || gotPlaces[i].endsRow {
			t.Fatalf("place %d: got %+v, want width %v", i, gotPlaces[i], w)
		}
	}
	if !layout.Pages[0].Sections[0].Cards[3].Tile.Vertical {
		t.Fatalf("expected card 3 to be vertical")
	}
}

func TestStacksSplitTheirWidth(t *testing.T) {
	layout := mustParse(t, `{ "views": [{ "type": "sections", "sections": [{ "cards": [
		{ "type": "horizontal-stack", "cards": [
			{ "type": "tile", "entity": "light.l0" },
			{ "type": "tile", "entity": "light.l1" },
			{ "type": "tile", "entity": "light.l2" }
		]},
		{ "type": "grid", "columns": 2, "cards": [
			{ "type": "tile", "entity": "light.l0" },
			{ "type": "tile", "entity": "light.l1" },
			{ "type": "tile", "entity": "light.l2" },
			{ "type": "tile", "entity": "light.l3" }
		]},
		{ "type": "vertical-stack", "cards": [
			{ "type": "tile", "entity": "light.l0" },
			{ "type": "tile", "entity": "light.l1" }
		]},
		{ "type": "glance", "entities": ["light.a", "light.b", "light.c", "light.d"] },
		{ "type": "entities", "entities": ["light.e", "light.f"] }
	]}]}]}`)
	want := []placeTuple{
		{4, true, false},
		{4, false, false},
		{4, false, true},
		{6, true, false},
		{6, false, false},
		{6, true, false},
		{6, false, true},
		{12, true, true},
		{12, true, true},
		{3, true, false},
		{3, false, false},
		{3, false, false},
		{3, false, true},
		{12, true, true},
		{12, true, true},
	}
	if got := pagePlaces(layout); !reflect.DeepEqual(got, want) {
		t.Fatalf("places:\ngot:  %v\nwant: %v", got, want)
	}
	if !layout.Pages[0].Sections[0].Cards[9].Tile.Vertical {
		t.Fatalf("expected glance tile to be vertical")
	}
}

func TestMasonryIsOneCardARow(t *testing.T) {
	layout := mustParse(t, `{ "views": [{ "cards": [
		{ "type": "tile", "entity": "light.a", "grid_options": { "columns": 4 } },
		{ "type": "tile", "entity": "light.b" },
		{ "type": "horizontal-stack", "cards": [
			{ "type": "tile", "entity": "light.c" },
			{ "type": "tile", "entity": "light.d" }
		]}
	]}]}`)
	want := []placeTuple{
		{12, false, false},
		{12, false, false},
		{6, true, false},
		{6, false, true},
	}
	if got := pagePlaces(layout); !reflect.DeepEqual(got, want) {
		t.Fatalf("places:\ngot:  %v\nwant: %v", got, want)
	}
}

func TestNestedStacksKeepTheirParentsRows(t *testing.T) {
	layout := mustParse(t, `{ "views": [{ "type": "sections", "sections": [{ "cards": [
		{ "type": "grid", "columns": 2, "cards": [
			{ "type": "horizontal-stack", "cards": [
				{ "type": "tile", "entity": "light.a" },
				{ "type": "tile", "entity": "light.b" }
			]},
			{ "type": "horizontal-stack", "cards": [
				{ "type": "tile", "entity": "light.c" },
				{ "type": "tile", "entity": "light.d" }
			]}
		]}
	]}]}]}`)
	want := []placeTuple{
		{3, true, false},
		{3, false, false},
		{3, false, false},
		{3, false, true},
	}
	if got := pagePlaces(layout); !reflect.DeepEqual(got, want) {
		t.Fatalf("places:\ngot:  %v\nwant: %v", got, want)
	}
}

func TestGridCardsOfTilesAreGroups(t *testing.T) {
	layout := mustParse(t, `{ "views": [{ "type": "sections", "sections": [{ "cards": [
		{ "type": "tile", "entity": "light.loose" },
		{ "type": "grid", "columns": 1, "cards": [
			{ "type": "grid", "columns": 2, "cards": [
				{ "type": "tile", "entity": "switch.pc" },
				{ "type": "sensor", "entity": "sensor.pc_w" }
			]},
			{ "type": "tile", "entity": "sensor.pc_v" }
		]},
		{ "type": "vertical-stack", "cards": [
			{ "type": "tile", "entity": "switch.tv" },
			{ "type": "tile", "entity": "sensor.tv_w" }
		]},
		{ "type": "grid", "cards": [
			{ "type": "tile", "entity": "light.a" },
			{ "type": "weather-forecast", "entity": "weather.w" }
		]}
	]}]}]}`)
	var groups []int
	for _, p := range layout.Pages[0].Sections[0].Places {
		groups = append(groups, p.Group)
	}
	want := []int{NoGroup, 1, 1, 1, 2, 2, NoGroup, NoGroup}
	if !reflect.DeepEqual(groups, want) {
		t.Fatalf("groups: got %v, want %v", groups, want)
	}
}

func TestMediaCalendarAndTodoCardsParse(t *testing.T) {
	layout := mustParse(t, `{ "views": [{ "type": "sections", "sections": [{ "cards": [
		{ "type": "media-control", "entity": "media_player.x" },
		{ "type": "media-control", "entity": "not an id" },
		{ "type": "calendar", "initial_view": "dayGridMonth", "show_add_event": false,
		  "entities": ["calendar.b", { "entity": "calendar.a" }, "bad", { "entity": "calendar.b" }] },
		{ "type": "calendar", "entities": ["bad"] },
		{ "type": "todo-list", "entity": "todo.list", "hide_create": false },
		{ "type": "todo-list", "entity": "todo.other", "hide_completed": false }
	]}]}]}`)
	wantCards := []Card{
		{Kind: CardMedia, Media: &MediaCard{EntityID: "media_player.x"}},
		{Kind: CardCalendar, Calendar: &CalendarCard{EntityIDs: []string{"calendar.b", "calendar.a", "calendar.b"}}},
		{Kind: CardTodo, Todo: &TodoCard{EntityID: "todo.list"}},
		{Kind: CardTodo, Todo: &TodoCard{EntityID: "todo.other"}},
	}
	if got := layout.Pages[0].Sections[0].Cards; !reflect.DeepEqual(got, wantCards) {
		t.Fatalf("cards:\ngot:  %+v\nwant: %+v", got, wantCards)
	}
	wantIDs := []string{"calendar.a", "calendar.b", "media_player.x", "todo.list", "todo.other"}
	if got := layout.EntityIDs(); !reflect.DeepEqual(got, wantIDs) {
		t.Fatalf("EntityIDs: %v", got)
	}
	if got := layout.Calendars(); !reflect.DeepEqual(got, []string{"calendar.a", "calendar.b"}) {
		t.Fatalf("Calendars: %v", got)
	}
	if got := layout.TodoLists(); !reflect.DeepEqual(got, []string{"todo.list", "todo.other"}) {
		t.Fatalf("TodoLists: %v", got)
	}
	for i, p := range pagePlaces(layout) {
		if p.cols != 12 {
			t.Fatalf("place %d width: got %v, want 12", i, p.cols)
		}
	}
}

func TestForecastKindAndLayoutErrorMessages(t *testing.T) {
	if ForecastDaily.Name() != "daily" || ForecastDaily.FeatureBit() != 1 {
		t.Fatalf("ForecastDaily mismatch: %q %d", ForecastDaily.Name(), ForecastDaily.FeatureBit())
	}
	if ForecastHourly.Name() != "hourly" || ForecastHourly.FeatureBit() != 2 {
		t.Fatalf("ForecastHourly mismatch: %q %d", ForecastHourly.Name(), ForecastHourly.FeatureBit())
	}
	if got := (&LayoutError{Kind: LayoutErrorStrategy}).Error(); got != "the dashboard is generated by a strategy, so it has no stored cards" {
		t.Fatalf("Strategy error: %q", got)
	}
	if got := (&LayoutError{Kind: LayoutErrorNoViews}).Error(); got != "the dashboard has no views" {
		t.Fatalf("NoViews error: %q", got)
	}
	if got := (&LayoutError{Kind: LayoutErrorUnavailable, Reason: "not found"}).Error(); got != "Home Assistant says not found" {
		t.Fatalf("Unavailable error: %q", got)
	}
}
