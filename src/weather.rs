//! Weather forecasts from HA's `weather/subscribe_forecast` events.

use serde_json::Value;

use crate::dashboard::ForecastKind;

#[derive(Debug, Clone, Default, PartialEq)]
pub struct Forecast {
    /// Seconds since the Unix epoch.
    pub time: i64,
    pub condition: Option<String>,
    pub temperature: Option<f64>,
    pub templow: Option<f64>,
    pub precipitation: Option<f64>,
    pub precipitation_probability: Option<f64>,
    pub humidity: Option<f64>,
    pub wind_speed: Option<f64>,
    pub wind_bearing: Option<f64>,
    pub uv_index: Option<f64>,
    pub is_daytime: Option<bool>,
}

/// Reads an event body: `{"type": "daily", "forecast": [...]}`.
pub fn parse(event: &Value) -> Option<(ForecastKind, Vec<Forecast>)> {
    let kind = match event.get("type")?.as_str()? {
        "daily" => ForecastKind::Daily,
        "hourly" => ForecastKind::Hourly,
        _ => return None,
    };
    let entries = event
        .get("forecast")
        .and_then(Value::as_array)
        .map_or(&[][..], Vec::as_slice)
        .iter()
        .filter_map(entry)
        .collect();
    Some((kind, entries))
}

fn entry(value: &Value) -> Option<Forecast> {
    let time = chrono::DateTime::parse_from_rfc3339(value.get("datetime")?.as_str()?)
        .ok()?
        .timestamp();
    let number = |key: &str| value.get(key).and_then(Value::as_f64);
    Some(Forecast {
        time,
        condition: value
            .get("condition")
            .and_then(Value::as_str)
            .map(str::to_owned),
        temperature: number("temperature"),
        templow: number("templow"),
        precipitation: number("precipitation"),
        precipitation_probability: number("precipitation_probability"),
        humidity: number("humidity"),
        wind_speed: number("wind_speed"),
        wind_bearing: number("wind_bearing"),
        uv_index: number("uv_index"),
        is_daytime: value.get("is_daytime").and_then(Value::as_bool),
    })
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;

    #[test]
    fn parses_entries_and_skips_ones_without_a_time() {
        let (kind, entries) = parse(&json!({"type": "daily", "forecast": [
            {"datetime": "2026-11-23T18:30:00+00:00", "condition": "rainy", "temperature": 27.0,
             "templow": 21.6, "precipitation_probability": 97.0, "wind_bearing": 75},
            {"condition": "sunny"},
            {"datetime": "soon"}
        ]}))
        .unwrap();
        assert_eq!(kind, ForecastKind::Daily);
        assert_eq!(
            entries,
            vec![Forecast {
                time: 1_795_458_600,
                condition: Some("rainy".into()),
                temperature: Some(27.0),
                templow: Some(21.6),
                precipitation_probability: Some(97.0),
                wind_bearing: Some(75.0),
                ..Forecast::default()
            }]
        );
        assert_eq!(parse(&json!({"type": "weekly", "forecast": []})), None);
        assert_eq!(parse(&json!({"forecast": []})), None);
    }
}
