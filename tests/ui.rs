#[allow(dead_code)]
mod common;

use std::cell::RefCell;
use std::rc::Rc;

use hapanel::client::{Command, Update};
use hapanel::dashboard::parse_layout;
use hapanel::entities::EntityState;
use hapanel::view::View;
use hapanel::{Actions, CardData, CardKind, PanelWindow, SheetKind, TileData};
use i_slint_backend_testing::{AccessibleRole, ElementQuery};
use serde_json::{Value, json};
use slint::{ComponentHandle, Model, ModelRc};
use tokio::sync::mpsc::Receiver;

use common::{point, state as with_attributes, tap};

fn state(value: &str, friendly_name: &str) -> Option<EntityState> {
    with_attributes(value, json!({ "friendly_name": friendly_name }))
}

fn setup() -> (PanelWindow, Rc<RefCell<View>>, Receiver<Command>) {
    i_slint_backend_testing::init_no_event_loop();
    let window = PanelWindow::new().unwrap();
    let (commands, receiver) = tokio::sync::mpsc::channel(8);
    let view = View::install(&window, commands);
    (window, view, receiver)
}

/// Runs Slint's timers and `changed` handlers as if `seconds` passed.
fn step(seconds: u64) {
    i_slint_backend_testing::mock_elapsed_time(std::time::Duration::from_secs(seconds));
}

fn layout(view: &Rc<RefCell<View>>, config: Value) {
    view.borrow_mut()
        .apply(Update::Layout(parse_layout(&config)));
}

fn show(window: &PanelWindow) {
    // Repeated elements exist only once the window has been laid out.
    window
        .window()
        .set_size(slint::LogicalSize::new(432.0, 898.0));
    window.show().unwrap();
}

/// The cells of one row of one section.
fn cells(window: &PanelWindow, page: usize, section: usize, row: usize) -> ModelRc<CardData> {
    window
        .get_pages()
        .row_data(page)
        .unwrap()
        .sections
        .row_data(section)
        .unwrap()
        .rows
        .row_data(row)
        .unwrap()
        .cells
}

/// Every card of one section, row after row.
fn cards(window: &PanelWindow, page: usize, section: usize) -> Vec<CardData> {
    let section = window
        .get_pages()
        .row_data(page)
        .unwrap()
        .sections
        .row_data(section)
        .unwrap();
    section
        .rows
        .iter()
        .flat_map(|row| row.cells.iter().collect::<Vec<_>>())
        .collect()
}

/// Every tile of one section, row after row.
fn tiles(window: &PanelWindow, page: usize, section: usize) -> Vec<TileData> {
    cards(window, page, section)
        .into_iter()
        .filter(|card| card.kind == CardKind::Tile)
        .map(|card| card.tile)
        .collect()
}

fn press(window: &PanelWindow, label: &str) {
    let found = ElementQuery::from_root(window)
        .match_accessible_role(AccessibleRole::Button)
        .match_accessible_label(label)
        .find_all();
    assert_eq!(found.len(), 1, "{label}");
    found[0].invoke_accessible_default_action();
}

#[test]
fn tapping_a_tile_sends_its_place_and_states_update_only_their_tile() {
    let (window, view, mut receiver) = setup();
    layout(
        &view,
        json!({ "views": [{ "cards": [
            { "type": "tile", "entity": "light.desk" },
            { "type": "tile", "entity": "light.kitchen" },
            { "type": "tile", "entity": "sensor.outside", "name": "Outside" },
        ]}]}),
    );
    view.borrow_mut().apply(Update::States(vec![
        ("light.desk".into(), state("off", "Desk")),
        ("light.kitchen".into(), state("on", "Kitchen")),
    ]));

    let shown = tiles(&window, 0, 0);
    assert_eq!(shown.len(), 3);
    assert_eq!(shown[1].name, "Kitchen");
    assert!(shown[1].on);
    assert_eq!(shown[2].value, "Unavailable");
    assert!(!shown[2].available);
    // A Masonry view gives each card its own row, as HA does on a phone.
    let kitchen = cells(&window, 0, 0, 1);

    show(&window);
    press(&window, "Kitchen");
    assert_eq!(receiver.try_recv().unwrap(), tap(1, 0, 0, 1));

    view.borrow_mut().apply(Update::States(vec![(
        "light.kitchen".into(),
        state("off", "Kitchen"),
    )]));
    // The same row model, changed in place.
    assert!(!kitchen.row_data(0).unwrap().tile.on);
    assert_eq!(tiles(&window, 0, 0)[0].name, "Desk");

    // A reloaded layout is the next generation, so the client can drop taps aimed at the old one.
    layout(
        &view,
        json!({ "views": [{ "cards": [{ "type": "tile", "entity": "light.kitchen" }]}]}),
    );
    view.borrow_mut().apply(Update::States(vec![(
        "light.kitchen".into(),
        state("off", "Kitchen"),
    )]));
    press(&window, "Kitchen");
    assert_eq!(receiver.try_recv().unwrap(), tap(2, 0, 0, 0));
}

#[test]
fn values_and_units_are_apart_and_shown_only_when_available() {
    let (window, view, _receiver) = setup();
    layout(
        &view,
        json!({ "views": [{ "cards": [
            { "type": "tile", "entity": "sensor.outside" },
            { "type": "tile", "entity": "sensor.inside" },
            { "type": "tile", "entity": "sensor.attic" },
        ]}]}),
    );
    let celsius = |value| with_attributes(value, json!({ "unit_of_measurement": "°C" }));
    view.borrow_mut().apply(Update::States(vec![
        ("sensor.outside".into(), celsius("21")),
        ("sensor.inside".into(), celsius("unavailable")),
        ("sensor.attic".into(), celsius("unknown")),
    ]));
    let shown: Vec<_> = tiles(&window, 0, 0)
        .iter()
        .map(|t| (t.value.to_string(), t.unit.to_string()))
        .collect();
    assert_eq!(
        shown,
        [
            ("21".into(), "°C".into()),
            ("Unavailable".into(), String::new()),
            ("Unknown".into(), String::new())
        ]
    );
}

#[test]
fn the_clock_global_follows_the_view_clock() {
    let before = chrono::Local::now();
    let (window, view, _receiver) = setup();
    let after = chrono::Local::now();
    let clock = window.global::<hapanel::Clock>();
    let shown = (clock.get_hour() as u32, clock.get_minute() as u32);
    use chrono::Timelike;
    assert!(
        [before, after]
            .iter()
            .any(|t| (t.hour(), t.minute()) == shown),
        "{shown:?}"
    );

    view.borrow_mut().set_clock(|| {
        use chrono::TimeZone;
        chrono::Local
            .with_ymd_and_hms(2026, 11, 25, 7, 5, 0)
            .unwrap()
    });
    step(1);
    assert_eq!((clock.get_hour(), clock.get_minute()), (7, 5));
}

fn two_pages(window: &PanelWindow, view: &Rc<RefCell<View>>) {
    layout(
        view,
        json!({ "views": [
            { "cards": [{ "type": "tile", "entity": "light.desk", "name": "Desk" }] },
            { "cards": [
                { "type": "tile", "entity": "switch.fan", "name": "Fan" },
                { "type": "tile", "entity": "light.hall", "name": "Hall" },
            ]},
        ]}),
    );
    view.borrow_mut().apply(Update::States(vec![
        ("light.desk".into(), state("on", "Desk")),
        ("switch.fan".into(), state("on", "Fan")),
        ("light.hall".into(), state("off", "Hall")),
    ]));
    show(window);
}

#[test]
fn each_view_is_a_page_and_taps_name_it() {
    let (window, view, mut receiver) = setup();
    two_pages(&window, &view);

    // Two HA pages and the stats page.
    assert_eq!(window.get_page_count(), 3);
    assert_eq!(window.get_current_page(), 0);
    window.invoke_show_page(1);
    assert_eq!(window.get_current_page(), 1);
    press(&window, "Hall");
    assert_eq!(receiver.try_recv().unwrap(), tap(1, 1, 0, 1));
    // Past the last page stays on the last page.
    window.invoke_show_page(9);
    assert_eq!(window.get_current_page(), 2);
}

#[test]
fn stats_disabled_hides_stats_page_and_empty_title() {
    let (window, view, _) = setup();
    window.set_stats_enabled(false);
    assert_eq!(window.get_page_count(), 0);
    assert!(!window.get_stats_shown());

    layout(
        &view,
        json!({ "views": [
            { "title": "Home", "cards": [{ "type": "tile", "entity": "light.a" }] },
            { "title": "Office", "cards": [{ "type": "tile", "entity": "light.b" }] }
        ]}),
    );
    assert_eq!(window.get_page_count(), 2);
    window.invoke_show_page(5);
    assert_eq!(window.get_current_page(), 1);
    assert!(!window.get_stats_shown());
}

#[test]
fn the_stats_page_is_filled_only_while_shown() {
    let (window, view, _receiver) = setup();
    hapanel::stats_page::watch(&window, "/".into(), None);
    two_pages(&window, &view);
    assert_eq!(window.get_stats().row_count(), 0);

    window.invoke_show_page(2);
    // `changed` handlers run on the next event-loop turn; the mocked clock runs them here.
    i_slint_backend_testing::mock_elapsed_time(std::time::Duration::ZERO);
    let labels: Vec<String> = window
        .get_stats()
        .iter()
        .map(|row| row.label.to_string())
        .collect();
    let expected: Vec<String> = hapanel::stats::rows(&Default::default(), None, false)
        .into_iter()
        .map(|row| row.label.to_owned())
        .collect();
    assert_eq!(labels, expected);
}

#[test]
fn the_panel_returns_to_the_first_page_after_a_minute_untouched() {
    let (window, view, _receiver) = setup();
    two_pages(&window, &view);

    window.invoke_show_page(1);
    // The Timer element starts in Slint's change handlers, which the event loop runs at once and
    // the mocked clock runs on each step.
    i_slint_backend_testing::mock_elapsed_time(std::time::Duration::ZERO);
    i_slint_backend_testing::mock_elapsed_time(std::time::Duration::from_secs(59));
    assert_eq!(window.get_current_page(), 1);
    i_slint_backend_testing::mock_elapsed_time(std::time::Duration::from_secs(2));
    assert_eq!(window.get_current_page(), 0);
}

#[test]
fn a_card_tap_restarts_the_idle_countdown() {
    let (window, view, _receiver) = setup();
    two_pages(&window, &view);

    window.invoke_show_page(1);
    step(0);
    step(50);
    press(&window, "Hall");
    step(0);
    step(50);
    assert_eq!(
        window.get_current_page(),
        1,
        "a minute after the page change"
    );
    step(11);
    assert_eq!(window.get_current_page(), 0, "a minute after the tap");
}

#[test]
fn motion_stops_three_minutes_after_the_last_touch() {
    let (window, view, _receiver) = setup();
    layout(
        &view,
        json!({ "views": [{ "cards": [{ "type": "tile", "entity": "fan.purifier" }] }] }),
    );
    view.borrow_mut().apply(Update::States(vec![(
        "fan.purifier".into(),
        with_attributes("on", json!({ "percentage": 50 })),
    )]));
    let t = || window.global::<hapanel::Motion>().get_t();

    window.invoke_show_page(0);
    step(0);
    step(1);
    assert!(t() > 0.0, "the fan spins after a touch");

    step(180);
    let still = t();
    step(10);
    assert_eq!(t(), still, "and stops three minutes later");

    window.invoke_show_page(0);
    step(0);
    step(1);
    assert!(t() > still, "a touch starts it again");
}

#[test]
fn long_press_opens_a_sheet_that_loads_history_and_sends_controls() {
    let (window, view, mut receiver) = setup();
    layout(
        &view,
        json!({ "views": [{ "cards": [
            { "type": "tile", "entity": "light.neon", "name": "Neon" },
            { "type": "tile", "entity": "fan.purifier" },
        ]}]}),
    );
    view.borrow_mut().apply(Update::States(vec![
        (
            "light.neon".into(),
            with_attributes(
                "on",
                json!({"brightness": 128, "supported_color_modes": ["hs"], "color_mode": "hs",
                       "hs_color": [0.0, 100.0]}),
            ),
        ),
        (
            "fan.purifier".into(),
            with_attributes(
                "on",
                json!({"friendly_name": "Purifier", "preset_modes": ["Auto", "Sleep"],
                       "preset_mode": "Auto", "percentage": 33, "percentage_step": 33.3}),
            ),
        ),
    ]));

    let actions = window.global::<Actions>();
    actions.invoke_held(0, 0, 0);
    assert!(window.get_sheet_open());
    let sheet = window.get_sheet();
    assert_eq!(
        (sheet.kind, sheet.name.as_str()),
        (SheetKind::Light, "Neon")
    );
    assert!(sheet.loading);
    assert_eq!(sheet.swatch, 0);
    assert_eq!(
        receiver.try_recv().unwrap(),
        Command::History {
            entity_id: "light.neon".into(),
            hours: 24
        }
    );

    view.borrow_mut().apply(Update::History(vec![(
        "light.neon".into(),
        vec![point(1.0, "on")],
    )]));
    let sheet = window.get_sheet();
    assert!(!sheet.loading);
    assert_eq!(sheet.timeline.row_count(), 1);

    actions.invoke_sheet_level(0.5);
    actions.invoke_sheet_swatch(1);
    actions.invoke_sheet_level(0.0);
    let calls: Vec<(String, Value)> = std::iter::from_fn(|| receiver.try_recv().ok())
        .map(|c| match c {
            Command::Call {
                entity_id,
                service,
                data,
            } => {
                assert_eq!(entity_id, "light.neon");
                (service, data)
            }
            other => panic!("{other:?}"),
        })
        .collect();
    assert_eq!(
        calls,
        [
            ("turn_on".into(), json!({"brightness_pct": 50})),
            ("turn_on".into(), json!({"hs_color": [28.0, 100.0]})),
            ("turn_off".into(), json!({})),
        ]
    );

    actions.invoke_held(0, 0, 1);
    let _history = receiver.try_recv().unwrap();
    assert_eq!(window.get_sheet().name, "Purifier");
    actions.invoke_sheet_preset(1);
    actions.invoke_sheet_level(0.66);
    actions.invoke_sheet_toggle();
    let services: Vec<String> = std::iter::from_fn(|| receiver.try_recv().ok())
        .map(|c| match c {
            Command::Call { service, data, .. } => format!("{service} {data}"),
            other => panic!("{other:?}"),
        })
        .collect();
    assert_eq!(
        services,
        [
            r#"set_preset_mode {"preset_mode":"Sleep"}"#,
            r#"set_percentage {"percentage":66}"#,
            "toggle {}",
        ]
    );

    // Closing forgets the sheet, so its controls do nothing.
    window.set_sheet_open(false);
    actions.invoke_sheet_closed();
    actions.invoke_sheet_toggle();
    assert!(receiver.try_recv().is_err());
}

#[test]
fn sensors_open_their_sheet_on_tap_and_have_a_graph() {
    let (window, view, mut receiver) = setup();
    layout(
        &view,
        json!({ "views": [{ "cards": [
            { "type": "tile", "entity": "sensor.temp", "features": [{"type": "trend-graph"}] },
        ]}]}),
    );
    let now = chrono::Utc::now().timestamp() as f64;
    view.borrow_mut().apply(Update::States(vec![(
        "sensor.temp".into(),
        with_attributes(
            "22",
            json!({"friendly_name": "Hall", "unit_of_measurement": "°C", "device_class": "temperature"}),
        ),
    )]));
    view.borrow_mut().apply(Update::History(vec![(
        "sensor.temp".into(),
        vec![point(now - 20.0 * 3600.0, "20"), point(now - 3600.0, "22")],
    )]));
    let tile = tiles(&window, 0, 0)[0].clone();
    assert!(tile.graph_line.starts_with('M'));
    assert!(tile.graph_area.ends_with('Z'));

    show(&window);
    press(&window, "Hall");
    assert!(window.get_sheet_open());
    assert_eq!(
        receiver.try_recv().unwrap(),
        Command::History {
            entity_id: "sensor.temp".into(),
            hours: 24
        }
    );
}

// Cards and how sections lay them out; a subfolder, so Cargo does not build it as its own test.
#[path = "ui/cards.rs"]
mod cards;

// How updates reach the screen.
#[path = "ui/refresh.rs"]
mod refresh;

#[path = "ui/extras.rs"]
mod extras;
