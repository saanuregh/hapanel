//! Material Design Icons glyphs: the full table generated from `assets/icons.txt` at build time.

use crate::entities::{EntityState, domain};

include!(concat!(env!("OUT_DIR"), "/icons.rs"));

/// The glyph for an icon name, with or without its `mdi:` prefix.
pub fn glyph(name: &str) -> Option<String> {
    let name = name.strip_prefix("mdi:").unwrap_or(name);
    ICONS
        .binary_search_by_key(&name, |&(key, _)| key)
        .ok()
        .map(|index| ICONS[index].1.to_string())
}

/// `glyph` for names known to be in assets/icons.txt.
pub fn named(name: &str) -> String {
    glyph(name).unwrap_or_default()
}

/// The icon HA would show for an entity: the card's, else the entity's, else one for its domain,
/// device class and state.
pub fn for_entity(
    entity_id: &str,
    configured: Option<&str>,
    state: Option<&EntityState>,
) -> String {
    let attribute = |name| state.and_then(|s| s.text(name));
    if let Some(glyph) = configured.or_else(|| attribute("icon")).and_then(glyph) {
        return glyph;
    }
    let value = state.map_or("", |s| s.state.as_str());
    let on = value == "on";
    let name = match domain(entity_id) {
        // Solid either way: a thin outline is hard to make out from across the room.
        "light" => "lightbulb",
        "fan" if value == "off" => "fan-off",
        "fan" => "fan",
        "remote" if value == "off" => "remote-off",
        "remote" => "remote",
        "switch" | "input_boolean" if on => "toggle-switch",
        "switch" | "input_boolean" => "toggle-switch-off-outline",
        "automation" | "script" => "script-text",
        "scene" => "palette",
        "climate" => "thermostat",
        "media_player" => "speaker",
        "vacuum" => "robot-vacuum",
        "camera" => "cctv",
        "lock" if value == "unlocked" => "lock-open",
        "lock" => "lock",
        "person" | "device_tracker" => "account",
        "sun" => "white-balance-sunny",
        "weather" => return condition(value, false),
        "binary_sensor" => match (attribute("device_class"), on) {
            (Some("door" | "garage_door"), true) => "door-open",
            (Some("door" | "garage_door"), false) => "door",
            (Some("window"), true) => "window-open",
            (Some("window"), false) => "window-closed",
            (Some("motion" | "occupancy" | "presence"), _) => "motion-sensor",
            _ => "eye-outline",
        },
        _ => match attribute("device_class") {
            Some("temperature") => "thermometer",
            Some("humidity" | "moisture") => "water-percent",
            Some("pm25" | "pm10" | "pm1" | "volatile_organic_compounds" | "aqi") => "molecule",
            Some("carbon_dioxide") => "molecule",
            Some("power" | "current" | "voltage" | "apparent_power") => "flash",
            Some("energy") => "lightning-bolt",
            Some("battery") => "battery",
            Some("illuminance") => "brightness-6",
            Some("pressure") => "gauge",
            Some("precipitation" | "precipitation_intensity") => "weather-rainy",
            Some("wind_speed") => "weather-windy",
            _ => "eye",
        },
    };
    named(name)
}

/// The icon for a weather condition; `night` swaps the sunny ones for night ones.
pub fn condition(condition: &str, night: bool) -> String {
    named(match condition {
        "sunny" if night => "weather-night",
        "sunny" => "weather-sunny",
        "clear-night" => "weather-night",
        "partlycloudy" if night => "weather-night-partly-cloudy",
        "partlycloudy" => "weather-partly-cloudy",
        "cloudy" => "weather-cloudy",
        "fog" => "weather-fog",
        "hail" => "weather-hail",
        "lightning" => "weather-lightning",
        "lightning-rainy" => "weather-lightning-rainy",
        "pouring" => "weather-pouring",
        "rainy" => "weather-rainy",
        "snowy" => "weather-snowy",
        "snowy-rainy" => "weather-snowy-rainy",
        "windy" => "weather-windy",
        "windy-variant" => "weather-windy-variant",
        _ => "alert-circle-outline",
    })
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;

    fn state(value: &str, attributes: serde_json::Value) -> EntityState {
        EntityState::fake(value, attributes)
    }

    #[test]
    fn every_listed_icon_is_a_private_use_glyph() {
        assert!(ICONS.len() > 7_000, "got {} icons", ICONS.len());
        assert!(
            ICONS
                .iter()
                .all(|&(_, c)| ('\u{F0000}'..='\u{FFFFD}').contains(&c))
        );
        assert_eq!(glyph("mdi:fan").as_deref(), Some("\u{F0210}"));
        assert_eq!(glyph("fan").as_deref(), Some("\u{F0210}"));
        assert_eq!(glyph("mdi:not-an-icon"), None);
    }

    #[test]
    fn picks_configured_then_entity_then_class_icons() {
        let temp = state("21", json!({"device_class": "temperature"}));
        assert_eq!(
            for_entity("sensor.t", None, Some(&temp)),
            named("thermometer")
        );
        assert_eq!(
            for_entity("sensor.t", Some("mdi:leaf"), Some(&temp)),
            named("leaf")
        );
        assert_eq!(
            for_entity("sensor.t", Some("mdi:unknown-thing"), Some(&temp)),
            named("thermometer")
        );
        let own = state("on", json!({"icon": "mdi:fire"}));
        assert_eq!(for_entity("switch.x", None, Some(&own)), named("fire"));
        assert_eq!(
            for_entity("light.a", None, Some(&state("on", json!({})))),
            named("lightbulb")
        );
        assert_eq!(for_entity("light.a", None, None), named("lightbulb"));
        assert_eq!(
            condition("partlycloudy", true),
            named("weather-night-partly-cloudy")
        );
        assert_eq!(condition("bogus", false), named("alert-circle-outline"));
    }
}
