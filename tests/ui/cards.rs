//! Weather, distribution and clock cards, and HA's grid rows.

use hapanel::Backdrop;
use hapanel::backdrop::{Sky, colors};
use hapanel::dashboard::ForecastKind;
use hapanel::weather::Forecast;

use super::*;

#[test]
fn weather_and_distribution_cards() {
    let (window, view, _receiver) = setup();
    layout(
        &view,
        json!({ "views": [{ "type": "sections", "sections": [{ "cards": [
            { "type": "heading", "heading": "Power", "heading_style": "title" },
            { "type": "weather-forecast", "entity": "weather.home" },
            { "type": "distribution", "entities": ["sensor.pc", "sensor.desk"] },
        ]}]}]}),
    );
    let watts = |v, name| {
        with_attributes(
            v,
            json!({"unit_of_measurement": "W", "friendly_name": name}),
        )
    };
    view.borrow_mut().apply(Update::States(vec![
        ("sensor.pc".into(), watts("300", "Power PC")),
        ("sensor.desk".into(), watts("100", "Power Desk")),
        (
            "weather.home".into(),
            with_attributes(
                "sunny",
                json!({"temperature": 21.5, "temperature_unit": "°C"}),
            ),
        ),
    ]));
    let now = chrono::Utc::now().timestamp();
    view.borrow_mut().apply(Update::Forecast {
        entity_id: "weather.home".into(),
        kind: ForecastKind::Daily,
        entries: vec![Forecast {
            time: now,
            condition: Some("rainy".into()),
            temperature: Some(24.0),
            templow: Some(15.0),
            ..Forecast::default()
        }],
    });

    let section = window
        .get_pages()
        .row_data(0)
        .unwrap()
        .sections
        .row_data(0)
        .unwrap();
    assert_eq!(section.title, "Power");
    assert_eq!(section.subtitle, "400 W");
    let cards = cards(&window, 0, 0);
    let weather = &cards[0];
    assert_eq!(weather.kind, CardKind::Weather);
    assert_eq!(weather.weather.temperature, "21.5");
    assert_eq!(weather.weather.condition, "Sunny");
    assert!(weather.weather.detail.contains("H 24°"), "today's high");
    let segments: Vec<_> = cards[1]
        .segments
        .iter()
        .map(|s| (s.name.to_string(), s.value.to_string(), s.start, s.fraction))
        .collect();
    assert_eq!(
        segments,
        [
            ("PC".into(), "300 W".into(), 0.0, 0.75),
            ("Desk".into(), "100 W".into(), 0.75, 0.25)
        ]
    );

    window.global::<hapanel::Actions>().invoke_held(0, 0, 0);
    assert_eq!(window.get_sheet().kind, SheetKind::Weather);
    assert_eq!(window.get_sheet().daily.row_count(), 1);
}

#[test]
fn a_clock_card_shows_its_date_line() {
    let (window, view, _receiver) = setup();
    layout(
        &view,
        json!({ "views": [{ "cards": [{ "type": "clock", "show_seconds": true,
            "date_format": ["weekday-long", "day-numeric", "month-short", "year-numeric"] }] }] }),
    );
    let card = cells(&window, 0, 0, 0).row_data(0).unwrap();
    assert_eq!(card.kind, CardKind::Clock);
    assert!(card.clock.seconds);
    let today = chrono::Local::now().date_naive();
    let parts: Vec<String> = ["weekday-long", "day-numeric", "month-short", "year-numeric"]
        .map(str::to_owned)
        .into();
    assert_eq!(card.clock.date, hapanel::format::date_line(&parts, today));
    assert!(card.clock.date.contains(&today.format("%Y").to_string()));
}

#[test]
fn sections_rows_match_ha() {
    let (window, view, mut receiver) = setup();
    let sensors = |vertical: bool| -> Vec<Value> {
        ["sensor.t", "sensor.h", "sensor.pm"]
            .map(|id| {
                json!({ "type": "tile", "entity": id, "vertical": vertical,
                        "features": [{ "type": "trend-graph" }], "grid_options": { "columns": 4 } })
            })
            .to_vec()
    };
    let dashboard = |vertical: bool| {
        let mut cards = vec![
            json!({ "type": "clock", "clock_size": "medium", "grid_options": { "columns": "full" } }),
            json!({ "type": "tile", "entity": "light.main" }),
            json!({ "type": "tile", "entity": "light.mood" }),
            json!({ "type": "weather-forecast", "entity": "weather.home" }),
        ];
        cards.extend(sensors(vertical));
        cards.push(json!({ "type": "tile", "entity": "fan.purifier", "name": "Air purifier" }));
        json!({ "views": [{ "type": "sections", "sections": [{ "cards": cards }] }] })
    };
    let shape = |window: &PanelWindow| -> Vec<Vec<f32>> {
        let section = window
            .get_pages()
            .row_data(0)
            .unwrap()
            .sections
            .row_data(0)
            .unwrap();
        section
            .rows
            .iter()
            .map(|row| row.cells.iter().map(|c| c.span).collect())
            .collect()
    };

    // Horizontal tiles cannot be narrower than half a row, so the sensors wrap 2 + 1, as in HA.
    layout(&view, dashboard(false));
    assert_eq!(
        shape(&window),
        [
            vec![12.0],
            vec![6.0, 6.0],
            vec![12.0],
            vec![6.0, 6.0],
            vec![6.0, 6.0]
        ]
    );

    layout(&view, dashboard(true));
    assert_eq!(
        shape(&window),
        [
            vec![12.0],
            vec![6.0, 6.0],
            vec![12.0],
            vec![4.0, 4.0, 4.0],
            vec![6.0]
        ]
    );
    assert!(tiles(&window, 0, 0)[2].vertical);

    show(&window);
    press(&window, "Air purifier");
    assert_eq!(receiver.try_recv().unwrap(), tap(2, 0, 0, 7));
}

#[test]
fn names_shorten_among_the_sections_tiles_of_a_kind() {
    let (window, view, _receiver) = setup();
    let sensor =
        |id: &str| json!({ "type": "tile", "entity": id, "grid_options": { "columns": 4 } });
    layout(
        &view,
        json!({ "views": [{ "type": "sections", "sections": [{ "cards": [
            sensor("sensor.t"), sensor("sensor.h"), sensor("sensor.pm"),
            { "type": "tile", "entity": "light.desk" },
        ]}]}]}),
    );
    view.borrow_mut().apply(Update::States(vec![
        (
            "sensor.t".into(),
            state("21", "Purifier 4 Environment Temperature"),
        ),
        (
            "sensor.h".into(),
            state("60", "Purifier 4 Environment Relative Humidity"),
        ),
        (
            "sensor.pm".into(),
            state("3", "Purifier 4 Environment PM2.5"),
        ),
        ("light.desk".into(), state("on", "Bedroom Desk Lamp")),
    ]));
    // PM2.5 sits alone on its row, but is shortened with the other sensors.
    let names: Vec<String> = tiles(&window, 0, 0)
        .iter()
        .map(|t| t.name.to_string())
        .collect();
    assert_eq!(
        names,
        [
            "Temperature",
            "Relative Humidity",
            "PM2.5",
            "Bedroom Desk Lamp"
        ]
    );
}

#[test]
fn a_grid_card_of_tiles_is_one_card() {
    let (window, view, mut receiver) = setup();
    let tile = |id: &str, name: &str| json!({ "type": "tile", "entity": id, "name": name });
    layout(
        &view,
        json!({ "views": [{ "type": "sections", "sections": [{ "cards": [
            tile("light.desk", "Desk"),
            { "type": "grid", "columns": 1, "cards": [
                { "type": "grid", "columns": 2, "cards": [
                    tile("switch.acc2", "Power - Accessories 2"),
                    { "type": "sensor", "entity": "sensor.acc2_power", "name": "Live Power Draw" },
                ]},
                { "type": "grid", "columns": 2, "cards": [
                    tile("sensor.acc2_voltage", "Voltage"), tile("sensor.acc2_today", "Today"),
                ]},
                { "type": "grid", "columns": 4, "cards": [
                    tile("switch.socket_1", "Socket 1"), tile("switch.socket_2", "Socket 2"),
                ]},
            ]},
        ]}]}]}),
    );
    view.borrow_mut().apply(Update::States(vec![
        ("switch.acc2".into(), state("on", "Acc 2")),
        (
            "sensor.acc2_power".into(),
            with_attributes("3.2", json!({ "unit_of_measurement": "W" })),
        ),
        ("switch.socket_1".into(), state("on", "S1")),
        ("switch.socket_2".into(), state("off", "S2")),
    ]));

    // The loose light stays a tile; the grid card's six tiles are one card.
    let cards = cards(&window, 0, 0);
    assert_eq!(
        cards.iter().map(|c| c.kind).collect::<Vec<_>>(),
        [CardKind::Tile, CardKind::Group]
    );
    let group = &cards[1].group;
    assert_eq!(group.title, "Power - Accessories 2");
    assert!(group.has_header && group.header.on);
    assert_eq!(
        (group.headline.value.as_str(), group.headline.unit.as_str()),
        ("3.2", " W")
    );
    let names = |model: &ModelRc<TileData>| -> Vec<String> {
        model.iter().map(|t| t.name.to_string()).collect()
    };
    assert_eq!(names(&group.stats), ["Voltage", "Today"]);
    assert_eq!(names(&group.toggles), ["Socket 1", "Socket 2"]);

    // A socket toggles like its own tile would.
    show(&window);
    press(&window, "Socket 2");
    assert_eq!(receiver.try_recv().unwrap(), tap(1, 0, 0, 6));
}

#[test]
fn a_plain_on_hides_under_a_live_reading() {
    let (window, view, _receiver) = setup();
    let group = |switch: &str, power: &str| {
        json!({ "type": "grid", "columns": 2, "cards": [
            { "type": "tile", "entity": switch },
            { "type": "sensor", "entity": power },
        ]})
    };
    layout(
        &view,
        json!({ "views": [{ "type": "sections", "sections": [{ "cards": [
            group("switch.pc", "sensor.pc_power"),
            group("fan.purifier", "sensor.pm25"),
        ]}]}]}),
    );
    let watts = with_attributes("294.2", json!({ "unit_of_measurement": "W" }));
    view.borrow_mut().apply(Update::States(vec![
        ("switch.pc".into(), state("on", "PC")),
        ("sensor.pc_power".into(), watts.clone()),
        (
            "fan.purifier".into(),
            with_attributes(
                "on",
                json!({ "friendly_name": "Purifier", "percentage": 33 }),
            ),
        ),
        ("sensor.pm25".into(), watts),
    ]));
    let header = |card: usize| cards(&window, 0, 0)[card].group.header.value.to_string();
    // The watts already say it is on; a fan's level says more than "On".
    assert_eq!(header(0), "");
    assert_eq!(header(1), "33%");

    view.borrow_mut().apply(Update::States(vec![(
        "switch.pc".into(),
        state("off", "PC"),
    )]));
    assert_eq!(header(0), "Off");
}

#[test]
fn a_group_of_several_graphs_draws_each_in_its_stat() {
    let (window, view, _receiver) = setup();
    let graphed =
        |id: &str| json!({ "type": "tile", "entity": id, "features": [{"type": "trend-graph"}] });
    layout(
        &view,
        json!({ "views": [{ "type": "sections", "sections": [{ "cards": [
            { "type": "vertical-stack", "cards": [
                { "type": "tile", "entity": "fan.purifier", "name": "Air purifier", "vertical": true },
                { "type": "horizontal-stack", "cards": [
                    graphed("sensor.pm25"), graphed("sensor.temp"), graphed("sensor.humidity"),
                ]},
            ]},
        ]}]}]}),
    );
    let now = chrono::Utc::now().timestamp() as f64;
    let rising =
        |low: &str, high: &str| vec![point(now - 20.0 * 3600.0, low), point(now - 3600.0, high)];
    view.borrow_mut().apply(Update::States(vec![
        ("fan.purifier".into(), state("on", "Purifier")),
        (
            "sensor.pm25".into(),
            with_attributes(
                "7",
                json!({ "friendly_name": "PM2.5", "unit_of_measurement": "µg/m³" }),
            ),
        ),
        (
            "sensor.temp".into(),
            with_attributes(
                "27",
                json!({ "friendly_name": "Temperature", "unit_of_measurement": "°C" }),
            ),
        ),
        (
            "sensor.humidity".into(),
            with_attributes(
                "69",
                json!({ "friendly_name": "Humidity", "unit_of_measurement": "%" }),
            ),
        ),
    ]));
    view.borrow_mut().apply(Update::History(vec![
        ("sensor.pm25".into(), rising("40", "7")),
        ("sensor.temp".into(), rising("25", "27")),
        ("sensor.humidity".into(), rising("60", "69")),
    ]));

    // With more than one graph none is the headline: each sensor keeps its own beside its value.
    let group = cards(&window, 0, 0)[0].group.clone();
    assert!(group.has_header && !group.has_headline && group.stat_graphs);
    let stats: Vec<TileData> = group.stats.iter().collect();
    assert_eq!(
        stats.iter().map(|t| t.name.to_string()).collect::<Vec<_>>(),
        ["PM2.5", "Temperature", "Humidity"]
    );
    assert!(stats.iter().all(|t| t.graph_line.starts_with('M')));

    // A new value updates the stats in place: replacing the list would rebuild them on screen,
    // and every graph would draw itself in again.
    let shown = group.stats.clone();
    view.borrow_mut().apply(Update::States(vec![(
        "sensor.temp".into(),
        with_attributes(
            "28",
            json!({ "friendly_name": "Temperature", "unit_of_measurement": "°C" }),
        ),
    )]));
    let group = cards(&window, 0, 0)[0].group.clone();
    assert!(group.stats == shown);
    assert_eq!(group.stats.row_data(1).unwrap().value, "28");
}

#[test]
fn the_page_sky_follows_the_sun_and_the_weather() {
    let (window, view, _receiver) = setup();
    layout(
        &view,
        json!({ "views": [{ "cards": [{ "type": "weather-forecast", "entity": "weather.home" }] }] }),
    );
    let sun = |elevation: f64| {
        with_attributes(
            "above_horizon",
            json!({ "elevation": elevation, "rising": false }),
        )
    };
    let top = || window.global::<Backdrop>().get_top();
    view.borrow_mut().apply(Update::States(vec![
        ("weather.home".into(), state("sunny", "Home")),
        ("sun.sun".into(), sun(4.0)),
    ]));
    assert_eq!(top(), colors(Sky::Sunset).0);

    view.borrow_mut()
        .apply(Update::States(vec![("sun.sun".into(), sun(40.0))]));
    assert_eq!(top(), colors(Sky::Day).0);

    view.borrow_mut().apply(Update::States(vec![(
        "weather.home".into(),
        state("rainy", "Home"),
    )]));
    assert_eq!(top(), colors(Sky::Rain).0);
}

#[test]
fn a_tiles_color_tints_it_while_it_is_active_as_in_ha() {
    let (window, view, _receiver) = setup();
    layout(
        &view,
        json!({ "views": [{ "cards": [
            { "type": "tile", "entity": "switch.pc", "color": "deep-purple" },
            { "type": "tile", "entity": "sensor.volts", "color": "#ff0000" },
            { "type": "tile", "entity": "fan.purifier" },
        ]}]}),
    );
    view.borrow_mut().apply(Update::States(vec![
        ("switch.pc".into(), state("on", "PC")),
        (
            "sensor.volts".into(),
            with_attributes("240", json!({ "unit_of_measurement": "V" })),
        ),
        ("fan.purifier".into(), state("on", "Purifier")),
    ]));
    let accents = || {
        tiles(&window, 0, 0)
            .iter()
            .map(|t| t.accent)
            .collect::<Vec<_>>()
    };
    let hex = |rgb: u32| slint::Color::from_rgb_u8((rgb >> 16) as u8, (rgb >> 8) as u8, rgb as u8);
    // HA's deep purple, a CSS colour as given, and HA's cyan for a fan that is on.
    assert_eq!(accents(), [hex(0x6e41ab), hex(0xff0000), hex(0x00bcd4)]);

    // Off, the switch is grey as any switch that is off; the colour is only for the on state.
    view.borrow_mut().apply(Update::States(vec![(
        "switch.pc".into(),
        state("off", "PC"),
    )]));
    assert_ne!(accents()[0], hex(0x6e41ab));
}

#[test]
fn at_night_the_screen_dims_a_minute_after_the_last_touch() {
    let (window, view, _receiver) = setup();
    layout(
        &view,
        json!({ "views": [{ "cards": [{ "type": "weather-forecast", "entity": "weather.home" }] }] }),
    );
    let bright = Rc::new(RefCell::new(Vec::new()));
    let seen = bright.clone();
    window.on_brightness_changed(move |on| seen.borrow_mut().push(on));
    let sun = |elevation: f64| {
        with_attributes(
            "above_horizon",
            json!({ "elevation": elevation, "rising": false }),
        )
    };

    // By day nothing changes when the panel goes idle.
    view.borrow_mut()
        .apply(Update::States(vec![("sun.sun".into(), sun(30.0))]));
    step(61);
    assert!(bright.borrow().is_empty());

    // At night, idle dims it; a touch brings it back.
    view.borrow_mut()
        .apply(Update::States(vec![("sun.sun".into(), sun(-20.0))]));
    step(0);
    assert_eq!(*bright.borrow(), [false]);
    window.invoke_show_page(0);
    step(0);
    assert_eq!(*bright.borrow(), [false, true]);
    step(61);
    assert_eq!(*bright.borrow(), [false, true, false]);
}

#[test]
fn power_readings_round_and_units_space() {
    let (window, view, _receiver) = setup();
    layout(
        &view,
        json!({ "views": [{ "cards": [
            { "type": "tile", "entity": "sensor.power" },
            { "type": "tile", "entity": "sensor.humidity" },
        ]}]}),
    );
    view.borrow_mut().apply(Update::States(vec![
        (
            "sensor.power".into(),
            with_attributes("294.2", json!({ "unit_of_measurement": "W" })),
        ),
        (
            "sensor.humidity".into(),
            with_attributes("69", json!({ "unit_of_measurement": "%" })),
        ),
    ]));
    let shown: Vec<(String, String)> = tiles(&window, 0, 0)
        .iter()
        .map(|t| (t.value.to_string(), t.unit.to_string()))
        .collect();
    assert_eq!(
        shown,
        [("294".into(), " W".into()), ("69".into(), "%".into())]
    );
}

#[test]
fn a_small_humidity_change_draws_a_nearly_flat_line() {
    let (window, view, _receiver) = setup();
    layout(
        &view,
        json!({ "views": [{ "cards": [
            { "type": "tile", "entity": "sensor.humidity", "features": [{"type": "trend-graph"}] },
        ]}]}),
    );
    let now = chrono::Utc::now().timestamp() as f64;
    view.borrow_mut().apply(Update::States(vec![(
        "sensor.humidity".into(),
        with_attributes(
            "69",
            json!({ "friendly_name": "Humidity", "unit_of_measurement": "%" }),
        ),
    )]));
    view.borrow_mut().apply(Update::History(vec![(
        "sensor.humidity".into(),
        vec![point(now - 20.0 * 3600.0, "68"), point(now - 3600.0, "69")],
    )]));

    // A percentage spans at least 10 points, so one point of change stays near the middle.
    let line = tiles(&window, 0, 0)[0].graph_line.to_string();
    let numbers: Vec<f64> = line
        .split(' ')
        .filter_map(|v| v.parse::<f64>().ok())
        .collect();
    assert!(numbers.len() > 2);
    let ys: Vec<f64> = numbers.iter().skip(1).step_by(2).copied().collect();
    assert!(ys.iter().all(|y| (400.0..=600.0).contains(y)), "{line}");
}
