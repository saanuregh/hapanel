//! The media, calendar and to-do cards: what each draws, their controls, and what they keep
//! between updates (album art, each calendar's month and day, items ticked off).

use std::collections::HashMap;
use std::time::Duration;

use chrono::{Datelike, Days, Months, NaiveDate};
use serde_json::{Value, json};
use slint::{Color, Image, Rgba8Pixel, SharedPixelBuffer};

use super::{View, segment_color};
use crate::calendar::{self, Event};
use crate::client::Command;
use crate::dashboard::{CalendarCard, Card, MediaCard, Page, TodoCard};
use crate::look;
use crate::todo::{self, Item};
use crate::{CalendarData, DayCell, EventRow, MediaData, TodoData, TodoRow, art, format, media};

/// How far past today the calendar asks for events, for its "Next" list.
const AHEAD_DAYS: u64 = 60;
const UPCOMING: usize = 3;
/// How long a ticked item waits for HA's new list before it shows open again.
const TICK_SECONDS: f64 = 30.0;

struct Art {
    /// The `entity_picture` it was fetched from; shown only while the player still names it.
    url: String,
    image: Image,
    tint: Color,
}

/// The month a calendar card shows and its selected day; today's month and today by default.
#[derive(Clone, Copy, PartialEq)]
struct Shown {
    month: NaiveDate,
    selected: NaiveDate,
}

#[derive(Default)]
pub(super) struct Extras {
    art: HashMap<String, Art>,
    /// Each calendar entity's events in the current window.
    events: HashMap<String, Vec<Event>>,
    items: HashMap<String, Vec<Item>>,
    /// Per calendar card, by its entities; absent means today.
    shown: HashMap<Vec<String>, Shown>,
    /// (to-do list, item) ticked here, and when; cleared by HA's next list for it, a new
    /// layout, or after `TICK_SECONDS`, so a call that never landed doesn't stay ticked.
    ticked: HashMap<(String, String), f64>,
    /// The day the calendars last showed, to notice midnight.
    today: Option<NaiveDate>,
    /// The calendar window last asked of the client.
    window: Option<(String, String)>,
}

impl View {
    pub(super) fn calendar_events(&mut self, entity_id: String, events: &Value) {
        self.extras
            .events
            .insert(entity_id.clone(), calendar::parse(events));
        self.refresh_entities(&[entity_id]);
    }

    pub(super) fn todo_items(&mut self, entity_id: String, items: &Value) {
        let items = todo::parse(items);
        // This list answers every tick on it: a ticked item is now done or gone, or HA kept it.
        self.extras.ticked.retain(|(list, _), _| list != &entity_id);
        self.extras.items.insert(entity_id.clone(), items);
        self.refresh_entities(&[entity_id]);
    }

    /// The player's current `entity_picture`.
    fn picture(&self, entity_id: &str) -> Option<&str> {
        self.states.get(entity_id)?.text("entity_picture")
    }

    /// Decodes and shapes new album art; a picture that won't decode leaves the speaker icon.
    /// Art for a picture the player no longer names (a slow fetch for an earlier track) is dropped.
    pub(super) fn album_art(&mut self, entity_id: String, url: String, bytes: &[u8]) {
        if self.picture(&entity_id) != Some(url.as_str()) {
            return;
        }
        let shaped = Image::load_from_data(bytes, None)
            .ok()
            .and_then(|image| image.to_rgba8())
            .map(|pixels| art::shape(pixels.as_bytes(), pixels.width(), pixels.height()))
            .filter(|shaped| shaped.width > 0);
        let Some(shaped) = shaped else {
            eprintln!("hapanel: album art for {entity_id} could not be decoded");
            self.extras.art.remove(&entity_id);
            self.refresh_entities(&[entity_id]);
            return;
        };
        let [r, g, b] = shaped.tint;
        let pixels = SharedPixelBuffer::<Rgba8Pixel>::clone_from_slice(
            &shaped.rgba,
            shaped.width,
            shaped.height,
        );
        self.extras.art.insert(
            entity_id.clone(),
            Art {
                url,
                image: Image::from_rgba8(pixels),
                tint: Color::from_rgb_u8(r, g, b),
            },
        );
        self.refresh_entities(&[entity_id]);
    }

    pub(super) fn media_data(&self, card: &MediaCard) -> MediaData {
        let state = self.states.get(&card.entity_id);
        let playback = media::playback(state, self.now());
        let art = self
            .extras
            .art
            .get(&card.entity_id)
            .filter(|art| playback.active && self.picture(&card.entity_id) == Some(&art.url));
        MediaData {
            name: look::name(&card.entity_id, card.name.as_deref(), state).into(),
            title: playback.title.into(),
            artist: playback.artist.into(),
            active: playback.active,
            playing: playback.playing,
            state: look::value(&card.entity_id, state).0.into(),
            has_art: art.is_some(),
            art: art.map(|a| a.image.clone()).unwrap_or_default(),
            tint: art.map_or(Color::default(), |a| a.tint),
            position: playback.position.unwrap_or(-1.0),
        }
    }

    fn shown(&self, card: &CalendarCard) -> Shown {
        self.extras
            .shown
            .get(&card.entity_ids)
            .copied()
            .unwrap_or_else(|| Shown {
                month: calendar::first_of_month(self.today()),
                selected: self.today(),
            })
    }

    pub(super) fn calendar_data(&self, card: &CalendarCard) -> CalendarData {
        let shown = self.shown(card);
        let today = self.today();
        let mut events: Vec<Event> = Vec::new();
        for (index, entity_id) in card.entity_ids.iter().enumerate() {
            for event in self.extras.events.get(entity_id).into_iter().flatten() {
                events.push(Event {
                    calendar: index,
                    ..event.clone()
                });
            }
        }
        let start = calendar::grid_start(shown.month);
        let days: Vec<DayCell> = (0..calendar::grid_days(shown.month) as u64)
            .filter_map(|i| start.checked_add_days(Days::new(i)))
            .map(|day| {
                let mut calendars: Vec<usize> = calendar::on_day(&events, day)
                    .iter()
                    .map(|event| event.calendar)
                    .collect();
                calendars.sort_unstable();
                calendars.dedup();
                DayCell {
                    number: day.day().to_string().into(),
                    in_month: day.month() == shown.month.month(),
                    today: day == today,
                    selected: day == shown.selected,
                    dots: format::model(calendars.into_iter().map(segment_color).collect()),
                }
            })
            .collect();
        let row = |event: &Event, with_date: bool| {
            let entity_id = &card.entity_ids[event.calendar];
            let name = look::name(entity_id, None, self.states.get(entity_id));
            EventRow {
                summary: event.summary.clone().into(),
                detail: calendar::detail(event, &name, with_date).into(),
                color: segment_color(event.calendar),
            }
        };
        let on_selected: Vec<EventRow> = calendar::on_day(&events, shown.selected)
            .into_iter()
            .map(|event| row(event, false))
            .collect();
        let upcoming: Vec<EventRow> = if shown.selected == today {
            calendar::upcoming(&events, self.local_now(), UPCOMING)
                .into_iter()
                .map(|event| row(event, true))
                .collect()
        } else {
            Vec::new()
        };
        let date = calendar::short_date(shown.selected).to_uppercase();
        CalendarData {
            month: shown.month.format("%B %Y").to_string().into(),
            days: format::model(days),
            heading: if shown.selected == today {
                format!("TODAY · {date}")
            } else {
                date
            }
            .into(),
            events: format::model(on_selected),
            upcoming: format::model(upcoming),
        }
    }

    pub(super) fn todo_data(&self, card: &TodoCard) -> TodoData {
        let now = self.local_now();
        let rows: Vec<TodoRow> = self
            .extras
            .items
            .get(&card.entity_id)
            .into_iter()
            .flatten()
            .filter(|item| !item.done)
            .map(|item| {
                let (due, late) = item
                    .due
                    .as_ref()
                    .map(|due| todo::due_text(due, now))
                    .unwrap_or_default();
                TodoRow {
                    uid: item.uid.clone().into(),
                    summary: item.summary.clone().into(),
                    due: due.into(),
                    late,
                    ticked: self
                        .extras
                        .ticked
                        .contains_key(&(card.entity_id.clone(), item.uid.clone())),
                }
            })
            .collect();
        let open = rows.iter().filter(|row| !row.ticked).count();
        TodoData {
            // HA's name for the list, once its state has arrived.
            title: self
                .states
                .get(&card.entity_id)
                .map_or_else(
                    || "To-do".to_owned(),
                    |state| look::name(&card.entity_id, None, Some(state)),
                )
                .into(),
            open: if open == 0 {
                String::new()
            } else {
                format!("{open} open")
            }
            .into(),
            items: format::model(rows),
        }
    }

    /// A control inside a media, calendar or to-do card (`card-action` in ui/panel.slint).
    pub(super) fn card_action(
        &mut self,
        page: i32,
        section: i32,
        card: i32,
        name: &str,
        value: &str,
    ) {
        match (self.tile_at(page, section, card).cloned(), name) {
            (Some(Card::Media(media)), "media") => self.send(Command::Call {
                entity_id: media.entity_id,
                service: value.to_owned(),
                data: json!({}),
            }),
            (Some(Card::Calendar(calendar)), "month") => {
                let shown = self.shown(&calendar);
                let month = match value {
                    "-1" => shown.month.checked_sub_months(Months::new(1)),
                    _ => shown.month.checked_add_months(Months::new(1)),
                };
                if let Some(month) = month {
                    let selected = if month == calendar::first_of_month(self.today()) {
                        self.today()
                    } else {
                        month
                    };
                    self.extras
                        .shown
                        .insert(calendar.entity_ids.clone(), Shown { month, selected });
                    self.ask_calendar_window();
                    self.refresh_entities(&calendar.entity_ids);
                }
            }
            (Some(Card::Calendar(calendar)), "day") => {
                let shown = self.shown(&calendar);
                let days = calendar::grid_days(shown.month) as u64;
                let day = value
                    .parse::<u64>()
                    .ok()
                    .filter(|&i| i < days)
                    .and_then(|i| calendar::grid_start(shown.month).checked_add_days(Days::new(i)));
                if let Some(selected) = day {
                    self.extras
                        .shown
                        .insert(calendar.entity_ids.clone(), Shown { selected, ..shown });
                    self.refresh_entities(&calendar.entity_ids);
                }
            }
            (Some(Card::Todo(todo)), "done") => {
                let key = (todo.entity_id.clone(), value.to_owned());
                let time = self.now();
                if let std::collections::hash_map::Entry::Vacant(entry) =
                    self.extras.ticked.entry(key)
                {
                    entry.insert(time);
                    self.send(Command::Call {
                        entity_id: todo.entity_id.clone(),
                        service: "update_item".into(),
                        data: json!({ "item": value, "status": "completed" }),
                    });
                    self.refresh_entities(&[todo.entity_id]);
                }
            }
            _ => {}
        }
    }

    /// Back to today's month and day on every calendar: on a page change, and at midnight (the
    /// minute refresh notices the new day).
    pub(super) fn reset_calendars(&mut self, page_changed: bool) {
        let today = self.today();
        let new_day = self.extras.today.replace(today) != Some(today);
        let reset = new_day || (page_changed && !self.extras.shown.is_empty());
        if !reset {
            return;
        }
        let ids: Vec<String> = std::mem::take(&mut self.extras.shown)
            .into_keys()
            .flatten()
            .collect();
        self.ask_calendar_window();
        if !ids.is_empty() {
            self.refresh_entities(&ids);
        }
    }

    /// Asks the client for the days every calendar card shows, plus the next `AHEAD_DAYS` for
    /// the "Next" list, when that changed.
    pub(super) fn ask_calendar_window(&mut self) {
        let Some(layout) = &self.layout else {
            return;
        };
        let starts: Vec<NaiveDate> = layout
            .cards()
            .filter_map(|card| match card {
                Card::Calendar(calendar) => Some(calendar::grid_start(self.shown(calendar).month)),
                _ => None,
            })
            .collect();
        let (Some(&first), Some(&last)) = (starts.iter().min(), starts.iter().max()) else {
            return;
        };
        let end = (last + Days::new(42)).max(self.today() + Days::new(AHEAD_DAYS));
        let midnight = calendar::local_midnight;
        let (Some(start), Some(end)) = (midnight(first), midnight(end)) else {
            return;
        };
        let window = (start.to_rfc3339(), end.to_rfc3339());
        if self.extras.window.as_ref() != Some(&window) {
            self.extras.window = Some(window.clone());
            self.send(Command::CalendarWindow {
                start: window.0,
                end: window.1,
            });
        }
    }

    /// A new layout: the client dropped its calendar subscriptions, so ask again.
    pub(super) fn extras_layout_changed(&mut self) {
        self.extras.window = None;
        self.extras.shown.clear();
        self.extras.ticked.clear();
        self.extras.today = Some(self.today());
        self.ask_calendar_window();
        self.update_progress();
    }

    /// Shows open again the items ticked over `TICK_SECONDS` ago that HA's list never answered:
    /// the call was refused or lost. Run by the minute refresh.
    pub(super) fn expire_ticks(&mut self) {
        let cut = self.now() - TICK_SECONDS;
        let mut lists: Vec<String> = Vec::new();
        self.extras.ticked.retain(|(list, _), at| {
            let keep = *at > cut;
            if !keep {
                lists.push(list.clone());
            }
            keep
        });
        if !lists.is_empty() {
            self.refresh_entities(&lists);
        }
    }

    /// Runs the one-second progress timer only while the current page has a playing media card.
    pub(super) fn update_progress(&self) {
        let any_playing = self
            .media_on_current_page()
            .iter()
            .any(|id| media::playback(self.states.get(id), self.now()).playing);
        if !any_playing {
            self.progress.stop();
        } else if !self.progress.running() {
            let weak = self.this.clone();
            self.progress.start(
                slint::TimerMode::Repeated,
                Duration::from_secs(1),
                move || {
                    if let Some(view) = weak.upgrade() {
                        let mut view = view.borrow_mut();
                        let ids = view.media_on_current_page();
                        view.refresh_entities(&ids);
                    }
                },
            );
        }
    }

    fn media_on_current_page(&self) -> Vec<String> {
        let page = self.current_page();
        self.layout
            .iter()
            .flat_map(|layout| layout.pages.get(page))
            .flat_map(Page::cards)
            .filter_map(|card| match card {
                Card::Media(media) => Some(media.entity_id.clone()),
                _ => None,
            })
            .collect()
    }
}
