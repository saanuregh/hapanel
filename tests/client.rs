//! Behaviour tests for `client::run` against a scripted fake Home Assistant server.

mod common;

use std::time::Duration;

use common::*;
use hapanel::client::{Command, ConnectionState, Timing, Update, run};
use hapanel::dashboard::{LayoutError, parse_layout};
use serde_json::{Value, json};
use tokio::sync::mpsc;
use tokio::time::timeout;

#[tokio::test]
async fn auth_ok_loads_layout_then_first_states_then_diffs() {
    with_client(Some("panel"), quick(), |mut h| async move {
        let mut peer = h.fake.accept().await;
        peer.handshake(
            config_a(),
            json!(["light.desk", "script.movie", "sensor.temp"]),
        )
        .await;
        h.updates.expect_start(&config_a()).await;

        peer.event(
            3,
            json!({"a": {
                "light.desk": {"s": "on", "a": {"friendly_name": "Desk"}, "c": "x", "lc": 1.0},
                "sensor.temp": {"s": "21", "a": {}, "c": "y", "lu": 2.0}
            }}),
        )
        .await;
        let mut desk = state("on", json!({"friendly_name": "Desk"}));
        desk.as_mut().unwrap().last_changed = 1.0;
        h.updates
            .expect(states(&[
                ("light.desk", desk),
                ("sensor.temp", state("21", json!({}))),
            ]))
            .await;

        peer.event(
            3,
            json!({
                "c": {"light.desk": {"+": {"s": "off", "a": {"brightness": 0}}}},
                "r": ["sensor.temp"]
            }),
        )
        .await;
        h.updates
            .expect(states(&[
                ("light.desk", {
                    let mut desk = state("off", json!({"friendly_name": "Desk", "brightness": 0}));
                    desk.as_mut().unwrap().last_changed = 1.0;
                    desk
                }),
                ("sensor.temp", None),
            ]))
            .await;
    })
    .await;
}

#[tokio::test]
async fn auth_invalid_reports_auth_failed_and_returns() {
    let fake = Fake::new().await;
    let (update_tx, mut update_rx) = mpsc::unbounded_channel();
    let (_command_tx, command_rx) = mpsc::channel(16);
    let client = run(
        fake.url.clone(),
        TOKEN.into(),
        Some("panel".into()),
        quick(),
        command_rx,
        move |update| {
            let _ = update_tx.send(update);
        },
    );
    let script = async {
        let mut peer = fake.accept().await;
        peer.send(json!({"type": "auth_required"})).await;
        peer.expect(json!({"type": "auth", "access_token": TOKEN}))
            .await;
        peer.send(json!({"type": "auth_invalid", "message": "Invalid access token"}))
            .await;
        peer
    };
    let (_peer, ()) = timeout(WAIT, async { tokio::join!(script, client) })
        .await
        .expect("run did not return after auth_invalid");

    let mut seen = Vec::new();
    while let Ok(update) = update_rx.try_recv() {
        seen.push(update);
    }
    assert_eq!(
        seen,
        vec![
            connection(ConnectionState::Connecting),
            connection(ConnectionState::AuthFailed)
        ]
    );
}

#[tokio::test]
async fn closing_the_command_channel_ends_run() {
    let fake = Fake::new().await;
    let (command_tx, command_rx) = mpsc::channel(16);
    let client = run(
        fake.url.clone(),
        TOKEN.into(),
        Some("panel".into()),
        quick(),
        command_rx,
        |_| {},
    );
    let script = async {
        let mut peer = fake.accept().await;
        peer.authenticate().await;
        peer.recv().await;
        drop(command_tx);
        peer
    };
    timeout(WAIT, async { tokio::join!(script, client) })
        .await
        .expect("run did not return after the command channel closed");
}

#[tokio::test]
async fn taps_send_call_service_for_toggle_and_call_tiles() {
    with_client(Some("panel"), quick(), |mut h| async move {
        // Not connected yet: dropped. Generation 0 also keeps it stale if it is read late.
        h.commands.send(tap(0, 0, 0, 0)).await.unwrap();
        let mut peer = h.fake.accept().await;
        peer.handshake(
            config_a(),
            json!(["light.desk", "script.movie", "sensor.temp"]),
        )
        .await;
        h.updates.expect_start(&config_a()).await;

        h.commands.send(tap(1, 0, 0, 0)).await.unwrap();
        peer.expect(json!({
            "id": 4, "type": "call_service", "domain": "homeassistant", "service": "toggle",
            "target": {"entity_id": "light.desk"}
        }))
        .await;
        peer.send(json!({"id": 4, "type": "result", "success": false,
                         "error": {"code": "unauthorized", "message": "no"}}))
            .await;

        h.commands.send(tap(1, 0, 0, 1)).await.unwrap();
        peer.expect(json!({
            "id": 5, "type": "call_service", "domain": "scene", "service": "turn_on",
            "target": {"entity_id": "scene.movie"}, "service_data": {"transition": 2}
        }))
        .await;

        // TapAction::None and out-of-range indexes send nothing.
        for command in [tap(1, 0, 0, 2), tap(1, 0, 0, 9), tap(1, 0, 4, 0)] {
            h.commands.send(command).await.unwrap();
        }
        h.commands.send(tap(1, 0, 0, 0)).await.unwrap();
        peer.expect(json!({
            "id": 6, "type": "call_service", "domain": "homeassistant", "service": "toggle",
            "target": {"entity_id": "light.desk"}
        }))
        .await;
    })
    .await;
}

#[tokio::test]
async fn a_tap_on_a_later_page_acts_on_that_page() {
    let config = json!({"views": [
        {"cards": [{"type": "tile", "entity": "light.desk"}]},
        {"cards": [{"type": "tile", "entity": "switch.fan"}]}
    ]});
    with_client(Some("panel"), quick(), |mut h| async move {
        let mut peer = h.fake.accept().await;
        peer.handshake(config.clone(), json!(["light.desk", "switch.fan"]))
            .await;
        h.updates.expect_start(&config).await;

        h.commands.send(tap(1, 1, 0, 0)).await.unwrap();
        peer.expect(json!({
            "id": 4, "type": "call_service", "domain": "homeassistant", "service": "toggle",
            "target": {"entity_id": "switch.fan"}
        }))
        .await;

        // A page past the last one sends nothing.
        h.commands.send(tap(1, 2, 0, 0)).await.unwrap();
        h.commands.send(tap(1, 0, 0, 0)).await.unwrap();
        peer.expect(json!({
            "id": 5, "type": "call_service", "domain": "homeassistant", "service": "toggle",
            "target": {"entity_id": "light.desk"}
        }))
        .await;
    })
    .await;
}

#[tokio::test]
async fn lovelace_updated_for_our_dashboard_reloads_and_resubscribes() {
    with_client(Some("panel"), quick(), |mut h| async move {
        let mut peer = h.fake.accept().await;
        peer.handshake(
            config_a(),
            json!(["light.desk", "script.movie", "sensor.temp"]),
        )
        .await;
        h.updates.expect_start(&config_a()).await;
        peer.event(
            3,
            json!({"a": {
                "light.desk": {"s": "on", "a": {}},
                "script.movie": {"s": "off", "a": {}},
                "sensor.temp": {"s": "21", "a": {}}
            }}),
        )
        .await;
        h.updates
            .expect(states(&[
                ("light.desk", state("on", json!({}))),
                ("script.movie", state("off", json!({}))),
                ("sensor.temp", state("21", json!({}))),
            ]))
            .await;

        peer.event(
            2,
            json!({"event_type": "lovelace_updated", "data": {"url_path": "other"}}),
        )
        .await;
        peer.event(
            2,
            json!({"event_type": "lovelace_updated", "data": {"url_path": "panel"}}),
        )
        .await;
        peer.expect(json!({"id": 4, "type": "lovelace/config", "url_path": "panel"}))
            .await;
        peer.result(4, config_b()).await;
        h.updates
            .expect(Update::Layout(parse_layout(&config_b())))
            .await;
        peer.expect(json!({"id": 5, "type": "unsubscribe_events", "subscription": 3}))
            .await;
        peer.expect(json!({
            "id": 6, "type": "subscribe_entities", "entity_ids": ["light.desk", "switch.fan"]
        }))
        .await;

        // Late event for the old subscription: ignored.
        peer.event(3, json!({"c": {"light.desk": {"+": {"s": "off"}}}}))
            .await;
        peer.result(5, Value::Null).await;
        peer.result(6, Value::Null).await;
        peer.event(
            6,
            json!({"a": {
                "light.desk": {"s": "on", "a": {}},
                "switch.fan": {"s": "off", "a": {}}
            }}),
        )
        .await;
        h.updates
            .expect(states(&[
                ("light.desk", state("on", json!({}))),
                ("script.movie", None),
                ("sensor.temp", None),
                ("switch.fan", state("off", json!({}))),
            ]))
            .await;

        // A tap aimed at the old layout (generation 1) is dropped; its tile 1 would now be
        // light.desk. The new layout drives taps: tile 0 is now switch.fan.
        h.commands.send(tap(1, 0, 0, 1)).await.unwrap();
        h.commands.send(tap(2, 0, 0, 0)).await.unwrap();
        peer.expect(json!({
            "id": 7, "type": "call_service", "domain": "homeassistant", "service": "toggle",
            "target": {"entity_id": "switch.fan"}
        }))
        .await;
    })
    .await;
}

#[tokio::test]
async fn default_dashboard_omits_url_path_and_reports_config_errors() {
    with_client(None, quick(), |mut h| async move {
        let mut peer = h.fake.accept().await;
        peer.authenticate().await;
        peer.expect(json!({"id": 1, "type": "lovelace/config"}))
            .await;
        peer.expect(json!({"id": 2, "type": "subscribe_events", "event_type": "lovelace_updated"}))
            .await;
        peer.result(1, config_b()).await;
        peer.expect(json!({
            "id": 3, "type": "subscribe_entities", "entity_ids": ["light.desk", "switch.fan"]
        }))
        .await;
        h.updates.expect_start(&config_b()).await;

        // Another dashboard: ignored. A missing url_path is the default dashboard.
        peer.event(
            2,
            json!({"event_type": "lovelace_updated", "data": {"url_path": "panel"}}),
        )
        .await;
        peer.event(2, json!({"event_type": "lovelace_updated", "data": {}}))
            .await;
        peer.expect(json!({"id": 4, "type": "lovelace/config"}))
            .await;
        peer.send(json!({"id": 4, "type": "result", "success": false,
                         "error": {"code": "config_not_found", "message": "No config found."}}))
            .await;
        h.updates
            .expect(Update::Layout(Err(LayoutError::Unavailable(
                "config_not_found (No config found.)".into(),
            ))))
            .await;
        peer.expect(json!({"id": 5, "type": "unsubscribe_events", "subscription": 3}))
            .await;

        // No subscription for a failed layout: the next message is the next reload.
        peer.event(
            2,
            json!({"event_type": "lovelace_updated", "data": {"url_path": null}}),
        )
        .await;
        peer.expect(json!({"id": 6, "type": "lovelace/config"}))
            .await;
    })
    .await;
}

#[tokio::test]
async fn malformed_messages_do_not_break_the_connection() {
    with_client(Some("panel"), quick(), |mut h| async move {
        let mut peer = h.fake.accept().await;
        peer.handshake(config_b(), json!(["light.desk", "switch.fan"]))
            .await;
        h.updates.expect_start(&config_b()).await;

        peer.send_raw("{not json").await;
        peer.send(json!([1, "two", null, {"type": "result"}, {"type": "event", "id": "x"}]))
            .await;
        peer.event(3, json!("not an object")).await;
        peer.send(json!({"type": "lovelace/config"})).await;
        peer.event(
            3,
            json!({"a": {"switch.fan": {"s": "on", "a": {}}, "light.desk": "bad"}}),
        )
        .await;
        h.updates
            .expect(states(&[("switch.fan", state("on", json!({})))]))
            .await;
    })
    .await;
}

#[tokio::test]
async fn server_drop_retries_reconnects_and_replaces_states() {
    with_client(Some("panel"), quick(), |mut h| async move {
        let ids = json!(["light.desk", "script.movie", "sensor.temp"]);
        let mut peer = h.fake.accept().await;
        peer.handshake(config_a(), ids.clone()).await;
        h.updates.expect_start(&config_a()).await;
        peer.event(
            3,
            json!({"a": {
                "light.desk": {"s": "on", "a": {}},
                "sensor.temp": {"s": "21", "a": {}}
            }}),
        )
        .await;
        h.updates
            .expect(states(&[
                ("light.desk", state("on", json!({}))),
                ("sensor.temp", state("21", json!({}))),
            ]))
            .await;

        drop(peer);
        h.updates
            .expect(connection(ConnectionState::Retrying { seconds: 1 }))
            .await;

        let mut peer = h.fake.accept().await;
        peer.handshake(config_a(), ids).await;
        h.updates.expect_start(&config_a()).await;
        peer.event(3, json!({"a": {"light.desk": {"s": "off", "a": {}}}}))
            .await;
        h.updates
            .expect(states(&[
                ("light.desk", state("off", json!({}))),
                ("sensor.temp", None),
            ]))
            .await;

        // The generation counts layouts across reconnects: the reload made it 2.
        h.commands.send(tap(1, 0, 0, 1)).await.unwrap();
        h.commands.send(tap(2, 0, 0, 0)).await.unwrap();
        peer.expect(json!({
            "id": 4, "type": "call_service", "domain": "homeassistant", "service": "toggle",
            "target": {"entity_id": "light.desk"}
        }))
        .await;
    })
    .await;
}

#[tokio::test]
async fn missing_pong_retries() {
    let timing = Timing {
        ping_every: Duration::from_millis(50),
        pong_timeout: Duration::from_millis(50),
        backoff_start: Duration::from_millis(10),
        backoff_max: Duration::from_millis(40),
        history_every: Duration::from_secs(600),
    };
    with_client(Some("panel"), timing, |mut h| async move {
        let mut peer = h.fake.accept().await;
        peer.authenticate().await;
        // Config and subscription requests stay unanswered, so pings are the only traffic.
        peer.expect(json!({"id": 1, "type": "lovelace/config", "url_path": "panel"}))
            .await;
        peer.expect(json!({"id": 2, "type": "subscribe_events", "event_type": "lovelace_updated"}))
            .await;
        h.updates
            .expect(connection(ConnectionState::Connecting))
            .await;
        h.updates
            .expect(connection(ConnectionState::Connected))
            .await;

        peer.expect(json!({"id": 3, "type": "ping"})).await;
        peer.send(json!({"id": 3, "type": "pong"})).await;
        peer.expect(json!({"id": 4, "type": "ping"})).await;
        h.updates
            .expect(connection(ConnectionState::Retrying { seconds: 1 }))
            .await;
        h.updates
            .expect(connection(ConnectionState::Connecting))
            .await;
        let _again = h.fake.accept().await;
    })
    .await;
}

#[tokio::test]
async fn failed_art_fetch_retries_on_next_state_update() {
    let config = json!({"views": [{"cards": [
        {"type": "media-control", "entity": "media_player.den"}
    ]}]});
    with_client(Some("panel"), quick(), |mut h| async move {
        let mut peer = h.fake.accept().await;
        peer.handshake(config.clone(), json!(["media_player.den"]))
            .await;
        h.updates.expect_start(&config).await;

        let path = "/api/media_player_proxy/media_player.den?token=t1";
        peer.event(
            3,
            json!({"a": {"media_player.den": {"s": "playing", "a": {"entity_picture": path}}}}),
        )
        .await;
        let _states = h.updates.next().await;

        let http = h.fake.accept_http().await;
        assert_eq!(http.request_line(), format!("GET {path} HTTP/1.0"));
        http.respond(
            "HTTP/1.1 500 Internal Server Error\r\nContent-Length: 0",
            b"",
        )
        .await;
        // Let the client observe the failed fetch before the next state arrives.
        tokio::time::sleep(Duration::from_millis(50)).await;

        peer.event(
            3,
            json!({"c": {"media_player.den": {"+": {"s": "paused"}}}}),
        )
        .await;
        let _states = h.updates.next().await;

        let http = h.fake.accept_http().await;
        assert_eq!(http.request_line(), format!("GET {path} HTTP/1.0"));
        http.respond("HTTP/1.1 200 OK\r\nContent-Length: 5", b"cover")
            .await;
        h.updates
            .expect(Update::Art {
                entity_id: "media_player.den".into(),
                url: path.into(),
                bytes: b"cover".to_vec(),
            })
            .await;
    })
    .await;
}

#[tokio::test]
async fn stalled_send_times_out_and_retries() {
    let timing = Timing {
        ping_every: Duration::from_secs(60),
        pong_timeout: Duration::from_millis(50),
        backoff_start: Duration::from_millis(10),
        backoff_max: Duration::from_millis(40),
        history_every: Duration::from_secs(600),
    };
    let config = json!({"views": [{"cards": [
        {"type": "calendar", "entities": ["calendar.work"]}
    ]}]});
    with_client(Some("panel"), timing, |mut h| async move {
        let mut peer = h.fake.accept().await;
        peer.handshake(config.clone(), json!(["calendar.work"]))
            .await;
        h.updates.expect_start(&config).await;

        // Keep `peer` alive without reading so its TCP buffer fills and `socket.send` stalls.
        let payload = "x".repeat(2 * 1024 * 1024);
        let fill = async {
            for _ in 0..16 {
                let _ = h
                    .commands
                    .send(Command::CalendarWindow {
                        start: payload.clone(),
                        end: String::new(),
                    })
                    .await;
            }
            std::future::pending::<()>().await;
        };
        tokio::select! {
            () = fill => unreachable!(),
            () = h.updates.expect(connection(ConnectionState::Retrying { seconds: 1 })) => {}
        }
        h.updates
            .expect(connection(ConnectionState::Connecting))
            .await;
        let _again = h.fake.accept().await;
        drop(peer);
    })
    .await;
}

// Forecasts, trends and sheet controls; a subfolder, so Cargo does not build it as its own test.
#[path = "client/forecasts.rs"]
mod forecasts;

// To-do lists, calendars and album art.
#[path = "client/lists.rs"]
mod lists;
