//! How updates reach the screen: lists changed in place, and only the pages Slint has built.

use super::*;

#[test]
fn a_cards_lists_change_in_place_when_their_rows_change() {
    let (window, view, _receiver) = setup();
    layout(
        &view,
        json!({ "views": [{ "type": "sections", "sections": [{ "cards": [
            { "type": "distribution", "entities": ["sensor.pc", "sensor.desk"] },
        ]}]}]}),
    );
    let watts = |v| with_attributes(v, json!({"unit_of_measurement": "W"}));
    view.borrow_mut().apply(Update::States(vec![
        ("sensor.pc".into(), watts("300")),
        ("sensor.desk".into(), watts("100")),
    ]));
    let segments = cards(&window, 0, 0)[0].segments.clone();

    // A new reading changes the rows of the list already on screen.
    view.borrow_mut()
        .apply(Update::States(vec![("sensor.pc".into(), watts("100"))]));
    assert!(cards(&window, 0, 0)[0].segments == segments);
    assert_eq!(segments.row_data(0).unwrap().value, "100 W");
}

#[test]
fn names_shorten_again_on_other_rows_when_one_changes() {
    let (window, view, _receiver) = setup();
    layout(
        &view,
        json!({ "views": [{ "cards": [
            { "type": "tile", "entity": "sensor.t" },
            { "type": "tile", "entity": "light.desk" },
            { "type": "tile", "entity": "sensor.h" },
        ]}]}),
    );
    view.borrow_mut().apply(Update::States(vec![
        ("sensor.t".into(), state("21", "Purifier Temperature")),
        ("sensor.h".into(), state("60", "Purifier Humidity")),
        ("light.desk".into(), state("on", "Desk")),
    ]));
    let names = || -> Vec<String> {
        tiles(&window, 0, 0)
            .iter()
            .map(|t| t.name.to_string())
            .collect()
    };
    assert_eq!(names(), ["Temperature", "Desk", "Humidity"]);

    // Only the temperature reports, but the humidity on its own row loses the shared word too.
    view.borrow_mut().apply(Update::States(vec![(
        "sensor.t".into(),
        state("21", "Kitchen Temperature"),
    )]));
    assert_eq!(
        names(),
        ["Kitchen Temperature", "Desk", "Purifier Humidity"]
    );
}

#[test]
fn pages_slint_has_not_built_catch_up_when_they_come_near() {
    let (window, view, _receiver) = setup();
    let page = |id: &str| json!({ "cards": [{ "type": "tile", "entity": id, "name": id }] });
    layout(
        &view,
        json!({ "views": [page("light.a"), page("light.b"), page("fan.c")] }),
    );
    show(&window);
    view.borrow_mut().apply(Update::States(vec![
        ("light.a".into(), state("on", "A")),
        ("light.b".into(), state("on", "B")),
        (
            "fan.c".into(),
            with_attributes("on", json!({ "percentage": 50 })),
        ),
    ]));
    let on = |page: usize| tiles(&window, page, 0)[0].on;
    let moving = |page: usize| window.get_pages().row_data(page).unwrap().moving;

    // The first page and its neighbour are built; the third waits, though its fan spins already.
    assert!(on(0) && on(1));
    assert!(!on(2));
    assert!(moving(2));

    window.invoke_show_page(1);
    i_slint_backend_testing::mock_elapsed_time(std::time::Duration::ZERO);
    assert!(on(2));
}

#[test]
fn each_page_carries_its_view_title() {
    let (window, view, _receiver) = setup();
    layout(
        &view,
        json!({ "views": [
            { "title": "Home", "cards": [{ "type": "tile", "entity": "light.a" }] },
            { "cards": [{ "type": "tile", "entity": "light.b" }] },
        ]}),
    );
    let titles: Vec<String> = window
        .get_pages()
        .iter()
        .map(|page| page.title.to_string())
        .collect();
    assert_eq!(titles, ["Home", ""]);
}
