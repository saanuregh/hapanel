//! The page background: a sky that follows the sun and the weather.

use slint::Color;

use crate::entities::EntityState;
use crate::look::hex;

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Sky {
    Night,
    Sunrise,
    Day,
    Cloudy,
    Rain,
    Sunset,
}

/// The sun's height around dawn and dusk that counts as sunrise or sunset: civil twilight up to
/// a low sun.
const TWILIGHT: std::ops::Range<f64> = -6.0..10.0;

/// Which sky to show, from the weather card's condition, HA's `sun.sun` and the local hour (used
/// only without `sun.sun`).
pub fn sky(condition: Option<&str>, sun: Option<&EntityState>, hour: u32) -> Sky {
    let elevation = sun.and_then(|s| s.number("elevation"));
    let rising = sun
        .and_then(|s| s.attribute("rising"))
        .and_then(|v| v.as_bool());
    let night = match (elevation, sun) {
        (Some(elevation), _) => elevation < TWILIGHT.start,
        (None, Some(sun)) => sun.state == "below_horizon",
        (None, None) => !(6..18).contains(&hour),
    };
    let weather = condition.and_then(|condition| match condition {
        "rainy" | "pouring" | "lightning" | "lightning-rainy" | "hail" | "snowy-rainy" => {
            Some(Sky::Rain)
        }
        "cloudy" | "fog" | "snowy" | "windy" | "windy-variant" | "exceptional" => Some(Sky::Cloudy),
        _ => None,
    });
    match (night, weather) {
        (_, Some(Sky::Rain)) => Sky::Rain,
        (true, _) => Sky::Night,
        (false, Some(sky)) => sky,
        (false, None) => match elevation {
            Some(elevation) if TWILIGHT.contains(&elevation) => {
                if rising.unwrap_or(hour < 12) {
                    Sky::Sunrise
                } else {
                    Sky::Sunset
                }
            }
            _ => Sky::Day,
        },
    }
}

/// The sky's colours: the top of the page, a third of the way down, and a glow at the top.
/// Every sky is dark from the middle down, where most text sits.
pub fn colors(sky: Sky) -> (Color, Color, Color) {
    let (top, middle, glow) = match sky {
        Sky::Night => (0x111a3a, 0x0b1128, 0x3b3f8a),
        Sky::Sunrise => (0x3a2544, 0x231a33, 0xc06070),
        Sky::Day => (0x1f3556, 0x15223a, 0x4a7ac0),
        Sky::Cloudy => (0x2b2f38, 0x1c1f26, 0x3a3f4a),
        Sky::Rain => (0x1c2a30, 0x141c21, 0x2f4a5a),
        Sky::Sunset => (0x45261f, 0x2c1a22, 0xd0703a),
    };
    (hex(top), hex(middle), hex(glow))
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;

    fn sun(state: &str, elevation: f64, rising: bool) -> EntityState {
        EntityState::fake(state, json!({ "elevation": elevation, "rising": rising }))
    }

    #[test]
    fn the_sun_sets_the_time_of_day() {
        let at = |elevation, rising| {
            sky(
                Some("sunny"),
                Some(&sun("above_horizon", elevation, rising)),
                12,
            )
        };
        assert_eq!(at(40.0, false), Sky::Day);
        assert_eq!(at(4.0, true), Sky::Sunrise);
        assert_eq!(at(-3.0, false), Sky::Sunset);
        assert_eq!(at(-20.0, false), Sky::Night);
    }

    #[test]
    fn weather_wins_by_day_and_only_rain_at_night() {
        let noon = sun("above_horizon", 50.0, false);
        let midnight = sun("below_horizon", -40.0, true);
        assert_eq!(sky(Some("fog"), Some(&noon), 12), Sky::Cloudy);
        assert_eq!(sky(Some("pouring"), Some(&noon), 12), Sky::Rain);
        assert_eq!(sky(Some("partlycloudy"), Some(&noon), 12), Sky::Day);
        assert_eq!(sky(Some("fog"), Some(&midnight), 0), Sky::Night);
        assert_eq!(sky(Some("rainy"), Some(&midnight), 0), Sky::Rain);
        // A low sun behind cloud is just cloudy.
        assert_eq!(
            sky(Some("cloudy"), Some(&sun("above_horizon", 5.0, false)), 17),
            Sky::Cloudy
        );
    }

    #[test]
    fn without_the_sun_the_clock_decides() {
        assert_eq!(sky(None, None, 13), Sky::Day);
        assert_eq!(sky(None, None, 23), Sky::Night);
        let old = EntityState {
            state: "below_horizon".into(),
            attributes: Default::default(),
            last_changed: 0.0,
        };
        assert_eq!(sky(None, Some(&old), 13), Sky::Night);
    }
}
