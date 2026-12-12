use chrono::{DateTime, Local};
use serde_json::Value;

use crate::calendar::{self, When};

#[derive(Debug, Clone, PartialEq)]
pub struct Item {
    pub uid: String,
    pub summary: String,
    pub done: bool,
    pub due: Option<When>,
}

/// The items in a `todo/item/subscribe` event, in HA's order; items without a uid or summary
/// are skipped.
pub fn parse(event: &Value) -> Vec<Item> {
    let Some(items) = event.get("items").and_then(Value::as_array) else {
        return Vec::new();
    };
    items
        .iter()
        .filter_map(|entry| {
            Some(Item {
                uid: entry.get("uid")?.as_str()?.to_owned(),
                summary: entry.get("summary")?.as_str()?.to_owned(),
                done: entry.get("status").and_then(Value::as_str) == Some("completed"),
                due: entry
                    .get("due")
                    .and_then(Value::as_str)
                    .and_then(calendar::parse_when),
            })
        })
        .collect()
}

/// "Due today", "Due Fri 27 Nov", "Due 17:30"…, and whether the item is overdue.
pub fn due_text(due: &When, now: DateTime<Local>) -> (String, bool) {
    let today = now.date_naive();
    match due {
        When::Day(day) => {
            let text = if *day == today {
                "Due today".to_owned()
            } else if today.pred_opt() == Some(*day) {
                "Due yesterday".to_owned()
            } else if today.succ_opt() == Some(*day) {
                "Due tomorrow".to_owned()
            } else {
                format!("Due {}", calendar::short_date(*day))
            };
            (text, *day < today)
        }
        When::At(time) => {
            let clock = time.format("%H:%M");
            let text = if time.date_naive() == today {
                format!("Due {clock}")
            } else {
                format!("Due {} {clock}", calendar::short_date(time.date_naive()))
            };
            (text, *time < now)
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use chrono::{NaiveDate, TimeZone};
    use serde_json::json;

    fn date(y: i32, m: u32, d: u32) -> NaiveDate {
        NaiveDate::from_ymd_opt(y, m, d).unwrap()
    }

    fn at(y: i32, m: u32, d: u32, h: u32, min: u32) -> DateTime<Local> {
        Local
            .from_local_datetime(&date(y, m, d).and_hms_opt(h, min, 0).unwrap())
            .single()
            .unwrap()
    }

    fn now() -> DateTime<Local> {
        at(2026, 11, 25, 12, 0)
    }

    #[test]
    fn parse_keeps_order_and_skips_items_missing_fields() {
        let items = parse(&json!({"items": [
            {"summary": "Buy milk", "uid": "a", "status": "needs_action", "due": null, "description": null},
            {"summary": "No uid", "status": "needs_action"},
            {"uid": "c", "status": "needs_action"},
            {"summary": "Water plants", "uid": "d", "status": "completed", "due": "2026-11-27", "completed": "2026-11-24T10:00:00+00:00"},
            {"summary": "Call", "uid": "e", "due": "2026-11-27T17:30:00+05:30"},
            "garbage"
        ]}));
        let call = DateTime::parse_from_rfc3339("2026-11-27T17:30:00+05:30").unwrap();
        assert_eq!(
            items,
            vec![
                Item {
                    uid: "a".into(),
                    summary: "Buy milk".into(),
                    done: false,
                    due: None
                },
                Item {
                    uid: "d".into(),
                    summary: "Water plants".into(),
                    done: true,
                    due: Some(When::Day(date(2026, 11, 27)))
                },
                Item {
                    uid: "e".into(),
                    summary: "Call".into(),
                    done: false,
                    due: Some(When::At(call.with_timezone(&Local)))
                },
            ]
        );
        assert!(parse(&json!({})).is_empty());
    }

    #[test]
    fn due_dates_relative_to_today() {
        assert_eq!(
            due_text(&When::Day(date(2026, 11, 25)), now()),
            ("Due today".into(), false)
        );
        assert_eq!(
            due_text(&When::Day(date(2026, 11, 24)), now()),
            ("Due yesterday".into(), true)
        );
        assert_eq!(
            due_text(&When::Day(date(2026, 11, 26)), now()),
            ("Due tomorrow".into(), false)
        );
        assert_eq!(
            due_text(&When::Day(date(2026, 11, 27)), now()),
            ("Due Fri 27 Nov".into(), false)
        );
        assert_eq!(
            due_text(&When::Day(date(2026, 11, 20)), now()),
            ("Due Fri 20 Nov".into(), true)
        );
    }

    #[test]
    fn timed_due_shows_the_time() {
        assert_eq!(
            due_text(&When::At(at(2026, 11, 25, 17, 30)), now()),
            ("Due 17:30".into(), false)
        );
        assert_eq!(
            due_text(&When::At(at(2026, 11, 25, 9, 0)), now()),
            ("Due 09:00".into(), true)
        );
        assert_eq!(
            due_text(&When::At(at(2026, 11, 27, 17, 30)), now()),
            ("Due Fri 27 Nov 17:30".into(), false)
        );
    }
}
