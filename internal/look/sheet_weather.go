package look

import "fmt"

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
		Kind:         SheetWeather,
		Name:         name,
		Icon:         w.Icon,
		Accent:       w.IconColor,
		Value:        WithUnit(w.Temperature, w.Unit),
		Since:        fmt.Sprintf("%s · %s", w.Condition, w.Detail),
		On:           true,
		Available:    Available(state),
		Preset:       -1,
		Swatch:       -1,
		PresetTarget: -1,
		SwatchTarget: -1,
		Weather:      w,
		Hourly:       hourly,
		Daily:        daily,
		Details:      rows,
	}
}
