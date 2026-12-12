//! How an entity looks on the panel: its name, value, color, and whether it is lit.

use serde_json::Value;
use slint::Color;

use crate::entities::{EntityState, domain};

pub fn hex(rgb: u32) -> Color {
    Color::from_rgb_u8((rgb >> 16) as u8, (rgb >> 8) as u8, rgb as u8)
}

// Status colours, mirroring the `Theme` global in ui/theme.slint.
pub const GOOD: u32 = 0x4cd68a;
pub const WARN: u32 = 0xffb547;
/// HA's amber, its colour for a switch that is on.
const AMBER: u32 = 0xffc107;
pub const BAD: u32 = 0xff5c5c;
pub const FAINT: u32 = 0x5a606d;

fn attribute<'a>(state: Option<&'a EntityState>, name: &str) -> Option<&'a Value> {
    state.and_then(|s| s.attribute(name))
}

fn text_attribute<'a>(state: Option<&'a EntityState>, name: &str) -> Option<&'a str> {
    attribute(state, name).and_then(Value::as_str)
}

fn number_attribute(state: Option<&EntityState>, name: &str) -> Option<f64> {
    attribute(state, name).and_then(Value::as_f64)
}

pub fn available(state: Option<&EntityState>) -> bool {
    state.is_some_and(|s| !matches!(s.state.as_str(), "unavailable" | "unknown"))
}

/// Lit like HA's tile: an active state on a domain that has one.
pub fn is_on(state: Option<&EntityState>) -> bool {
    state.is_some_and(|s| {
        matches!(
            s.state.as_str(),
            "on" | "open" | "playing" | "home" | "heat" | "cool" | "heat_cool" | "unlocked"
        )
    })
}

/// Whether HA would draw the entity in its active colour: available and not in an off-like state.
pub fn active(state: Option<&EntityState>) -> bool {
    available(state)
        && state.is_some_and(|s| {
            !matches!(
                s.state.as_str(),
                "off" | "closed" | "idle" | "standby" | "paused" | "locked" | "not_home" | "docked"
            )
        })
}

/// A tile card's `color`: one of HA's theme colour names (its default theme's values, from
/// home-assistant/frontend `src/resources/theme/color/color.globals.ts`), or a `#rrggbb` colour.
/// None for anything else, such as `primary`, whose value depends on the HA theme.
pub fn theme_color(name: &str) -> Option<Color> {
    let rgb = match name {
        "accent" | "orange" => 0xff9800,
        "red" => 0xf44336,
        "pink" => 0xe91e63,
        "purple" => 0x926bc7,
        "deep-purple" => 0x6e41ab,
        "indigo" => 0x3f51b5,
        "blue" => 0x2196f3,
        "light-blue" => 0x03a9f4,
        "cyan" => 0x00bcd4,
        "teal" => 0x009688,
        "green" => 0x4caf50,
        "light-green" => 0x8bc34a,
        "lime" => 0xcddc39,
        "yellow" => 0xffeb3b,
        "amber" => AMBER,
        "deep-orange" => 0xff6f22,
        "brown" => 0x795548,
        "light-grey" => 0xbdbdbd,
        "grey" => 0x9e9e9e,
        "dark-grey" => 0x606060,
        "blue-grey" => 0x607d8b,
        "black" => 0x000000,
        "white" => 0xffffff,
        _ => {
            let digits = name.strip_prefix('#').filter(|d| d.len() == 6)?;
            u32::from_str_radix(digits, 16).ok()?
        }
    };
    Some(hex(rgb))
}

/// "partlycloudy" → "Partly cloudy", "clear-night" → "Clear night", "on" → "On".
pub fn humanize(state: &str) -> String {
    let words = match state {
        "partlycloudy" => "partly cloudy",
        "lightning-rainy" => "lightning, rainy",
        "snowy-rainy" => "snowy, rainy",
        "windy-variant" => "windy",
        other => other,
    };
    let spaced = words.replace(['_', '-'], " ");
    let mut chars = spaced.chars();
    match chars.next() {
        Some(first) => first.to_uppercase().chain(chars).collect(),
        None => String::new(),
    }
}

/// The card's name, else the entity's friendly name with a doubled phrase said once
/// ("Fan Remote Fan Remote" → "Fan Remote"), else the entity id.
pub fn name(entity_id: &str, configured: Option<&str>, state: Option<&EntityState>) -> String {
    if let Some(name) = configured {
        return name.to_owned();
    }
    let Some(friendly) = text_attribute(state, "friendly_name") else {
        return entity_id.to_owned();
    };
    let words: Vec<&str> = friendly.split_whitespace().collect();
    let half = words.len() / 2;
    if words.len().is_multiple_of(2) && half > 0 && words[..half] == words[half..] {
        return words[..half].join(" ");
    }
    words.join(" ")
}

/// Drops the words every name shares at its start and end, as HA does when it shows entity names
/// without their device: "Power - PC Power", "Power - Desk Power" → "PC", "Desk". Names are left
/// alone when there is only one or stripping would empty one.
pub fn shorten(names: &mut [String]) {
    if names.len() < 2 {
        return;
    }
    let split: Vec<Vec<&str>> = names
        .iter()
        .map(|n| n.split_whitespace().collect())
        .collect();
    let shortest = split.iter().map(Vec::len).min().unwrap_or(0);
    let shared = |pick: &dyn Fn(&Vec<&str>, usize) -> String| {
        (0..shortest)
            .take_while(|&i| {
                split
                    .iter()
                    .all(|words| pick(words, i) == pick(&split[0], i))
            })
            .count()
    };
    let front = shared(&|words, i| words[i].to_lowercase());
    let back = shared(&|words, i| words[words.len() - 1 - i].to_lowercase());
    if front + back >= shortest {
        return;
    }
    let shortened: Vec<String> = split
        .iter()
        .map(|words| {
            let joined = words[front..words.len() - back].join(" ");
            joined.trim_start_matches(['-', '·', ':']).trim().to_owned()
        })
        .collect();
    for (name, short) in names.iter_mut().zip(shortened) {
        *name = short;
    }
}

/// The value as the tile shows it, and its unit apart so it can be drawn smaller.
pub fn value(entity_id: &str, state: Option<&EntityState>) -> (String, String) {
    let Some(entity) = state else {
        return ("Unavailable".into(), String::new());
    };
    if !available(state) {
        return (humanize(&entity.state), String::new());
    }
    let on = entity.state == "on";
    match domain(entity_id) {
        "light" if on => match number_attribute(state, "brightness") {
            Some(b) => (format!("{:.0}%", b / 255.0 * 100.0), String::new()),
            None => ("On".into(), String::new()),
        },
        "fan" if on => {
            let preset = text_attribute(state, "preset_mode");
            let percentage = number_attribute(state, "percentage").map(|p| format!("{p:.0}%"));
            let parts: Vec<String> = preset
                .map(str::to_owned)
                .into_iter()
                .chain(percentage)
                .collect();
            if parts.is_empty() {
                ("On".into(), String::new())
            } else {
                (parts.join(" · "), String::new())
            }
        }
        "weather" => (humanize(&entity.state), String::new()),
        "binary_sensor" if matches!(entity.state.as_str(), "on" | "off") => {
            let class = text_attribute(state, "device_class").unwrap_or("");
            (binary_words(class, on).into(), String::new())
        }
        _ => match text_attribute(state, "unit_of_measurement") {
            Some(unit) => (reading(&entity.state, unit), unit_label(unit)),
            None => (humanize(&entity.state), String::new()),
        },
    }
}

/// A binary sensor's state in HA's words for its device class
/// (homeassistant/components/binary_sensor/strings.json).
fn binary_words(device_class: &str, on: bool) -> &'static str {
    let (off_word, on_word) = match device_class {
        "battery" => ("Normal", "Low"),
        "battery_charging" => ("Not charging", "Charging"),
        "carbon_monoxide" | "gas" | "motion" | "occupancy" | "smoke" | "sound" | "vibration" => {
            ("Clear", "Detected")
        }
        "cold" => ("Normal", "Cold"),
        "connectivity" => ("Disconnected", "Connected"),
        "door" | "garage_door" | "opening" | "window" => ("Closed", "Open"),
        "glass_break" => ("Clear", "Glass break detected"),
        "heat" => ("Normal", "Hot"),
        "light" => ("No light", "Light detected"),
        "lock" => ("Locked", "Unlocked"),
        "moisture" => ("Dry", "Wet"),
        "moving" => ("Not moving", "Moving"),
        "plug" => ("Unplugged", "Plugged in"),
        "presence" => ("Away", "Home"),
        "problem" => ("OK", "Problem"),
        "running" => ("Not running", "Running"),
        "safety" => ("Safe", "Unsafe"),
        "tamper" => ("Clear", "Tampering detected"),
        "update" => ("Up-to-date", "Update available"),
        _ => ("Off", "On"),
    };
    if on { on_word } else { off_word }
}

/// Brightness or fan speed, 0 to 1; None for entities without one.
pub fn level(entity_id: &str, state: Option<&EntityState>) -> Option<f32> {
    match domain(entity_id) {
        "light" => Some(
            number_attribute(state, "brightness")
                .map_or(if is_on(state) { 1.0 } else { 0.0 }, |b| (b / 255.0) as f32),
        ),
        "fan" => number_attribute(state, "percentage").map(|p| (p / 100.0) as f32),
        _ => None,
    }
}

/// How fast a running fan's icon turns, in turns per second.
pub fn spin(entity_id: &str, state: Option<&EntityState>) -> f32 {
    if domain(entity_id) != "fan" || !is_on(state) {
        return 0.0;
    }
    0.35 + 0.65 * level(entity_id, state).unwrap_or(0.5)
}

/// A light's color from its attributes: its rgb, else its color temperature, else warm white.
fn light_color(state: Option<&EntityState>) -> Color {
    if let Some(rgb) = attribute(state, "rgb_color").and_then(Value::as_array) {
        let c: Vec<u8> = rgb
            .iter()
            .filter_map(|v| v.as_u64().map(|v| v.min(255) as u8))
            .collect();
        if let [r, g, b] = c[..] {
            return Color::from_rgb_u8(r, g, b);
        }
    }
    match number_attribute(state, "color_temp_kelvin") {
        Some(kelvin) => kelvin_color(kelvin),
        None => hex(0xffc069),
    }
}

/// Warm amber at 2000 K to cool white at 6500 K.
pub fn kelvin_color(kelvin: f64) -> Color {
    let t = ((kelvin - 2000.0) / 4500.0).clamp(0.0, 1.0) as f32;
    let (warm, cool) = ((255.0, 170.0, 80.0), (220.0, 232.0, 255.0));
    let mix = |a: f32, b: f32| (a + (b - a) * t) as u8;
    Color::from_rgb_u8(
        mix(warm.0, cool.0),
        mix(warm.1, cool.1),
        mix(warm.2, cool.2),
    )
}

/// The quality band of a pollutant or CO2 reading: label and color, worst last.
fn quality(device_class: &str, value: f64) -> Option<(&'static str, u32)> {
    let bands: &[(f64, &str, u32)] = match device_class {
        // US EPA PM2.5 breakpoints (2024).
        "pm25" => &[
            (9.0, "Good", GOOD),
            (35.4, "Moderate", 0xffd84d),
            (55.4, "Sensitive", 0xff9f43),
            (125.4, "Unhealthy", BAD),
            (f64::INFINITY, "Hazardous", 0xc27cff),
        ],
        "pm10" => &[
            (54.0, "Good", GOOD),
            (154.0, "Moderate", 0xffd84d),
            (254.0, "Sensitive", 0xff9f43),
            (f64::INFINITY, "Unhealthy", BAD),
        ],
        "carbon_dioxide" => &[
            (800.0, "Good", GOOD),
            (1200.0, "Fair", 0xffd84d),
            (f64::INFINITY, "Poor", BAD),
        ],
        _ => return None,
    };
    bands
        .iter()
        .find(|(limit, _, _)| value <= *limit)
        .map(|&(_, label, color)| (label, color))
}

/// A short verdict under some sensors' values, like "Good" for clean air.
pub fn badge(state: Option<&EntityState>) -> Option<(String, Color)> {
    let class = text_attribute(state, "device_class")?;
    let value: f64 = state?.state.parse().ok()?;
    quality(class, value).map(|(label, color)| (label.to_owned(), hex(color)))
}

/// The entity's color: a light's own, a fan's teal, a sensor's by what it measures.
pub fn accent(entity_id: &str, state: Option<&EntityState>) -> Color {
    if !available(state) {
        return hex(FAINT);
    }
    if let Some((_, color)) = badge(state) {
        return color;
    }
    let class = text_attribute(state, "device_class");
    hex(match domain(entity_id) {
        "light" => return light_color(state),
        // HA's colour for a fan that is on.
        "fan" => 0x00bcd4,
        // HA's colour for a switch that is on.
        "switch" | "input_boolean" => AMBER,
        "automation" | "script" => 0x5b9cff,
        "remote" | "media_player" => 0x9a8cff,
        "climate" => 0xff8a50,
        "lock" => GOOD,
        "binary_sensor" => WARN,
        _ => match class {
            Some("temperature") => 0xff9f43,
            Some("humidity" | "moisture") => 0x4fb3ff,
            Some("power" | "energy" | "current" | "voltage") => 0x8b7bff,
            Some("illuminance") => 0xffd84d,
            Some("battery") => match state.and_then(EntityState::numeric) {
                Some(p) if p <= 20.0 => BAD,
                Some(p) if p <= 50.0 => WARN,
                _ => GOOD,
            },
            _ => 0x7aa2ff,
        },
    })
}

/// "Changed 5 min ago", from seconds since the epoch.
pub fn since(last_changed: f64, now: f64) -> String {
    if last_changed <= 0.0 {
        return String::new();
    }
    let seconds = (now - last_changed).max(0.0) as u64;
    let ago = match seconds {
        0..60 => return "Changed just now".into(),
        60..3600 => format!("{} min", seconds / 60),
        3600..86400 => format!("{} h", seconds / 3600),
        _ => format!("{} d", seconds / 86400),
    };
    format!("Changed {ago} ago")
}

/// A number with at most `decimals` places and no trailing zeros: 1016.64 → "1017" at 0.
pub fn number(value: f64, decimals: usize) -> String {
    let text = format!("{value:.decimals$}");
    if text.contains('.') {
        text.trim_end_matches('0').trim_end_matches('.').to_owned()
    } else {
        text
    }
}

/// A numeric state rounded for its unit: "294.2" W → "294", "0.555" kWh → "0.56".
/// Non-numeric states and units without a rule are returned unchanged.
pub fn reading(value: &str, unit: &str) -> String {
    match value.trim().parse::<f64>() {
        Ok(number_value) => match decimals_for(unit, number_value) {
            Some(decimals) => number(number_value, decimals),
            None => value.to_owned(),
        },
        Err(_) => value.to_owned(),
    }
}

/// How many decimals a reading of `value` in `unit` shows, by its size; `None` for units without
/// a rule, which keep the precision they come with.
pub fn decimals_for(unit: &str, value: f64) -> Option<usize> {
    let size = value.abs();
    match unit {
        "W" => Some(usize::from(size < 10.0)),
        "kWh" | "kW" | "Wh" | "A" | "V" => Some(match size {
            s if s < 1.0 => 2,
            s if s < 100.0 => 1,
            _ => 0,
        }),
        _ => None,
    }
}

/// The unit as it follows a value: "%" and "°C" join it, any other unit is spaced: " W".
pub fn unit_label(unit: &str) -> String {
    if unit.is_empty() || unit == "%" || unit.starts_with('°') {
        unit.to_owned()
    } else {
        format!(" {unit}")
    }
}

/// A value and its unit as one text: "11 km/h", "21°C".
pub fn with_unit(value: &str, unit: &str) -> String {
    format!("{value}{}", unit_label(unit))
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;

    #[test]
    fn readings_round_by_size() {
        for (value, unit, shown) in [
            ("294.2", "W", "294"),
            ("-12.6", "W", "-13"),
            ("9.44", "W", "9.4"),
            ("0.555", "kWh", "0.56"),
            ("2.04", "kWh", "2"),
            ("14.12", "kW", "14.1"),
            ("58.241", "Wh", "58.2"),
            ("237.1", "V", "237"),
            ("0.42", "A", "0.42"),
            ("21.25", "°C", "21.25"),
            ("69.5", "%", "69.5"),
            ("on", "W", "on"),
            ("unknown", "kWh", "unknown"),
        ] {
            assert_eq!(reading(value, unit), shown, "{value} {unit}");
        }
    }

    #[test]
    fn units_space_by_kind() {
        assert_eq!(unit_label(""), "");
        assert_eq!(unit_label("%"), "%");
        assert_eq!(unit_label("°C"), "°C");
        assert_eq!(unit_label("W"), " W");
        assert_eq!(unit_label("µg/m³"), " µg/m³");
        assert_eq!(with_unit("11", "km/h"), "11 km/h");
        assert_eq!(with_unit("21", "°C"), "21°C");
    }

    fn state(value: &str, attributes: Value) -> Option<EntityState> {
        Some(EntityState::fake(value, attributes))
    }

    #[test]
    fn values_follow_the_domain() {
        let light = state("on", json!({"brightness": 128}));
        assert_eq!(value("light.a", light.as_ref()), ("50%".into(), "".into()));
        let fan = state("on", json!({"preset_mode": "Auto", "percentage": 33}));
        assert_eq!(value("fan.a", fan.as_ref()).0, "Auto · 33%");
        let temp = state("27.1", json!({"unit_of_measurement": "°C"}));
        assert_eq!(
            value("sensor.t", temp.as_ref()),
            ("27.1".into(), "°C".into())
        );
        assert_eq!(
            value("remote.r", state("unknown", json!({})).as_ref()).0,
            "Unknown"
        );
        assert_eq!(value("sensor.x", None).0, "Unavailable");
        assert_eq!(value("switch.s", state("off", json!({})).as_ref()).0, "Off");
    }

    #[test]
    fn binary_sensors_read_as_home_assistant_words_them() {
        let read = |device_class: &str, on: &str| {
            let attributes = json!({ "device_class": device_class });
            value("binary_sensor.b", state(on, attributes).as_ref()).0
        };
        assert_eq!(read("window", "off"), "Closed");
        assert_eq!(read("door", "on"), "Open");
        assert_eq!(read("motion", "on"), "Detected");
        assert_eq!(read("battery", "on"), "Low");
        assert_eq!(read("lock", "off"), "Locked");
        assert_eq!(read("presence", "off"), "Away");
        // Without a device class, or one HA words as on/off, it stays On or Off.
        assert_eq!(read("power", "on"), "On");
        assert_eq!(
            value("binary_sensor.b", state("off", json!({})).as_ref()).0,
            "Off"
        );
    }

    #[test]
    fn names_drop_doubled_and_shared_words() {
        let remote = state("on", json!({"friendly_name": "Fan Remote Fan Remote"}));
        assert_eq!(name("remote.r", None, remote.as_ref()), "Fan Remote");
        assert_eq!(name("remote.r", Some("Mine"), remote.as_ref()), "Mine");
        let mut names = vec![
            "Power - PC Power".to_owned(),
            "Power - Accessories 1 Power".to_owned(),
            "Power - Accessories 2 Power".to_owned(),
        ];
        shorten(&mut names);
        assert_eq!(names, ["PC", "Accessories 1", "Accessories 2"]);
        let mut names = vec![
            "Xiaomi Air Purifier 4  Environment Temperature".to_owned(),
            "Xiaomi Air Purifier 4  Environment PM2.5".to_owned(),
        ];
        shorten(&mut names);
        assert_eq!(names, ["Temperature", "PM2.5"]);
        let mut same = vec!["Lamp".to_owned(), "Lamp".to_owned()];
        shorten(&mut same);
        assert_eq!(same, ["Lamp", "Lamp"]);
    }

    #[test]
    fn colors_and_badges() {
        let pm = state("3", json!({"device_class": "pm25"}));
        assert_eq!(badge(pm.as_ref()), Some(("Good".into(), hex(GOOD))));
        assert_eq!(accent("sensor.pm", pm.as_ref()), hex(GOOD));
        let red = state("on", json!({"rgb_color": [255, 0, 0]}));
        assert_eq!(
            accent("light.a", red.as_ref()),
            Color::from_rgb_u8(255, 0, 0)
        );
        assert_eq!(
            accent("light.a", state("unavailable", json!({})).as_ref()),
            hex(FAINT)
        );
        assert_eq!(kelvin_color(2000.0), Color::from_rgb_u8(255, 170, 80));
    }

    #[test]
    fn small_formatters() {
        assert_eq!(humanize("partlycloudy"), "Partly cloudy");
        assert_eq!(humanize("clear-night"), "Clear night");
        assert_eq!(number(1016.64, 0), "1017");
        assert_eq!(number(22.50, 1), "22.5");
        assert_eq!(number(11.0, 1), "11");
        assert_eq!(since(100.0, 130.0), "Changed just now");
        assert_eq!(since(100.0, 100.0 + 300.0), "Changed 5 min ago");
        assert_eq!(since(0.0, 5.0), "");
        assert_eq!(spin("fan.a", state("off", json!({})).as_ref()), 0.0);
    }
}
