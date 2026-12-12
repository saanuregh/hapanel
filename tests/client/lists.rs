//! To-do and calendar subscriptions, album-art fetches, and the calls their cards make.

use super::*;
use hapanel::client::Command;

/// A media card, a calendar card, a to-do card, and a calendar shown only as a tile.
fn lists_config() -> Value {
    json!({"views": [{"cards": [
        {"type": "media-control", "entity": "media_player.den"},
        {"type": "calendar", "entities": ["calendar.work", "calendar.family"]},
        {"type": "todo-list", "entity": "todo.chores"},
        {"type": "tile", "entity": "calendar.other"}
    ]}]})
}

fn lists_entities() -> Value {
    json!([
        "calendar.family",
        "calendar.other",
        "calendar.work",
        "media_player.den",
        "todo.chores"
    ])
}

/// A media card and a person tile whose picture is not album art.
fn media_config() -> Value {
    json!({"views": [{"cards": [
        {"type": "media-control", "entity": "media_player.den"},
        {"type": "tile", "entity": "person.ana"}
    ]}]})
}

fn window(start: &str, end: &str) -> Command {
    Command::CalendarWindow {
        start: start.into(),
        end: end.into(),
    }
}

fn calendar_subscribe(id: u64, entity_id: &str, start: &str, end: &str) -> Value {
    json!({"id": id, "type": "calendar/event/subscribe", "entity_id": entity_id,
           "start": start, "end": end})
}

const NOV: (&str, &str) = ("2026-11-01T00:00:00+05:30", "2027-01-24T00:00:00+05:30");
const DEC: (&str, &str) = ("2026-11-29T00:00:00+05:30", "2027-01-24T00:00:00+05:30");

/// The handshake for `lists_config`, then the to-do subscription (id 4) and its result.
async fn start_lists(h: &mut Harness) -> Peer {
    let mut peer = h.fake.accept().await;
    peer.handshake(lists_config(), lists_entities()).await;
    h.updates.expect_start(&lists_config()).await;
    peer.expect(json!({"id": 4, "type": "todo/item/subscribe", "entity_id": "todo.chores"}))
        .await;
    peer.result(4, Value::Null).await;
    peer
}

fn picture(path: &str) -> Value {
    json!({"c": {"media_player.den": {"+": {"a": {"entity_picture": path}}}}})
}

#[tokio::test]
async fn todo_lists_subscribe_with_the_layout_and_report_items() {
    with_client(Some("panel"), quick(), |mut h| async move {
        let mut peer = start_lists(&mut h).await;
        let items = json!({"items": [
            {"uid": "1", "summary": "Water the plants", "status": "needs_action",
             "due": "2026-11-27"}
        ]});
        peer.event(4, items.clone()).await;
        h.updates
            .expect(Update::TodoItems {
                entity_id: "todo.chores".into(),
                items: items.clone(),
            })
            .await;
        // HA pushes the whole list again after a change.
        let ticked = json!({"items": [
            {"uid": "1", "summary": "Water the plants", "status": "completed"}
        ]});
        peer.event(4, ticked.clone()).await;
        h.updates
            .expect(Update::TodoItems {
                entity_id: "todo.chores".into(),
                items: ticked,
            })
            .await;
    })
    .await;
}

#[tokio::test]
async fn calendar_window_replaces_subscriptions_for_layout_calendars() {
    with_client(Some("panel"), quick(), |mut h| async move {
        let mut peer = start_lists(&mut h).await;
        h.commands.send(window(NOV.0, NOV.1)).await.unwrap();
        // calendar.other is in the layout, but only as a tile.
        peer.expect(calendar_subscribe(5, "calendar.family", NOV.0, NOV.1))
            .await;
        peer.expect(calendar_subscribe(6, "calendar.work", NOV.0, NOV.1))
            .await;
        peer.result(5, Value::Null).await;
        peer.result(6, Value::Null).await;
        let events = json!({"events": [
            {"summary": "Dentist", "start": "2026-11-27", "end": "2026-11-28",
             "uid": "a", "all_day": true}
        ]});
        peer.event(5, events.clone()).await;
        h.updates
            .expect(Update::CalendarEvents {
                entity_id: "calendar.family".into(),
                events,
            })
            .await;

        h.commands.send(window(DEC.0, DEC.1)).await.unwrap();
        peer.expect(json!({"id": 7, "type": "unsubscribe_events", "subscription": 5}))
            .await;
        peer.expect(json!({"id": 8, "type": "unsubscribe_events", "subscription": 6}))
            .await;
        peer.expect(calendar_subscribe(9, "calendar.family", DEC.0, DEC.1))
            .await;
        peer.expect(calendar_subscribe(10, "calendar.work", DEC.0, DEC.1))
            .await;
        // The first window's events are stale; only the new subscription's reach the view.
        peer.event(5, json!({"events": []})).await;
        let work = json!({"events": [
            {"summary": "Review", "start": "2026-12-02T10:00:00+05:30",
             "end": "2026-12-02T11:00:00+05:30", "uid": "b", "all_day": false}
        ]});
        peer.event(10, work.clone()).await;
        h.updates
            .expect(Update::CalendarEvents {
                entity_id: "calendar.work".into(),
                events: work,
            })
            .await;
    })
    .await;
}

#[tokio::test]
async fn calendar_window_without_calendars_subscribes_nothing() {
    with_client(Some("panel"), quick(), |mut h| async move {
        let mut peer = h.fake.accept().await;
        peer.handshake(
            config_a(),
            json!(["light.desk", "script.movie", "sensor.temp"]),
        )
        .await;
        h.updates.expect_start(&config_a()).await;
        h.commands.send(window(NOV.0, NOV.1)).await.unwrap();
        h.commands
            .send(Command::Call {
                entity_id: "light.desk".into(),
                service: "turn_off".into(),
                data: json!({}),
            })
            .await
            .unwrap();
        peer.expect(json!({"id": 4, "type": "call_service", "domain": "light",
                           "service": "turn_off", "target": {"entity_id": "light.desk"},
                           "service_data": {}}))
            .await;
    })
    .await;
}

#[tokio::test]
async fn a_new_layout_drops_todo_and_calendar_subscriptions() {
    with_client(Some("panel"), quick(), |mut h| async move {
        let mut peer = start_lists(&mut h).await;
        h.commands.send(window(NOV.0, NOV.1)).await.unwrap();
        peer.expect(calendar_subscribe(5, "calendar.family", NOV.0, NOV.1))
            .await;
        peer.expect(calendar_subscribe(6, "calendar.work", NOV.0, NOV.1))
            .await;

        peer.event(
            2,
            json!({"event_type": "lovelace_updated", "data": {"url_path": "panel"}}),
        )
        .await;
        peer.expect(json!({"id": 7, "type": "lovelace/config", "url_path": "panel"}))
            .await;
        peer.result(7, config_b()).await;
        h.updates
            .expect(Update::Layout(parse_layout(&config_b())))
            .await;
        for (id, subscription) in [(8, 3), (9, 4), (10, 5), (11, 6)] {
            peer.expect(json!({"id": id, "type": "unsubscribe_events",
                               "subscription": subscription}))
                .await;
        }
        peer.expect(json!({
            "id": 12, "type": "subscribe_entities", "entity_ids": ["light.desk", "switch.fan"]
        }))
        .await;
        peer.result(12, Value::Null).await;

        // Late events from the old subscriptions are dropped; the new layout's states arrive.
        peer.event(4, json!({"items": []})).await;
        peer.event(5, json!({"events": []})).await;
        peer.event(12, json!({"a": {"switch.fan": {"s": "on", "a": {}}}}))
            .await;
        h.updates
            .expect(states(&[("switch.fan", state("on", json!({})))]))
            .await;
    })
    .await;
}

#[tokio::test]
async fn media_picture_change_fetches_art_once() {
    with_client(Some("panel"), quick(), |mut h| async move {
        let mut peer = h.fake.accept().await;
        peer.handshake(media_config(), json!(["media_player.den", "person.ana"]))
            .await;
        h.updates.expect_start(&media_config()).await;
        let first = "/api/media_player_proxy/media_player.den?token=t1&cache=c1";
        peer.event(
            3,
            json!({"a": {
                "media_player.den": {"s": "playing", "a": {"entity_picture": first}},
                "person.ana": {"s": "home", "a": {"entity_picture": "/api/image/ana.jpg"}}
            }}),
        )
        .await;
        let _states = h.updates.next().await;
        let http = h.fake.accept_http().await;
        assert_eq!(http.request_line(), format!("GET {first} HTTP/1.0"));
        let host = h
            .fake
            .url
            .trim_start_matches("ws://")
            .split('/')
            .next()
            .unwrap();
        assert!(
            http.request.contains(&format!("\r\nHost: {host}\r\n")),
            "{}",
            http.request
        );
        assert!(http.request.contains("\r\nConnection: close\r\n"));
        http.respond("HTTP/1.1 200 OK\r\nContent-Length: 9", b"cover one")
            .await;
        h.updates
            .expect(Update::Art {
                entity_id: "media_player.den".into(),
                url: first.into(),
                bytes: b"cover one".to_vec(),
            })
            .await;

        // Paused, then the same picture sent again: nothing new to fetch.
        peer.event(
            3,
            json!({"c": {"media_player.den": {"+": {"s": "paused"}}}}),
        )
        .await;
        let _states = h.updates.next().await;
        peer.event(
            3,
            json!({"c": {"media_player.den": {"+": {"s": "playing",
                                                    "a": {"entity_picture": first}}}}}),
        )
        .await;
        let _states = h.updates.next().await;

        let second = "/api/media_player_proxy/media_player.den?token=t1&cache=c2";
        peer.event(3, picture(second)).await;
        let _states = h.updates.next().await;
        let http = h.fake.accept_http().await;
        assert_eq!(http.request_line(), format!("GET {second} HTTP/1.0"));
        http.respond(
            "HTTP/1.1 200 OK\r\nContent-Type: image/jpeg\r\ncontent-length: 9",
            b"cover two",
        )
        .await;
        h.updates
            .expect(Update::Art {
                entity_id: "media_player.den".into(),
                url: second.into(),
                bytes: b"cover two".to_vec(),
            })
            .await;
    })
    .await;
}

#[tokio::test]
async fn art_fetch_failures_are_logged_not_fatal() {
    with_client(Some("panel"), quick(), |mut h| async move {
        let mut peer = h.fake.accept().await;
        peer.handshake(media_config(), json!(["media_player.den", "person.ana"]))
            .await;
        h.updates.expect_start(&media_config()).await;
        peer.event(
            3,
            json!({"a": {"media_player.den": {"s": "playing", "a": {}}}}),
        )
        .await;
        let _states = h.updates.next().await;

        let too_big = vec![b'x'; 2 * 1024 * 1024 + 1];
        let replies: [(&str, String, &[u8]); 3] = [
            (
                "/art/missing",
                "HTTP/1.1 404 Not Found\r\nContent-Length: 0".into(),
                b"",
            ),
            (
                "/art/huge",
                format!("HTTP/1.1 200 OK\r\nContent-Length: {}", too_big.len()),
                &too_big,
            ),
            (
                "/art/chunked",
                "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked".into(),
                b"5\r\nhello\r\n0\r\n\r\n",
            ),
        ];
        for (path, head, body) in replies {
            peer.event(3, picture(path)).await;
            let _states = h.updates.next().await;
            let http = h.fake.accept_http().await;
            assert_eq!(http.request_line(), format!("GET {path} HTTP/1.0"));
            http.respond(&head, body).await;
        }
        // Absolute URLs aren't HA's to serve; nothing is fetched and the socket still works.
        peer.event(3, picture("https://images.example/cover.jpg"))
            .await;
        let _states = h.updates.next().await;
        peer.event(
            3,
            json!({"c": {"media_player.den": {"+": {"s": "paused"}}}}),
        )
        .await;
        h.updates
            .expect(states(&[(
                "media_player.den",
                state(
                    "paused",
                    json!({"entity_picture": "https://images.example/cover.jpg"}),
                ),
            )]))
            .await;
        tokio::time::sleep(Duration::from_millis(100)).await;
        assert!(h.updates.0.try_recv().is_err(), "a failed fetch sent art");
    })
    .await;
}

#[tokio::test]
async fn media_and_todo_calls_pass_the_allow_list() {
    with_client(Some("panel"), quick(), |mut h| async move {
        let mut peer = start_lists(&mut h).await;
        let call = |entity_id: &str, service: &str, data: Value| Command::Call {
            entity_id: entity_id.into(),
            service: service.into(),
            data,
        };
        h.commands
            .send(call("media_player.den", "media_play_pause", json!({})))
            .await
            .unwrap();
        peer.expect(
            json!({"id": 5, "type": "call_service", "domain": "media_player",
                           "service": "media_play_pause",
                           "target": {"entity_id": "media_player.den"}, "service_data": {}}),
        )
        .await;
        // Reopening an item is refused; only ticking it off is sent.
        h.commands
            .send(call(
                "todo.chores",
                "update_item",
                json!({"item": "1", "status": "needs_action"}),
            ))
            .await
            .unwrap();
        h.commands
            .send(call(
                "todo.chores",
                "update_item",
                json!({"item": "1", "status": "completed"}),
            ))
            .await
            .unwrap();
        peer.expect(json!({"id": 6, "type": "call_service", "domain": "todo",
                           "service": "update_item", "target": {"entity_id": "todo.chores"},
                           "service_data": {"item": "1", "status": "completed"}}))
            .await;
    })
    .await;
}
