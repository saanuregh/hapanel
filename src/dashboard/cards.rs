//! Parsers for single cards: tiles and the entities they name, weather, clock and distribution
//! cards, and tap actions. `collect_cards` in `mod.rs` places them in the grid.

use serde_json::{Map, Value};

use super::{
    CalendarCard, ClockCard, ClockSize, ClockTicks, Distribution, DistributionEntity, MediaCard,
    TapAction, Tile, TodoCard, WeatherCard, array, string,
};

pub(super) fn entity_id(value: &Value) -> Option<String> {
    value
        .get("entity")?
        .as_str()
        .filter(|id| is_entity_id(id))
        .map(str::to_owned)
}

pub(super) fn entity_tile(item: &Value, trend_hours: Option<u32>) -> Option<Tile> {
    let entity_id = entity_id(item)?;
    Some(Tile {
        name: string(item.get("name")),
        icon: string(item.get("icon")),
        action: tap_action(item.get("tap_action"), &entity_id),
        trend_hours,
        vertical: item.get("vertical").and_then(Value::as_bool) == Some(true),
        color: string(item.get("color")),
        entity_id,
    })
}

pub(super) fn hours_to_show(item: &Value) -> u32 {
    item.get("hours_to_show")
        .and_then(Value::as_u64)
        .and_then(|h| u32::try_from(h).ok())
        .filter(|&h| h > 0)
        .unwrap_or(24)
}

pub(super) fn trend_hours(card: &Value) -> Option<u32> {
    array(card.get("features"))
        .iter()
        .find(|f| f.get("type").and_then(Value::as_str) == Some("trend-graph"))
        .map(hours_to_show)
}

/// HA's weather forecast card. Its `show_current`, `show_forecast`, `forecast_type` and
/// `forecast_slots` are left out: the card always shows today and its sheet the rest.
pub(super) fn weather_card(card: &Value) -> Option<WeatherCard> {
    Some(WeatherCard {
        entity_id: entity_id(card)?,
        name: string(card.get("name")),
    })
}

pub(super) fn media_card(card: &Value) -> Option<MediaCard> {
    Some(MediaCard {
        entity_id: entity_id(card)?,
        name: string(card.get("name")),
    })
}

/// HA accepts each calendar entry as an id or as `{ "entity": id }`.
pub(super) fn calendar_card(card: &Value) -> Option<CalendarCard> {
    let entity_ids: Vec<String> = array(card.get("entities"))
        .iter()
        .filter_map(|entry| match entry {
            Value::String(id) => Some(id.clone()),
            _ => string(entry.get("entity")),
        })
        .filter(|id| is_entity_id(id))
        .collect();
    (!entity_ids.is_empty()).then_some(CalendarCard { entity_ids })
}

pub(super) fn todo_card(card: &Value) -> Option<TodoCard> {
    Some(TodoCard {
        entity_id: entity_id(card)?,
    })
}

pub(super) fn clock_card(card: &Value) -> ClockCard {
    let text = |key: &str| card.get(key).and_then(Value::as_str);
    let flag = |key: &str| card.get(key).and_then(Value::as_bool);
    let analog = card.get("analog_options");
    ClockCard {
        title: string(card.get("title")),
        analog: text("clock_style") == Some("analog"),
        size: match text("clock_size") {
            Some("medium") => ClockSize::Medium,
            Some("large") => ClockSize::Large,
            _ => ClockSize::Small,
        },
        show_seconds: flag("show_seconds").unwrap_or(false),
        twelve_hour: text("time_format") == Some("12"),
        background: !flag("no_background").unwrap_or(false),
        date_format: array(card.get("date_format"))
            .iter()
            .filter_map(Value::as_str)
            .map(str::to_owned)
            .collect(),
        ticks: match analog.and_then(|a| a.get("ticks")).and_then(Value::as_str) {
            Some("none") => ClockTicks::None,
            Some("quarter") => ClockTicks::Quarter,
            Some("minute") => ClockTicks::Minute,
            _ => ClockTicks::Hour,
        },
        border: analog
            .and_then(|a| a.get("border"))
            .and_then(Value::as_bool)
            .unwrap_or(false),
    }
}

pub(super) fn distribution(card: &Value) -> Option<Distribution> {
    let entities: Vec<DistributionEntity> = array(card.get("entities"))
        .iter()
        .filter_map(|item| match item {
            Value::String(id) if is_entity_id(id) => Some(DistributionEntity {
                entity_id: id.clone(),
                name: None,
            }),
            Value::Object(_) => Some(DistributionEntity {
                entity_id: entity_id(item)?,
                name: string(item.get("name")),
            }),
            _ => None,
        })
        .collect();
    (!entities.is_empty()).then_some(Distribution { entities })
}

/// HA's `domain.object_id` shape. One malformed id makes HA reject the whole
/// `subscribe_entities` request, which would blank every tile.
pub(super) fn is_entity_id(id: &str) -> bool {
    let part = |p: &str| {
        !p.is_empty()
            && !p.starts_with('_')
            && !p.ends_with('_')
            && p.bytes()
                .all(|b| b.is_ascii_lowercase() || b.is_ascii_digit() || b == b'_')
    };
    id.split_once('.')
        .is_some_and(|(domain, object_id)| part(domain) && part(object_id))
}

pub(super) fn tap_action(action: Option<&Value>, entity_id: &str) -> TapAction {
    let Some(action) = action else {
        return match crate::entities::domain(entity_id) {
            "light" | "switch" | "fan" | "input_boolean" | "automation" => TapAction::Toggle,
            // HA's tile opens its more-info dialog when there is nothing to toggle.
            _ => TapAction::MoreInfo,
        };
    };
    // The panel has no confirm dialog, so a guarded action must not run at all.
    if action
        .get("confirmation")
        .is_some_and(|c| *c != Value::Bool(false))
    {
        return TapAction::None;
    }
    let service_key = match action.get("action").and_then(Value::as_str) {
        Some("toggle") => return TapAction::Toggle,
        Some("more-info") => return TapAction::MoreInfo,
        Some("perform-action") => "perform_action",
        Some("call-service") => "service",
        _ => return TapAction::None,
    };
    let Some((domain, service)) = action
        .get(service_key)
        .and_then(Value::as_str)
        .and_then(|s| s.split_once('.'))
        .filter(|(d, s)| !d.is_empty() && !s.is_empty() && !s.contains('.'))
    else {
        return TapAction::None;
    };
    let object = |key: &str| action.get(key).filter(|v| v.is_object()).cloned();
    TapAction::Call {
        domain: domain.to_owned(),
        service: service.to_owned(),
        target: object("target").unwrap_or_else(|| Value::Object(Map::new())),
        data: object("data")
            .or_else(|| object("service_data"))
            .unwrap_or_else(|| Value::Object(Map::new())),
    }
}
