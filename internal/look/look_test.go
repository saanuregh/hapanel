package look

import (
	"math"
	"slices"
	"strings"
	"testing"
	"time"
)

func fakeEntity(state string, attrs map[string]any) *EntityInfo {
	return &EntityInfo{State: state, Attrs: attrs}
}

func ptr[T any](v T) *T { return &v }

func TestReadingsRoundBySizeAndUnitsSpace(t *testing.T) {
	cases := [][3]string{
		{"294.2", "W", "294"},
		{"-12.6", "W", "-13"},
		{"9.44", "W", "9.4"},
		{"0.555", "kWh", "0.56"},
		{"2.04", "kWh", "2"},
		{"14.12", "kW", "14.1"},
		{"58.241", "Wh", "58.2"},
		{"237.1", "V", "237"},
		{"0.42", "A", "0.42"},
		{"21.25", "°C", "21.25"},
		{"69.5", "%", "69.5"},
		{"on", "W", "on"},
		{"unknown", "kWh", "unknown"},
	}
	for _, tc := range cases {
		if got := Reading(tc[0], tc[1]); got != tc[2] {
			t.Errorf("Reading(%q, %q) = %q, want %q", tc[0], tc[1], got, tc[2])
		}
	}
	if UnitLabel("") != "" || UnitLabel("%") != "%" || UnitLabel("°C") != "°C" {
		t.Fatal("compact unit labels mismatch")
	}
	if UnitLabel("W") != " W" || UnitLabel("µg/m³") != " µg/m³" {
		t.Fatal("spaced unit labels mismatch")
	}
	if WithUnit("11", "km/h") != "11 km/h" || WithUnit("21", "°C") != "21°C" {
		t.Fatal("WithUnit mismatch")
	}
}

func TestValuesBinarySensorsNamesAndColors(t *testing.T) {
	v, u := Value("light.a", fakeEntity("on", map[string]any{"brightness": 128}))
	if v != "50%" || u != "" {
		t.Fatalf("light = (%q, %q)", v, u)
	}
	v, _ = Value("fan.a", fakeEntity("on", map[string]any{"preset_mode": "Auto", "percentage": 33}))
	if v != "Auto · 33%" {
		t.Fatalf("fan = %q", v)
	}
	v, u = Value("sensor.t", fakeEntity("27.1", map[string]any{"unit_of_measurement": "°C"}))
	if v != "27.1" || u != "°C" {
		t.Fatalf("temp = (%q, %q)", v, u)
	}
	if v, _ = Value("remote.r", fakeEntity("unknown", nil)); v != "Unknown" {
		t.Fatalf("unknown = %q", v)
	}
	if v, _ = Value("sensor.x", nil); v != "Unavailable" {
		t.Fatalf("nil = %q", v)
	}
	if v, _ = Value("switch.s", fakeEntity("off", nil)); v != "Off" {
		t.Fatalf("switch off = %q", v)
	}

	binCases := [][3]string{
		{"window", "off", "Closed"},
		{"door", "on", "Open"},
		{"motion", "on", "Detected"},
		{"battery", "on", "Low"},
		{"lock", "off", "Locked"},
		{"presence", "off", "Away"},
		{"power", "on", "On"},
		{"", "off", "Off"},
	}
	for _, bc := range binCases {
		attrs := map[string]any{}
		if bc[0] != "" {
			attrs["device_class"] = bc[0]
		}
		if got, _ := Value("binary_sensor.b", fakeEntity(bc[1], attrs)); got != bc[2] {
			t.Errorf("binary_sensor(%q, %q) = %q, want %q", bc[0], bc[1], got, bc[2])
		}
	}

	remote := fakeEntity("on", map[string]any{"friendly_name": "Fan Remote Fan Remote"})
	if got := Name("remote.r", "", remote); got != "Fan Remote" {
		t.Fatalf("Name dedup = %q", got)
	}
	if got := Name("remote.r", "Mine", remote); got != "Mine" {
		t.Fatalf("Name configured = %q", got)
	}

	names := []string{"Power - PC Power", "Power - Accessories 1 Power", "Power - Accessories 2 Power"}
	Shorten(names)
	if !slices.Equal(names, []string{"PC", "Accessories 1", "Accessories 2"}) {
		t.Fatalf("Shorten power = %v", names)
	}
	names = []string{"Xiaomi Air Purifier 4  Environment Temperature", "Xiaomi Air Purifier 4  Environment PM2.5"}
	Shorten(names)
	if !slices.Equal(names, []string{"Temperature", "PM2.5"}) {
		t.Fatalf("Shorten xiaomi = %v", names)
	}
	same := []string{"Lamp", "Lamp"}
	Shorten(same)
	if !slices.Equal(same, []string{"Lamp", "Lamp"}) {
		t.Fatalf("Shorten same = %v", same)
	}

	pm := fakeEntity("3", map[string]any{"device_class": "pm25"})
	if lbl, col, ok := Badge(pm); !ok || lbl != "Good" || col != Good {
		t.Fatalf("Badge(pm25) = (%q, %x, %v)", lbl, col, ok)
	}
	if Accent("sensor.pm", pm) != Good {
		t.Fatal("Accent(pm25) != Good")
	}
	red := fakeEntity("on", map[string]any{"rgb_color": []any{255, 0, 0}})
	if Accent("light.a", red) != FromRGB(255, 0, 0) {
		t.Fatal("Accent(light rgb) mismatch")
	}
	if Accent("light.a", fakeEntity("unavailable", nil)) != Faint {
		t.Fatal("Accent(unavailable) != Faint")
	}
	if KelvinColor(2000) != FromRGB(255, 170, 80) {
		t.Fatalf("KelvinColor(2000) = %x", KelvinColor(2000))
	}
	if c, ok := ThemeColor("amber"); !ok || c != Amber {
		t.Fatal("ThemeColor(amber) mismatch")
	}
	if c, ok := ThemeColor("#12ab34"); !ok || c != 0x12ab34 {
		t.Fatal("ThemeColor(#12ab34) mismatch")
	}
	if _, ok := ThemeColor("primary"); ok {
		t.Fatal("ThemeColor(primary) should be false")
	}
	if Humanize("partlycloudy") != "Partly cloudy" || Humanize("clear-night") != "Clear night" {
		t.Fatal("Humanize mismatch")
	}
	if Number(1016.64, 0) != "1017" || Number(22.50, 1) != "22.5" || Number(11.0, 1) != "11" {
		t.Fatal("Number mismatch")
	}
	if Since(100, 130) != "Changed just now" || Since(100, 400) != "Changed 5 min ago" || Since(0, 5) != "" {
		t.Fatal("Since mismatch")
	}
	if Spin("fan.a", fakeEntity("off", nil)) != 0 {
		t.Fatal("Spin off != 0")
	}
}

func TestDateLine(t *testing.T) {
	d := time.Date(2026, 3, 5, 12, 0, 0, 0, time.UTC)
	if got := DateLine([]string{"weekday-long", "day-numeric", "month-short", "year-numeric"}, d); got != "Thursday, 5 Mar 2026" {
		t.Fatalf("got %q", got)
	}
	if got := DateLine([]string{"weekday-short"}, d); got != "Thu" {
		t.Fatalf("got %q", got)
	}
	if got := DateLine([]string{"day-2-digit", "month-2-digit", "year-2-digit"}, d); got != "05/03/26" {
		t.Fatalf("got %q", got)
	}
	if got := DateLine([]string{"month-long", "day-numeric"}, d); got != "March 5" {
		t.Fatalf("got %q", got)
	}
	if got := DateLine([]string{"unknown"}, d); got != "" {
		t.Fatalf("got %q", got)
	}
	if got := DateLine(nil, d); got != "" {
		t.Fatalf("got %q", got)
	}
}

func TestBackdropSky(t *testing.T) {
	sun := func(state string, elev float64, rising bool) *EntityInfo {
		return fakeEntity(state, map[string]any{"elevation": elev, "rising": rising})
	}
	if BackdropSky("sunny", sun("above_horizon", 40, false), 12) != SkyDay {
		t.Fatal("expected Day")
	}
	if BackdropSky("sunny", sun("above_horizon", 4, true), 12) != SkySunrise {
		t.Fatal("expected Sunrise")
	}
	if BackdropSky("sunny", sun("above_horizon", -3, false), 12) != SkySunset {
		t.Fatal("expected Sunset")
	}
	if BackdropSky("sunny", sun("above_horizon", -20, false), 12) != SkyNight {
		t.Fatal("expected Night")
	}
	noon := sun("above_horizon", 50, false)
	midnight := sun("below_horizon", -40, true)
	if BackdropSky("fog", noon, 12) != SkyCloudy {
		t.Fatal("fog noon -> Cloudy")
	}
	if BackdropSky("pouring", noon, 12) != SkyRain {
		t.Fatal("pouring noon -> Rain")
	}
	if BackdropSky("partlycloudy", noon, 12) != SkyDay {
		t.Fatal("partlycloudy noon -> Day")
	}
	if BackdropSky("fog", midnight, 0) != SkyNight {
		t.Fatal("fog midnight -> Night")
	}
	if BackdropSky("rainy", midnight, 0) != SkyRain {
		t.Fatal("rainy midnight -> Rain")
	}
	if BackdropSky("cloudy", sun("above_horizon", 5, false), 17) != SkyCloudy {
		t.Fatal("cloudy twilight -> Cloudy")
	}
	if BackdropSky("", nil, 13) != SkyDay || BackdropSky("", nil, 23) != SkyNight {
		t.Fatal("clock fallback failed")
	}
	if BackdropSky("", fakeEntity("below_horizon", nil), 13) != SkyNight {
		t.Fatal("sun below_horizon without elevation -> Night")
	}
}

func TestIsNight(t *testing.T) {
	sun := func(state string, elev float64) *EntityInfo {
		return fakeEntity(state, map[string]any{"elevation": elev})
	}
	cases := []struct {
		name string
		sun  *EntityInfo
		hour int
		want bool
	}{
		{"elev below twilight", sun("above_horizon", -6.1), 12, true},
		{"elev deep night", sun("below_horizon", -20), 12, true},
		{"elev at twilight boundary", sun("below_horizon", -6.0), 23, false},
		{"elev twilight", sun("above_horizon", -3.0), 23, false},
		{"elev day", sun("above_horizon", 40.0), 23, false},
		{"state below_horizon no elev", fakeEntity("below_horizon", nil), 12, true},
		{"state above_horizon no elev", fakeEntity("above_horizon", nil), 23, false},
		{"nil sun midnight", nil, 0, true},
		{"nil sun 5am", nil, 5, true},
		{"nil sun 6am", nil, 6, false},
		{"nil sun noon", nil, 12, false},
		{"nil sun 17", nil, 17, false},
		{"nil sun 18", nil, 18, true},
		{"nil sun 23", nil, 23, true},
	}
	for _, tc := range cases {
		if got := IsNight(tc.sun, tc.hour); got != tc.want {
			t.Errorf("%s: IsNight = %v, want %v", tc.name, got, tc.want)
		}
	}
	midnight := sun("below_horizon", -40)
	if BackdropSky("rainy", midnight, 2) != SkyRain {
		t.Fatal("BackdropSky should preserve Rain > Night priority")
	}
	if !IsNight(midnight, 2) {
		t.Fatal("IsNight should report true at midnight regardless of rain")
	}
}

func TestForecastParseAndWeather(t *testing.T) {
	kind, entries, ok := ParseForecast(map[string]any{
		"type": "daily",
		"forecast": []any{
			map[string]any{
				"datetime":                  "2026-11-23T18:30:00+00:00",
				"condition":                 "rainy",
				"temperature":               27.0,
				"templow":                   21.6,
				"precipitation_probability": 97.0,
				"wind_bearing":              75,
			},
			map[string]any{"condition": "sunny"},
			map[string]any{"datetime": "soon"},
		},
	})
	if !ok || kind != ForecastDaily || len(entries) != 1 || entries[0].Time != 1795458600 {
		t.Fatalf("ParseForecast = (%v, %d, %v)", kind, len(entries), ok)
	}
	if _, _, ok := ParseForecast(map[string]any{"type": "weekly", "forecast": []any{}}); ok {
		t.Fatal("expected false for weekly")
	}

	now := int64(1000000)
	day := int64(86400)
	days := Days([]ForecastEntry{
		{Time: now - 2*day, Condition: "sunny", Temperature: ptr(30.0), TempLow: ptr(10.0), PrecipitationProbability: ptr(0.0)},
		{Time: now - 3600, Condition: "rainy", Temperature: ptr(26.0), TempLow: ptr(20.0), PrecipitationProbability: ptr(97.0)},
		{Time: now + day, Condition: "sunny", Temperature: ptr(30.0), TempLow: ptr(22.0), PrecipitationProbability: ptr(5.0)},
	}, ForecastDaily, now, 5)
	if len(days) != 2 || days[0].High != "26°" || days[0].Rain != "97%" || days[1].Rain != "" {
		t.Fatalf("Days = %+v", days)
	}
	if math.Abs(float64(days[0].From)-0.0) > 1e-5 || math.Abs(float64(days[0].To)-0.6) > 1e-5 {
		t.Fatalf("day[0] range = (%v, %v)", days[0].From, days[0].To)
	}
	if math.Abs(float64(days[1].From)-0.2) > 1e-5 || math.Abs(float64(days[1].To)-1.0) > 1e-5 {
		t.Fatalf("day[1] range = (%v, %v)", days[1].From, days[1].To)
	}

	wNow := int64(1795485000)
	wState := fakeEntity("fog", map[string]any{
		"temperature": 22.5, "temperature_unit": "°C", "humidity": 87,
		"apparent_temperature": 24.6, "wind_speed": 11.1, "wind_speed_unit": "km/h",
		"wind_bearing": 65, "pressure": 1016.64, "pressure_unit": "hPa", "dew_point": 18.2,
	})
	hourly := make([]ForecastEntry, 30)
	for h := range 30 {
		hourly[h] = ForecastEntry{
			Time:        wNow - 1800 + int64(h)*3600,
			Condition:   "fog",
			Temperature: ptr(22.0 + float64(h%12)/2.0),
		}
	}
	forecasts := map[ForecastKey][]ForecastEntry{
		{EntityID: "weather.home", Kind: ForecastDaily}: {
			{Time: wNow - 3600, Condition: "rainy", Temperature: ptr(27.0), TempLow: ptr(21.6), PrecipitationProbability: ptr(97.0)},
		},
		{EntityID: "weather.home", Kind: ForecastHourly}: hourly,
	}
	wd := BuildWeather("weather.home", wState, nil, forecasts, wNow)
	if wd.Temperature != "22.5" || wd.Condition != "Fog" || wd.Scene != SceneFog {
		t.Fatalf("BuildWeather = %+v", wd)
	}
	if wd.Detail != "Feels like 25°  ·  Humidity 87%  ·  H 27°  L 22°" || wd.Rain != "97%" {
		t.Fatalf("detail=%q rain=%q", wd.Detail, wd.Rain)
	}
	if !wd.HasCurve || len(wd.Hours) == 0 || wd.Hours[0].Text != "Now" {
		t.Fatalf("curve missing or bad hours: %+v", wd.Hours)
	}

	sheet := BuildWeatherSheet("weather.home", "", wState, nil, forecasts, wNow)
	if sheet.Kind != SheetWeather || len(sheet.Details) < 3 {
		t.Fatalf("BuildWeatherSheet = %+v", sheet)
	}
	if sheet.Details[0] != (StatRow{"Wind", "11 km/h NE"}) ||
		sheet.Details[1] != (StatRow{"Pressure", "1017 hPa"}) ||
		sheet.Details[2] != (StatRow{"Dew point", "18.2°C"}) {
		t.Fatalf("weather sheet details = %+v", sheet.Details)
	}
	if !strings.Contains(sheet.Since, "Humidity 87%") {
		t.Fatalf("weather sheet since = %q", sheet.Since)
	}
}

func TestCalendarGridOnDayUpcomingAndDetail(t *testing.T) {
	d := func(y int, m time.Month, day int) Date { return Date{Year: y, Month: m, Day: day} }
	at := func(y int, m time.Month, day, h, min int) time.Time {
		return time.Date(y, m, day, h, min, 0, 0, time.Local)
	}

	if GridDays(d(2026, 2, 14)) != 28 || GridDays(d(2026, 11, 18)) != 35 || GridDays(d(2026, 8, 1)) != 42 {
		t.Fatal("GridDays mismatch")
	}
	if GridStart(d(2026, 11, 17)) != d(2026, 11, 1) || GridStart(d(2026, 8, 1)) != d(2026, 7, 26) {
		t.Fatal("GridStart mismatch")
	}

	parsed := ParseCalendar(map[string]any{
		"events": []any{
			map[string]any{"start": "2026-11-08", "end": "2026-11-09", "summary": "Picnic"},
			map[string]any{"start": "2026-11-25T17:30:00+05:30", "end": "2026-11-25T18:15:00+05:30", "summary": "Call"},
			map[string]any{"start": "nonsense", "end": "2026-11-09", "summary": "Bad"},
			map[string]any{"start": "2026-11-08", "end": "2026-11-09"},
			"garbage",
		},
	})
	if len(parsed) != 2 || parsed[0].Summary != "Picnic" || parsed[1].Summary != "Call" {
		t.Fatalf("ParseCalendar = %+v", parsed)
	}

	allDay := func(sum string, s, e Date) CalendarEvent {
		return CalendarEvent{Summary: sum, Start: DayWhen(s), End: DayWhen(e)}
	}
	timed := func(sum string, s, e time.Time) CalendarEvent {
		return CalendarEvent{Calendar: 1, Summary: sum, Start: AtWhen(s), End: AtWhen(e)}
	}

	// Exclusive all-day end.
	picnic := allDay("Picnic", d(2026, 11, 8), d(2026, 11, 9))
	if len(OnDay([]CalendarEvent{picnic}, d(2026, 11, 8))) != 1 ||
		len(OnDay([]CalendarEvent{picnic}, d(2026, 11, 9))) != 0 {
		t.Fatal("exclusive all-day end failed")
	}
	// Timed event past midnight vs ending at midnight.
	party := timed("Party", at(2026, 11, 27, 22, 0), at(2026, 11, 28, 1, 30))
	if len(OnDay([]CalendarEvent{party}, d(2026, 11, 27))) != 1 ||
		len(OnDay([]CalendarEvent{party}, d(2026, 11, 28))) != 1 ||
		len(OnDay([]CalendarEvent{party}, d(2026, 11, 29))) != 0 {
		t.Fatal("overnight timed event failed")
	}
	late := timed("Late", at(2026, 11, 27, 22, 0), at(2026, 11, 28, 0, 0))
	if len(OnDay([]CalendarEvent{late}, d(2026, 11, 28))) != 0 {
		t.Fatal("event ending at midnight should stay on its day")
	}
	// Order: all-day first, then by start.
	dayEvs := OnDay([]CalendarEvent{
		timed("Dinner", at(2026, 11, 27, 19, 0), at(2026, 11, 27, 20, 0)),
		timed("Lunch", at(2026, 11, 27, 12, 0), at(2026, 11, 27, 13, 0)),
		allDay("Holiday", d(2026, 11, 27), d(2026, 11, 28)),
	}, d(2026, 11, 27))
	if dayEvs[0].Summary != "Holiday" || dayEvs[1].Summary != "Lunch" || dayEvs[2].Summary != "Dinner" {
		t.Fatalf("OnDay order = %+v", dayEvs)
	}
	// Upcoming skips today and truncates.
	up := Upcoming([]CalendarEvent{
		timed("Later today", at(2026, 11, 25, 18, 0), at(2026, 11, 25, 19, 0)),
		allDay("Today", d(2026, 11, 25), d(2026, 11, 26)),
		allDay("Fourth", d(2026, 12, 3), d(2026, 12, 4)),
		timed("Second", at(2026, 11, 27, 17, 30), at(2026, 11, 27, 18, 15)),
		allDay("First", d(2026, 11, 26), d(2026, 11, 27)),
		allDay("Third", d(2026, 12, 1), d(2026, 12, 2)),
	}, at(2026, 11, 25, 9, 0), 3)
	if len(up) != 3 || up[0].Summary != "First" || up[1].Summary != "Second" || up[2].Summary != "Third" {
		t.Fatalf("Upcoming = %+v", up)
	}

	call := timed("Call", at(2026, 11, 27, 17, 30), at(2026, 11, 27, 18, 15))
	picDec := allDay("Picnic", d(2026, 12, 1), d(2026, 12, 2))
	if EventDetail(picDec, "Family", false) != "All day · Family" ||
		EventDetail(call, "Personal", false) != "17:30 – 18:15 · Personal" ||
		EventDetail(call, "Personal", true) != "Fri 27 Nov · 17:30 – 18:15 · Personal" ||
		EventDetail(picDec, "Personal", true) != "Tue 1 Dec · All day · Personal" {
		t.Fatal("EventDetail mismatch")
	}
}

func TestTodoAndMedia(t *testing.T) {
	items := ParseTodo(map[string]any{
		"items": []any{
			map[string]any{"summary": "Buy milk", "uid": "a", "status": "needs_action", "due": nil},
			map[string]any{"summary": "No uid", "status": "needs_action"},
			map[string]any{"uid": "c", "status": "needs_action"},
			map[string]any{"summary": "Water plants", "uid": "d", "status": "completed", "due": "2026-11-27"},
			map[string]any{"summary": "Call", "uid": "e", "due": "2026-11-27T17:30:00+05:30"},
			"garbage",
		},
	})
	if len(items) != 3 || items[0].UID != "a" || !items[1].Done || items[2].Due == nil {
		t.Fatalf("ParseTodo = %+v", items)
	}
	now := time.Date(2026, 11, 25, 12, 0, 0, 0, time.Local)
	if txt, over := DueText(DayWhen(Date{2026, 11, 25}), now); txt != "Due today" || over {
		t.Fatalf("today = (%q, %v)", txt, over)
	}
	if txt, over := DueText(DayWhen(Date{2026, 11, 24}), now); txt != "Due yesterday" || !over {
		t.Fatalf("yesterday = (%q, %v)", txt, over)
	}
	if txt, over := DueText(DayWhen(Date{2026, 11, 26}), now); txt != "Due tomorrow" || over {
		t.Fatalf("tomorrow = (%q, %v)", txt, over)
	}
	if txt, over := DueText(DayWhen(Date{2026, 11, 27}), now); txt != "Due Fri 27 Nov" || over {
		t.Fatalf("future = (%q, %v)", txt, over)
	}
	if txt, over := DueText(AtWhen(time.Date(2026, 11, 25, 9, 0, 0, 0, time.Local)), now); txt != "Due 09:00" || !over {
		t.Fatalf("past timed = (%q, %v)", txt, over)
	}

	const updated = 1795559285.0
	player := fakeEntity("playing", map[string]any{
		"media_title":               "Made Up Song",
		"media_album_name":          "Pretend Album",
		"media_position":            30.0,
		"media_position_updated_at": "2026-11-24T22:28:05+00:00",
		"media_duration":            200.0,
	})
	pb := Playback(player, updated+10)
	if !pb.Playing || !pb.Active || !pb.HasPosition || math.Abs(float64(pb.Position)-0.2) > 1e-5 {
		t.Fatalf("Playback playing = %+v", pb)
	}
	player.State = "paused"
	pb = Playback(player, updated+100)
	if pb.Playing || !pb.Active || math.Abs(float64(pb.Position)-0.15) > 1e-5 {
		t.Fatalf("Playback paused = %+v", pb)
	}
	player.State = "playing"
	pb = Playback(player, updated+500)
	if pb.Position != 1.0 {
		t.Fatalf("Playback clamped = %v", pb.Position)
	}
	if Playback(nil, updated).Active {
		t.Fatal("nil player should be inactive")
	}
}

func TestEntitySheetsLightFanHistoryTimeline(t *testing.T) {
	light := &EntityInfo{
		State:       "on",
		LastChanged: 100,
		Attrs: map[string]any{
			"supported_color_modes": []any{"hs", "white"},
			"color_mode":            "hs",
			"hs_color":              []any{31.0, 94.5},
			"brightness":            255,
		},
	}
	data, colors := BuildEntitySheet("light.neon", "Neon", light, nil, false, 200)
	if data.Kind != SheetLight || data.Name != "Neon" || !data.Loading || !data.CanToggle || data.Level != 1.0 {
		t.Fatalf("light sheet = %+v", data)
	}
	if len(colors) != 9 || colors[0].Data["white"] != true || data.Swatch != 2 {
		t.Fatalf("light swatches = len %d, current %d", len(colors), data.Swatch)
	}

	fan := &EntityInfo{
		State:       "on",
		LastChanged: 100,
		Attrs: map[string]any{
			"preset_modes":    []any{"Auto", "Sleep"},
			"preset_mode":     "Sleep",
			"percentage":      33,
			"percentage_step": 33.333333333333336,
		},
	}
	data, _ = BuildEntitySheet("fan.purifier", "", fan, nil, true, 200)
	if data.Kind != SheetFan || data.LevelSteps != 3 || data.Preset != 1 || len(data.Presets) != 2 || data.Loading {
		t.Fatalf("fan sheet = %+v", data)
	}

	now := 10.0 * daySeconds
	temp := fakeEntity("21", map[string]any{"unit_of_measurement": "°C"})
	pts := []HistoryPoint{{Time: now - 2*daySeconds, State: "20"}, {Time: now - 3600, State: "22"}}
	data, _ = BuildEntitySheet("sensor.t", "", temp, pts, true, now)
	if data.Kind != SheetHistory || !data.HasGraph || data.GraphLow != "20°C" || data.GraphHigh != "22°C" {
		t.Fatalf("history sheet = %+v", data)
	}

	sw := fakeEntity("on", nil)
	pts = []HistoryPoint{{Time: now - 2*daySeconds, State: "off"}, {Time: now - daySeconds/2, State: "on"}}
	data, _ = BuildEntitySheet("switch.s", "", sw, pts, true, now)
	if data.Kind != SheetSwitch || len(data.Timeline) != 2 ||
		data.Timeline[0].Start != 0 || data.Timeline[0].Fraction != 0.5 ||
		data.Timeline[1].Start != 0.5 || data.Timeline[1].Fraction != 0.5 {
		t.Fatalf("timeline = %+v", data.Timeline)
	}

	if hueRGB(0) != FromRGB(255, 0, 0) || hueRGB(120) != FromRGB(0, 255, 0) || hueRGB(240) != FromRGB(0, 0, 255) {
		t.Fatal("hueRGB mismatch")
	}
}
