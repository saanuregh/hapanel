use chrono::DateTime;

use crate::entities::EntityState;

/// What the media card shows for a player.
#[derive(Debug, Clone, PartialEq)]
pub struct Playback {
    pub title: String,
    pub artist: String,
    pub playing: bool,
    pub active: bool,
    /// How far through the track, 0–1; `None` when the player gives no duration.
    pub position: Option<f32>,
}

/// The playback for a player's state at `now`, in seconds since the Unix epoch.
pub fn playback(state: Option<&EntityState>, now: f64) -> Playback {
    let Some(state) = state else {
        return Playback {
            title: String::new(),
            artist: String::new(),
            playing: false,
            active: false,
            position: None,
        };
    };
    let playing = state.state == "playing";
    let artist = state
        .text("media_artist")
        .or_else(|| state.text("media_album_name"))
        .unwrap_or_default();
    Playback {
        title: state.text("media_title").unwrap_or_default().to_owned(),
        artist: artist.to_owned(),
        playing,
        active: playing || state.state == "paused",
        position: position(state, playing, now),
    }
}

fn position(state: &EntityState, playing: bool, now: f64) -> Option<f32> {
    let duration = state.number("media_duration").filter(|d| *d > 0.0)?;
    let mut seconds = state.number("media_position").unwrap_or(0.0);
    if playing {
        let updated = state
            .text("media_position_updated_at")
            .and_then(|t| DateTime::parse_from_rfc3339(t).ok());
        if let Some(updated) = updated {
            seconds += now - updated.timestamp_millis() as f64 / 1000.0;
        }
    }
    Some((seconds / duration).clamp(0.0, 1.0) as f32)
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;

    // 2026-11-24T22:28:05+00:00
    const UPDATED: f64 = 1_795_559_285.0;

    fn player(state: &str, duration: Option<f64>) -> EntityState {
        let mut attributes = json!({
            "media_title": "Made Up Song",
            "media_album_name": "Pretend Album",
            "media_position": 30.0,
            "media_position_updated_at": "2026-11-24T22:28:05+00:00",
        });
        if let Some(duration) = duration {
            attributes["media_duration"] = json!(duration);
        }
        EntityState::fake(state, attributes)
    }

    #[test]
    fn playing_position_advances_from_the_update_time() {
        let state = player("playing", Some(200.0));
        let playback = playback(Some(&state), UPDATED + 10.0);
        assert_eq!(playback.position, Some(0.2));
        assert!(playback.playing);
        assert!(playback.active);
        assert_eq!(playback.title, "Made Up Song");
        assert_eq!(playback.artist, "Pretend Album");
    }

    #[test]
    fn paused_position_stays_put() {
        let state = player("paused", Some(200.0));
        let playback = playback(Some(&state), UPDATED + 100.0);
        assert_eq!(playback.position, Some(0.15));
        assert!(!playback.playing);
        assert!(playback.active);
    }

    #[test]
    fn no_duration_means_no_position() {
        assert_eq!(
            playback(Some(&player("playing", None)), UPDATED).position,
            None
        );
        assert_eq!(
            playback(Some(&player("playing", Some(0.0))), UPDATED).position,
            None
        );
    }

    #[test]
    fn position_past_the_end_is_clamped() {
        let state = player("playing", Some(200.0));
        assert_eq!(playback(Some(&state), UPDATED + 500.0).position, Some(1.0));
    }

    #[test]
    fn artist_wins_over_album_and_idle_is_inactive() {
        let mut state = player("idle", None);
        state
            .attributes
            .insert("media_artist".into(), json!("Some Band"));
        let playback = playback(Some(&state), UPDATED);
        assert_eq!(playback.artist, "Some Band");
        assert!(!playback.active);
        assert!(!playback.playing);
    }

    #[test]
    fn missing_player_is_empty() {
        let playback = playback(None, UPDATED);
        assert_eq!(playback.title, "");
        assert_eq!(playback.artist, "");
        assert!(!playback.active);
        assert_eq!(playback.position, None);
    }
}
