//! What each section draws: rows of tiles, weather and distribution cards, and its subtitle.

use slint::{Model, SharedString};

use super::{View, segment_color};
use crate::dashboard::{COLUMNS, Card, ClockCard, Distribution, Section, TapAction, Tile};
use crate::entities::{EntityState, domain};
use crate::format;
use crate::history::numeric_since;
use crate::look::{self, number};
use crate::{CardData, CardKind, ClockData, SegmentData, TileData, graph, icons, weather_view};

/// The section's rows as HA's grid flows its cards, by card index: a card starts a row when it
/// asks to, when the card before it ended one, or when it does not fit what is left of the row.
/// A group's tiles share a row of their own.
pub(super) fn rows(section: &Section) -> Vec<Vec<usize>> {
    let mut rows: Vec<Vec<usize>> = Vec::new();
    let mut used = 0.0;
    let mut closed = true;
    let mut previous_group = None;
    for (i, place) in section.places.iter().enumerate() {
        let new_row = match (place.group, previous_group) {
            (Some(group), Some(previous)) if group == previous => false,
            (Some(_), _) | (None, Some(_)) => true,
            // Slack for the fractions stacks give, such as three thirds of a row.
            (None, None) => closed || place.new_row || used + place.columns > COLUMNS + 0.01,
        };
        if new_row {
            rows.push(Vec::new());
            used = 0.0;
        }
        if let Some(row) = rows.last_mut() {
            row.push(i);
        }
        used += place.columns;
        closed = place.ends_row;
        previous_group = place.group;
    }
    rows
}

impl View {
    /// A distribution's total, else how many of the section's lights and switches are on.
    pub(super) fn subtitle(&self, section: &Section) -> String {
        for card in &section.cards {
            if let Card::Distribution(distribution) = card {
                let (total, unit) = self.distribution_total(distribution);
                return look::with_unit(&amount(total), &unit);
            }
        }
        // Only for a section of switchable things, like a group of lights.
        let switches: Vec<&Tile> = section
            .cards
            .iter()
            .filter_map(|c| match c {
                Card::Tile(t) if crate::controls::can_toggle(&t.entity_id) => Some(t),
                _ => None,
            })
            .collect();
        if switches.len() < 2 || switches.len() < section.cards.len() {
            return String::new();
        }
        let on = switches
            .iter()
            .filter(|t| look::is_on(self.states.get(&t.entity_id)))
            .count();
        if on == 0 {
            "All off".into()
        } else {
            format!("{on} on")
        }
    }

    /// The rows a section draws; tile names are shortened among the tiles of each row.
    pub(super) fn rows(&self, page: usize, section: usize) -> Vec<Vec<CardData>> {
        let Some(found) = self.section(page, section) else {
            return Vec::new();
        };
        rows(found)
            .into_iter()
            .map(|row| self.row(found, &row))
            .collect()
    }

    /// The cells of one row of `section`, its cards' indices as `rows` gives them.
    pub(super) fn row(&self, section: &Section, row: &[usize]) -> Vec<CardData> {
        if section.places[row[0]].group.is_some() {
            return vec![self.group_card(section, row)];
        }
        let mut tiles = self.tiles(section, row).into_iter();
        let mut start = 0.0;
        row.iter()
            .map(|&index| {
                let span = section.places[index].columns;
                let cell = CardData {
                    card: index as i32,
                    span,
                    start,
                    ..CardData::default()
                };
                start += span;
                match &section.cards[index] {
                    Card::Tile(_) => CardData {
                        kind: CardKind::Tile,
                        tile: tiles.next().unwrap_or_default(),
                        ..cell
                    },
                    Card::Weather(card) => CardData {
                        kind: CardKind::Weather,
                        weather: weather_view::weather(
                            card,
                            self.states.get(&card.entity_id),
                            self.states.get("sun.sun"),
                            &self.forecasts,
                            self.now() as i64,
                        ),
                        ..cell
                    },
                    Card::Distribution(distribution) => CardData {
                        kind: CardKind::Distribution,
                        segments: format::model(self.segments(distribution)),
                        ..cell
                    },
                    Card::Clock(clock) => CardData {
                        kind: CardKind::Clock,
                        clock: clock_data(clock, self.today()),
                        ..cell
                    },
                    Card::Media(media) => CardData {
                        kind: CardKind::Media,
                        media: self.media_data(media),
                        ..cell
                    },
                    Card::Calendar(calendar) => CardData {
                        kind: CardKind::Calendar,
                        calendar: self.calendar_data(calendar),
                        ..cell
                    },
                    Card::Todo(todo) => CardData {
                        kind: CardKind::Todo,
                        todo: self.todo_data(todo),
                        ..cell
                    },
                }
            })
            .collect()
    }

    /// The tiles among `cards`. A tile without a name of its own is named like HA, with the words
    /// it shares with the section's other unnamed tiles of its kind dropped: "Purifier Environment
    /// PM2.5" among the purifier's sensors is "PM2.5", whichever row it lands on.
    pub(super) fn tiles(&self, section: &Section, cards: &[usize]) -> Vec<TileData> {
        let mut kinds: Vec<(&str, Vec<usize>, Vec<String>)> = Vec::new();
        for (index, card) in section.cards.iter().enumerate() {
            let (Card::Tile(tile), Some(kind)) = (card, named_among(card)) else {
                continue;
            };
            let name = look::name(&tile.entity_id, None, self.states.get(&tile.entity_id));
            match kinds.iter_mut().find(|(k, ..)| *k == kind) {
                Some((_, indices, names)) => {
                    indices.push(index);
                    names.push(name);
                }
                None => kinds.push((kind, vec![index], vec![name])),
            }
        }
        for (_, _, names) in &mut kinds {
            look::shorten(names);
        }
        cards
            .iter()
            .filter_map(|&index| match &section.cards[index] {
                Card::Tile(tile) => {
                    let short = kinds.iter().find_map(|(_, indices, names)| {
                        let at = indices.iter().position(|&i| i == index)?;
                        Some(names[at].clone())
                    });
                    let name = tile.name.clone().or(short).unwrap_or_default();
                    Some(self.tile_data(index, tile, name))
                }
                _ => None,
            })
            .collect()
    }

    fn tile_data(&self, index: usize, tile: &Tile, name: String) -> TileData {
        let state = self.states.get(&tile.entity_id);
        let (value, unit) = look::value(&tile.entity_id, state);
        let (badge, badge_color) = look::badge(state).unwrap_or_default();
        let mut data = TileData {
            card: index as i32,
            name: name.into(),
            value: value.into(),
            unit: unit.into(),
            icon: icons::for_entity(&tile.entity_id, tile.icon.as_deref(), state).into(),
            // HA uses a tile's own colour only while its entity is active.
            accent: tile
                .color
                .as_deref()
                .filter(|_| look::active(state))
                .and_then(look::theme_color)
                .unwrap_or_else(|| look::accent(&tile.entity_id, state)),
            on: look::is_on(state),
            available: look::available(state),
            tappable: tile.action != TapAction::None,
            level: look::level(&tile.entity_id, state).unwrap_or(-1.0),
            spin: look::spin(&tile.entity_id, state),
            badge: badge.into(),
            badge_color,
            lamp: domain(&tile.entity_id) == "light",
            vertical: tile.vertical,
            ..TileData::default()
        };
        if let (Some(hours), Some(points)) = (tile.trend_hours, self.history.get(&tile.entity_id)) {
            let end = self.now();
            let start = end - f64::from(hours) * 3600.0;
            let buckets = graph::buckets(&numeric_since(points, start), start, end, 36);
            let scale = graph::scale_for(
                state
                    .and_then(|s| s.text("unit_of_measurement"))
                    .unwrap_or(""),
            );
            if let Some(drawn) = graph::build(&buckets, start, end, 0.14, scale) {
                data.graph_line = drawn.line.into();
                data.graph_area = drawn.area.into();
            }
        }
        data
    }

    fn distribution_total(&self, distribution: &Distribution) -> (f64, String) {
        let unit = distribution
            .entities
            .first()
            .and_then(|e| self.states.get(&e.entity_id))
            .and_then(|s| s.text("unit_of_measurement"))
            .unwrap_or("")
            .to_owned();
        let total = distribution
            .entities
            .iter()
            .map(|e| self.reading(&e.entity_id))
            .sum();
        (total, unit)
    }

    fn reading(&self, entity_id: &str) -> f64 {
        self.states
            .get(entity_id)
            .and_then(EntityState::numeric)
            .unwrap_or(0.0)
            .max(0.0)
    }

    fn segments(&self, distribution: &Distribution) -> Vec<SegmentData> {
        let (total, unit) = self.distribution_total(distribution);
        let mut names: Vec<String> = distribution
            .entities
            .iter()
            .filter(|e| e.name.is_none())
            .map(|e| look::name(&e.entity_id, None, self.states.get(&e.entity_id)))
            .collect();
        look::shorten(&mut names);
        let mut names = names.into_iter();
        let mut start = 0.0;
        distribution
            .entities
            .iter()
            .enumerate()
            .map(|(i, e)| {
                let value = self.reading(&e.entity_id);
                let fraction = if total > 0.0 { value / total } else { 0.0 } as f32;
                let name = e.name.clone().or_else(|| names.next()).unwrap_or_default();
                let segment = SegmentData {
                    entity: e.entity_id.as_str().into(),
                    name: name.into(),
                    value: look::with_unit(&amount(value), &unit).into(),
                    share: if total > 0.0 {
                        format!("{:.0}%", fraction * 100.0).into()
                    } else {
                        SharedString::new()
                    },
                    start,
                    fraction,
                    color: segment_color(i),
                };
                start += fraction;
                segment
            })
            .collect()
    }

    /// The name the tile shows, shortened as the section draws it.
    pub(super) fn shown_name(&self, page: usize, section: usize, card: usize) -> Option<String> {
        let found = self.section(page, section)?;
        Some(self.tiles(found, &[card]).first()?.name.to_string())
    }
}

/// The kind of tile whose unnamed tiles in a section are named together (`View::tiles`), so a
/// change to one can rename the others; `None` for a card named on its own.
pub(super) fn named_among(card: &Card) -> Option<&str> {
    match card {
        Card::Tile(tile) if tile.name.is_none() => Some(domain(&tile.entity_id)),
        _ => None,
    }
}

/// `card` with `old`'s lists, their rows changed in place: the screen keeps the items it built for
/// them, rather than rebuilding them and replaying their draw-in.
pub(super) fn keep_lists(old: &CardData, mut card: CardData) -> CardData {
    use format::update_in_place as keep;
    keep(&old.segments, &mut card.segments);
    let (was, weather) = (&old.weather, &mut card.weather);
    keep(&was.curve_labels, &mut weather.curve_labels);
    keep(&was.hours, &mut weather.hours);
    keep(&old.group.toggles, &mut card.group.toggles);
    keep(&old.group.stats, &mut card.group.stats);
    let (was, calendar) = (&old.calendar, &mut card.calendar);
    // Each day's dots are a list of their own, so they are kept first.
    for (i, old_day) in was.days.iter().enumerate() {
        if let Some(mut day) = calendar.days.row_data(i) {
            keep(&old_day.dots, &mut day.dots);
            calendar.days.set_row_data(i, day);
        }
    }
    keep(&was.days, &mut calendar.days);
    keep(&was.events, &mut calendar.events);
    keep(&was.upcoming, &mut calendar.upcoming);
    keep(&old.todo.items, &mut card.todo.items);
    card
}

fn clock_data(clock: &ClockCard, today: chrono::NaiveDate) -> ClockData {
    ClockData {
        title: clock.title.clone().unwrap_or_default().into(),
        analog: clock.analog,
        size: clock.size,
        seconds: clock.show_seconds,
        twelve_hour: clock.twelve_hour,
        background: clock.background,
        // Refreshed every minute, so the date turns over within a minute of midnight.
        date: format::date_line(&clock.date_format, today).into(),
        ticks: clock.ticks,
        border: clock.border,
    }
}

/// 3.3 → "3.3", 276.9 → "277".
fn amount(value: f64) -> String {
    number(value, if value.abs() < 10.0 { 1 } else { 0 })
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::dashboard::parse_layout;
    use serde_json::{Value, json};

    fn shape(config: Value) -> Vec<Vec<usize>> {
        let layout = parse_layout(&config).unwrap();
        rows(&layout.pages[0].sections[0])
    }

    #[test]
    fn rows_follow_ha_widths_and_breaks() {
        let tile = |id: &str| json!({"type": "tile", "entity": id});
        let vertical = |id: &str| json!({"type": "tile", "entity": id, "vertical": true, "grid_options": {"columns": 4}});
        let config = json!({"views": [{"type": "sections", "sections": [{"cards": [
            {"type": "clock", "grid_options": {"columns": "full"}},
            tile("light.a"), tile("light.b"), tile("fan.c"),
            {"type": "weather-forecast", "entity": "weather.w"},
            {"type": "horizontal-stack", "cards": [tile("light.d"), tile("light.e")]},
            tile("light.f"), vertical("sensor.g"), vertical("sensor.h"),
            {"type": "distribution", "entities": ["sensor.p"]},
        ]}]}]});
        // Half-width tiles pair up; a card that does not fit starts a row and leaves the gap.
        assert_eq!(
            shape(config),
            [
                vec![0],
                vec![1, 2],
                vec![3],
                vec![4],
                vec![5, 6],
                vec![7, 8],
                vec![9],
                vec![10]
            ]
        );
        let masonry = json!({"views": [{"cards": [tile("light.a"), tile("light.b")]}]});
        assert_eq!(shape(masonry), [vec![0], vec![1]]);
    }
}
