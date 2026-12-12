//! Home Assistant WebSocket messages the client sends.

use serde_json::{Value, json};

pub(crate) fn auth(token: &str) -> Value {
    json!({"type": "auth", "access_token": token})
}

pub(crate) fn lovelace_config(id: u64, url_path: Option<&str>) -> Value {
    let mut message = json!({"id": id, "type": "lovelace/config"});
    if let Some(url_path) = url_path {
        message["url_path"] = url_path.into();
    }
    message
}

pub(crate) fn subscribe_lovelace_updated(id: u64) -> Value {
    json!({"id": id, "type": "subscribe_events", "event_type": "lovelace_updated"})
}

pub(crate) fn subscribe_entities(id: u64, entity_ids: &[String]) -> Value {
    json!({"id": id, "type": "subscribe_entities", "entity_ids": entity_ids})
}

pub(crate) fn unsubscribe_events(id: u64, subscription: u64) -> Value {
    json!({"id": id, "type": "unsubscribe_events", "subscription": subscription})
}

pub(crate) fn call_service(
    id: u64,
    domain: &str,
    service: &str,
    target: &Value,
    service_data: Option<&Value>,
) -> Value {
    let mut message = json!({
        "id": id, "type": "call_service", "domain": domain, "service": service, "target": target
    });
    if let Some(data) = service_data {
        message["service_data"] = data.clone();
    }
    message
}

pub(crate) fn ping(id: u64) -> Value {
    json!({"id": id, "type": "ping"})
}

pub(crate) fn history(id: u64, entity_ids: &[String], start_time: &str) -> Value {
    json!({
        "id": id, "type": "history/history_during_period", "start_time": start_time,
        "entity_ids": entity_ids, "minimal_response": true, "no_attributes": true,
        "significant_changes_only": false
    })
}

pub(crate) fn subscribe_forecast(id: u64, entity_id: &str, forecast_type: &str) -> Value {
    json!({
        "id": id, "type": "weather/subscribe_forecast", "entity_id": entity_id,
        "forecast_type": forecast_type
    })
}

pub(crate) fn subscribe_todo_items(id: u64, entity_id: &str) -> Value {
    json!({"id": id, "type": "todo/item/subscribe", "entity_id": entity_id})
}

/// `start` and `end` are RFC 3339 times.
pub(crate) fn subscribe_calendar_events(id: u64, entity_id: &str, start: &str, end: &str) -> Value {
    json!({
        "id": id, "type": "calendar/event/subscribe", "entity_id": entity_id, "start": start,
        "end": end
    })
}
