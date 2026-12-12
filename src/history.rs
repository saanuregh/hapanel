//! Entity history from HA's `history/history_during_period`, and the window of it a graph shows.

use serde_json::Value;

#[derive(Debug, Clone, PartialEq)]
pub struct Point {
    /// Seconds since the Unix epoch.
    pub time: f64,
    pub state: String,
}

/// Reads a `minimal_response` result: `{entity_id: [{"s": state, "lu": seconds}, ...]}`.
pub fn parse(result: &Value) -> Vec<(String, Vec<Point>)> {
    let Some(entities) = result.as_object() else {
        return Vec::new();
    };
    entities
        .iter()
        .map(|(id, entries)| {
            let points = entries
                .as_array()
                .map_or(&[][..], Vec::as_slice)
                .iter()
                .filter_map(|entry| {
                    let state = entry.get("s")?.as_str()?.to_owned();
                    let time = entry
                        .get("lu")
                        .or_else(|| entry.get("lc"))
                        .and_then(Value::as_f64)?;
                    Some(Point { time, state })
                })
                .collect();
            (id.clone(), points)
        })
        .collect()
}

/// The numeric points from `since` on, starting with the value held at `since`.
pub fn numeric_since(points: &[Point], since: f64) -> Vec<(f64, f64)> {
    let mut values: Vec<(f64, f64)> = Vec::new();
    let mut held = None;
    for point in points {
        let Some(value) = crate::entities::numeric(&point.state) else {
            continue;
        };
        if point.time < since {
            held = Some(value);
        } else {
            values.push((point.time, value));
        }
    }
    if let Some(value) = held {
        values.insert(0, (since, value));
    }
    values
}

/// Seconds since the Unix epoch as the UTC time HA's history API takes.
pub fn iso_time(seconds: i64) -> String {
    use chrono::{DateTime, Datelike, Timelike};
    let time = DateTime::from_timestamp(seconds, 0).unwrap_or_default();
    format!(
        "{:04}-{:02}-{:02}T{:02}:{:02}:{:02}+00:00",
        time.year(),
        time.month(),
        time.day(),
        time.hour(),
        time.minute(),
        time.second()
    )
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;

    fn point(time: f64, state: &str) -> Point {
        Point {
            time,
            state: state.into(),
        }
    }

    #[test]
    fn parses_minimal_responses_and_skips_broken_entries() {
        let parsed = parse(&json!({
            "sensor.t": [{"s": "26.2", "a": {}, "lu": 10.5}, {"s": "26.3", "lu": 20.0}, {"lu": 3}, {"s": "x"}],
            "light.a": [{"s": "on", "lc": 5.0}],
            "junk": 4
        }));
        assert_eq!(
            parsed,
            vec![
                ("junk".into(), vec![]),
                ("light.a".into(), vec![point(5.0, "on")]),
                (
                    "sensor.t".into(),
                    vec![point(10.5, "26.2"), point(20.0, "26.3")]
                ),
            ]
        );
        assert!(parse(&json!(null)).is_empty());
    }

    #[test]
    fn numeric_window_starts_with_the_held_value() {
        let points = [
            point(1.0, "5"),
            point(2.0, "7"),
            point(3.0, "unavailable"),
            point(4.0, "9"),
            point(5.0, "NaN"),
        ];
        assert_eq!(numeric_since(&points, 2.5), vec![(2.5, 7.0), (4.0, 9.0)]);
        assert_eq!(
            numeric_since(&points, 0.0),
            vec![(1.0, 5.0), (2.0, 7.0), (4.0, 9.0)]
        );
    }

    #[test]
    fn iso_time_is_utc() {
        assert_eq!(iso_time(0), "1970-01-01T00:00:00+00:00");
        assert_eq!(iso_time(1_795_484_767), "2026-11-24T01:46:07+00:00");
    }
}
