mod layout;

use super::*;
use serde_json::json;

fn load(text: &str) -> Value {
    serde_json::from_str(text).unwrap()
}

fn tile(entity_id: &str, name: Option<&str>, action: TapAction) -> Card {
    Card::Tile(Tile {
        entity_id: entity_id.into(),
        name: name.map(Into::into),
        icon: None,
        action,
        trend_hours: None,
        vertical: false,
        color: None,
    })
}

fn ids(section: &Section) -> Vec<&str> {
    section.cards.iter().flat_map(Card::entity_ids).collect()
}

fn actions(section: &Section) -> Vec<TapAction> {
    section
        .cards
        .iter()
        .map(|card| match card {
            Card::Tile(tile) => tile.action.clone(),
            other => panic!("not a tile: {other:?}"),
        })
        .collect()
}

#[test]
fn masonry_view_is_one_untitled_section() {
    let layout = parse_layout(&load(include_str!(
        "../../../tests/dashboards/masonry.json"
    )))
    .unwrap();
    assert_eq!(
        layout.pages[0].sections,
        vec![Section {
            title: None,
            large_title: false,
            cards: vec![
                tile("light.kitchen", Some("Kitchen"), TapAction::Toggle),
                tile("switch.fan_plug", None, TapAction::Toggle),
                tile("light.bedroom", None, TapAction::Toggle),
                Card::Weather(WeatherCard {
                    entity_id: "weather.home".into(),
                    name: None,
                }),
                tile("sensor.temperature", None, TapAction::MoreInfo),
            ],
            places: vec![Place::new(COLUMNS, false, false); 5],
        }]
    );
}

#[test]
fn sections_view_splits_on_headings_and_drops_empty_sections() {
    let layout = parse_layout(&load(include_str!(
        "../../../tests/dashboards/sections.json"
    )))
    .unwrap();
    let titles: Vec<_> = layout.pages[0]
        .sections
        .iter()
        .map(|s| s.title.as_deref())
        .collect();
    assert_eq!(titles, vec![Some("Lights"), Some("Climate"), None]);
    let large: Vec<_> = layout.pages[0]
        .sections
        .iter()
        .map(|s| s.large_title)
        .collect();
    assert_eq!(large, vec![true, false, false]);
    assert_eq!(
        ids(&layout.pages[0].sections[0]),
        vec!["light.lamp", "light.ceiling"]
    );
    assert_eq!(ids(&layout.pages[0].sections[1]), vec!["climate.hall"]);
    assert_eq!(ids(&layout.pages[0].sections[2]), vec!["fan.office"]);
}

#[test]
fn containers_flatten_into_current_section() {
    let layout =
        parse_layout(&load(include_str!("../../../tests/dashboards/nested.json"))).unwrap();
    assert_eq!(layout.pages[0].sections.len(), 1);
    assert_eq!(
        ids(&layout.pages[0].sections[0]),
        vec![
            "light.a",
            "switch.b",
            "input_boolean.c",
            "automation.d",
            "light.e"
        ]
    );
    assert!(
        actions(&layout.pages[0].sections[0])
            .iter()
            .all(|a| *a == TapAction::Toggle)
    );
}

#[test]
fn entities_card_reads_strings_and_objects_and_skips_rows() {
    let layout = parse_layout(&load(include_str!(
        "../../../tests/dashboards/entities_card.json"
    )))
    .unwrap();
    assert_eq!(
        layout.pages[0].sections[0].cards,
        vec![
            tile("light.hall", None, TapAction::Toggle),
            tile("switch.heater", Some("Heater"), TapAction::Toggle),
            tile("sensor.humidity", None, TapAction::Toggle),
        ]
    );
}

#[test]
fn tap_actions() {
    let layout = parse_layout(&load(include_str!(
        "../../../tests/dashboards/tap_actions.json"
    )))
    .unwrap();
    assert_eq!(
        actions(&layout.pages[0].sections[0]),
        vec![
            TapAction::Toggle,
            TapAction::Call {
                domain: "scene".into(),
                service: "turn_on".into(),
                target: json!({"entity_id": "scene.movie"}),
                data: json!({"transition": 2}),
            },
            TapAction::Call {
                domain: "script".into(),
                service: "turn_on".into(),
                target: json!({}),
                data: json!({"entity_id": "script.c"}),
            },
            TapAction::None,
            TapAction::MoreInfo,
            TapAction::None,
            TapAction::Call {
                domain: "light".into(),
                service: "toggle".into(),
                target: json!({}),
                data: json!({}),
            },
            TapAction::None,
        ]
    );
}

#[test]
fn heading_after_tiles_starts_a_new_section() {
    let config = json!({"views": [{"type": "sections", "sections": [{"cards": [
        {"type": "tile", "entity": "light.a"},
        {"type": "heading", "heading": "Lights"},
        {"type": "tile", "entity": "light.b"}
    ]}]}]});
    let layout = parse_layout(&config).unwrap();
    let titles: Vec<_> = layout.pages[0]
        .sections
        .iter()
        .map(|s| s.title.as_deref())
        .collect();
    assert_eq!(titles, vec![None, Some("Lights")]);
    assert_eq!(ids(&layout.pages[0].sections[0]), vec!["light.a"]);
    assert_eq!(ids(&layout.pages[0].sections[1]), vec!["light.b"]);
}

#[test]
fn entity_ids_not_shaped_like_ha_ids_are_skipped() {
    let bad = [
        "light",
        "light.",
        ".desk",
        "light.desk.lamp",
        "Light.desk",
        "light.Desk",
        "light.de-sk",
        "light.de sk",
        "_light.desk",
        "light_.desk",
        "light._desk",
        "light.desk_",
        "",
    ];
    let mut cards: Vec<Value> = bad
        .iter()
        .map(|id| json!({"type": "tile", "entity": id}))
        .collect();
    cards.push(json!({"type": "entities", "entities": bad}));
    cards.push(json!({"type": "tile", "entity": "light.desk_2"}));
    cards.push(json!({"type": "entities", "entities": ["switch.fan", {"entity": "x.Y"}]}));
    let layout = parse_layout(&json!({"views": [{"cards": cards}]})).unwrap();
    assert_eq!(
        ids(&layout.pages[0].sections[0]),
        vec!["light.desk_2", "switch.fan"]
    );
}

#[test]
fn confirmation_makes_an_action_do_nothing() {
    let action = |extra: Value| {
        let mut tap = json!({"action": "perform-action", "perform_action": "lock.unlock"});
        if let Value::Object(extra) = extra {
            tap.as_object_mut().unwrap().extend(extra);
        }
        let config = json!({"views": [{"cards": [
            {"type": "tile", "entity": "lock.door", "tap_action": tap}
        ]}]});
        actions(&parse_layout(&config).unwrap().pages[0].sections[0])[0].clone()
    };
    assert_eq!(action(json!({"confirmation": true})), TapAction::None);
    assert_eq!(
        action(json!({"confirmation": {"text": "Sure?"}})),
        TapAction::None
    );
    assert_eq!(
        action(json!({"action": "toggle", "confirmation": true})),
        TapAction::None
    );
    assert!(matches!(
        action(json!({"confirmation": false})),
        TapAction::Call { .. }
    ));
    assert!(matches!(action(json!({})), TapAction::Call { .. }));
}

#[test]
fn strategy_dashboard_is_an_error() {
    let config = load(include_str!("../../../tests/dashboards/strategy.json"));
    assert_eq!(parse_layout(&config), Err(LayoutError::Strategy));
}

#[test]
fn every_view_is_a_page_in_order() {
    let config = json!({"views": [
        {"title": "Home", "cards": [{"type": "tile", "entity": "light.a"}]},
        42,
        {"type": "sections", "sections": [{"cards": [
            {"type": "tile", "entity": "switch.b"},
            {"type": "tile", "entity": "light.a"},
        ]}]},
        {"title": "Empty", "cards": []},
    ]});
    let layout = parse_layout(&config).unwrap();
    assert_eq!(layout.pages.len(), 3);
    assert_eq!(ids(&layout.pages[0].sections[0]), vec!["light.a"]);
    assert_eq!(
        ids(&layout.pages[1].sections[0]),
        vec!["switch.b", "light.a"]
    );
    assert!(layout.pages[2].sections.is_empty());
    let titles: Vec<&str> = layout.pages.iter().map(|p| p.title.as_str()).collect();
    assert_eq!(titles, ["Home", "", "Empty"]);
    assert_eq!(layout.entity_ids(), vec!["light.a", "switch.b"]);
}

#[test]
fn missing_or_empty_views_is_an_error() {
    let config = load(include_str!("../../../tests/dashboards/no_views.json"));
    assert_eq!(parse_layout(&config), Err(LayoutError::NoViews));
    assert_eq!(parse_layout(&json!({})), Err(LayoutError::NoViews));
    assert_eq!(parse_layout(&json!("junk")), Err(LayoutError::NoViews));
    assert_eq!(
        parse_layout(&json!({"views": [42]})),
        Err(LayoutError::NoViews)
    );
}

#[test]
fn entity_ids_are_sorted_and_deduplicated() {
    let section = |cards: Vec<Card>| Section {
        title: None,
        large_title: false,
        places: vec![Place::new(COLUMNS, false, false); cards.len()],
        cards,
    };
    let layout = Layout {
        pages: vec![
            Page {
                title: String::new(),
                sections: vec![section(vec![
                    tile("switch.b", None, TapAction::None),
                    tile("light.a", None, TapAction::None),
                ])],
            },
            Page {
                title: String::new(),
                sections: vec![section(vec![tile("switch.b", None, TapAction::Toggle)])],
            },
        ],
    };
    assert_eq!(layout.entity_ids(), vec!["light.a", "switch.b"]);
}
