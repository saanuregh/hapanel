//! Keeps the window's models in step with client updates, changing only the rows whose data
//! changed so little is redrawn, and turns taps, long-presses and sheet controls into commands.

mod cards;
mod extras;
mod group;
mod refresh;
mod sheets;

use std::cell::RefCell;
use std::collections::HashMap;
use std::rc::{Rc, Weak as RcWeak};
use std::time::Duration;

use chrono::{DateTime, Local, Timelike};
use serde_json::json;
use slint::{ComponentHandle, ModelRc, SharedString, VecModel, Weak};
use tokio::sync::mpsc::Sender;

use crate::backdrop;
use crate::client::{Command, ConnectionState, Update};
use crate::dashboard::{Card, Layout, LayoutError, Section, TapAction};
use crate::entities::EntityState;
use crate::history::Point;
use crate::look;
use crate::sheet::Swatch;
use crate::weather_view::Forecasts;
use crate::{Actions, Backdrop, CardData, PageData, PanelWindow, RowData, SectionData};

/// How long history is kept beyond the longest trend graph: the sheet shows a day.
const SHEET_HOURS: u32 = 24;
const SEGMENT_COLORS: [u32; 6] = [0xa594ff, 0x36c2d8, 0xf5b14a, 0xff6b8b, 0x4cd68a, 0xc27cff];

/// The colour of the `index`th distribution segment or calendar, cycling through the palette.
fn segment_color(index: usize) -> slint::Color {
    look::hex(SEGMENT_COLORS[index % SEGMENT_COLORS.len()])
}

enum Target {
    Entity {
        entity_id: String,
        name: Option<String>,
    },
    Weather {
        page: usize,
        section: usize,
        card: usize,
    },
}

struct OpenSheet {
    target: Target,
    swatches: Vec<Swatch>,
    history: bool,
}

struct SectionModels {
    rows: Rc<VecModel<RowData>>,
    /// Per row, its cells; a refresh sets only the cells that changed.
    cells: Vec<Rc<VecModel<CardData>>>,
}

struct PageModels {
    sections: Rc<VecModel<SectionData>>,
    models: Vec<SectionModels>,
    /// Changed while Slint had not built the page; refreshed when it is built (`refresh.rs`).
    stale: bool,
}

pub struct View {
    window: Weak<PanelWindow>,
    commands: Sender<Command>,
    layout: Option<Layout>,
    states: HashMap<String, EntityState>,
    history: HashMap<String, Vec<Point>>,
    forecasts: Forecasts,
    pages: Vec<PageModels>,
    pages_model: Rc<VecModel<PageData>>,
    /// How many `Update::Layout`s were applied; stamped on every tap so the client can drop taps
    /// aimed at a layout it has already replaced.
    layout_generation: u64,
    sheet: Option<OpenSheet>,
    refresh: slint::Timer,
    extras: extras::Extras,
    /// Steps the media cards' progress bars once a second while one plays on the current page.
    progress: slint::Timer,
    /// The view itself, for timers it starts after `install`.
    this: RcWeak<RefCell<View>>,
    /// Where everything the view draws reads the time (`View::set_clock`).
    clock: fn() -> DateTime<Local>,
}

impl View {
    /// Sets the clock the view and the `Clock` global read, so tests and screenshots can fix the
    /// time instead of racing it.
    pub fn set_clock(&mut self, clock: fn() -> DateTime<Local>) {
        self.clock = clock;
    }

    fn local_now(&self) -> DateTime<Local> {
        (self.clock)()
    }

    fn today(&self) -> chrono::NaiveDate {
        self.local_now().date_naive()
    }

    /// Unix time in seconds.
    fn now(&self) -> f64 {
        self.local_now().timestamp_millis() as f64 / 1000.0
    }

    /// Creates the view and connects the window's callbacks to it; a full command channel drops
    /// the command rather than block the UI.
    pub fn install(window: &PanelWindow, commands: Sender<Command>) -> Rc<RefCell<View>> {
        let view = Rc::new(RefCell::new(View {
            window: window.as_weak(),
            commands,
            layout: None,
            states: HashMap::new(),
            history: HashMap::new(),
            forecasts: Forecasts::new(),
            pages: Vec::new(),
            pages_model: Rc::new(VecModel::default()),
            layout_generation: 0,
            sheet: None,
            refresh: slint::Timer::default(),
            extras: extras::Extras::default(),
            progress: slint::Timer::default(),
            this: RcWeak::new(),
            clock: Local::now,
        }));
        view.borrow_mut().this = Rc::downgrade(&view);
        let weak = Rc::downgrade(&view);
        crate::strip::start(
            window,
            Rc::new(move || match weak.upgrade() {
                Some(view) => view
                    .try_borrow()
                    .map_or_else(|_| Local::now(), |v| v.local_now()),
                None => Local::now(),
            }),
        );
        let on = |f: fn(&mut View, i32, i32, i32)| {
            let view = view.clone();
            move |p: i32, s: i32, c: i32| f(&mut view.borrow_mut(), p, s, c)
        };
        let v = view.clone();
        window.on_page_changed(move |page| v.borrow_mut().page_changed(page));
        let actions = window.global::<Actions>();
        actions.on_tapped(on(View::tapped));
        actions.on_held(on(View::held));
        let v = view.clone();
        actions.on_entity_held(move |entity| v.borrow_mut().open_entity(entity.as_str(), None));
        let v = view.clone();
        actions.on_sheet_closed(move || v.borrow_mut().sheet = None);
        let v = view.clone();
        actions.on_card_action(move |page, section, card, name, value| {
            v.borrow_mut()
                .card_action(page, section, card, name.as_str(), value.as_str());
        });
        let v = view.clone();
        actions.on_sheet_toggle(move || v.borrow_mut().sheet_call("toggle", json!({})));
        let v = view.clone();
        actions.on_sheet_level(move |level| v.borrow_mut().sheet_level(level));
        let v = view.clone();
        actions.on_sheet_preset(move |index| v.borrow_mut().sheet_preset(index));
        let v = view.clone();
        actions.on_sheet_swatch(move |index| v.borrow_mut().sheet_swatch(index));
        // Graphs slide with time and "changed 5 min ago" ages even when nothing reports.
        let weak = Rc::downgrade(&view);
        view.borrow().refresh.start(
            slint::TimerMode::Repeated,
            Duration::from_secs(60),
            move || {
                if let Some(view) = weak.upgrade() {
                    view.borrow_mut().refresh_all();
                }
            },
        );
        view
    }

    fn window(&self) -> Option<PanelWindow> {
        self.window.upgrade()
    }

    fn send(&self, command: Command) {
        if let Err(error) = self.commands.try_send(command) {
            eprintln!("hapanel: dropped a command, the client is busy or gone: {error}");
        }
    }

    pub fn apply(&mut self, update: Update) {
        let Some(window) = self.window() else {
            return;
        };
        match update {
            Update::Connection(state) => window.set_status(status_text(state).into()),
            Update::Layout(layout) => {
                self.layout_generation += 1;
                self.show_layout(layout, &window);
            }
            Update::States(changes) => {
                let time = self.now();
                let mut touched = Vec::new();
                for (id, state) in changes {
                    match state {
                        Some(state) => {
                            if let Some(points) = self.history.get_mut(&id) {
                                let time = if state.last_changed > 0.0 {
                                    state.last_changed
                                } else {
                                    time
                                };
                                if points.last().is_none_or(|p| p.state != state.state) {
                                    points.push(Point {
                                        time,
                                        state: state.state.clone(),
                                    });
                                }
                            }
                            self.states.insert(id.clone(), state);
                        }
                        None => {
                            self.states.remove(&id);
                        }
                    }
                    touched.push(id);
                }
                self.refresh_entities(&touched);
                self.update_progress();
            }
            Update::History(entities) => {
                let ids: Vec<String> = entities.iter().map(|(id, _)| id.clone()).collect();
                for (id, points) in entities {
                    // A shorter answer (a sheet's day after a two-day trend, or the other way
                    // round) keeps the older points it doesn't cover.
                    let merged = match (self.history.remove(&id), points.first()) {
                        (Some(old), Some(first)) => {
                            let first = first.time;
                            old.into_iter()
                                .filter(|p| p.time < first)
                                .chain(points)
                                .collect()
                        }
                        (old, _) => old.filter(|_| points.is_empty()).unwrap_or(points),
                    };
                    self.history.insert(id, merged);
                }
                self.trim_history();
                if let Some(sheet) = &mut self.sheet
                    && let Target::Entity { entity_id, .. } = &sheet.target
                {
                    sheet.history |= ids.contains(entity_id);
                }
                self.refresh_entities(&ids);
            }
            Update::Forecast {
                entity_id,
                kind,
                entries,
            } => {
                self.forecasts.insert((entity_id.clone(), kind), entries);
                self.refresh_entities(&[entity_id]);
            }
            Update::CalendarEvents { entity_id, events } => {
                self.calendar_events(entity_id, &events);
            }
            Update::TodoItems { entity_id, items } => self.todo_items(entity_id, &items),
            Update::Art {
                entity_id,
                url,
                bytes,
            } => self.album_art(entity_id, url, &bytes),
        }
        self.show_sky(&window);
    }

    /// Sets the page's sky from the sun and the dashboard's first weather card.
    fn show_sky(&self, window: &PanelWindow) {
        let weather = self
            .layout
            .iter()
            .flat_map(|layout| &layout.pages)
            .flat_map(|page| &page.sections)
            .flat_map(|section| &section.cards)
            .find_map(|card| match card {
                Card::Weather(weather) => Some(weather.entity_id.as_str()),
                _ => None,
            });
        let condition = weather
            .and_then(|id| self.states.get(id))
            .map(|s| s.state.as_str());
        let sky = backdrop::sky(
            condition,
            self.states.get("sun.sun"),
            self.local_now().hour(),
        );
        let (top, middle, glow) = backdrop::colors(sky);
        let global = window.global::<Backdrop>();
        global.set_top(top);
        global.set_middle(middle);
        global.set_glow(glow);
        global.set_night(sky == backdrop::Sky::Night);
    }

    fn show_layout(&mut self, layout: Result<Layout, LayoutError>, window: &PanelWindow) {
        self.pages.clear();
        match layout {
            Ok(layout) => {
                window.set_message(SharedString::new());
                self.layout = Some(layout);
                let pages: Vec<PageData> = (0..self.page_count())
                    .map(|p| {
                        let models: Vec<SectionModels> = (0..self.section_count(p))
                            .map(|s| self.section_models(p, s))
                            .collect();
                        let sections: Vec<SectionData> = models
                            .iter()
                            .enumerate()
                            .map(|(s, m)| self.section_data(p, s, m))
                            .collect();
                        let sections = Rc::new(VecModel::from(sections));
                        self.pages.push(PageModels {
                            sections: sections.clone(),
                            models,
                            stale: false,
                        });
                        PageData {
                            title: self
                                .layout
                                .as_ref()
                                .and_then(|layout| layout.pages.get(p))
                                .map_or_else(SharedString::new, |page| page.title.as_str().into()),
                            sections: sections.into(),
                            moving: self.moving(p),
                        }
                    })
                    .collect();
                self.pages_model = Rc::new(VecModel::from(pages));
                window.set_pages(self.pages_model.clone().into());
            }
            Err(error) => {
                window.set_message(format!("This dashboard cannot be shown: {error}.").into());
                self.layout = None;
                self.pages_model = Rc::new(VecModel::default());
                window.set_pages(ModelRc::default());
            }
        }
        if self.sheet.take().is_some() {
            window.set_sheet_open(false);
        }
        // Keeps the current page when it still exists; fewer views move it back to a real page.
        // Not `show-page`: a reload is not a touch.
        window.invoke_keep_page();
        self.extras_layout_changed();
    }

    fn page_count(&self) -> usize {
        self.layout.as_ref().map_or(0, |l| l.pages.len())
    }

    fn section_count(&self, page: usize) -> usize {
        self.layout
            .as_ref()
            .map_or(0, |l| l.pages[page].sections.len())
    }

    fn section(&self, page: usize, section: usize) -> Option<&Section> {
        self.layout.as_ref()?.pages.get(page)?.sections.get(section)
    }

    fn section_models(&self, page: usize, section: usize) -> SectionModels {
        let cells: Vec<Rc<VecModel<CardData>>> = self
            .rows(page, section)
            .into_iter()
            .map(|row| Rc::new(VecModel::from(row)))
            .collect();
        let rows = cells
            .iter()
            .map(|cells| RowData {
                cells: cells.clone().into(),
            })
            .collect::<Vec<_>>();
        SectionModels {
            rows: Rc::new(VecModel::from(rows)),
            cells,
        }
    }

    fn section_data(&self, page: usize, section: usize, models: &SectionModels) -> SectionData {
        let Some(found) = self.section(page, section) else {
            return SectionData::default();
        };
        SectionData {
            title: found.title.clone().unwrap_or_default().into(),
            large: found.large_title,
            subtitle: self.subtitle(found).into(),
            rows: models.rows.clone().into(),
        }
    }

    /// Drops history older than any graph shows, keeping the value held at the cut.
    fn trim_history(&mut self) {
        let longest = self
            .layout
            .as_ref()
            .map(Layout::trends)
            .unwrap_or_default()
            .into_iter()
            .map(|(_, hours)| hours)
            .chain([SHEET_HOURS])
            .max()
            .unwrap_or(SHEET_HOURS);
        let cut = self.now() - f64::from(longest + 1) * 3600.0;
        for points in self.history.values_mut() {
            let older = points.iter().take_while(|p| p.time < cut).count();
            points.drain(..older.saturating_sub(1));
        }
    }

    /// Whether something on the page moves by itself, so the ambient timer must run there.
    fn moving(&self, page: usize) -> bool {
        self.layout
            .as_ref()
            .and_then(|l| l.pages.get(page))
            .is_some_and(|page| {
                page.cards().any(|card| match card {
                    Card::Tile(t) => look::spin(&t.entity_id, self.states.get(&t.entity_id)) > 0.0,
                    Card::Weather(_)
                    | Card::Distribution(_)
                    | Card::Clock(_)
                    | Card::Media(_)
                    | Card::Calendar(_)
                    | Card::Todo(_) => false,
                })
            })
    }

    fn tile_at(&self, page: i32, section: i32, card: i32) -> Option<&Card> {
        let (p, s, c) = (
            usize::try_from(page).ok()?,
            usize::try_from(section).ok()?,
            usize::try_from(card).ok()?,
        );
        self.section(p, s)?.cards.get(c)
    }

    fn tapped(&mut self, page: i32, section: i32, card: i32) {
        match self.tile_at(page, section, card) {
            Some(Card::Tile(tile)) if tile.action == TapAction::MoreInfo => {
                self.held(page, section, card);
            }
            Some(Card::Tile(_)) => self.send(Command::Tap {
                generation: self.layout_generation,
                page: page as usize,
                section: section as usize,
                card: card as usize,
            }),
            Some(_) => self.held(page, section, card),
            None => {}
        }
    }

    fn held(&mut self, page: i32, section: i32, card: i32) {
        match self.tile_at(page, section, card) {
            Some(Card::Tile(tile)) => {
                let id = tile.entity_id.clone();
                let name = self.shown_name(page as usize, section as usize, card as usize);
                self.open_entity(&id, name);
            }
            Some(Card::Weather(_)) => {
                self.sheet = Some(OpenSheet {
                    target: Target::Weather {
                        page: page as usize,
                        section: section as usize,
                        card: card as usize,
                    },
                    swatches: Vec::new(),
                    history: true,
                });
                self.show_sheet();
            }
            _ => {}
        }
    }
}

fn status_text(state: ConnectionState) -> String {
    match state {
        ConnectionState::Connecting => "Connecting…".into(),
        ConnectionState::Connected => String::new(),
        ConnectionState::AuthFailed => "Token refused".into(),
        ConnectionState::Retrying { seconds } => format!("Offline · retrying in {seconds} s"),
    }
}
