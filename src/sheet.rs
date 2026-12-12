//! The detail sheet: what it shows for an entity, and which service each of its controls calls.

use chrono::Timelike;
use serde_json::{Value, json};
use slint::Color;

use crate::dashboard::{ForecastKind, WeatherCard};
use crate::entities::{EntityState, domain};
use crate::format::{local, model};
use crate::history::{Point, numeric_since};
use crate::look::{self, hex, number};
use crate::strip::clock_text;
use crate::weather_view::{self, Forecasts};
use crate::{GraphLabel, SegmentData, SheetData, SheetKind, StatRow, controls, graph, icons};

const DAY: f64 = 86_400.0;

/// A color the sheet offers for a light, and the `light.turn_on` data that picks it.
pub struct Swatch {
    pub color: Color,
    pub data: Value,
    hue: Option<f64>,
}

fn swatches(state: Option<&EntityState>) -> Vec<Swatch> {
    let modes: Vec<&str> = state
        .and_then(|s| s.attribute("supported_color_modes"))
        .and_then(Value::as_array)
        .map(|m| m.iter().filter_map(Value::as_str).collect())
        .unwrap_or_default();
    let has = |mode: &str| modes.contains(&mode);
    let mut out = Vec::new();
    if has("color_temp") {
        for kelvin in [2700.0, 4000.0, 6000.0] {
            out.push(Swatch {
                color: look::kelvin_color(kelvin),
                data: json!({ "color_temp_kelvin": kelvin as u32 }),
                hue: None,
            });
        }
    } else if has("white") {
        out.push(Swatch {
            color: hex(0xfff1dc),
            data: json!({ "white": true }),
            hue: None,
        });
    }
    if ["hs", "rgb", "rgbw", "rgbww", "xy"].iter().any(|m| has(m)) {
        for hue in [0.0, 28.0, 50.0, 130.0, 190.0, 225.0, 275.0, 320.0] {
            let (r, g, b) = hue_rgb(hue);
            out.push(Swatch {
                color: Color::from_rgb_u8(r, g, b),
                data: json!({ "hs_color": [hue, 100.0] }),
                hue: Some(hue),
            });
        }
    }
    out
}

/// A fully saturated, full-value color at `hue` degrees.
fn hue_rgb(hue: f64) -> (u8, u8, u8) {
    let h = (hue % 360.0) / 60.0;
    let x = 1.0 - (h % 2.0 - 1.0).abs();
    let (r, g, b) = match h as u32 {
        0 => (1.0, x, 0.0),
        1 => (x, 1.0, 0.0),
        2 => (0.0, 1.0, x),
        3 => (0.0, x, 1.0),
        4 => (x, 0.0, 1.0),
        _ => (1.0, 0.0, x),
    };
    let byte = |v: f64| (v * 255.0).round() as u8;
    (byte(r), byte(g), byte(b))
}

/// The swatch matching the light's current color, if any.
fn current_swatch(swatches: &[Swatch], state: Option<&EntityState>) -> i32 {
    let attribute = |name: &str| state.and_then(|s| s.attribute(name));
    let mode = attribute("color_mode").and_then(Value::as_str);
    let found = match mode {
        Some("hs" | "rgb" | "xy" | "rgbw" | "rgbww") => {
            let hue = attribute("hs_color")
                .and_then(Value::as_array)
                .and_then(|hs| hs.first())
                .and_then(Value::as_f64);
            hue.and_then(|hue| {
                swatches.iter().position(|s| {
                    s.hue.is_some_and(|h| {
                        let d = (h - hue).abs() % 360.0;
                        d.min(360.0 - d) < 12.0
                    })
                })
            })
        }
        Some("color_temp") => {
            let kelvin = attribute("color_temp_kelvin").and_then(Value::as_f64);
            kelvin.and_then(|k| {
                swatches.iter().position(|s| {
                    s.data
                        .get("color_temp_kelvin")
                        .and_then(Value::as_f64)
                        .is_some_and(|sk| (sk - k).abs() < 500.0)
                })
            })
        }
        Some("white") => swatches.iter().position(|s| s.data.get("white").is_some()),
        _ => None,
    };
    found.map_or(-1, |i| i as i32)
}

fn local_hour(time: f64) -> String {
    let time = local(time as i64);
    clock_text(time.hour(), time.minute())
}

/// Time marks under a day-long graph: every six hours, and now at the end.
fn day_marks(now: f64) -> Vec<GraphLabel> {
    (0..=4)
        .map(|i| GraphLabel {
            x: i as f32 / 4.0,
            y: 1.0,
            text: if i == 4 {
                "Now".into()
            } else {
                local_hour(now - DAY + i as f64 * DAY / 4.0).into()
            },
        })
        .collect()
}

/// The day's states as colored segments, for entities whose states are not numbers.
fn timeline(points: &[Point], now: f64, accent: Color) -> Vec<SegmentData> {
    let start = now - DAY;
    let mut segments = Vec::new();
    let held = points.iter().rev().find(|p| p.time <= start);
    let mut current = held.map(|p| (start, p.state.as_str()));
    for point in points.iter().filter(|p| p.time > start) {
        if let Some((from, state)) = current {
            segments.push((from, point.time, state.to_owned()));
        }
        current = Some((point.time, point.state.as_str()));
    }
    if let Some((from, state)) = current {
        segments.push((from, now, state.to_owned()));
    }
    segments
        .into_iter()
        .map(|(from, to, state)| SegmentData {
            name: look::humanize(&state).into(),
            start: ((from - start) / DAY) as f32,
            fraction: ((to - from) / DAY) as f32,
            color: match state.as_str() {
                "on" | "open" | "playing" | "home" => accent,
                "unavailable" | "unknown" => hex(0x5c2a2a),
                _ => hex(0x2a2c35),
            },
            ..SegmentData::default()
        })
        .collect()
}

const HIDDEN: &[&str] = &[
    "friendly_name",
    "icon",
    "entity_picture",
    "supported_features",
    "supported_color_modes",
    "unit_of_measurement",
    "device_class",
    "state_class",
    "attribution",
    "hs_color",
    "rgb_color",
    "xy_color",
    "preset_modes",
    "percentage_step",
    "min_color_temp_kelvin",
    "max_color_temp_kelvin",
    "min_mireds",
    "max_mireds",
    "color_temp",
    "brightness",
    "percentage",
    "preset_mode",
];

/// Attribute values with a plainer name than their raw one.
fn plain(value: &str) -> String {
    match value {
        "hs" | "rgb" | "rgbw" | "rgbww" | "xy" => "Color".into(),
        "color_temp" => "White temperature".into(),
        "onoff" => "On/off".into(),
        other => look::humanize(other),
    }
}

fn details(state: Option<&EntityState>) -> Vec<StatRow> {
    let mut rows = Vec::new();
    if let Some(entity) = state {
        for (key, value) in &entity.attributes {
            if HIDDEN.contains(&key.as_str()) || rows.len() >= 3 {
                continue;
            }
            let text = match value {
                Value::String(s) => plain(s),
                Value::Number(n) => n.as_f64().map_or_else(String::new, |n| number(n, 2)),
                Value::Bool(b) => if *b { "Yes" } else { "No" }.into(),
                _ => continue,
            };
            rows.push(StatRow {
                label: look::humanize(key).into(),
                value: text.into(),
            });
        }
        if entity.last_changed > 0.0 {
            rows.push(StatRow {
                label: "Last changed".into(),
                value: local_hour(entity.last_changed).into(),
            });
        }
    }
    rows
}

/// What a sheet for one entity shows; `history` is None while it loads.
pub fn entity(
    entity_id: &str,
    configured_name: Option<&str>,
    state: Option<&EntityState>,
    history: Option<&[Point]>,
    now: f64,
) -> (SheetData, Vec<Swatch>) {
    let domain = domain(entity_id);
    let accent = look::accent(entity_id, state);
    let (value, unit) = look::value(entity_id, state);
    let attribute = |name: &str| state.and_then(|s| s.attribute(name));
    let can_toggle = controls::can_toggle(entity_id) && look::available(state);
    let kind = match domain {
        "light" => SheetKind::Light,
        "fan" => SheetKind::Fan,
        _ if can_toggle => SheetKind::Switch,
        _ => SheetKind::History,
    };
    let mut data = SheetData {
        kind,
        name: look::name(entity_id, configured_name, state).into(),
        icon: icons::for_entity(entity_id, None, state).into(),
        accent,
        value: value.into(),
        unit: unit.into(),
        since: look::since(state.map_or(0.0, |s| s.last_changed), now).into(),
        on: look::is_on(state),
        available: look::available(state),
        can_toggle,
        level: look::level(entity_id, state).unwrap_or(0.0),
        loading: history.is_none(),
        preset: -1,
        swatch: -1,
        graph_times: model(day_marks(now)),
        details: model(details(state)),
        ..SheetData::default()
    };
    let mut colors = Vec::new();
    match domain {
        "light" => {
            data.level_label = "Brightness".into();
            colors = swatches(state);
            data.swatch = current_swatch(&colors, state);
            data.swatches = model(colors.iter().map(|s| s.color).collect());
        }
        "fan" => {
            data.level_label = "Speed".into();
            let step = attribute("percentage_step").and_then(Value::as_f64);
            data.level_steps = step.map_or(0, |s| (100.0 / s).round() as i32);
            let presets: Vec<slint::SharedString> = attribute("preset_modes")
                .and_then(Value::as_array)
                .map(|p| p.iter().filter_map(Value::as_str).map(Into::into).collect())
                .unwrap_or_default();
            let current = attribute("preset_mode").and_then(Value::as_str);
            data.preset = presets
                .iter()
                .position(|p| Some(p.as_str()) == current)
                .map_or(-1, |i| i as i32);
            data.presets = model(presets);
        }
        _ => {}
    }
    if let Some(points) = history {
        let series = numeric_since(points, now - DAY);
        let unit = state
            .and_then(|s| s.text("unit_of_measurement"))
            .unwrap_or("");
        let buckets = graph::buckets(&series, now - DAY, now, 96);
        if let Some(drawn) = graph::build(&buckets, now - DAY, now, 0.1, graph::scale_for(unit)) {
            let with_unit = |v: f64| {
                let decimals = look::decimals_for(unit, v).unwrap_or(1);
                look::with_unit(&number(v, decimals), unit)
            };
            data.graph_line = drawn.line.into();
            data.graph_area = drawn.area.into();
            data.graph_high = with_unit(drawn.high).into();
            data.graph_low = with_unit(drawn.low).into();
        } else if series.is_empty() {
            data.timeline = model(timeline(points, now, accent));
        }
    }
    (data, colors)
}

/// The weather sheet: the next day hour by hour, and the week.
pub fn weather(
    card: &WeatherCard,
    state: Option<&EntityState>,
    sun: Option<&EntityState>,
    forecasts: &Forecasts,
    now: i64,
) -> SheetData {
    let weather = weather_view::weather(card, state, sun, forecasts, now);
    let hourly = forecasts
        .get(&(card.entity_id.clone(), ForecastKind::Hourly))
        .map(|h| weather_view::hourly(h, now))
        .unwrap_or_default();
    let daily = forecasts
        .get(&(card.entity_id.clone(), ForecastKind::Daily))
        .map(|d| weather_view::days(d, ForecastKind::Daily, now, 7))
        .unwrap_or_default();
    let mut rows = Vec::new();
    let attribute = |name: &str| state.and_then(|s| s.number(name));
    let text = |name: &str| state.and_then(|s| s.text(name)).unwrap_or("");
    let mut row = |label: &str, value: String| {
        rows.push(StatRow {
            label: label.into(),
            value: value.into(),
        });
    };
    if let Some(speed) = attribute("wind_speed") {
        let mut wind = look::with_unit(&number(speed, 0), text("wind_speed_unit"));
        if let Some(bearing) = attribute("wind_bearing") {
            wind = format!("{wind} {}", weather_view::compass(bearing));
        }
        row("Wind", wind);
    }
    if let Some(pressure) = attribute("pressure") {
        row(
            "Pressure",
            look::with_unit(&number(pressure, 0), text("pressure_unit")),
        );
    }
    for (label, key, unit) in [
        ("Dew point", "dew_point", text("temperature_unit")),
        ("Visibility", "visibility", text("visibility_unit")),
        ("Wind gusts", "wind_gust_speed", text("wind_speed_unit")),
        ("Cloud cover", "cloud_coverage", "%"),
    ] {
        if let Some(value) = attribute(key) {
            row(label, look::with_unit(&number(value, 1), unit));
        }
    }
    SheetData {
        kind: SheetKind::Weather,
        name: card
            .name
            .clone()
            .unwrap_or_else(|| look::name(&card.entity_id, None, state))
            .into(),
        icon: weather.icon.clone(),
        accent: weather.icon_color,
        value: look::with_unit(&weather.temperature, &weather.unit).into(),
        since: format!("{} · {}", weather.condition, weather.detail).into(),
        on: true,
        available: look::available(state),
        preset: -1,
        swatch: -1,
        weather,
        hourly: model(hourly),
        daily: model(daily),
        details: model(rows),
        ..SheetData::default()
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use slint::Model;

    fn state(value: &str, attributes: Value) -> Option<EntityState> {
        Some(EntityState {
            last_changed: 100.0,
            ..EntityState::fake(value, attributes)
        })
    }

    fn point(time: f64, state: &str) -> Point {
        Point {
            time,
            state: state.into(),
        }
    }

    #[test]
    fn weather_sheet_shows_humidity_and_lists_wind_and_pressure() {
        let card = WeatherCard {
            entity_id: "weather.home".into(),
            name: None,
        };
        let weather = state(
            "fog",
            json!({"temperature": 22.5, "temperature_unit": "°C", "humidity": 87,
                "wind_speed": 11.1, "wind_speed_unit": "km/h", "wind_bearing": 65,
                "pressure": 1016.64, "pressure_unit": "hPa", "dew_point": 18.2}),
        );
        let now = 1_795_485_000;
        let mut forecasts = Forecasts::new();
        forecasts.insert(
            ("weather.home".into(), ForecastKind::Hourly),
            (0..30)
                .map(|h| crate::weather::Forecast {
                    time: now - 1800 + h * 3600,
                    temperature: Some(22.0 + (h % 12) as f64 / 2.0),
                    ..Default::default()
                })
                .collect(),
        );
        let data = super::weather(&card, weather.as_ref(), None, &forecasts, now);
        let rows: Vec<(String, String)> = data
            .details
            .iter()
            .map(|r| (r.label.to_string(), r.value.to_string()))
            .collect();
        assert_eq!(
            rows[..3],
            [
                ("Wind".into(), "11 km/h NE".into()),
                ("Pressure".into(), "1017 hPa".into()),
                ("Dew point".into(), "18.2°C".into()),
            ]
        );
        // Humidity is in the summary line, as on the card.
        assert!(data.since.contains("Humidity 87%"), "{}", data.since);
        // The next day's curve, as on the card.
        assert!(data.weather.curve_line.starts_with("M 0.0"));
        assert_eq!(data.weather.hours.row_data(0).unwrap().text, "Now");
        assert_eq!(data.weather.curve_labels.row_data(0).unwrap().text, "22°");
    }

    #[test]
    fn light_sheet_offers_its_colors_and_marks_the_current_one() {
        let light = state(
            "on",
            json!({"supported_color_modes": ["hs", "white"], "color_mode": "hs",
                   "hs_color": [31.0, 94.5], "brightness": 255}),
        );
        let (data, colors) = entity("light.neon", Some("Neon"), light.as_ref(), None, 200.0);
        assert_eq!(data.kind, SheetKind::Light);
        assert_eq!(data.name, "Neon");
        assert!(data.loading && data.can_toggle);
        assert_eq!(data.level, 1.0);
        assert_eq!(colors.len(), 9);
        assert_eq!(colors[0].data, json!({"white": true}));
        // 31° is closest to the 28° swatch, second of the hues after white.
        assert_eq!(data.swatch, 2);
        assert_eq!(colors[2].data, json!({"hs_color": [28.0, 100.0]}));
    }

    #[test]
    fn fan_sheet_has_steps_and_presets() {
        let fan = state(
            "on",
            json!({"preset_modes": ["Auto", "Sleep"], "preset_mode": "Sleep",
                   "percentage": 33, "percentage_step": 33.333333333333336}),
        );
        let (data, _) = entity("fan.purifier", None, fan.as_ref(), Some(&[]), 200.0);
        assert_eq!(
            (data.kind, data.level_steps, data.preset),
            (SheetKind::Fan, 3, 1)
        );
        assert_eq!(data.presets.row_count(), 2);
        assert!(!data.loading);
    }

    #[test]
    fn numeric_history_is_a_graph_and_on_off_history_a_timeline() {
        let now = 10.0 * DAY;
        let temp = state("21", json!({"unit_of_measurement": "°C"}));
        let points = [point(now - 2.0 * DAY, "20"), point(now - 3600.0, "22")];
        let (data, _) = entity("sensor.t", None, temp.as_ref(), Some(&points), now);
        assert_eq!(data.kind, SheetKind::History);
        assert!(data.graph_line.starts_with('M'));
        assert_eq!(
            (data.graph_low.as_str(), data.graph_high.as_str()),
            ("20°C", "22°C")
        );

        let switch = state("on", json!({}));
        let points = [point(now - 2.0 * DAY, "off"), point(now - DAY / 2.0, "on")];
        let (data, _) = entity("switch.s", None, switch.as_ref(), Some(&points), now);
        assert_eq!(data.kind, SheetKind::Switch);
        let segments: Vec<(f32, f32)> = data
            .timeline
            .iter()
            .map(|s| (s.start, s.fraction))
            .collect();
        assert_eq!(segments, [(0.0, 0.5), (0.5, 0.5)]);
    }

    #[test]
    fn hues_are_saturated() {
        assert_eq!(hue_rgb(0.0), (255, 0, 0));
        assert_eq!(hue_rgb(120.0), (0, 255, 0));
        assert_eq!(hue_rgb(240.0), (0, 0, 255));
    }
}
