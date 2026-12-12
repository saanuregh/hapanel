//! Draws the panel into a PNG with the software renderer at portrait size (1080 × 2246), from
//! data captured from Home Assistant, to review the UI off-screen:
//!
//! `cargo run --example screenshot -- <dir> <out.png> [entity_id | weather | stats | held:page,section,card | page:N | action:page,section,card,name,value] [seconds]`
//!
//! `<dir>` holds `config.json` (a `lovelace/config` result), `states.json` (a `get_states`
//! result), `history.json` (a `history/history_during_period` result) and `forecasts.json`
//! (`{entity_id: {kind: forecast event}}`). Optional: `lists.json` (`{entity_id: event body}` of
//! a `calendar/event/subscribe` or `todo/item/subscribe` event) and `art/<entity_id>.jpg` or `.png`
//! (a media player's album art). The optional entity opens its detail sheet; `seconds`
//! is how long animations run before the picture (default 3). With `SCREENSHOT_NOW` set to an
//! RFC 3339 time, the panel reads that time instead of the clock (examples/screens.py sets it).

use std::cell::Cell;
use std::rc::Rc;
use std::time::Duration;

use hapanel::client::Update;
use hapanel::dashboard::{ForecastKind, parse_layout};
use hapanel::entities::EntityState;
use hapanel::view::View;
use serde_json::Value;
use slint::platform::software_renderer::{
    MinimalSoftwareWindow, PremultipliedRgbaColor, RepaintBufferType,
};
use slint::platform::{Platform, WindowAdapter, WindowEvent};
use slint::{ComponentHandle, PhysicalSize};

const WIDTH: u32 = 1080;
const HEIGHT: u32 = 2246;

struct Offscreen {
    window: Rc<MinimalSoftwareWindow>,
    clock: Rc<Cell<Duration>>,
}

impl Platform for Offscreen {
    fn create_window_adapter(&self) -> Result<Rc<dyn WindowAdapter>, slint::PlatformError> {
        Ok(self.window.clone())
    }

    fn duration_since_start(&self) -> Duration {
        self.clock.get()
    }
}

fn read(dir: &std::path::Path, name: &str) -> Value {
    let path = dir.join(name);
    let text = std::fs::read_to_string(&path).unwrap_or_else(|e| panic!("{}: {e}", path.display()));
    serde_json::from_str(&text).unwrap_or_else(|e| panic!("{}: {e}", path.display()))
}

/// The time in `SCREENSHOT_NOW`, read once; the system clock without it.
fn now() -> chrono::DateTime<chrono::Local> {
    static FIXED: std::sync::OnceLock<Option<chrono::DateTime<chrono::Local>>> =
        std::sync::OnceLock::new();
    let fixed = FIXED.get_or_init(|| {
        let text = std::env::var("SCREENSHOT_NOW").ok()?;
        let time = chrono::DateTime::parse_from_rfc3339(&text)
            .unwrap_or_else(|e| panic!("SCREENSHOT_NOW={text:?}: {e}"));
        Some(time.with_timezone(&chrono::Local))
    });
    fixed.unwrap_or_else(chrono::Local::now)
}

fn seconds(text: Option<&str>) -> f64 {
    text.and_then(|t| chrono::DateTime::parse_from_rfc3339(t).ok())
        .map_or(0.0, |t| t.timestamp_millis() as f64 / 1000.0)
}

fn main() {
    let args: Vec<String> = std::env::args().collect();
    let (dir, out) = match &args[..] {
        [_, dir, out, ..] => (std::path::Path::new(dir), out),
        _ => panic!("usage: see the header of examples/screenshot.rs"),
    };
    let sheet = args.get(3).filter(|a| !a.is_empty());
    let run_for: f64 = args.get(4).and_then(|s| s.parse().ok()).unwrap_or(3.0);

    let window = MinimalSoftwareWindow::new(RepaintBufferType::NewBuffer);
    let clock = Rc::new(Cell::new(Duration::ZERO));
    slint::platform::set_platform(Box::new(Offscreen {
        window: window.clone(),
        clock: clock.clone(),
    }))
    .unwrap();
    window.set_size(PhysicalSize::new(WIDTH, HEIGHT));
    window.dispatch_event(WindowEvent::ScaleFactorChanged { scale_factor: 2.5 });

    let panel = hapanel::PanelWindow::new().unwrap();
    panel.show().unwrap();
    let (commands, _receiver) = tokio::sync::mpsc::channel(64);
    let view = View::install(&panel, commands);
    view.borrow_mut().set_clock(now);
    let apply = |update| view.borrow_mut().apply(update);

    let layout = parse_layout(&read(dir, "config.json"));
    let ids = layout.as_ref().map(|l| l.entity_ids()).unwrap_or_default();
    apply(Update::Layout(layout));
    let all_states = read(dir, "states.json");
    let states = all_states
        .as_array()
        .into_iter()
        .flatten()
        .filter_map(|s| {
            let id = s.get("entity_id")?.as_str()?.to_owned();
            ids.contains(&id).then(|| {
                let state = EntityState {
                    state: s.get("state")?.as_str()?.to_owned(),
                    attributes: s.get("attributes")?.as_object()?.clone(),
                    last_changed: seconds(s.get("last_changed").and_then(Value::as_str)),
                };
                Some((id, Some(state)))
            })?
        })
        .collect();
    apply(Update::States(states));
    let history = hapanel::history::parse(&read(dir, "history.json"));
    apply(Update::History(history.clone()));
    for (entity_id, kinds) in read(dir, "forecasts.json")
        .as_object()
        .into_iter()
        .flatten()
    {
        for event in kinds.as_object().into_iter().flatten().map(|(_, e)| e) {
            if let Some((kind, entries)) = hapanel::weather::parse(event) {
                let _: ForecastKind = kind;
                apply(Update::Forecast {
                    entity_id: entity_id.clone(),
                    kind,
                    entries,
                });
            }
        }
    }

    if dir.join("lists.json").exists() {
        for (entity_id, body) in read(dir, "lists.json").as_object().into_iter().flatten() {
            let entity_id = entity_id.clone();
            apply(if entity_id.starts_with("todo.") {
                Update::TodoItems {
                    entity_id,
                    items: body.clone(),
                }
            } else {
                Update::CalendarEvents {
                    entity_id,
                    events: body.clone(),
                }
            });
        }
    }
    for id in &ids {
        let found = ["jpg", "png"]
            .iter()
            .map(|extension| dir.join("art").join(format!("{id}.{extension}")))
            .find(|path| path.exists());
        // Shown only under the player's current picture, as from HA.
        let picture = all_states
            .as_array()
            .into_iter()
            .flatten()
            .find(|s| s.get("entity_id").and_then(Value::as_str) == Some(id.as_str()))
            .and_then(|s| {
                s.pointer("/attributes/entity_picture")?
                    .as_str()
                    .map(str::to_owned)
            });
        if let (Some(path), Some(url)) = (found, picture) {
            apply(Update::Art {
                entity_id: id.clone(),
                url,
                bytes: std::fs::read(&path).unwrap(),
            });
        }
    }

    let advance = |seconds: f64| {
        let steps = (seconds / 0.02).ceil() as u32;
        for _ in 0..steps {
            clock.set(clock.get() + Duration::from_millis(20));
            slint::platform::update_timers_and_animations();
        }
    };
    // Repeated elements are made, and their draw-in animations start, at their first frame.
    let mut pixels = vec![PremultipliedRgbaColor::default(); (WIDTH * HEIGHT) as usize];
    let frame = |pixels: &mut Vec<PremultipliedRgbaColor>| {
        window.request_redraw();
        window.draw_if_needed(|renderer| {
            renderer.render(pixels, WIDTH as usize);
        });
    };
    frame(&mut pixels);
    advance(0.5);
    let actions = panel.global::<hapanel::Actions>();
    match sheet.map(String::as_str) {
        Some("weather") => actions.invoke_held(0, 0, 0),
        Some("stats") => {
            panel.set_stats(
                std::rc::Rc::new(slint::VecModel::from(
                    demo_stats()
                        .into_iter()
                        .map(hapanel::stats_page::tile)
                        .collect::<Vec<_>>(),
                ))
                .into(),
            );
            // The stats page comes after the dashboard's pages.
            panel.invoke_show_page(panel.get_page_count() - 1);
        }
        Some(spec) if spec.starts_with("held:") => {
            let at: Vec<i32> = spec[5..]
                .split(',')
                .filter_map(|n| n.parse().ok())
                .collect();
            actions.invoke_held(at[0], at[1], at[2]);
            apply(Update::History(history));
        }
        Some(spec) if spec.starts_with("page:") => {
            panel.invoke_show_page(spec[5..].parse().unwrap());
        }
        Some(spec) if spec.starts_with("action:") => {
            let parts: Vec<&str> = spec[7..].split(',').collect();
            let at: Vec<i32> = parts[..3].iter().map(|n| n.parse().unwrap()).collect();
            panel.invoke_show_page(at[0]);
            // The page change resets the calendars; let it run before the action.
            advance(0.5);
            actions.invoke_card_action(at[0], at[1], at[2], parts[3].into(), parts[4].into());
        }
        Some(entity) => {
            actions.invoke_entity_held(entity.into());
            apply(Update::History(history));
        }
        None => {}
    }
    frame(&mut pixels);
    advance(run_for);
    frame(&mut pixels);
    let bytes: Vec<u8> = pixels
        .iter()
        .flat_map(|p| [p.red, p.green, p.blue])
        .collect();
    let file = std::fs::File::create(out).unwrap();
    let mut encoder = png::Encoder::new(std::io::BufWriter::new(file), WIDTH, HEIGHT);
    encoder.set_color(png::ColorType::Rgb);
    encoder.set_depth(png::BitDepth::Eight);
    // Unfiltered rows: a little larger, and screens.py reads them without decoding each byte.
    encoder.set_filter(png::Filter::NoFilter);
    encoder
        .write_header()
        .unwrap()
        .write_image_data(&bytes)
        .unwrap();
}

/// Sample readings that show every tone: a warm CPU, a weak signal and a charging battery.
fn demo_stats() -> Vec<hapanel::stats::Row> {
    let stats = hapanel::stats::Stats {
        cpu_percent: Some(14.0),
        memory_used_mib: Some(1840),
        memory_total_mib: Some(5526),
        cpu_celsius: Some(74.0),
        wifi_percent: Some(24),
        uptime_seconds: Some(3 * 86400 + 4 * 3600),
        app_memory_mib: Some(117),
    };
    let battery = hapanel::strip::Battery {
        percent: 82,
        charging: true,
        celsius: Some(33.0),
    };
    hapanel::stats::rows(&stats, Some(&battery), true)
}
