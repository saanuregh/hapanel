//! Small shared helpers: Slint list models, local time, and day and date names.

use std::rc::Rc;

use chrono::{DateTime, Local, TimeZone};
use slint::{Model, ModelRc, VecModel};

pub const WEEKDAYS: [&str; 7] = ["Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"];

pub fn model<T: Clone + 'static>(items: Vec<T>) -> ModelRc<T> {
    ModelRc::from(Rc::new(VecModel::from(items)))
}

/// Puts `new`'s rows into `old`, a list made by `model`, and gives `new` that list: only rows that
/// differ are set, and rows are added or removed at the end, so the screen keeps the items it built
/// for the rest. `new` stays as it is when `old` is not such a list.
pub fn update_in_place<T: Clone + PartialEq + 'static>(old: &ModelRc<T>, new: &mut ModelRc<T>) {
    let Some(rows) = old.as_any().downcast_ref::<VecModel<T>>() else {
        return;
    };
    let count = new.row_count();
    for (i, row) in new.iter().enumerate() {
        match rows.row_data(i) {
            Some(shown) if shown == row => {}
            Some(_) => rows.set_row_data(i, row),
            None => rows.push(row),
        }
    }
    while rows.row_count() > count {
        rows.remove(rows.row_count() - 1);
    }
    *new = old.clone();
}

/// Local time for a Unix time; now when the time does not exist locally.
pub fn local(time: i64) -> DateTime<Local> {
    Local
        .timestamp_opt(time, 0)
        .single()
        .unwrap_or_else(Local::now)
}

const MONTHS: [&str; 12] = [
    "January",
    "February",
    "March",
    "April",
    "May",
    "June",
    "July",
    "August",
    "September",
    "October",
    "November",
    "December",
];
const DAYS: [&str; 7] = [
    "Monday",
    "Tuesday",
    "Wednesday",
    "Thursday",
    "Friday",
    "Saturday",
    "Sunday",
];

/// The date line of HA's clock card from its `date_format` parts, in their order: the weekday,
/// then day, month and year, separated by spaces, or by slashes when the month is a number.
/// "Tuesday, 24 Nov 2026" for `weekday-long`, `day-numeric`, `month-short`, `year-numeric`.
pub fn date_line(parts: &[String], date: chrono::NaiveDate) -> String {
    use chrono::Datelike;
    let weekday = date.weekday().num_days_from_monday() as usize;
    let month = date.month0() as usize;
    let mut weekdays = Vec::new();
    let mut rest = Vec::new();
    let mut numeric_month = false;
    for part in parts {
        let text = match part.as_str() {
            "weekday-long" => DAYS[weekday].to_owned(),
            "weekday-short" => WEEKDAYS[weekday].to_owned(),
            "day-numeric" => date.day().to_string(),
            "day-2-digit" => format!("{:02}", date.day()),
            "month-long" => MONTHS[month].to_owned(),
            "month-short" => MONTHS[month][..3].to_owned(),
            "month-numeric" => {
                numeric_month = true;
                date.month().to_string()
            }
            "month-2-digit" => {
                numeric_month = true;
                format!("{:02}", date.month())
            }
            "year-numeric" => date.year().to_string(),
            "year-2-digit" => format!("{:02}", date.year() % 100),
            _ => continue,
        };
        if part.starts_with("weekday") {
            weekdays.push(text);
        } else {
            rest.push(text);
        }
    }
    let rest = rest.join(if numeric_month { "/" } else { " " });
    match (weekdays.is_empty(), rest.is_empty()) {
        (false, false) => format!("{}, {rest}", weekdays.join(" ")),
        (false, true) => weekdays.join(" "),
        _ => rest,
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn line(parts: &[&str]) -> String {
        let parts: Vec<String> = parts.iter().map(|p| (*p).to_owned()).collect();
        date_line(&parts, chrono::NaiveDate::from_ymd_opt(2026, 3, 5).unwrap())
    }

    #[test]
    fn lists_update_in_place() {
        let rows = |model: &ModelRc<u8>| model.iter().collect::<Vec<_>>();
        let shown = model(vec![1, 2, 3]);
        for next in [vec![1, 5, 3], vec![1], vec![1, 2, 3, 4], vec![]] {
            let mut new = model(next.clone());
            update_in_place(&shown, &mut new);
            assert!(new == shown);
            assert_eq!(rows(&shown), next);
        }
        // Only a list made by `model` can be changed; another is replaced.
        let mut new = model(vec![1]);
        update_in_place(&ModelRc::default(), &mut new);
        assert_eq!(rows(&new), [1]);
    }

    #[test]
    fn date_lines_follow_the_cards_parts() {
        assert_eq!(
            line(&["weekday-long", "day-numeric", "month-short", "year-numeric"]),
            "Thursday, 5 Mar 2026"
        );
        assert_eq!(line(&["weekday-short"]), "Thu");
        assert_eq!(
            line(&["day-2-digit", "month-2-digit", "year-2-digit"]),
            "05/03/26"
        );
        assert_eq!(line(&["month-long", "day-numeric"]), "March 5");
        assert_eq!(line(&["unknown"]), "");
        assert_eq!(line(&[]), "");
    }
}
