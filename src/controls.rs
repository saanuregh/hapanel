//! The services the panel's controls may call (detail sheets, media and to-do cards): only these,
//! and only on an entity in the layout, so the panel can't be made to act on anything the
//! dashboard doesn't show.

/// The services each domain's controls use.
fn services(domain: &str) -> &'static [&'static str] {
    match domain {
        "light" => &["turn_on", "turn_off", "toggle"],
        "fan" => &[
            "turn_on",
            "turn_off",
            "toggle",
            "set_percentage",
            "set_preset_mode",
        ],
        "switch" | "input_boolean" | "remote" | "automation" => &["turn_on", "turn_off", "toggle"],
        "media_player" => &[
            "media_play_pause",
            "media_next_track",
            "media_previous_track",
        ],
        // Only ticking an item off; see `data_allowed`.
        "todo" => &["update_item"],
        _ => &[],
    }
}

pub fn allowed(entity_id: &str, service: &str) -> bool {
    entity_id
        .split_once('.')
        .is_some_and(|(domain, _)| services(domain).contains(&service))
}

/// HA merges these from the service data into the target, which would reach past the entity.
fn targets_nothing_else(data: &serde_json::Value) -> bool {
    const TARGETS: [&str; 5] = ["entity_id", "device_id", "area_id", "floor_id", "label_id"];
    data.as_object()
        .is_some_and(|data| TARGETS.iter().all(|key| !data.contains_key(*key)))
}

/// Whether a call's data is one the panel sends: a to-do item may only be marked completed, so
/// `update_item` can't rename, reopen or re-date it; other services only must not retarget.
pub fn data_allowed(entity_id: &str, service: &str, data: &serde_json::Value) -> bool {
    if crate::entities::domain(entity_id) == "todo" && service == "update_item" {
        return data.as_object().is_some_and(|data| {
            data.len() == 2
                && data.get("item").is_some_and(serde_json::Value::is_string)
                && data.get("status").and_then(serde_json::Value::as_str) == Some("completed")
        });
    }
    targets_nothing_else(data)
}

/// Whether the sheet shows an on/off switch for this entity.
pub fn can_toggle(entity_id: &str) -> bool {
    allowed(entity_id, "toggle")
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn only_listed_services_on_known_domains() {
        assert!(allowed("light.desk", "turn_on"));
        assert!(allowed("fan.purifier", "set_preset_mode"));
        assert!(allowed("remote.tv", "toggle"));
        assert!(!allowed("light.desk", "set_preset_mode"));
        assert!(!allowed("lock.door", "unlock"));
        assert!(!allowed("script.x", "turn_on"));
        assert!(!allowed("nodot", "toggle"));
        assert!(can_toggle("switch.fan") && !can_toggle("sensor.t"));
        assert!(targets_nothing_else(
            &serde_json::json!({"brightness_pct": 4})
        ));
        assert!(!targets_nothing_else(
            &serde_json::json!({"area_id": "kitchen"})
        ));
        assert!(!targets_nothing_else(&serde_json::json!("x")));
    }

    #[test]
    fn media_controls_and_ticking_off_todos_only() {
        use serde_json::json;
        for service in [
            "media_play_pause",
            "media_next_track",
            "media_previous_track",
        ] {
            assert!(allowed("media_player.spotify", service));
            assert!(data_allowed("media_player.spotify", service, &json!({})));
        }
        assert!(!allowed("media_player.spotify", "volume_set"));
        assert!(!allowed("media_player.spotify", "toggle"));
        assert!(!can_toggle("media_player.spotify") && !can_toggle("todo.list"));

        let done = json!({"item": "uid-1", "status": "completed"});
        assert!(allowed("todo.list", "update_item"));
        assert!(data_allowed("todo.list", "update_item", &done));
        assert!(!allowed("todo.list", "remove_item"));
        assert!(!allowed("todo.list", "add_item"));
        for refused in [
            json!({"item": "uid-1", "status": "needs_action"}),
            json!({"item": "uid-1", "status": "completed", "rename": "x"}),
            json!({"status": "completed"}),
            json!({"item": 4, "status": "completed"}),
            json!({"item": "uid-1", "status": "completed", "entity_id": "todo.other"}),
        ] {
            assert!(
                !data_allowed("todo.list", "update_item", &refused),
                "{refused}"
            );
        }
        assert!(!data_allowed(
            "light.desk",
            "turn_on",
            &json!({"area_id": "kitchen"})
        ));
        assert!(data_allowed(
            "light.desk",
            "turn_on",
            &json!({"brightness_pct": 4})
        ));
    }
}
