//! Forecasts and trend history after the first states, and the checks on sheet controls.

use super::*;

#[tokio::test]
async fn forecasts_and_trends_load_after_the_first_states_and_controls_are_checked() {
    use hapanel::client::Command;
    use hapanel::dashboard::ForecastKind;
    use hapanel::weather::Forecast;

    let config = json!({"views": [{"cards": [
        {"type": "weather-forecast", "entity": "weather.home"},
        {"type": "tile", "entity": "sensor.temp",
         "features": [{"type": "trend-graph", "hours_to_show": 6}]},
        {"type": "tile", "entity": "light.desk"}
    ]}]});
    with_client(Some("panel"), quick(), |mut h| async move {
        let mut peer = h.fake.accept().await;
        peer.handshake(
            config.clone(),
            json!(["light.desk", "sensor.temp", "sun.sun", "weather.home"]),
        )
        .await;
        h.updates.expect_start(&config).await;
        peer.event(
            3,
            json!({"a": {
                "weather.home": {"s": "sunny", "a": {"supported_features": 1}},
                "sensor.temp": {"s": "21", "a": {}},
                "light.desk": {"s": "on", "a": {}}
            }}),
        )
        .await;
        let _states = h.updates.next().await;

        let history = peer.recv().await;
        assert_eq!(history["id"], 4);
        assert_eq!(history["type"], "history/history_during_period");
        assert_eq!(history["entity_ids"], json!(["sensor.temp"]));
        assert_eq!(history["minimal_response"], json!(true));
        let start = chrono::DateTime::parse_from_rfc3339(history["start_time"].as_str().unwrap())
            .unwrap()
            .timestamp();
        let hours_ago = (chrono::Utc::now().timestamp() - start) as f64 / 3600.0;
        assert!((hours_ago - 6.0).abs() < 0.1, "{hours_ago}");

        // Daily only: this weather entity has no hourly forecast.
        peer.expect(json!({"id": 5, "type": "weather/subscribe_forecast",
                           "entity_id": "weather.home", "forecast_type": "daily"}))
            .await;
        peer.result(4, json!({"sensor.temp": [{"s": "20", "lu": 1.0}]}))
            .await;
        h.updates
            .expect(Update::History(vec![(
                "sensor.temp".into(),
                vec![point(1.0, "20")],
            )]))
            .await;
        peer.event(
            5,
            json!({"type": "daily", "forecast": [
                {"datetime": "2026-11-23T18:30:00+00:00", "temperature": 27.0}
            ]}),
        )
        .await;
        h.updates
            .expect(Update::Forecast {
                entity_id: "weather.home".into(),
                kind: ForecastKind::Daily,
                entries: vec![Forecast {
                    time: 1_795_458_600,
                    temperature: Some(27.0),
                    ..Forecast::default()
                }],
            })
            .await;

        // A service outside the allowlist, or an entity outside the layout, sends nothing.
        let call = |entity_id: &str, service: &str| Command::Call {
            entity_id: entity_id.into(),
            service: service.into(),
            data: json!({"brightness_pct": 40}),
        };
        h.commands.send(call("light.desk", "lock")).await.unwrap();
        h.commands
            .send(call("light.attic", "turn_on"))
            .await
            .unwrap();
        h.commands
            .send(call("light.desk", "turn_on"))
            .await
            .unwrap();
        peer.expect(json!({"id": 6, "type": "call_service", "domain": "light",
                           "service": "turn_on", "target": {"entity_id": "light.desk"},
                           "service_data": {"brightness_pct": 40}}))
            .await;

        // A sheet's history; HA leaving the entity out still answers it, with nothing.
        h.commands
            .send(Command::History {
                entity_id: "light.attic".into(),
                hours: 24,
            })
            .await
            .unwrap();
        h.commands
            .send(Command::History {
                entity_id: "light.desk".into(),
                hours: 24,
            })
            .await
            .unwrap();
        let history = peer.recv().await;
        assert_eq!(
            (history["id"].clone(), history["entity_ids"].clone()),
            (json!(7), json!(["light.desk"]))
        );
        peer.result(7, json!({})).await;
        h.updates
            .expect(Update::History(vec![("light.desk".into(), vec![])]))
            .await;
    })
    .await;
}

#[tokio::test]
async fn a_refused_forecast_is_asked_again_when_the_weather_changes() {
    let config = json!({"views": [{"cards": [
        {"type": "weather-forecast", "entity": "weather.home", "forecast_type": "hourly"}
    ]}]});
    with_client(Some("panel"), quick(), |mut h| async move {
        let mut peer = h.fake.accept().await;
        peer.handshake(config.clone(), json!(["sun.sun", "weather.home"]))
            .await;
        h.updates.expect_start(&config).await;
        // Still loading after an HA restart: no forecast support yet, so nothing is asked.
        peer.event(
            3,
            json!({"a": {"weather.home": {"s": "unavailable", "a": {}}}}),
        )
        .await;
        let _states = h.updates.next().await;
        peer.event(
            3,
            json!({"c": {"weather.home": {"+": {"s": "fog", "a": {"supported_features": 2}}}}}),
        )
        .await;
        let _states = h.updates.next().await;
        let subscribe = json!({"type": "weather/subscribe_forecast",
                               "entity_id": "weather.home", "forecast_type": "hourly"});
        let mut first = subscribe.clone();
        first["id"] = json!(4);
        peer.expect(first).await;
        peer.send(json!({"id": 4, "type": "result", "success": false,
                         "error": {"code": "not_found", "message": "Entity not found"}}))
            .await;
        peer.event(3, json!({"c": {"weather.home": {"+": {"s": "rainy"}}}}))
            .await;
        let _states = h.updates.next().await;
        let mut again = subscribe;
        again["id"] = json!(5);
        peer.expect(again).await;
    })
    .await;
}
