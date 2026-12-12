//! The weather card and the weather detail sheet, from the entity and its forecasts.

use std::collections::HashMap;

use chrono::{Datelike, Timelike};
use slint::{Color, SharedString};

use crate::dashboard::{ForecastKind, WeatherCard};
use crate::entities::EntityState;
use crate::format::{WEEKDAYS, local, model};
use crate::look::{hex, humanize, number};
use crate::weather::Forecast;
use crate::{DayData, GraphLabel, HourData, WeatherData, WeatherScene, graph, icons};

pub type Forecasts = HashMap<(String, ForecastKind), Vec<Forecast>>;

/// The sky a weather card draws.
fn scene(condition: &str) -> WeatherScene {
    match condition {
        "sunny" | "clear-night" => WeatherScene::Clear,
        "partlycloudy" => WeatherScene::PartlyCloudy,
        "fog" => WeatherScene::Fog,
        "rainy" | "hail" | "snowy-rainy" => WeatherScene::Rain,
        "pouring" => WeatherScene::Pouring,
        "snowy" => WeatherScene::Snow,
        "lightning" | "lightning-rainy" => WeatherScene::Lightning,
        "windy" | "windy-variant" => WeatherScene::Windy,
        _ => WeatherScene::Cloudy,
    }
}

/// The sky gradient's top and bottom colors.
fn sky(scene: WeatherScene, night: bool) -> (Color, Color) {
    let (top, bottom) = match (scene, night) {
        (WeatherScene::Clear, false) => (0x3b82e0, 0x173a72),
        (WeatherScene::Clear, true) => (0x1b2150, 0x0a0d1f),
        (WeatherScene::PartlyCloudy, false) => (0x4a6fa3, 0x1c2c48),
        (WeatherScene::PartlyCloudy, true) => (0x22284a, 0x0d1020),
        (WeatherScene::Cloudy, _) => (0x434b5c, 0x1b1f28),
        (WeatherScene::Fog, _) => (0x4a515e, 0x1d2129),
        (WeatherScene::Rain, _) => (0x2e3e58, 0x141a26),
        (WeatherScene::Pouring, _) => (0x26324a, 0x10141e),
        (WeatherScene::Snow, _) => (0x56637a, 0x232a38),
        (WeatherScene::Lightning, _) => (0x2f2850, 0x120f22),
        (WeatherScene::Windy, _) => (0x34525e, 0x16242a),
    };
    (hex(top), hex(bottom))
}

/// The icon color for a condition.
pub fn condition_color(condition: &str) -> Color {
    hex(match condition {
        "sunny" => 0xffc94d,
        "clear-night" => 0xc9d4ff,
        "partlycloudy" => 0xffd98a,
        "cloudy" => 0xc5cdd9,
        "fog" => 0xd3d9e2,
        "rainy" | "pouring" => 0x7cc4ff,
        "snowy" | "snowy-rainy" | "hail" => 0xe8f1ff,
        "lightning" | "lightning-rainy" => 0xffd84d,
        "windy" | "windy-variant" => 0xa7e3d8,
        _ => 0xff8a80,
    })
}

fn slot_label(entry: &Forecast, kind: ForecastKind, now: i64) -> String {
    let time = local(entry.time);
    let today = local(now);
    match kind {
        ForecastKind::Hourly => format!("{:02}:00", time.hour()),
        ForecastKind::Daily if time.date_naive() == today.date_naive() => "Today".into(),
        ForecastKind::Daily => WEEKDAYS[time.weekday().num_days_from_monday() as usize].into(),
    }
}

fn degrees(value: Option<f64>) -> String {
    value.map_or_else(String::new, |v| format!("{v:.0}°"))
}

/// Entries from the current slot on: a daily entry stays until its day ends.
fn upcoming(entries: &[Forecast], kind: ForecastKind, now: i64) -> impl Iterator<Item = &Forecast> {
    let slot = match kind {
        ForecastKind::Hourly => 3600,
        ForecastKind::Daily => 24 * 3600,
    };
    entries.iter().filter(move |e| e.time + slot > now)
}

/// Forecast slots with their lows and highs placed on a shared scale.
pub fn days(entries: &[Forecast], kind: ForecastKind, now: i64, slots: usize) -> Vec<DayData> {
    let shown: Vec<&Forecast> = upcoming(entries, kind, now).take(slots).collect();
    let lows = shown.iter().filter_map(|e| e.templow.or(e.temperature));
    let highs = shown.iter().filter_map(|e| e.temperature);
    let low = lows.fold(f64::INFINITY, f64::min);
    let high = highs.fold(f64::NEG_INFINITY, f64::max);
    let range = (high - low).max(1.0);
    shown
        .iter()
        .map(|entry| {
            let condition = entry.condition.as_deref().unwrap_or("");
            let night = entry.is_daytime == Some(false);
            let top = entry.temperature.unwrap_or(low);
            let bottom = entry.templow.unwrap_or(top);
            let chance = entry.precipitation_probability.unwrap_or(0.0);
            DayData {
                label: slot_label(entry, kind, now).into(),
                icon: icons::condition(condition, night).into(),
                icon_color: condition_color(condition),
                high: degrees(entry.temperature).into(),
                low: degrees(entry.templow).into(),
                from: ((bottom - low) / range) as f32,
                to: ((top - low) / range) as f32,
                rain: if chance >= 20.0 {
                    format!("{chance:.0}%").into()
                } else {
                    SharedString::new()
                },
                rain_chance: (chance / 100.0) as f32,
            }
        })
        .collect()
}

/// The next 24 hours' temperatures as a curve, labelled at now, its high, its low and the end.
fn curve(hourly: &[Forecast], now: i64, data: &mut WeatherData) {
    let hours: Vec<&Forecast> = upcoming(hourly, ForecastKind::Hourly, now)
        .filter(|e| e.temperature.is_some())
        .take(25)
        .collect();
    let points: Vec<(f64, f64)> = hours
        .iter()
        .enumerate()
        .map(|(i, e)| (i as f64, e.temperature.unwrap_or_default()))
        .collect();
    let Some(drawn) = graph::build(
        &points,
        0.0,
        (points.len().max(2) - 1) as f64,
        0.2,
        graph::Scale::default(),
    ) else {
        return;
    };
    let last = points.len() - 1;
    let max = (0..points.len()).max_by(|&a, &b| points[a].1.total_cmp(&points[b].1));
    let min = (0..points.len()).min_by(|&a, &b| points[a].1.total_cmp(&points[b].1));
    let mut marks: Vec<usize> = Vec::new();
    for index in [Some(0), max, min, Some(last)].into_iter().flatten() {
        if marks.iter().all(|&m| m.abs_diff(index) >= 3) {
            marks.push(index);
        }
    }
    let labels = marks
        .into_iter()
        .map(|i| GraphLabel {
            x: drawn.points[i].0 as f32,
            y: drawn.points[i].1 as f32,
            text: format!("{:.0}°", points[i].1).into(),
        })
        .collect();
    let hour_marks = (0..=last)
        .step_by(4)
        .map(|i| GraphLabel {
            x: drawn.points[i].0 as f32,
            y: 1.0,
            text: if i == 0 {
                "Now".into()
            } else {
                format!("{:02}:00", local(hours[i].time).hour()).into()
            },
        })
        .collect();
    data.curve_line = drawn.line.into();
    data.curve_area = drawn.area.into();
    data.curve_labels = model(labels);
    data.hours = model(hour_marks);
}

pub fn weather(
    card: &WeatherCard,
    state: Option<&EntityState>,
    sun: Option<&EntityState>,
    forecasts: &Forecasts,
    now: i64,
) -> WeatherData {
    let number_of = |name: &str| state.and_then(|s| s.number(name));
    let text_of = |name: &str| state.and_then(|s| s.text(name)).unwrap_or("");
    let condition = state.map_or("unavailable", |s| s.state.as_str());
    let night = match sun.map(|s| s.state.as_str()) {
        Some(sun) => sun == "below_horizon",
        None => condition == "clear-night",
    };
    let scene = scene(condition);
    let (sky_top, sky_bottom) = sky(scene, night);
    let daily = forecasts.get(&(card.entity_id.clone(), ForecastKind::Daily));
    let today = daily.and_then(|d| upcoming(d, ForecastKind::Daily, now).next());

    let mut detail = Vec::new();
    if let Some(feels) = number_of("apparent_temperature") {
        detail.push(format!("Feels like {}°", number(feels, 0)));
    }
    if let Some(humidity) = number_of("humidity") {
        detail.push(format!("Humidity {humidity:.0}%"));
    }
    if let Some(today) = today
        && let (Some(high), Some(low)) = (today.temperature, today.templow)
    {
        detail.push(format!("H {high:.0}°  L {low:.0}°"));
    }

    let rain = today
        .and_then(|t| t.precipitation_probability)
        .map(|chance| format!("{chance:.0}%"))
        .unwrap_or_default();

    let mut data = WeatherData {
        condition: humanize(condition).into(),
        icon: icons::condition(condition, night).into(),
        icon_color: condition_color(condition),
        temperature: number_of("temperature")
            .map_or_else(|| "—".into(), |t| number(t, 1))
            .into(),
        unit: text_of("temperature_unit").into(),
        detail: detail.join("  ·  ").into(),
        scene,
        night,
        sky_top,
        sky_bottom,
        rain: rain.into(),
        ..WeatherData::default()
    };
    if let Some(hourly) = forecasts.get(&(card.entity_id.clone(), ForecastKind::Hourly)) {
        curve(hourly, now, &mut data);
    }
    data
}

/// The eight-point compass direction of `bearing` in degrees: 65 → "NE".
pub fn compass(bearing: f64) -> &'static str {
    const POINTS: [&str; 8] = ["N", "NE", "E", "SE", "S", "SW", "W", "NW"];
    POINTS[((bearing.rem_euclid(360.0) + 22.5) / 45.0) as usize % 8]
}

/// Every third hour of the next day, for the weather sheet.
pub fn hourly(entries: &[Forecast], now: i64) -> Vec<HourData> {
    upcoming(entries, ForecastKind::Hourly, now)
        .step_by(3)
        .take(8)
        .map(|entry| {
            let condition = entry.condition.as_deref().unwrap_or("");
            let time = local(entry.time);
            let night = !(6..18).contains(&time.hour());
            HourData {
                time: format!("{:02}", time.hour()).into(),
                icon: icons::condition(condition, night).into(),
                icon_color: condition_color(condition),
                temperature: degrees(entry.temperature).into(),
                rain_chance: (entry.precipitation_probability.unwrap_or(0.0) / 100.0) as f32,
            }
        })
        .collect()
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;
    use slint::Model;

    fn forecast(time: i64, condition: &str, high: f64, low: Option<f64>, rain: f64) -> Forecast {
        Forecast {
            time,
            condition: Some(condition.into()),
            temperature: Some(high),
            templow: low,
            precipitation_probability: Some(rain),
            ..Forecast::default()
        }
    }

    #[test]
    fn days_share_one_scale_and_skip_past_days() {
        let now = 1_000_000;
        let day = 86_400;
        let entries = [
            forecast(now - 2 * day, "sunny", 30.0, Some(10.0), 0.0),
            forecast(now - 3600, "rainy", 26.0, Some(20.0), 97.0),
            forecast(now + day, "sunny", 30.0, Some(22.0), 5.0),
        ];
        let shown = days(&entries, ForecastKind::Daily, now, 5);
        assert_eq!(shown.len(), 2);
        assert_eq!(shown[0].high, "26°");
        assert_eq!(shown[0].rain, "97%");
        assert_eq!(shown[1].rain, "");
        assert_eq!((shown[0].from, shown[0].to), (0.0, 0.6));
        assert_eq!((shown[1].from, shown[1].to), (0.2, 1.0));
    }

    #[test]
    fn card_from_entity_and_forecasts() {
        let card = WeatherCard {
            entity_id: "weather.home".into(),
            name: None,
        };
        let state = EntityState::fake(
            "fog",
            json!({"temperature": 22.5, "temperature_unit": "°C", "humidity": 87,
                "apparent_temperature": 24.6, "wind_speed": 11.1, "wind_speed_unit": "km/h",
                "wind_bearing": 65, "pressure": 1016.64, "pressure_unit": "hPa"}),
        );
        let now = 1_795_485_000;
        let mut forecasts = Forecasts::new();
        forecasts.insert(
            ("weather.home".into(), ForecastKind::Daily),
            vec![forecast(now - 3600, "rainy", 27.0, Some(21.6), 97.0)],
        );
        forecasts.insert(
            ("weather.home".into(), ForecastKind::Hourly),
            (0..30)
                .map(|h| {
                    forecast(
                        now - 1800 + h * 3600,
                        "fog",
                        22.0 + (h % 12) as f64 / 2.0,
                        None,
                        0.0,
                    )
                })
                .collect(),
        );
        let data = weather(&card, Some(&state), None, &forecasts, now);
        assert_eq!(data.temperature, "22.5");
        assert_eq!(data.condition, "Fog");
        assert_eq!(data.scene, WeatherScene::Fog);
        assert_eq!(
            data.detail,
            "Feels like 25°  ·  Humidity 87%  ·  H 27°  L 22°"
        );
        assert_eq!(data.rain, "97%");
        assert!(data.curve_line.starts_with("M 0.0"));
        assert_eq!(data.hours.row_data(0).unwrap().text, "Now");
    }
}
