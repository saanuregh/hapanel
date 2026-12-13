package look

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"

	"github.com/saanuregh/hapanel/internal/graph"
	"github.com/saanuregh/hapanel/internal/icons"
)

const daySeconds = 86400.0

// HistoryPoint is one state sample from HA's history/history_during_period.
type HistoryPoint struct {
	Time  float64
	State string
}

// SheetKind selects which detail sheet drawer layout to render.
type SheetKind int

const (
	SheetLight SheetKind = iota
	SheetFan
	SheetSwitch
	SheetHistory
	SheetWeather
)

// Swatch is a colour option for a light sheet and its light.turn_on service payload.
type Swatch struct {
	Color RGB
	Data  map[string]any
	hue   *float64
}

// StatRow is a label/value row in a detail sheet.
type StatRow struct {
	Label string
	Value string
}

// Segment is one coloured state span in a 24h non-numeric timeline.
type Segment struct {
	Name     string
	Start    float32
	Fraction float32
	Color    RGB
}

// SheetData holds the complete presentation state for an entity or weather detail sheet.
type SheetData struct {
	Kind       SheetKind
	Name       string
	Icon       string
	Accent     RGB
	Value      string
	Unit       string
	Since      string
	On         bool
	Available  bool
	CanToggle  bool
	Level      float32
	LevelLabel string
	LevelSteps int
	Loading    bool
	Preset     int
	Presets    []string
	Swatch     int
	Swatches   []RGB
	Graph      graph.Curve
	HasGraph   bool
	GraphHigh  string
	GraphLow   string
	GraphTimes []GraphLabel
	Timeline   []Segment
	Details    []StatRow
	Weather    WeatherData
	Hourly     []HourView
	Daily      []DayView
}

// CanToggle reports whether the detail sheet shows an on/off toggle for entityID.
func CanToggle(entityID string) bool {
	domain, _, ok := strings.Cut(entityID, ".")
	if !ok {
		return false
	}
	switch domain {
	case "light", "fan", "switch", "input_boolean", "remote", "automation":
		return true
	default:
		return false
	}
}

// NumericSince extracts finite numeric samples from since onward, prepending
// the last numeric value held before since if one exists.
func NumericSince(points []HistoryPoint, since float64) []graph.Point {
	var values []graph.Point
	var held float64
	hasHeld := false
	for _, pt := range points {
		v, ok := Numeric(pt.State)
		if !ok {
			continue
		}
		if pt.Time < since {
			held = v
			hasHeld = true
		} else {
			values = append(values, graph.Point{Time: pt.Time, Value: v})
		}
	}
	if hasHeld {
		out := make([]graph.Point, 0, len(values)+1)
		out = append(out, graph.Point{Time: since, Value: held})
		out = append(out, values...)
		return out
	}
	return values
}

func stringSliceAttr(state *EntityInfo, name string) []string {
	raw, ok := state.Attr(name)
	if !ok {
		return nil
	}
	switch arr := raw.(type) {
	case []string:
		return arr
	case []any:
		out := make([]string, 0, len(arr))
		for _, v := range arr {
			if s, ok := v.(string); ok {
				out = append(out, s)
			}
		}
		return out
	default:
		return nil
	}
}

func buildSwatches(state *EntityInfo) []Swatch {
	modes := stringSliceAttr(state, "supported_color_modes")
	has := func(mode string) bool { return slices.Contains(modes, mode) }
	var out []Swatch
	if has("color_temp") {
		for _, kelvin := range []float64{2700, 4000, 6000} {
			out = append(out, Swatch{
				Color: KelvinColor(kelvin),
				Data:  map[string]any{"color_temp_kelvin": int(kelvin)},
			})
		}
	} else if has("white") {
		out = append(out, Swatch{
			Color: 0xfff1dc,
			Data:  map[string]any{"white": true},
		})
	}
	if has("hs") || has("rgb") || has("rgbw") || has("rgbww") || has("xy") {
		for _, hue := range []float64{0, 28, 50, 130, 190, 225, 275, 320} {
			h := hue
			out = append(out, Swatch{
				Color: hueRGB(hue),
				Data:  map[string]any{"hs_color": []float64{hue, 100.0}},
				hue:   &h,
			})
		}
	}
	return out
}

func hueRGB(hue float64) RGB {
	h := math.Mod(hue, 360.0) / 60.0
	if h < 0 {
		h += 6.0
	}
	x := 1.0 - math.Abs(math.Mod(h, 2.0)-1.0)
	var r, g, b float64
	switch int(h) {
	case 0:
		r, g, b = 1, x, 0
	case 1:
		r, g, b = x, 1, 0
	case 2:
		r, g, b = 0, 1, x
	case 3:
		r, g, b = 0, x, 1
	case 4:
		r, g, b = x, 0, 1
	default:
		r, g, b = 1, 0, x
	}
	toByte := func(v float64) uint8 { return uint8(math.Round(v * 255.0)) }
	return FromRGB(toByte(r), toByte(g), toByte(b))
}

func currentSwatch(swatches []Swatch, state *EntityInfo) int {
	mode, ok := state.Text("color_mode")
	if !ok {
		return -1
	}
	switch mode {
	case "hs", "rgb", "xy", "rgbw", "rgbww":
		raw, ok := state.Attr("hs_color")
		if !ok {
			return -1
		}
		var hue float64
		hasHue := false
		switch hs := raw.(type) {
		case []any:
			if len(hs) > 0 {
				hue, hasHue = asFloat64(hs[0])
			}
		case []float64:
			if len(hs) > 0 {
				hue, hasHue = hs[0], true
			}
		}
		if !hasHue {
			return -1
		}
		for i, s := range swatches {
			if s.hue != nil {
				d := math.Mod(math.Abs(*s.hue-hue), 360.0)
				if min(d, 360.0-d) < 12.0 {
					return i
				}
			}
		}
	case "color_temp":
		k, ok := state.Number("color_temp_kelvin")
		if !ok {
			return -1
		}
		for i, s := range swatches {
			if sk, ok := asFloat64(s.Data["color_temp_kelvin"]); ok && math.Abs(sk-k) < 500.0 {
				return i
			}
		}
	case "white":
		for i, s := range swatches {
			if _, ok := s.Data["white"]; ok {
				return i
			}
		}
	}
	return -1
}

func localHourText(unixSec float64) string {
	t := LocalTime(int64(unixSec))
	return ClockText(t.Hour(), t.Minute())
}

func dayMarks(now float64) []GraphLabel {
	out := make([]GraphLabel, 5)
	for i := range 5 {
		txt := "Now"
		if i < 4 {
			txt = localHourText(now - daySeconds + float64(i)*daySeconds/4.0)
		}
		out[i] = GraphLabel{
			X:    float32(i) / 4.0,
			Y:    1.0,
			Text: txt,
		}
	}
	return out
}

func buildTimeline(points []HistoryPoint, now float64, accent RGB) []Segment {
	start := now - daySeconds
	var curFrom float64
	var curState string
	hasCur := false
	for i := len(points) - 1; i >= 0; i-- {
		if points[i].Time <= start {
			curFrom = start
			curState = points[i].State
			hasCur = true
			break
		}
	}
	type rawSeg struct {
		from, to float64
		state    string
	}
	var segs []rawSeg
	for _, pt := range points {
		if pt.Time <= start {
			continue
		}
		if hasCur {
			segs = append(segs, rawSeg{from: curFrom, to: pt.Time, state: curState})
		}
		curFrom = pt.Time
		curState = pt.State
		hasCur = true
	}
	if hasCur {
		segs = append(segs, rawSeg{from: curFrom, to: now, state: curState})
	}
	out := make([]Segment, len(segs))
	for i, s := range segs {
		var c RGB
		switch s.state {
		case "on", "open", "playing", "home":
			c = accent
		case "unavailable", "unknown":
			c = 0x5c2a2a
		default:
			c = 0x2a2c35
		}
		out[i] = Segment{
			Name:     Humanize(s.state),
			Start:    float32((s.from - start) / daySeconds),
			Fraction: float32((s.to - s.from) / daySeconds),
			Color:    c,
		}
	}
	return out
}

var hiddenAttrs = map[string]bool{
	"friendly_name":         true,
	"icon":                  true,
	"entity_picture":        true,
	"supported_features":    true,
	"supported_color_modes": true,
	"unit_of_measurement":   true,
	"device_class":          true,
	"state_class":           true,
	"attribution":           true,
	"hs_color":              true,
	"rgb_color":             true,
	"xy_color":              true,
	"preset_modes":          true,
	"percentage_step":       true,
	"min_color_temp_kelvin": true,
	"max_color_temp_kelvin": true,
	"min_mireds":            true,
	"max_mireds":            true,
	"color_temp":            true,
	"brightness":            true,
	"percentage":            true,
	"preset_mode":           true,
}

func plainAttrValue(val string) string {
	switch val {
	case "hs", "rgb", "rgbw", "rgbww", "xy":
		return "Color"
	case "color_temp":
		return "White temperature"
	case "onoff":
		return "On/off"
	default:
		return Humanize(val)
	}
}

func entityDetails(state *EntityInfo) []StatRow {
	if state == nil {
		return nil
	}
	keys := make([]string, 0, len(state.Attrs))
	for k := range state.Attrs {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var rows []StatRow
	for _, k := range keys {
		if hiddenAttrs[k] || len(rows) >= 3 {
			continue
		}
		v := state.Attrs[k]
		var text string
		switch val := v.(type) {
		case string:
			text = plainAttrValue(val)
		case bool:
			if val {
				text = "Yes"
			} else {
				text = "No"
			}
		default:
			if n, ok := asFloat64(v); ok {
				text = Number(n, 2)
			} else {
				continue
			}
		}
		rows = append(rows, StatRow{Label: Humanize(k), Value: text})
	}
	if state.LastChanged > 0 {
		rows = append(rows, StatRow{
			Label: "Last changed",
			Value: localHourText(state.LastChanged),
		})
	}
	return rows
}

// BuildEntitySheet builds the detail sheet state for one entity. Pass hasHistory=false
// while history is still loading.
func BuildEntitySheet(
	entityID, configuredName string,
	state *EntityInfo,
	history []HistoryPoint,
	hasHistory bool,
	now float64,
) (SheetData, []Swatch) {
	domain := Domain(entityID)
	accent := Accent(entityID, state)
	val, unit := Value(entityID, state)
	canToggle := CanToggle(entityID) && Available(state)

	var kind SheetKind
	switch {
	case domain == "light":
		kind = SheetLight
	case domain == "fan":
		kind = SheetFan
	case canToggle:
		kind = SheetSwitch
	default:
		kind = SheetHistory
	}

	var stateStr, attrIcon, devClass string
	var lastChanged float64
	if state != nil {
		stateStr = state.State
		attrIcon, _ = state.Text("icon")
		devClass, _ = state.Text("device_class")
		lastChanged = state.LastChanged
	}
	lvl, _ := Level(entityID, state)

	data := SheetData{
		Kind:       kind,
		Name:       Name(entityID, configuredName, state),
		Icon:       icons.ForEntity(entityID, "", stateStr, attrIcon, devClass),
		Accent:     accent,
		Value:      val,
		Unit:       unit,
		Since:      Since(lastChanged, now),
		On:         IsOn(state),
		Available:  Available(state),
		CanToggle:  canToggle,
		Level:      lvl,
		Loading:    !hasHistory,
		Preset:     -1,
		Swatch:     -1,
		GraphTimes: dayMarks(now),
		Details:    entityDetails(state),
	}

	var colors []Swatch
	switch domain {
	case "light":
		data.LevelLabel = "Brightness"
		colors = buildSwatches(state)
		data.Swatch = currentSwatch(colors, state)
		data.Swatches = make([]RGB, len(colors))
		for i, c := range colors {
			data.Swatches[i] = c.Color
		}
	case "fan":
		data.LevelLabel = "Speed"
		if step, ok := state.Number("percentage_step"); ok && step > 0 {
			data.LevelSteps = int(math.Round(100.0 / step))
		}
		presets := stringSliceAttr(state, "preset_modes")
		current, hasCurrent := state.Text("preset_mode")
		if hasCurrent {
			if idx := slices.Index(presets, current); idx >= 0 {
				data.Preset = idx
			}
		}
		data.Presets = presets
	}

	if hasHistory {
		series := NumericSince(history, now-daySeconds)
		u, _ := state.Text("unit_of_measurement")
		buckets := graph.Buckets(series, now-daySeconds, now, 96)
		if drawn, ok := graph.Build(buckets, now-daySeconds, now, 0.1, graph.ScaleFor(u)); ok {
			fmtBound := func(v float64) string {
				dec, ok := DecimalsFor(u, v)
				if !ok {
					dec = 1
				}
				return WithUnit(Number(v, dec), u)
			}
			data.Graph = drawn
			data.HasGraph = true
			data.GraphHigh = fmtBound(drawn.High)
			data.GraphLow = fmtBound(drawn.Low)
		} else if len(series) == 0 {
			data.Timeline = buildTimeline(history, now, accent)
		}
	}

	return data, colors
}

// BuildWeatherSheet builds the scrollable weather detail sheet with 24h curve,
// 3-hour strip, 7-day forecast, and meteorological details.
func BuildWeatherSheet(
	entityID, configuredName string,
	state, sun *EntityInfo,
	forecasts map[ForecastKey][]ForecastEntry,
	now int64,
) SheetData {
	w := BuildWeather(entityID, state, sun, forecasts, now)
	var hourly []HourView
	if h := forecasts[ForecastKey{EntityID: entityID, Kind: ForecastHourly}]; len(h) > 0 {
		hourly = Hourly(h, now)
	}
	var daily []DayView
	if d := forecasts[ForecastKey{EntityID: entityID, Kind: ForecastDaily}]; len(d) > 0 {
		daily = Days(d, ForecastDaily, now, 7)
	}

	var rows []StatRow
	addRow := func(label, value string) {
		rows = append(rows, StatRow{Label: label, Value: value})
	}
	text := func(key string) string {
		s, _ := state.Text(key)
		return s
	}

	if speed, ok := state.Number("wind_speed"); ok {
		wind := WithUnit(Number(speed, 0), text("wind_speed_unit"))
		if bearing, ok := state.Number("wind_bearing"); ok {
			wind = fmt.Sprintf("%s %s", wind, Compass(bearing))
		}
		addRow("Wind", wind)
	}
	if pressure, ok := state.Number("pressure"); ok {
		addRow("Pressure", WithUnit(Number(pressure, 0), text("pressure_unit")))
	}
	for _, item := range []struct {
		label, key, unit string
	}{
		{"Dew point", "dew_point", text("temperature_unit")},
		{"Visibility", "visibility", text("visibility_unit")},
		{"Wind gusts", "wind_gust_speed", text("wind_speed_unit")},
		{"Cloud cover", "cloud_coverage", "%"},
	} {
		if v, ok := state.Number(item.key); ok {
			addRow(item.label, WithUnit(Number(v, 1), item.unit))
		}
	}

	name := configuredName
	if name == "" {
		name = Name(entityID, "", state)
	}
	return SheetData{
		Kind:      SheetWeather,
		Name:      name,
		Icon:      w.Icon,
		Accent:    w.IconColor,
		Value:     WithUnit(w.Temperature, w.Unit),
		Since:     fmt.Sprintf("%s · %s", w.Condition, w.Detail),
		On:        true,
		Available: Available(state),
		Preset:    -1,
		Swatch:    -1,
		Weather:   w,
		Hourly:    hourly,
		Daily:     daily,
		Details:   rows,
	}
}
