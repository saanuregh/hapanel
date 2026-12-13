package look

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/saanuregh/hapanel/internal/graph"
	"github.com/saanuregh/hapanel/internal/icons"
)

// ForecastKind distinguishes daily and hourly weather forecasts.
type ForecastKind int

const (
	ForecastDaily ForecastKind = iota
	ForecastHourly
)

// ForecastKey keys a forecast map by weather entity ID and forecast kind.
type ForecastKey struct {
	EntityID string
	Kind     ForecastKind
}

// ForecastEntry is one slot from HA's weather/subscribe_forecast event.
type ForecastEntry struct {
	// Time is seconds since the Unix epoch.
	Time                     int64
	Condition                string
	Temperature              *float64
	TempLow                  *float64
	Precipitation            *float64
	PrecipitationProbability *float64
	Humidity                 *float64
	WindSpeed                *float64
	WindBearing              *float64
	UVIndex                  *float64
	IsDaytime                *bool
}

// WeatherScene selects the illustrated sky scene on the weather card and sheet.
type WeatherScene int

const (
	SceneClear WeatherScene = iota
	ScenePartlyCloudy
	SceneCloudy
	SceneFog
	SceneRain
	ScenePouring
	SceneSnow
	SceneLightning
	SceneWindy
)

// GraphLabel places a label in normalized 0..1 graph coordinates.
type GraphLabel struct {
	X, Y float32
	Text string
}

// DayView holds one daily forecast row with shared-scale temperature range bars.
type DayView struct {
	Label      string
	Icon       string
	IconColor  RGB
	High       string
	Low        string
	From       float32
	To         float32
	Rain       string
	RainChance float32
}

// HourView holds one 3-hour slot for the weather sheet's hourly strip.
type HourView struct {
	Time        string
	Icon        string
	IconColor   RGB
	Temperature string
	RainChance  float32
}

// WeatherData holds the rendered state for a weather card or sheet header.
type WeatherData struct {
	Condition   string
	Icon        string
	IconColor   RGB
	Temperature string
	Unit        string
	Detail      string
	Scene       WeatherScene
	Night       bool
	SkyTop      RGB
	SkyBottom   RGB
	Rain        string
	Curve       graph.Curve
	HasCurve    bool
	CurveLabels []GraphLabel
	Hours       []GraphLabel
}

// ParseForecast parses a weather/subscribe_forecast event body.
func ParseForecast(event map[string]any) (ForecastKind, []ForecastEntry, bool) {
	kindStr, ok := event["type"].(string)
	if !ok {
		return 0, nil, false
	}
	var kind ForecastKind
	switch kindStr {
	case "daily":
		kind = ForecastDaily
	case "hourly":
		kind = ForecastHourly
	default:
		return 0, nil, false
	}
	raw, _ := event["forecast"].([]any)
	entries := make([]ForecastEntry, 0, len(raw))
	for _, item := range raw {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if e, ok := parseForecastEntry(m); ok {
			entries = append(entries, e)
		}
	}
	return kind, entries, true
}

func parseForecastEntry(m map[string]any) (ForecastEntry, bool) {
	dtStr, ok := m["datetime"].(string)
	if !ok {
		return ForecastEntry{}, false
	}
	t, err := time.Parse(time.RFC3339Nano, dtStr)
	if err != nil {
		return ForecastEntry{}, false
	}
	optFloat := func(key string) *float64 {
		v, ok := m[key]
		if !ok {
			return nil
		}
		f, ok := asFloat64(v)
		if !ok {
			return nil
		}
		return &f
	}
	var isDay *bool
	if b, ok := m["is_daytime"].(bool); ok {
		isDay = &b
	}
	cond, _ := m["condition"].(string)
	return ForecastEntry{
		Time:                     t.Unix(),
		Condition:                cond,
		Temperature:              optFloat("temperature"),
		TempLow:                  optFloat("templow"),
		Precipitation:            optFloat("precipitation"),
		PrecipitationProbability: optFloat("precipitation_probability"),
		Humidity:                 optFloat("humidity"),
		WindSpeed:                optFloat("wind_speed"),
		WindBearing:              optFloat("wind_bearing"),
		UVIndex:                  optFloat("uv_index"),
		IsDaytime:                isDay,
	}, true
}

// WeatherSceneFor maps a Home Assistant weather condition to its scene.
func WeatherSceneFor(condition string) WeatherScene {
	switch condition {
	case "sunny", "clear-night":
		return SceneClear
	case "partlycloudy":
		return ScenePartlyCloudy
	case "fog":
		return SceneFog
	case "rainy", "hail", "snowy-rainy":
		return SceneRain
	case "pouring":
		return ScenePouring
	case "snowy":
		return SceneSnow
	case "lightning", "lightning-rainy":
		return SceneLightning
	case "windy", "windy-variant":
		return SceneWindy
	default:
		return SceneCloudy
	}
}

// WeatherSky returns the sky gradient's top and bottom RGB colours.
func WeatherSky(scene WeatherScene, night bool) (top, bottom RGB) {
	switch scene {
	case SceneClear:
		if night {
			return 0x1b2150, 0x0a0d1f
		}
		return 0x3b82e0, 0x173a72
	case ScenePartlyCloudy:
		if night {
			return 0x22284a, 0x0d1020
		}
		return 0x4a6fa3, 0x1c2c48
	case SceneCloudy:
		return 0x434b5c, 0x1b1f28
	case SceneFog:
		return 0x4a515e, 0x1d2129
	case SceneRain:
		return 0x2e3e58, 0x141a26
	case ScenePouring:
		return 0x26324a, 0x10141e
	case SceneSnow:
		return 0x56637a, 0x232a38
	case SceneLightning:
		return 0x2f2850, 0x120f22
	case SceneWindy:
		return 0x34525e, 0x16242a
	default:
		return 0x434b5c, 0x1b1f28
	}
}

// ConditionColor returns the icon colour for a weather condition.
func ConditionColor(condition string) RGB {
	switch condition {
	case "sunny":
		return 0xffc94d
	case "clear-night":
		return 0xc9d4ff
	case "partlycloudy":
		return 0xffd98a
	case "cloudy":
		return 0xc5cdd9
	case "fog":
		return 0xd3d9e2
	case "rainy", "pouring":
		return 0x7cc4ff
	case "snowy", "snowy-rainy", "hail":
		return 0xe8f1ff
	case "lightning", "lightning-rainy":
		return 0xffd84d
	case "windy", "windy-variant":
		return 0xa7e3d8
	default:
		return 0xff8a80
	}
}

// Compass returns the 8-point compass direction for bearing in degrees (65 -> "NE").
func Compass(bearing float64) string {
	points := [8]string{"N", "NE", "E", "SE", "S", "SW", "W", "NW"}
	norm := math.Mod(math.Mod(bearing, 360.0)+360.0, 360.0)
	idx := int((norm+22.5)/45.0) % 8
	return points[idx]
}

func upcomingForecasts(entries []ForecastEntry, kind ForecastKind, now int64) []ForecastEntry {
	slot := int64(3600)
	if kind == ForecastDaily {
		slot = 24 * 3600
	}
	var out []ForecastEntry
	for _, e := range entries {
		if e.Time+slot > now {
			out = append(out, e)
		}
	}
	return out
}

func slotLabel(entry ForecastEntry, kind ForecastKind, now int64) string {
	t := LocalTime(entry.Time)
	if kind == ForecastHourly {
		return fmt.Sprintf("%02d:00", t.Hour())
	}
	if DateOf(t) == DateOf(LocalTime(now)) {
		return "Today"
	}
	return Weekdays[(int(t.Weekday())+6)%7]
}

func degreesStr(v *float64) string {
	if v == nil {
		return ""
	}
	return fmt.Sprintf("%.0f°", *v)
}

// Days builds up to slots forecast rows with lows and highs placed on a shared scale.
func Days(entries []ForecastEntry, kind ForecastKind, now int64, slots int) []DayView {
	shown := upcomingForecasts(entries, kind, now)
	if len(shown) > slots {
		shown = shown[:slots]
	}
	low := math.Inf(1)
	high := math.Inf(-1)
	for _, e := range shown {
		lo := e.TempLow
		if lo == nil {
			lo = e.Temperature
		}
		if lo != nil && *lo < low {
			low = *lo
		}
		if e.Temperature != nil && *e.Temperature > high {
			high = *e.Temperature
		}
	}
	span := max(high-low, 1.0)
	out := make([]DayView, 0, len(shown))
	for _, e := range shown {
		night := e.IsDaytime != nil && !*e.IsDaytime
		top := low
		if e.Temperature != nil {
			top = *e.Temperature
		}
		bottom := top
		if e.TempLow != nil {
			bottom = *e.TempLow
		}
		chance := 0.0
		if e.PrecipitationProbability != nil {
			chance = *e.PrecipitationProbability
		}
		rain := ""
		if chance >= 20.0 {
			rain = fmt.Sprintf("%.0f%%", chance)
		}
		out = append(out, DayView{
			Label:      slotLabel(e, kind, now),
			Icon:       icons.Condition(e.Condition, night),
			IconColor:  ConditionColor(e.Condition),
			High:       degreesStr(e.Temperature),
			Low:        degreesStr(e.TempLow),
			From:       float32((bottom - low) / span),
			To:         float32((top - low) / span),
			Rain:       rain,
			RainChance: float32(chance / 100.0),
		})
	}
	return out
}

// Hourly builds every third hour of the next day (up to 8 entries) for the weather sheet.
func Hourly(entries []ForecastEntry, now int64) []HourView {
	up := upcomingForecasts(entries, ForecastHourly, now)
	var out []HourView
	for i := 0; i < len(up) && len(out) < 8; i += 3 {
		e := up[i]
		t := LocalTime(e.Time)
		night := t.Hour() < 6 || t.Hour() >= 18
		chance := 0.0
		if e.PrecipitationProbability != nil {
			chance = *e.PrecipitationProbability
		}
		out = append(out, HourView{
			Time:        fmt.Sprintf("%02d", t.Hour()),
			Icon:        icons.Condition(e.Condition, night),
			IconColor:   ConditionColor(e.Condition),
			Temperature: degreesStr(e.Temperature),
			RainChance:  float32(chance / 100.0),
		})
	}
	return out
}

func buildWeatherCurve(hourly []ForecastEntry, now int64, data *WeatherData) {
	up := upcomingForecasts(hourly, ForecastHourly, now)
	var hours []ForecastEntry
	for _, e := range up {
		if e.Temperature != nil {
			hours = append(hours, e)
			if len(hours) == 25 {
				break
			}
		}
	}
	if len(hours) < 2 {
		return
	}
	points := make([]graph.Point, len(hours))
	for i, e := range hours {
		points[i] = graph.Point{Time: float64(i), Value: *e.Temperature}
	}
	drawn, ok := graph.Build(points, 0.0, float64(max(len(points), 2)-1), 0.2, graph.Scale{})
	if !ok {
		return
	}
	last := len(points) - 1
	maxIdx := 0
	minIdx := 0
	for i := 1; i < len(points); i++ {
		if points[i].Value >= points[maxIdx].Value {
			maxIdx = i
		}
		if points[i].Value < points[minIdx].Value {
			minIdx = i
		}
	}
	var marks []int
	for _, idx := range []int{0, maxIdx, minIdx, last} {
		far := true
		for _, m := range marks {
			diff := m - idx
			if diff < 0 {
				diff = -diff
			}
			if diff < 3 {
				far = false
				break
			}
		}
		if far {
			marks = append(marks, idx)
		}
	}
	labels := make([]GraphLabel, len(marks))
	for i, idx := range marks {
		x, y := drawn.Point(idx)
		labels[i] = GraphLabel{
			X:    x,
			Y:    y,
			Text: fmt.Sprintf("%.0f°", points[idx].Value),
		}
	}
	var hourMarks []GraphLabel
	for i := 0; i <= last; i += 4 {
		x, _ := drawn.Point(i)
		txt := "Now"
		if i > 0 {
			txt = fmt.Sprintf("%02d:00", LocalTime(hours[i].Time).Hour())
		}
		hourMarks = append(hourMarks, GraphLabel{X: x, Y: 1.0, Text: txt})
	}
	data.Curve = drawn
	data.HasCurve = true
	data.CurveLabels = labels
	data.Hours = hourMarks
}

// BuildWeather constructs the weather card view data from entity state, sun.sun, and forecasts.
func BuildWeather(entityID string, state, sun *EntityInfo, forecasts map[ForecastKey][]ForecastEntry, now int64) WeatherData {
	condition := "unavailable"
	if state != nil {
		condition = state.State
	}
	var night bool
	if sun != nil {
		night = sun.State == "below_horizon"
	} else {
		night = condition == "clear-night"
	}
	scene := WeatherSceneFor(condition)
	skyTop, skyBottom := WeatherSky(scene, night)

	var today *ForecastEntry
	if daily := forecasts[ForecastKey{EntityID: entityID, Kind: ForecastDaily}]; len(daily) > 0 {
		if up := upcomingForecasts(daily, ForecastDaily, now); len(up) > 0 {
			today = &up[0]
		}
	}

	var detail []string
	if feels, ok := state.Number("apparent_temperature"); ok {
		detail = append(detail, fmt.Sprintf("Feels like %s°", Number(feels, 0)))
	}
	if hum, ok := state.Number("humidity"); ok {
		detail = append(detail, fmt.Sprintf("Humidity %.0f%%", hum))
	}
	if today != nil && today.Temperature != nil && today.TempLow != nil {
		detail = append(detail, fmt.Sprintf("H %.0f°  L %.0f°", *today.Temperature, *today.TempLow))
	}

	rain := ""
	if today != nil && today.PrecipitationProbability != nil {
		rain = fmt.Sprintf("%.0f%%", *today.PrecipitationProbability)
	}

	temp := "—"
	if t, ok := state.Number("temperature"); ok {
		temp = Number(t, 1)
	}
	unit, _ := state.Text("temperature_unit")

	data := WeatherData{
		Condition:   Humanize(condition),
		Icon:        icons.Condition(condition, night),
		IconColor:   ConditionColor(condition),
		Temperature: temp,
		Unit:        unit,
		Detail:      strings.Join(detail, "  ·  "),
		Scene:       scene,
		Night:       night,
		SkyTop:      skyTop,
		SkyBottom:   skyBottom,
		Rain:        rain,
	}
	if hourly := forecasts[ForecastKey{EntityID: entityID, Kind: ForecastHourly}]; len(hourly) > 0 {
		buildWeatherCurve(hourly, now, &data)
	}
	return data
}
