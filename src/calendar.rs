use chrono::{DateTime, Datelike, Days, Local, NaiveDate, NaiveTime, TimeZone};
use serde_json::Value;

/// When an event or to-do item starts, ends or is due: a whole day, or a moment.
#[derive(Debug, Clone, PartialEq)]
pub enum When {
    Day(NaiveDate),
    At(DateTime<Local>),
}

#[derive(Debug, Clone, PartialEq)]
pub struct Event {
    /// The calendar's position in the card's list.
    pub calendar: usize,
    pub summary: String,
    pub start: When,
    /// Exclusive for all-day events, as HA sends it.
    pub end: When,
}

/// The events in a `calendar/event/subscribe` event body, all in calendar 0 (the card numbers its
/// calendars); malformed entries are skipped.
pub fn parse(event: &Value) -> Vec<Event> {
    let Some(events) = event.get("events").and_then(Value::as_array) else {
        return Vec::new();
    };
    events
        .iter()
        .filter_map(|entry| {
            Some(Event {
                calendar: 0,
                summary: entry.get("summary")?.as_str()?.to_owned(),
                start: parse_when(entry.get("start")?.as_str()?)?,
                end: parse_when(entry.get("end")?.as_str()?)?,
            })
        })
        .collect()
}

/// A date ("2026-11-27") or an RFC 3339 time, as HA sends them for events and to-do items.
pub fn parse_when(text: &str) -> Option<When> {
    if let Ok(day) = NaiveDate::parse_from_str(text, "%Y-%m-%d") {
        return Some(When::Day(day));
    }
    DateTime::parse_from_rfc3339(text)
        .ok()
        .map(|time| When::At(time.with_timezone(&Local)))
}

/// The first day of the month grid for `month`'s month: the Sunday on or before the 1st.
pub fn grid_start(month: NaiveDate) -> NaiveDate {
    let first = first_of_month(month);
    first - Days::new(u64::from(first.weekday().num_days_from_sunday()))
}

/// How many days the grid for `month`'s month shows: whole weeks from `grid_start` through the
/// month's last day, so 28, 35 or 42.
pub fn grid_days(month: NaiveDate) -> usize {
    let first = first_of_month(month);
    let leading = first.weekday().num_days_from_sunday() as usize;
    let length = first
        .checked_add_months(chrono::Months::new(1))
        .map_or(31, |next| (next - first).num_days() as usize);
    (leading + length).div_ceil(7) * 7
}

/// The events on `day`: all-day ones first, then by start.
pub fn on_day(events: &[Event], day: NaiveDate) -> Vec<&Event> {
    let mut found: Vec<&Event> = events
        .iter()
        .filter(|event| match (&event.start, &event.end) {
            (When::Day(start), When::Day(end)) => *start <= day && day < *end,
            _ => {
                let (Some(day_start), Some(next_start)) =
                    (local_midnight(day), day.succ_opt().and_then(local_midnight))
                else {
                    return false;
                };
                let start = start_time(&event.start);
                let end = start_time(&event.end);
                start < next_start && (end > day_start || (start == end && start >= day_start))
            }
        })
        .collect();
    found.sort_by_key(|event| {
        (
            !matches!(event.start, When::Day(_)),
            start_time(&event.start),
        )
    });
    found
}

/// The first `count` events starting after today, by start.
pub fn upcoming(events: &[Event], now: DateTime<Local>, count: usize) -> Vec<&Event> {
    let Some(tomorrow) = now.date_naive().succ_opt().and_then(local_midnight) else {
        return Vec::new();
    };
    let mut found: Vec<&Event> = events
        .iter()
        .filter(|event| start_time(&event.start) >= tomorrow)
        .collect();
    found.sort_by_key(|event| start_time(&event.start));
    found.truncate(count);
    found
}

/// "All day · Family" or "17:30 – 18:15 · Personal", with "Fri 27 Nov · " in front `with_date`.
pub fn detail(event: &Event, calendar_name: &str, with_date: bool) -> String {
    let times = match (&event.start, &event.end) {
        (When::At(start), When::At(end)) => {
            format!("{} – {}", start.format("%H:%M"), end.format("%H:%M"))
        }
        (When::At(start), When::Day(_)) => start.format("%H:%M").to_string(),
        (When::Day(_), _) => "All day".to_owned(),
    };
    if with_date {
        format!(
            "{} · {times} · {calendar_name}",
            short_date(day_of(&event.start))
        )
    } else {
        format!("{times} · {calendar_name}")
    }
}

/// The 1st of `day`'s month.
pub fn first_of_month(day: NaiveDate) -> NaiveDate {
    day.with_day(1).unwrap_or(day)
}

/// "Fri 27 Nov".
pub fn short_date(day: NaiveDate) -> String {
    day.format("%a %-d %b").to_string()
}

/// The local day a `When` falls on.
fn day_of(when: &When) -> NaiveDate {
    match when {
        When::Day(day) => *day,
        When::At(time) => time.date_naive(),
    }
}

/// When `day` starts here: midnight, or 01:00 where clocks skip midnight for summer time.
pub fn local_midnight(day: NaiveDate) -> Option<DateTime<Local>> {
    [
        NaiveTime::MIN,
        NaiveTime::from_hms_opt(1, 0, 0).unwrap_or(NaiveTime::MIN),
    ]
    .into_iter()
    .find_map(|time| Local.from_local_datetime(&day.and_time(time)).earliest())
}

/// When a `When` starts; a day starts at local midnight, or the Unix epoch if that doesn't exist.
fn start_time(when: &When) -> DateTime<Local> {
    match when {
        When::At(time) => *time,
        When::Day(day) => local_midnight(*day).unwrap_or_default(),
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;

    fn date(y: i32, m: u32, d: u32) -> NaiveDate {
        NaiveDate::from_ymd_opt(y, m, d).unwrap()
    }

    #[test]
    fn grid_days_fits_the_month() {
        assert_eq!(
            grid_days(date(2026, 2, 14)),
            28,
            "February 2026 starts on a Sunday"
        );
        assert_eq!(grid_days(date(2026, 11, 18)), 35);
        assert_eq!(grid_days(date(2026, 8, 1)), 42);
    }

    fn at(y: i32, m: u32, d: u32, h: u32, min: u32) -> DateTime<Local> {
        Local
            .from_local_datetime(&date(y, m, d).and_hms_opt(h, min, 0).unwrap())
            .single()
            .unwrap()
    }

    fn all_day(summary: &str, start: NaiveDate, end: NaiveDate) -> Event {
        Event {
            calendar: 0,
            summary: summary.into(),
            start: When::Day(start),
            end: When::Day(end),
        }
    }

    fn timed(summary: &str, start: DateTime<Local>, end: DateTime<Local>) -> Event {
        Event {
            calendar: 1,
            summary: summary.into(),
            start: When::At(start),
            end: When::At(end),
        }
    }

    fn summaries(events: Vec<&Event>) -> Vec<&str> {
        events.iter().map(|e| e.summary.as_str()).collect()
    }

    #[test]
    fn parse_reads_all_day_and_timed_events_and_skips_bad_ones() {
        let events = parse(&json!({"events": [
            {"start": "2026-11-08", "end": "2026-11-09", "summary": "Picnic", "all_day": true},
            {"start": "2026-11-25T17:30:00+05:30", "end": "2026-11-25T18:15:00+05:30", "summary": "Call"},
            {"start": "nonsense", "end": "2026-11-09", "summary": "Bad start"},
            {"start": "2026-11-08", "end": "2026-11-09"},
            "garbage"
        ]}));
        let start = DateTime::parse_from_rfc3339("2026-11-25T17:30:00+05:30").unwrap();
        let end = DateTime::parse_from_rfc3339("2026-11-25T18:15:00+05:30").unwrap();
        assert_eq!(
            events,
            vec![
                Event {
                    calendar: 0,
                    summary: "Picnic".into(),
                    start: When::Day(date(2026, 11, 8)),
                    end: When::Day(date(2026, 11, 9))
                },
                Event {
                    calendar: 0,
                    summary: "Call".into(),
                    start: When::At(start.with_timezone(&Local)),
                    end: When::At(end.with_timezone(&Local))
                },
            ]
        );
        assert!(parse(&json!("garbage")).is_empty());
    }

    #[test]
    fn grid_starts_on_the_first_when_it_is_a_sunday() {
        assert_eq!(grid_start(date(2026, 11, 17)), date(2026, 11, 1));
    }

    #[test]
    fn grid_starts_the_sunday_before_a_saturday_first() {
        assert_eq!(grid_start(date(2026, 8, 1)), date(2026, 7, 26));
    }

    #[test]
    fn all_day_end_is_exclusive() {
        let events = [all_day("Picnic", date(2026, 11, 8), date(2026, 11, 9))];
        assert_eq!(on_day(&events, date(2026, 11, 8)).len(), 1);
        assert!(on_day(&events, date(2026, 11, 9)).is_empty());
        assert!(on_day(&events, date(2026, 11, 7)).is_empty());
    }

    #[test]
    fn multi_day_event_shows_on_each_day() {
        let events = [all_day("Trip", date(2026, 11, 27), date(2026, 11, 30))];
        for d in 27..30 {
            assert_eq!(on_day(&events, date(2026, 11, d)).len(), 1, "day {d}");
        }
        assert!(on_day(&events, date(2026, 11, 30)).is_empty());
    }

    #[test]
    fn timed_event_past_midnight_shows_on_both_days() {
        let events = [timed(
            "Party",
            at(2026, 11, 27, 22, 0),
            at(2026, 11, 28, 1, 30),
        )];
        assert_eq!(on_day(&events, date(2026, 11, 27)).len(), 1);
        assert_eq!(on_day(&events, date(2026, 11, 28)).len(), 1);
        assert!(on_day(&events, date(2026, 11, 29)).is_empty());
    }

    #[test]
    fn timed_event_ending_at_midnight_stays_on_its_day() {
        let events = [timed(
            "Late",
            at(2026, 11, 27, 22, 0),
            at(2026, 11, 28, 0, 0),
        )];
        assert!(on_day(&events, date(2026, 11, 28)).is_empty());
    }

    #[test]
    fn day_lists_all_day_first_then_by_start() {
        let events = [
            timed("Dinner", at(2026, 11, 27, 19, 0), at(2026, 11, 27, 20, 0)),
            timed("Lunch", at(2026, 11, 27, 12, 0), at(2026, 11, 27, 13, 0)),
            all_day("Holiday", date(2026, 11, 27), date(2026, 11, 28)),
        ];
        assert_eq!(
            summaries(on_day(&events, date(2026, 11, 27))),
            ["Holiday", "Lunch", "Dinner"]
        );
    }

    #[test]
    fn upcoming_skips_today_and_takes_the_next_by_start() {
        let now = at(2026, 11, 25, 9, 0);
        let events = [
            timed(
                "Later today",
                at(2026, 11, 25, 18, 0),
                at(2026, 11, 25, 19, 0),
            ),
            all_day("Today", date(2026, 11, 25), date(2026, 11, 26)),
            all_day("Fourth", date(2026, 12, 3), date(2026, 12, 4)),
            timed("Second", at(2026, 11, 27, 17, 30), at(2026, 11, 27, 18, 15)),
            all_day("First", date(2026, 11, 26), date(2026, 11, 27)),
            all_day("Third", date(2026, 12, 1), date(2026, 12, 2)),
        ];
        assert_eq!(
            summaries(upcoming(&events, now, 3)),
            ["First", "Second", "Third"]
        );
    }

    #[test]
    fn detail_strings() {
        let picnic = all_day("Picnic", date(2026, 12, 1), date(2026, 12, 2));
        let call = timed("Call", at(2026, 11, 27, 17, 30), at(2026, 11, 27, 18, 15));
        assert_eq!(detail(&picnic, "Family", false), "All day · Family");
        assert_eq!(detail(&call, "Personal", false), "17:30 – 18:15 · Personal");
        assert_eq!(
            detail(&call, "Personal", true),
            "Fri 27 Nov · 17:30 – 18:15 · Personal"
        );
        assert_eq!(
            detail(&picnic, "Personal", true),
            "Tue 1 Dec · All day · Personal"
        );
    }
}
