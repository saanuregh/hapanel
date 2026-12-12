//! The media, calendar and to-do cards: what they show and what their controls send.

use std::time::Duration;

use chrono::{DateTime, Datelike, Days, Local, NaiveDate, TimeZone};
use hapanel::{CalendarData, MediaData, TodoData};
use i_slint_backend_testing::mock_elapsed_time;

use super::*;

/// Midday on a Wednesday mid-month, so no test races midnight or a month's end.
fn noon() -> DateTime<Local> {
    Local
        .from_local_datetime(
            &NaiveDate::from_ymd_opt(2026, 11, 18)
                .unwrap()
                .and_hms_opt(12, 0, 0)
                .unwrap(),
        )
        .earliest()
        .unwrap()
}

fn today() -> NaiveDate {
    noon().date_naive()
}

fn setup_on_a_fixed_day() -> (PanelWindow, Rc<RefCell<View>>, Receiver<Command>) {
    let (window, view, receiver) = setup();
    view.borrow_mut().set_clock(noon);
    (window, view, receiver)
}

fn only_card(window: &PanelWindow, page: usize) -> CardData {
    cards(window, page, 0).remove(0)
}

fn media(window: &PanelWindow, page: usize) -> MediaData {
    only_card(window, page).media
}

fn calendar(window: &PanelWindow) -> CalendarData {
    only_card(window, 0).calendar
}

fn todo(window: &PanelWindow) -> TodoData {
    only_card(window, 0).todo
}

fn texts<T: Clone + 'static>(model: &ModelRc<T>, text: impl Fn(&T) -> String) -> Vec<String> {
    model.iter().map(|item| text(&item)).collect()
}

fn playing(position: f64, duration: f64) -> Option<EntityState> {
    with_attributes(
        "playing",
        json!({
            "friendly_name": "Speaker",
            "media_title": "A Song",
            "media_artist": "A Band",
            "media_duration": duration,
            "media_position": position,
            "media_position_updated_at": chrono::Utc::now().to_rfc3339(),
            "entity_picture": "/api/media_player_proxy/media_player.speaker?token=t&cache=1",
        }),
    )
}

fn media_layout(view: &Rc<RefCell<View>>) {
    layout(
        view,
        json!({ "views": [
            { "type": "sections", "sections": [{ "cards": [
                { "type": "media-control", "entity": "media_player.speaker" },
            ]}]},
            { "cards": [{ "type": "tile", "entity": "light.desk" }] },
        ]}),
    );
}

fn png(width: u32, height: u32, rgb: [u8; 3]) -> Vec<u8> {
    let mut bytes = Vec::new();
    let mut encoder = ::png::Encoder::new(&mut bytes, width, height);
    encoder.set_color(::png::ColorType::Rgb);
    encoder.set_depth(::png::BitDepth::Eight);
    let mut writer = encoder.write_header().unwrap();
    let pixels: Vec<u8> = (0..width * height).flat_map(|_| rgb).collect();
    writer.write_image_data(&pixels).unwrap();
    writer.finish().unwrap();
    bytes
}

#[test]
fn media_card_shows_the_track_and_sends_controls() {
    let (window, view, mut receiver) = setup();
    media_layout(&view);
    view.borrow_mut().apply(Update::States(vec![(
        "media_player.speaker".into(),
        playing(30.0, 120.0),
    )]));
    show(&window);
    let card = only_card(&window, 0);
    assert_eq!(card.kind, CardKind::Media);
    let data = card.media;
    assert!(data.active && data.playing && !data.has_art);
    assert_eq!(
        (data.title.as_str(), data.artist.as_str()),
        ("A Song", "A Band")
    );
    assert!((data.position - 0.25).abs() < 0.02, "{}", data.position);

    for (label, service) in [
        ("Pause", "media_play_pause"),
        ("Next", "media_next_track"),
        ("Previous", "media_previous_track"),
    ] {
        press(&window, label);
        assert_eq!(
            receiver.try_recv().unwrap(),
            Command::Call {
                entity_id: "media_player.speaker".into(),
                service: service.into(),
                data: json!({}),
            }
        );
    }
}

#[test]
fn media_progress_steps_only_while_playing_on_the_current_page() {
    let (window, view, _receiver) = setup();
    media_layout(&view);
    view.borrow_mut().apply(Update::States(vec![(
        "media_player.speaker".into(),
        playing(0.0, 1.0),
    )]));
    show(&window);
    let step = || {
        let before = media(&window, 0).position;
        std::thread::sleep(Duration::from_millis(60));
        mock_elapsed_time(Duration::from_millis(1100));
        media(&window, 0).position - before
    };
    assert!(step() > 0.04, "the bar moves while playing");

    window.invoke_show_page(1);
    mock_elapsed_time(Duration::ZERO);
    assert_eq!(step(), 0.0, "and stops on another page");

    window.invoke_show_page(0);
    mock_elapsed_time(Duration::ZERO);
    let mut paused = playing(0.5, 1.0);
    paused.as_mut().unwrap().state = "paused".into();
    view.borrow_mut().apply(Update::States(vec![(
        "media_player.speaker".into(),
        paused,
    )]));
    assert_eq!(step(), 0.0, "and while paused");
    assert!(!media(&window, 0).playing);
}

#[test]
fn media_art_arrives_and_tints_the_card() {
    let (window, view, _receiver) = setup_on_a_fixed_day();
    media_layout(&view);
    view.borrow_mut().apply(Update::States(vec![(
        "media_player.speaker".into(),
        playing(0.0, 100.0),
    )]));
    show(&window);
    view.borrow_mut().apply(Update::Art {
        entity_id: "media_player.speaker".into(),
        url: "/api/media_player_proxy/media_player.speaker?token=t&cache=1".into(),
        bytes: png(8, 6, [250, 250, 250]),
    });
    let data = media(&window, 0);
    assert!(data.has_art);
    let size = data.art.size();
    assert_eq!((size.width, size.height), (6, 6), "cropped square");
    // A white cover is darkened until the card's text reads on it.
    assert!(data.tint.red() < 140, "{:?}", data.tint);

    view.borrow_mut().apply(Update::Art {
        entity_id: "media_player.speaker".into(),
        url: "/api/media_player_proxy/media_player.speaker?token=t&cache=1".into(),
        bytes: b"not a picture".to_vec(),
    });
    assert!(
        !media(&window, 0).has_art,
        "a broken picture falls back to the icon"
    );
}

#[test]
fn an_idle_player_is_hidden_and_returns_when_playing() {
    let (window, view, _receiver) = setup_on_a_fixed_day();
    media_layout(&view);
    view.borrow_mut().apply(Update::States(vec![(
        "media_player.speaker".into(),
        state("idle", "Speaker"),
    )]));
    show(&window);
    // Hidden elements are left out of queries; a shown card is found with its height.
    let card_height = || {
        ElementQuery::from_root(&window)
            .match_type_name("MediaCard")
            .find_first()
            .map(|card| card.size().height)
    };
    assert!(!media(&window, 0).active);
    assert_eq!(card_height(), None);

    view.borrow_mut().apply(Update::States(vec![(
        "media_player.speaker".into(),
        playing(10.0, 200.0),
    )]));
    assert!(media(&window, 0).active);
    assert!(card_height().is_some_and(|height| height > 0.0));
}

fn calendar_layout(view: &Rc<RefCell<View>>) {
    layout(
        view,
        json!({ "views": [
            { "type": "sections", "sections": [{ "cards": [
                { "type": "calendar", "entities": ["calendar.home", "calendar.work"] },
            ]}]},
            { "cards": [{ "type": "tile", "entity": "light.desk" }] },
        ]}),
    );
    view.borrow_mut().apply(Update::States(vec![
        ("calendar.home".into(), state("off", "Home")),
        ("calendar.work".into(), state("off", "Work")),
    ]));
}

fn day(date: NaiveDate) -> String {
    date.format("%Y-%m-%d").to_string()
}

fn events(items: &[(NaiveDate, &str)]) -> Value {
    json!({ "events": items.iter().map(|(date, summary)| json!({
        "start": day(*date),
        "end": day(*date + Days::new(1)),
        "summary": summary,
        "all_day": true,
    })).collect::<Vec<_>>() })
}

fn calendar_window(receiver: &mut Receiver<Command>) -> Option<(String, String)> {
    std::iter::from_fn(|| receiver.try_recv().ok())
        .filter_map(|command| match command {
            Command::CalendarWindow { start, end } => Some((start, end)),
            _ => None,
        })
        .last()
}

/// The grid index of `date` in the month shown today.
fn cell(date: NaiveDate) -> usize {
    let today = today();
    let start = hapanel::calendar::grid_start(today);
    (date - start).num_days() as usize
}

#[test]
fn the_grid_marks_today_and_a_dot_per_calendar() {
    let (window, view, mut receiver) = setup_on_a_fixed_day();
    calendar_layout(&view);
    let today = today();
    let (start, _) = calendar_window(&mut receiver).expect("asks for the shown days");
    assert!(start.starts_with(&day(hapanel::calendar::grid_start(today))));

    view.borrow_mut().apply(Update::CalendarEvents {
        entity_id: "calendar.home".into(),
        events: events(&[(today, "Dentist")]),
    });
    view.borrow_mut().apply(Update::CalendarEvents {
        entity_id: "calendar.work".into(),
        events: events(&[(today, "Standup")]),
    });
    show(&window);
    let data = calendar(&window);
    assert_eq!(only_card(&window, 0).kind, CardKind::Calendar);
    assert_eq!(data.days.row_count(), 35, "November 2026 needs five weeks");
    let cell = data.days.row_data(cell(today)).unwrap();
    assert!(cell.today && cell.selected);
    assert_eq!(cell.number.as_str(), today.day().to_string());
    assert_eq!(cell.dots.row_count(), 2, "one dot per calendar");
    assert_eq!(
        data.month.as_str(),
        today.format("%B %Y").to_string(),
        "the month heading"
    );
}

#[test]
fn today_lists_its_events_then_the_next_three() {
    let (window, view, _receiver) = setup_on_a_fixed_day();
    calendar_layout(&view);
    let today = today();
    let later = |days| today + Days::new(days);
    view.borrow_mut().apply(Update::CalendarEvents {
        entity_id: "calendar.home".into(),
        events: events(&[
            (today, "Dentist"),
            (later(2), "Dinner"),
            (later(3), "Visit"),
            (later(4), "Rent"),
            (later(5), "Too far"),
        ]),
    });
    show(&window);
    let data = calendar(&window);
    assert!(data.heading.starts_with("TODAY · "));
    assert_eq!(texts(&data.events, |e| e.summary.to_string()), ["Dentist"]);
    assert_eq!(
        texts(&data.events, |e| e.detail.to_string()),
        ["All day · Home"]
    );
    assert_eq!(
        texts(&data.upcoming, |e| e.summary.to_string()),
        ["Dinner", "Visit", "Rent"]
    );
    assert!(
        data.upcoming
            .row_data(0)
            .unwrap()
            .detail
            .contains(" · All day · Home")
    );
}

#[test]
fn tapping_a_day_and_the_month_arrows() {
    let (window, view, mut receiver) = setup_on_a_fixed_day();
    calendar_layout(&view);
    let today = today();
    let other = if today.day() > 15 {
        today - Days::new(3)
    } else {
        today + Days::new(3)
    };
    view.borrow_mut().apply(Update::CalendarEvents {
        entity_id: "calendar.work".into(),
        events: events(&[(other, "Review")]),
    });
    show(&window);
    calendar_window(&mut receiver);

    press(&window, &format!("Day {}", cell(other)));
    let data = calendar(&window);
    assert!(data.days.row_data(cell(other)).unwrap().selected);
    assert!(!data.heading.starts_with("TODAY"));
    assert_eq!(texts(&data.events, |e| e.summary.to_string()), ["Review"]);
    assert_eq!(
        data.upcoming.row_count(),
        0,
        "only today shows the next events"
    );

    press(&window, "Next month");
    let next = today
        .with_day(1)
        .unwrap()
        .checked_add_months(chrono::Months::new(1))
        .unwrap();
    assert_eq!(
        calendar(&window).month.as_str(),
        next.format("%B %Y").to_string()
    );
    let (start, _) = calendar_window(&mut receiver).expect("a new month asks for its days");
    assert!(start.starts_with(&day(hapanel::calendar::grid_start(next))));
    press(&window, "Previous month");
    assert_eq!(
        calendar(&window).month.as_str(),
        today.format("%B %Y").to_string()
    );
}

#[test]
fn november_has_five_weeks_and_its_last_cell_is_in_december() {
    let (window, view, _receiver) = setup_on_a_fixed_day();
    calendar_layout(&view);
    show(&window);
    assert_eq!(calendar(&window).days.row_count(), 35);

    press(&window, "Day 34");
    let data = calendar(&window);
    let last = data.days.row_data(34).unwrap();
    assert!(last.selected && !last.in_month);
    assert_eq!(last.number.as_str(), "5");
    assert!(!data.heading.starts_with("TODAY"), "5 December, not today");
}

#[test]
fn a_page_change_brings_the_calendar_back_to_today() {
    let (window, view, mut receiver) = setup_on_a_fixed_day();
    calendar_layout(&view);
    show(&window);
    press(&window, "Next month");
    assert_ne!(
        calendar(&window).month.as_str(),
        today().format("%B %Y").to_string()
    );
    calendar_window(&mut receiver);

    window.invoke_show_page(1);
    mock_elapsed_time(Duration::ZERO);
    let data = calendar(&window);
    assert_eq!(data.month.as_str(), today().format("%B %Y").to_string());
    assert!(data.heading.starts_with("TODAY"));
    assert!(
        calendar_window(&mut receiver).is_some(),
        "asks for this month again"
    );
}

fn todo_layout(view: &Rc<RefCell<View>>) {
    layout(
        view,
        json!({ "views": [{ "type": "sections", "sections": [{ "cards": [
            { "type": "todo-list", "entity": "todo.list" },
        ]}]}]}),
    );
}

#[test]
fn the_todo_list_shows_open_items_and_ticks_one_off() {
    let (window, view, mut receiver) = setup_on_a_fixed_day();
    todo_layout(&view);
    let yesterday = today() - Days::new(1);
    let items = |open_milk: bool| {
        json!({ "items": [
            { "uid": "1", "summary": "Milk", "status": if open_milk { "needs_action" } else { "completed" } },
            { "uid": "2", "summary": "Bills", "status": "needs_action", "due": day(yesterday) },
            { "uid": "3", "summary": "Old", "status": "completed" },
        ]})
    };
    view.borrow_mut().apply(Update::TodoItems {
        entity_id: "todo.list".into(),
        items: items(true),
    });
    show(&window);
    assert_eq!(
        todo(&window).title.as_str(),
        "To-do",
        "before HA names the list"
    );
    view.borrow_mut().apply(Update::States(vec![(
        "todo.list".into(),
        state("2", "Shopping"),
    )]));
    let data = todo(&window);
    assert_eq!(data.title.as_str(), "Shopping");
    assert_eq!(only_card(&window, 0).kind, CardKind::Todo);
    assert_eq!(
        texts(&data.items, |i| i.summary.to_string()),
        ["Milk", "Bills"]
    );
    assert_eq!(data.open.as_str(), "2 open");
    let bills = data.items.row_data(1).unwrap();
    assert_eq!((bills.due.as_str(), bills.late), ("Due yesterday", true));

    press(&window, "Milk");
    assert_eq!(
        receiver.try_recv().unwrap(),
        Command::Call {
            entity_id: "todo.list".into(),
            service: "update_item".into(),
            data: json!({ "item": "1", "status": "completed" }),
        }
    );
    let data = todo(&window);
    assert!(
        data.items.row_data(0).unwrap().ticked,
        "ticked until HA answers"
    );
    assert_eq!(data.open.as_str(), "1 open");
    press(&window, "Milk");
    assert!(receiver.try_recv().is_err(), "a ticked item sends once");

    view.borrow_mut().apply(Update::TodoItems {
        entity_id: "todo.list".into(),
        items: items(false),
    });
    assert_eq!(
        texts(&todo(&window).items, |i| i.summary.to_string()),
        ["Bills"]
    );
}

#[test]
fn an_empty_todo_list_says_nothing_to_do() {
    let (window, view, _receiver) = setup_on_a_fixed_day();
    todo_layout(&view);
    view.borrow_mut().apply(Update::TodoItems {
        entity_id: "todo.list".into(),
        items: json!({ "items": [] }),
    });
    show(&window);
    let data = todo(&window);
    assert_eq!(data.items.row_count(), 0);
    assert_eq!(data.open.as_str(), "");
    let found = ElementQuery::from_root(&window)
        .match_predicate(|element| {
            element
                .accessible_label()
                .is_some_and(|label| label == "Nothing to do")
        })
        .find_all();
    assert_eq!(found.len(), 1);
}

#[test]
fn the_minute_refresh_keeps_a_chosen_day_and_month() {
    let (window, view, _receiver) = setup_on_a_fixed_day();
    calendar_layout(&view);
    show(&window);
    press(&window, "Next month");
    let month = calendar(&window).month;
    mock_elapsed_time(Duration::from_secs(61));
    assert_eq!(
        calendar(&window).month,
        month,
        "only a page change or midnight resets it"
    );
}

#[test]
fn a_tick_clears_when_ha_still_lists_the_item_open() {
    let (window, view, _receiver) = setup_on_a_fixed_day();
    todo_layout(&view);
    let items = json!({ "items": [{ "uid": "1", "summary": "Milk", "status": "needs_action" }] });
    view.borrow_mut().apply(Update::TodoItems {
        entity_id: "todo.list".into(),
        items: items.clone(),
    });
    show(&window);
    press(&window, "Milk");
    assert!(todo(&window).items.row_data(0).unwrap().ticked);
    // HA refused or lost the call: its next list still has the item open.
    view.borrow_mut().apply(Update::TodoItems {
        entity_id: "todo.list".into(),
        items,
    });
    assert!(!todo(&window).items.row_data(0).unwrap().ticked);
}

#[test]
fn art_for_an_older_picture_is_not_shown() {
    let (window, view, _receiver) = setup_on_a_fixed_day();
    media_layout(&view);
    view.borrow_mut().apply(Update::States(vec![(
        "media_player.speaker".into(),
        playing(0.0, 100.0),
    )]));
    show(&window);
    view.borrow_mut().apply(Update::Art {
        entity_id: "media_player.speaker".into(),
        url: "/api/media_player_proxy/media_player.speaker?token=t&cache=old".into(),
        bytes: png(8, 8, [10, 200, 10]),
    });
    assert!(
        !media(&window, 0).has_art,
        "a late answer for the previous track"
    );

    view.borrow_mut().apply(Update::Art {
        entity_id: "media_player.speaker".into(),
        url: "/api/media_player_proxy/media_player.speaker?token=t&cache=1".into(),
        bytes: png(8, 8, [10, 200, 10]),
    });
    assert!(media(&window, 0).has_art);
    let mut next = playing(0.0, 100.0);
    next.as_mut().unwrap().attributes.insert(
        "entity_picture".into(),
        json!("/api/media_player_proxy/media_player.speaker?token=t&cache=2"),
    );
    view.borrow_mut()
        .apply(Update::States(vec![("media_player.speaker".into(), next)]));
    assert!(
        !media(&window, 0).has_art,
        "the old cover goes with the old track"
    );
}
