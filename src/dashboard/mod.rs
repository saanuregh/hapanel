use std::fmt;

use serde_json::{Map, Value};

// The clock card's options, as the UI's enums (ui/data.slint).
use crate::{ClockSize, ClockTicks};

mod cards;
mod grid;
use cards::{
    calendar_card, clock_card, distribution, entity_tile, hours_to_show, is_entity_id, media_card,
    tap_action, todo_card, trend_hours, weather_card,
};
pub use grid::{COLUMNS, Place};

#[derive(Debug, Clone, PartialEq)]
pub struct Layout {
    /// One page per dashboard view, in order.
    pub pages: Vec<Page>,
}

#[derive(Debug, Clone, PartialEq)]
pub struct Page {
    /// The view's title; empty when it has none.
    pub title: String,
    pub sections: Vec<Section>,
}

impl Page {
    pub fn cards(&self) -> impl Iterator<Item = &Card> {
        self.sections.iter().flat_map(|s| &s.cards)
    }
}

#[derive(Debug, Clone, PartialEq)]
pub struct Section {
    pub title: Option<String>,
    /// HA's `heading_style: title`, drawn larger than the default subtitle style.
    pub large_title: bool,
    pub cards: Vec<Card>,
    /// Where each card sits in HA's grid, one per card in the same order.
    pub places: Vec<Place>,
}

#[derive(Debug, Clone, PartialEq)]
pub enum Card {
    Tile(Tile),
    Weather(WeatherCard),
    Distribution(Distribution),
    Clock(ClockCard),
    Media(MediaCard),
    Calendar(CalendarCard),
    Todo(TodoCard),
}

#[derive(Debug, Clone, PartialEq)]
pub struct Tile {
    pub entity_id: String,
    pub name: Option<String>,
    /// An `mdi:` icon set in the card.
    pub icon: Option<String>,
    pub action: TapAction,
    /// Hours of history behind the tile, from a `trend-graph` feature or a sensor card.
    pub trend_hours: Option<u32>,
    /// HA's vertical tile: the icon above the name.
    pub vertical: bool,
    /// The card's `color`: a theme colour name such as `amber`, or a CSS colour.
    pub color: Option<String>,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Hash, PartialOrd, Ord)]
pub enum ForecastKind {
    Daily,
    Hourly,
}

impl ForecastKind {
    pub fn name(self) -> &'static str {
        match self {
            ForecastKind::Daily => "daily",
            ForecastKind::Hourly => "hourly",
        }
    }

    /// The bit for this kind in a weather entity's `supported_features`.
    pub fn feature_bit(self) -> u64 {
        match self {
            ForecastKind::Daily => 1,
            ForecastKind::Hourly => 2,
        }
    }
}

#[derive(Debug, Clone, PartialEq)]
pub struct WeatherCard {
    pub entity_id: String,
    pub name: Option<String>,
}

/// HA's clock card. `date_format` lists date parts such as `weekday-long` or `month-short`, in the
/// order the card shows them.
#[derive(Debug, Clone, PartialEq)]
pub struct ClockCard {
    pub title: Option<String>,
    pub analog: bool,
    pub size: ClockSize,
    pub show_seconds: bool,
    pub twelve_hour: bool,
    pub background: bool,
    pub date_format: Vec<String>,
    pub ticks: ClockTicks,
    pub border: bool,
}

#[derive(Debug, Clone, PartialEq)]
pub struct Distribution {
    pub entities: Vec<DistributionEntity>,
}

#[derive(Debug, Clone, PartialEq)]
pub struct DistributionEntity {
    pub entity_id: String,
    pub name: Option<String>,
}

#[derive(Debug, Clone, PartialEq)]
pub struct MediaCard {
    pub entity_id: String,
    pub name: Option<String>,
}

#[derive(Debug, Clone, PartialEq)]
pub struct CalendarCard {
    pub entity_ids: Vec<String>,
}

#[derive(Debug, Clone, PartialEq)]
/// Completed items are always hidden (HA's `hide_completed`, its default).
pub struct TodoCard {
    pub entity_id: String,
}

impl Card {
    pub fn entity_ids(&self) -> Vec<&str> {
        match self {
            Card::Tile(tile) => vec![tile.entity_id.as_str()],
            // The sky follows the sun, so a weather card also shows sun.sun.
            Card::Weather(weather) => vec![weather.entity_id.as_str(), "sun.sun"],
            Card::Distribution(distribution) => distribution
                .entities
                .iter()
                .map(|e| e.entity_id.as_str())
                .collect(),
            Card::Clock(_) => Vec::new(),
            Card::Media(media) => vec![media.entity_id.as_str()],
            Card::Calendar(calendar) => calendar.entity_ids.iter().map(String::as_str).collect(),
            Card::Todo(todo) => vec![todo.entity_id.as_str()],
        }
    }
}

#[derive(Debug, Clone, PartialEq)]
pub enum TapAction {
    Toggle,
    /// Opens the panel's detail sheet; the client never sees it.
    MoreInfo,
    Call {
        domain: String,
        service: String,
        target: Value,
        data: Value,
    },
    None,
}

#[derive(Debug, Clone, PartialEq)]
pub enum LayoutError {
    Strategy,
    NoViews,
    /// HA refused `lovelace/config`; holds its error message.
    Unavailable(String),
}

impl fmt::Display for LayoutError {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.write_str(match self {
            LayoutError::Strategy => {
                "the dashboard is generated by a strategy, so it has no stored cards"
            }
            LayoutError::NoViews => "the dashboard has no views",
            LayoutError::Unavailable(reason) => return write!(f, "Home Assistant says {reason}"),
        })
    }
}

impl std::error::Error for LayoutError {}

impl Layout {
    pub fn entity_ids(&self) -> Vec<String> {
        sorted_unique(self.cards().flat_map(Card::entity_ids).map(str::to_owned))
    }

    pub fn cards(&self) -> impl Iterator<Item = &Card> {
        self.pages.iter().flat_map(Page::cards)
    }

    /// Each entity with a trend graph and the longest history any of its tiles shows.
    pub fn trends(&self) -> Vec<(String, u32)> {
        let mut trends: Vec<(String, u32)> = Vec::new();
        for card in self.cards() {
            if let Card::Tile(Tile {
                entity_id,
                trend_hours: Some(hours),
                ..
            }) = card
            {
                match trends.iter_mut().find(|(id, _)| id == entity_id) {
                    Some((_, longest)) => *longest = (*longest).max(*hours),
                    None => trends.push((entity_id.clone(), *hours)),
                }
            }
        }
        trends.sort();
        trends
    }

    /// Each weather entity with the forecast kinds its cards need, deduplicated.
    pub fn forecasts(&self) -> Vec<(String, ForecastKind)> {
        let mut forecasts: Vec<(String, ForecastKind)> = self
            .cards()
            .filter_map(|card| match card {
                Card::Weather(weather) => Some(weather),
                _ => None,
            })
            .flat_map(|weather| {
                // The card shows today; its sheet the next day and the week, whatever the card's
                // forecast type in HA.
                [ForecastKind::Daily, ForecastKind::Hourly]
                    .map(|kind| (weather.entity_id.clone(), kind))
            })
            .collect();
        forecasts.sort();
        forecasts.dedup();
        forecasts
    }

    /// Every calendar entity the calendar cards show, sorted and deduplicated.
    pub fn calendars(&self) -> Vec<String> {
        sorted_unique(self.cards().flat_map(|card| match card {
            Card::Calendar(calendar) => calendar.entity_ids.clone(),
            _ => Vec::new(),
        }))
    }

    /// Every todo entity the todo-list cards show, sorted and deduplicated.
    pub fn todo_lists(&self) -> Vec<String> {
        sorted_unique(self.cards().filter_map(|card| match card {
            Card::Todo(todo) => Some(todo.entity_id.clone()),
            _ => None,
        }))
    }
}

fn sorted_unique(ids: impl Iterator<Item = String>) -> Vec<String> {
    let mut ids: Vec<String> = ids.collect();
    ids.sort();
    ids.dedup();
    ids
}

pub fn parse_layout(config: &Value) -> Result<Layout, LayoutError> {
    let views = config.get("views").and_then(Value::as_array);
    if views.is_none() && config.get("strategy").is_some() {
        return Err(LayoutError::Strategy);
    }
    let pages: Vec<Page> = views
        .map_or(&[][..], Vec::as_slice)
        .iter()
        .filter_map(Value::as_object)
        .map(parse_view)
        .collect();
    if pages.is_empty() {
        return Err(LayoutError::NoViews);
    }
    Ok(Layout { pages })
}

fn parse_view(view: &Map<String, Value>) -> Page {
    let mut sections = Vec::new();
    let sections_view = view.get("type").and_then(Value::as_str) == Some("sections");
    let section = |title: Option<String>, large_title: bool, placed: Vec<(Card, Place)>| {
        let (cards, places) = placed.into_iter().unzip();
        Section {
            title,
            large_title,
            cards,
            places,
        }
    };
    if sections_view {
        for found in array(view.get("sections")) {
            let (mut title, mut large) = (None, false);
            let mut placed = Vec::new();
            let mut seen_heading = false;
            for (index, card) in array(found.get("cards")).iter().enumerate() {
                if card.get("type").and_then(Value::as_str) == Some("heading") {
                    if seen_heading || !placed.is_empty() {
                        sections.push(section(title, large, std::mem::take(&mut placed)));
                    }
                    title = string(card.get("heading"));
                    large = card.get("heading_style").and_then(Value::as_str) == Some("title");
                    seen_heading = true;
                } else {
                    let from = placed.len();
                    let place = Place::new(grid::span(card), false, false);
                    collect_cards(card, place, &mut placed);
                    // A grid or stack of tiles is one group, drawn as one card.
                    if only_tiles(card) {
                        for (_, place) in &mut placed[from..] {
                            place.group = Some(index as u32);
                        }
                    }
                }
            }
            sections.push(section(title, large, placed));
        }
    } else {
        // HA shows a Masonry, Panel or Sidebar view as one card a row on a phone-width screen.
        let mut placed = Vec::new();
        for card in array(view.get("cards")) {
            collect_cards(card, Place::new(COLUMNS, false, false), &mut placed);
        }
        sections.push(section(None, false, placed));
    }
    sections.retain(|s| !s.cards.is_empty());
    Page {
        title: view
            .get("title")
            .and_then(Value::as_str)
            .unwrap_or_default()
            .to_owned(),
        sections,
    }
}

/// A grid or stack card holding only tiles, also inside nested grids and stacks.
fn only_tiles(card: &Value) -> bool {
    let stack = |card: &Value| {
        matches!(
            card.get("type").and_then(Value::as_str),
            Some("grid" | "vertical-stack" | "horizontal-stack")
        )
    };
    let tile = |card: &Value| {
        matches!(
            card.get("type").and_then(Value::as_str),
            Some("tile" | "button" | "light" | "entity" | "sensor")
        ) || only_tiles(card)
    };
    let inner = array(card.get("cards"));
    stack(card) && !inner.is_empty() && inner.iter().all(tile)
}

fn array(value: Option<&Value>) -> &[Value] {
    value.and_then(Value::as_array).map_or(&[], Vec::as_slice)
}

fn string(value: Option<&Value>) -> Option<String> {
    value.and_then(Value::as_str).map(str::to_owned)
}

/// Pushes `card`, or the cards inside a stack, with where each sits. A stack shares its own
/// place among its cards as HA lays them out, each starting and ending rows as the stack does.
fn collect_cards(card: &Value, place: Place, out: &mut Vec<(Card, Place)>) {
    let width = place.columns;
    let inner = array(card.get("cards"));
    let count = |n: usize| n.max(1) as f32;
    // A stack's cards start and end rows where the stack does; a full-width stack has rows of its
    // own, as its block does in HA.
    let full = width >= COLUMNS - 0.01;
    let (starts, ends) = (place.new_row || full, place.ends_row || full);
    match card.get("type").and_then(Value::as_str) {
        Some("vertical-stack") => {
            for item in inner {
                collect_cards(item, Place::new(width, true, true), out);
            }
        }
        Some("horizontal-stack") => {
            let last = inner.len().saturating_sub(1);
            for (i, item) in inner.iter().enumerate() {
                let share = width / count(inner.len());
                collect_cards(
                    item,
                    Place::new(share, i == 0 && starts, i == last && ends),
                    out,
                );
            }
        }
        Some("grid") => {
            let columns = card
                .get("columns")
                .and_then(Value::as_u64)
                .map_or(3, |c| c.max(1) as usize);
            let last = inner.len().saturating_sub(1);
            for (i, item) in inner.iter().enumerate() {
                let new_row = if i == 0 { starts } else { i % columns == 0 };
                let share = Place::new(width / columns as f32, new_row, i == last && ends);
                collect_cards(item, share, out);
            }
        }
        Some("tile" | "button" | "light" | "entity") => {
            if let Some(tile) = entity_tile(card, trend_hours(card)) {
                out.push((Card::Tile(tile), place));
            }
        }
        Some("sensor") => {
            // HA's sensor card draws a line graph unless `graph` is set to none.
            let hours = (card.get("graph").and_then(Value::as_str) != Some("none"))
                .then(|| hours_to_show(card));
            if let Some(tile) = entity_tile(card, hours) {
                out.push((Card::Tile(tile), place));
            }
        }
        // An Entities card's rows each take its width; a Glance card's entities share it.
        Some(kind @ ("entities" | "glance")) => {
            let glance = kind == "glance";
            let rows: Vec<Tile> = array(card.get("entities"))
                .iter()
                .filter_map(|item| match item {
                    Value::String(id) if is_entity_id(id) => Some(Tile {
                        entity_id: id.clone(),
                        name: None,
                        icon: None,
                        action: tap_action(None, id),
                        trend_hours: None,
                        vertical: false,
                        color: None,
                    }),
                    Value::String(_) => None,
                    _ => entity_tile(item, None),
                })
                .collect();
            let last = rows.len().saturating_sub(1);
            for (i, mut tile) in rows.into_iter().enumerate() {
                let share = if glance {
                    tile.vertical = true;
                    let each = (width / count(last + 1)).max(3.0).min(width);
                    Place::new(each, i == 0 && starts, i == last && ends)
                } else {
                    Place::new(width, true, true)
                };
                out.push((Card::Tile(tile), share));
            }
        }
        Some("weather-forecast") => {
            if let Some(weather) = weather_card(card) {
                out.push((Card::Weather(weather), place));
            }
        }
        Some("distribution") => {
            if let Some(distribution) = distribution(card) {
                out.push((Card::Distribution(distribution), place));
            }
        }
        Some("clock") => out.push((Card::Clock(clock_card(card)), place)),
        Some("media-control") => {
            if let Some(media) = media_card(card) {
                out.push((Card::Media(media), place));
            }
        }
        Some("calendar") => {
            if let Some(calendar) = calendar_card(card) {
                out.push((Card::Calendar(calendar), place));
            }
        }
        Some("todo-list") => {
            if let Some(todo) = todo_card(card) {
                out.push((Card::Todo(todo), place));
            }
        }
        _ => {}
    }
}

#[cfg(test)]
mod tests;
