//! HA's Sections grid: how wide each card is, out of 12 columns, and where rows break.
//! Defaults and minimums follow each card's `getGridOptions()` in the HA frontend, and a
//! `grid_options.columns` is clamped to them as `compute-card-grid-size.ts` does.

use serde_json::Value;

pub const COLUMNS: f32 = 12.0;

/// Where a card sits in the grid.
#[derive(Debug, Clone, Copy, PartialEq)]
pub struct Place {
    /// Width in grid columns, above 0 and at most 12; stacks give fractions.
    pub columns: f32,
    /// Starts a new row.
    pub new_row: bool,
    /// Nothing follows it on its row.
    pub ends_row: bool,
    /// The index in its section of the grid or stack card that groups it, drawn as one card.
    pub group: Option<u32>,
}

impl Place {
    pub fn new(columns: f32, new_row: bool, ends_row: bool) -> Self {
        Place {
            columns,
            new_row,
            ends_row,
            group: None,
        }
    }
}

/// A card's width in a Sections view: its `grid_options.columns`, or `"full"`, else its default,
/// never below its minimum.
pub fn span(card: &Value) -> f32 {
    let (default, minimum) = size(card);
    let asked = card.pointer("/grid_options/columns");
    let columns = match asked {
        Some(Value::String(full)) if full == "full" => COLUMNS,
        Some(number) => number.as_f64().map_or(default, |n| n as f32),
        None => default,
    };
    columns.clamp(minimum, COLUMNS)
}

/// HA's default and minimum width for a card.
fn size(card: &Value) -> (f32, f32) {
    let text = |key: &str| card.get(key).and_then(Value::as_str);
    let flag = |key: &str| card.get(key).and_then(Value::as_bool);
    match text("type").unwrap_or_default() {
        "tile" => {
            let inline = text("features_position") == Some("inline")
                && card
                    .get("features")
                    .and_then(Value::as_array)
                    .is_some_and(|f| !f.is_empty());
            let minimum = if flag("vertical") == Some(true) {
                3.0
            } else if inline {
                COLUMNS
            } else {
                6.0
            };
            (6.0, minimum)
        }
        "button" => {
            let shows_text = flag("show_name") != Some(false) || flag("show_state") == Some(true);
            if flag("show_icon") != Some(false) && shows_text {
                (6.0, 2.0)
            } else {
                (3.0, 2.0)
            }
        }
        "entity" | "sensor" => (6.0, 6.0),
        "entities" | "distribution" => (COLUMNS, 3.0),
        "weather-forecast" => {
            let both = flag("show_current") != Some(false) && flag("show_forecast") != Some(false);
            (COLUMNS, if both { 5.0 } else { 4.0 })
        }
        "clock" => {
            let large = text("clock_size") == Some("large");
            let medium = text("clock_size") == Some("medium");
            let minimum = match (text("clock_style") == Some("analog"), medium, large) {
                (_, _, true) => 6.0,
                (true, true, _) => 5.0,
                (true, _, _) => 2.0,
                (false, true, _) => 4.0,
                (false, _, _) => 3.0,
            };
            (6.0, minimum)
        }
        "heading" => (COLUMNS, COLUMNS),
        // Light, glance, stacks and the grid card declare nothing: HA's default is a full row.
        _ => (COLUMNS, 1.0),
    }
}
