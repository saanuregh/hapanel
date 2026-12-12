use super::*;

#[test]
fn panel_dashboard_cards_with_their_options() {
    let config = json!({"views": [{"type": "sections", "sections": [{"cards": [
        {"type": "heading", "heading": "Climate"},
        {"type": "weather-forecast", "entity": "weather.home", "forecast_type": "hourly",
         "show_current": false, "forecast_slots": 7, "name": "Outside"},
        {"type": "tile", "entity": "sensor.temp", "icon": "mdi:thermometer",
         "features": [{"type": "trend-graph"}]},
        {"type": "tile", "entity": "sensor.temp", "features": [{"type": "trend-graph", "hours_to_show": 48}]},
        {"type": "sensor", "entity": "sensor.pm25", "hours_to_show": 6},
        {"type": "sensor", "entity": "sensor.co2", "graph": "none"},
        {"type": "distribution", "entities": [
            "sensor.pc", {"entity": "sensor.desk", "name": "Desk"}, "bad id", {"name": "x"}
        ]},
        {"type": "distribution", "entities": []},
        {"type": "tile", "entity": "light.a", "tap_action": {"action": "more-info"}}
    ]}]}]});
    let layout = parse_layout(&config).unwrap();
    let cards = &layout.pages[0].sections[0].cards;
    assert_eq!(cards.len(), 7);
    assert_eq!(
        cards[0],
        Card::Weather(WeatherCard {
            entity_id: "weather.home".into(),
            name: Some("Outside".into()),
        })
    );
    let Card::Tile(temp) = &cards[1] else {
        panic!()
    };
    assert_eq!(temp.icon.as_deref(), Some("mdi:thermometer"));
    assert_eq!(temp.trend_hours, Some(24));
    assert_eq!(
        cards[5],
        Card::Distribution(Distribution {
            entities: vec![
                DistributionEntity {
                    entity_id: "sensor.pc".into(),
                    name: None
                },
                DistributionEntity {
                    entity_id: "sensor.desk".into(),
                    name: Some("Desk".into())
                },
            ]
        })
    );
    assert_eq!(
        layout.trends(),
        vec![("sensor.pm25".into(), 6), ("sensor.temp".into(), 48)]
    );
    assert_eq!(
        layout.forecasts(),
        // The sheet draws the week and the next day whatever the card's forecast type.
        vec![
            ("weather.home".into(), ForecastKind::Daily),
            ("weather.home".into(), ForecastKind::Hourly)
        ]
    );
    assert_eq!(
        layout.entity_ids(),
        vec![
            "light.a",
            "sensor.co2",
            "sensor.desk",
            "sensor.pc",
            "sensor.pm25",
            "sensor.temp",
            "sun.sun",
            "weather.home"
        ]
    );
    let Card::Tile(light) = &cards[6] else {
        panic!()
    };
    assert_eq!(light.action, TapAction::MoreInfo);
}

#[test]
fn clock_cards_keep_their_options() {
    let layout = parse_layout(&json!({ "views": [{ "cards": [
        { "type": "clock", "clock_size": "medium", "show_seconds": true,
          "date_format": ["weekday-long", "day-numeric"] },
        { "type": "clock", "clock_style": "analog", "time_format": "12", "no_background": true,
          "analog_options": { "ticks": "quarter", "border": true } },
    ]}]}))
    .unwrap();
    let cards = &layout.pages[0].sections[0].cards;
    assert_eq!(
        cards[0],
        Card::Clock(ClockCard {
            title: None,
            analog: false,
            size: ClockSize::Medium,
            show_seconds: true,
            twelve_hour: false,
            background: true,
            date_format: vec!["weekday-long".into(), "day-numeric".into()],
            ticks: ClockTicks::Hour,
            border: false,
        })
    );
    let Card::Clock(analog) = &cards[1] else {
        panic!("{:?}", cards[1]);
    };
    assert!(analog.analog && analog.twelve_hour && !analog.background && analog.border);
    assert_eq!(
        (analog.size, analog.ticks),
        (ClockSize::Small, ClockTicks::Quarter)
    );
    assert!(layout.entity_ids().is_empty());
}

fn places(layout: &Layout) -> Vec<(f32, bool, bool)> {
    layout.pages[0]
        .sections
        .iter()
        .flat_map(|s| &s.places)
        .map(|p| (p.columns, p.new_row, p.ends_row))
        .collect()
}

#[test]
fn sections_cards_take_ha_widths() {
    let layout = parse_layout(&json!({ "views": [{ "type": "sections", "sections": [{ "cards": [
        { "type": "clock", "clock_size": "medium", "grid_options": { "columns": "full" } },
        { "type": "tile", "entity": "light.a" },
        { "type": "tile", "entity": "light.b", "grid_options": { "columns": 4 } },
        { "type": "tile", "entity": "sensor.t", "vertical": true, "grid_options": { "columns": 4 } },
        { "type": "weather-forecast", "entity": "weather.home" },
        { "type": "distribution", "entities": ["sensor.p"], "grid_options": { "columns": 1 } },
        { "type": "clock" },
        { "type": "tile", "entity": "light.c", "features_position": "inline",
          "features": [{ "type": "light-brightness" }] },
    ]}]}]}))
    .unwrap();
    let widths: Vec<f32> = places(&layout).iter().map(|p| p.0).collect();
    // A horizontal tile cannot be narrower than half a row; a vertical one can.
    assert_eq!(widths, [12.0, 6.0, 6.0, 4.0, 12.0, 3.0, 6.0, 12.0]);
    let Card::Tile(vertical) = &layout.pages[0].sections[0].cards[3] else {
        panic!()
    };
    assert!(vertical.vertical);
    assert!(places(&layout).iter().all(|p| !p.1 && !p.2));
}

#[test]
fn stacks_split_their_width() {
    let tiles = |n: usize| -> Vec<Value> {
        (0..n)
            .map(|i| json!({ "type": "tile", "entity": format!("light.l{i}") }))
            .collect()
    };
    let layout = parse_layout(
        &json!({ "views": [{ "type": "sections", "sections": [{ "cards": [
            { "type": "horizontal-stack", "cards": tiles(3) },
            { "type": "grid", "columns": 2, "cards": tiles(4) },
            { "type": "vertical-stack", "cards": tiles(2) },
            { "type": "glance", "entities": ["light.a", "light.b", "light.c", "light.d"] },
            { "type": "entities", "entities": ["light.e", "light.f"] },
        ]}]}]}),
    )
    .unwrap();
    assert_eq!(
        places(&layout),
        [
            (4.0, true, false),
            (4.0, false, false),
            (4.0, false, true),
            (6.0, true, false),
            (6.0, false, false),
            (6.0, true, false),
            (6.0, false, true),
            (12.0, true, true),
            (12.0, true, true),
            (3.0, true, false),
            (3.0, false, false),
            (3.0, false, false),
            (3.0, false, true),
            (12.0, true, true),
            (12.0, true, true),
        ]
    );
    let Card::Tile(glanced) = &layout.pages[0].sections[0].cards[9] else {
        panic!()
    };
    assert!(glanced.vertical);
}

#[test]
fn masonry_is_one_card_a_row() {
    let layout = parse_layout(&json!({ "views": [{ "cards": [
        { "type": "tile", "entity": "light.a", "grid_options": { "columns": 4 } },
        { "type": "tile", "entity": "light.b" },
        { "type": "horizontal-stack", "cards": [
            { "type": "tile", "entity": "light.c" }, { "type": "tile", "entity": "light.d" } ] },
    ]}]}))
    .unwrap();
    assert_eq!(
        places(&layout),
        [
            (12.0, false, false),
            (12.0, false, false),
            (6.0, true, false),
            (6.0, false, true),
        ]
    );
}

#[test]
fn nested_stacks_keep_their_parents_rows() {
    let pair = |a: &str, b: &str| {
        json!({ "type": "horizontal-stack", "cards": [
            { "type": "tile", "entity": a }, { "type": "tile", "entity": b } ] })
    };
    let layout = parse_layout(&json!({ "views": [{ "type": "sections", "sections": [{ "cards": [
        { "type": "grid", "columns": 2, "cards": [pair("light.a", "light.b"), pair("light.c", "light.d")] },
    ]}]}]}))
    .unwrap();
    // One row of four, as HA draws two side-by-side pairs.
    assert_eq!(
        places(&layout),
        [
            (3.0, true, false),
            (3.0, false, false),
            (3.0, false, false),
            (3.0, false, true),
        ]
    );
}

#[test]
fn grid_cards_of_tiles_are_groups() {
    let tile = |id: &str| json!({ "type": "tile", "entity": id });
    let layout = parse_layout(&json!({ "views": [{ "type": "sections", "sections": [{ "cards": [
        tile("light.loose"),
        { "type": "grid", "columns": 1, "cards": [
            { "type": "grid", "columns": 2, "cards": [tile("switch.pc"), { "type": "sensor", "entity": "sensor.pc_w" }] },
            tile("sensor.pc_v"),
        ]},
        { "type": "vertical-stack", "cards": [tile("switch.tv"), tile("sensor.tv_w")] },
        { "type": "grid", "cards": [tile("light.a"), { "type": "weather-forecast", "entity": "weather.w" }] },
    ]}]}]}))
    .unwrap();
    let groups: Vec<Option<u32>> = layout.pages[0].sections[0]
        .places
        .iter()
        .map(|p| p.group)
        .collect();
    // Loose tiles and a grid holding a weather card are not groups.
    assert_eq!(
        groups,
        [
            None,
            Some(1),
            Some(1),
            Some(1),
            Some(2),
            Some(2),
            None,
            None
        ]
    );
}

#[test]
fn media_calendar_and_todo_cards_parse() {
    let layout = parse_layout(&json!({ "views": [{ "type": "sections", "sections": [{ "cards": [
        { "type": "media-control", "entity": "media_player.x" },
        { "type": "media-control", "entity": "not an id" },
        { "type": "calendar", "initial_view": "dayGridMonth", "show_add_event": false,
          "entities": ["calendar.b", { "entity": "calendar.a" }, "bad", { "entity": "calendar.b" }] },
        { "type": "calendar", "entities": ["bad"] },
        { "type": "todo-list", "entity": "todo.list", "hide_create": false },
        { "type": "todo-list", "entity": "todo.other", "hide_completed": false },
    ]}]}]}))
    .unwrap();
    let cards = &layout.pages[0].sections[0].cards;
    assert_eq!(
        cards,
        &[
            Card::Media(MediaCard {
                entity_id: "media_player.x".into(),
                name: None
            }),
            Card::Calendar(CalendarCard {
                entity_ids: vec![
                    "calendar.b".into(),
                    "calendar.a".into(),
                    "calendar.b".into()
                ],
            }),
            Card::Todo(TodoCard {
                entity_id: "todo.list".into(),
            }),
            Card::Todo(TodoCard {
                entity_id: "todo.other".into(),
            }),
        ]
    );
    assert_eq!(
        layout.entity_ids(),
        [
            "calendar.a",
            "calendar.b",
            "media_player.x",
            "todo.list",
            "todo.other"
        ]
    );
    assert_eq!(layout.calendars(), ["calendar.a", "calendar.b"]);
    assert_eq!(layout.todo_lists(), ["todo.list", "todo.other"]);
    assert!(places(&layout).iter().all(|p| p.0 == 12.0));
}
