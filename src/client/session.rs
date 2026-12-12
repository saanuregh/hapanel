//! One connection's state: what it has asked Home Assistant for, and what each answer means.

use std::collections::HashMap;

use serde_json::Value;
use tokio::time::Instant;

use super::{Command, ConnectionEnd, ConnectionState, Update};
use crate::dashboard::{Card, ForecastKind, Layout, LayoutError, TapAction, parse_layout};
use crate::entities::Entities;
use crate::history;
use crate::weather;
use crate::{controls, protocol};

/// Everything one connection knows; message ids and subscriptions die with the socket.
pub(super) struct Session<'a> {
    token: &'a str,
    dashboard: Option<&'a str>,
    entities: &'a mut Entities,
    /// Counts every `Update::Layout` sent during `run`, across reconnects.
    layout_generation: &'a mut u64,
    pub(super) authenticated: bool,
    next_id: u64,
    pub(super) outbox: Vec<Value>,
    layout: Option<Layout>,
    config_request: Option<u64>,
    lovelace_subscription: Option<u64>,
    entity_subscription: Option<u64>,
    awaiting_first_entities: bool,
    forecast_subscriptions: Vec<(u64, String, ForecastKind)>,
    /// Each to-do or calendar subscription and its entity.
    todo_subscriptions: Vec<(u64, String)>,
    calendar_subscriptions: Vec<(u64, String)>,
    /// The last `entity_picture` asked for per media card entity, so a repeat isn't fetched.
    art_requested: HashMap<String, String>,
    /// Album art to fetch, as (entity, path on HA); `connection` drains it.
    pub(super) art_wanted: Vec<(String, String)>,
    /// Each history request and the entities it asked for.
    history_requests: Vec<(u64, Vec<String>)>,
    pub(super) pending_ping: Option<(u64, Instant)>,
}

impl<'a> Session<'a> {
    pub(super) fn new(
        token: &'a str,
        dashboard: Option<&'a str>,
        entities: &'a mut Entities,
        layout_generation: &'a mut u64,
    ) -> Self {
        Self {
            token,
            dashboard,
            entities,
            layout_generation,
            authenticated: false,
            next_id: 1,
            outbox: Vec::new(),
            layout: None,
            config_request: None,
            lovelace_subscription: None,
            entity_subscription: None,
            awaiting_first_entities: false,
            forecast_subscriptions: Vec::new(),
            todo_subscriptions: Vec::new(),
            calendar_subscriptions: Vec::new(),
            art_requested: HashMap::new(),
            art_wanted: Vec::new(),
            history_requests: Vec::new(),
            pending_ping: None,
        }
    }

    fn request(&mut self, build: impl FnOnce(u64) -> Value) -> u64 {
        let id = self.next_id;
        self.next_id += 1;
        self.outbox.push(build(id));
        id
    }

    pub(super) fn receive(
        &mut self,
        text: &str,
        updates: &dyn Fn(Update),
    ) -> Result<(), ConnectionEnd> {
        match serde_json::from_str(text) {
            Ok(message) => self.handle(&message, updates),
            Err(error) => {
                eprintln!("hapanel: ignoring a frame that is not JSON: {error}");
                Ok(())
            }
        }
    }

    fn handle(&mut self, message: &Value, updates: &dyn Fn(Update)) -> Result<(), ConnectionEnd> {
        let kind = message.get("type").and_then(Value::as_str);
        let id = message.get("id").and_then(Value::as_u64);
        match (kind, id) {
            (Some("auth_required"), _) if !self.authenticated => {
                self.outbox.push(protocol::auth(self.token));
            }
            (Some("auth_ok"), _) if !self.authenticated => {
                self.authenticated = true;
                updates(Update::Connection(ConnectionState::Connected));
                self.load_layout();
                self.lovelace_subscription =
                    Some(self.request(protocol::subscribe_lovelace_updated));
            }
            (Some("auth_invalid"), _) => {
                let reason = message.get("message").and_then(Value::as_str);
                eprintln!("hapanel: authentication failed: {}", reason.unwrap_or("?"));
                return Err(ConnectionEnd::AuthFailed);
            }
            (Some("result"), Some(id)) if self.authenticated => self.result(id, message, updates),
            (Some("event"), Some(id)) if self.authenticated => {
                self.event(id, message.get("event"), updates);
            }
            (Some("pong"), Some(id)) => {
                if self.pending_ping.is_some_and(|(ping, _)| ping == id) {
                    self.pending_ping = None;
                }
            }
            _ => eprintln!("hapanel: ignoring a message of type {kind:?} with id {id:?}"),
        }
        Ok(())
    }

    fn load_layout(&mut self) {
        let dashboard = self.dashboard;
        self.config_request = Some(self.request(|id| protocol::lovelace_config(id, dashboard)));
    }

    fn result(&mut self, id: u64, message: &Value, updates: &dyn Fn(Update)) {
        let success = message.get("success").and_then(Value::as_bool) == Some(true);
        if self.config_request == Some(id) {
            self.config_request = None;
            let layout = if success {
                parse_layout(message.get("result").unwrap_or(&Value::Null))
            } else {
                let error = error_text(message);
                eprintln!(
                    "hapanel: lovelace/config for {:?} failed: {error}",
                    self.dashboard
                );
                Err(LayoutError::Unavailable(error))
            };
            self.layout = layout.as_ref().ok().cloned();
            *self.layout_generation += 1;
            updates(Update::Layout(layout));
            self.subscribe_entities();
        } else if let Some(at) = self
            .forecast_subscriptions
            .iter()
            .position(|(r, ..)| *r == id)
            && !success
        {
            // Likely the weather integration still loading after an HA restart; the next
            // history refresh, or the entity's next change, subscribes again.
            let (_, entity_id, kind) = self.forecast_subscriptions.swap_remove(at);
            eprintln!(
                "hapanel: {} forecast for {entity_id} refused: {}",
                kind.name(),
                error_text(message)
            );
        } else if !success && let Some(entity_id) = take(&mut self.todo_subscriptions, id) {
            eprintln!(
                "hapanel: to-do list {entity_id} refused: {}",
                error_text(message)
            );
        } else if !success && let Some(entity_id) = take(&mut self.calendar_subscriptions, id) {
            eprintln!(
                "hapanel: calendar {entity_id} refused: {}",
                error_text(message)
            );
        } else if let Some(at) = self.history_requests.iter().position(|(r, _)| *r == id) {
            let (_, asked) = self.history_requests.swap_remove(at);
            if success {
                let result = message.get("result").unwrap_or(&Value::Null);
                let mut found = history::parse(result);
                // HA leaves out entities without history; they get an empty one so a sheet
                // waiting for it stops waiting.
                for id in asked {
                    if !found.iter().any(|(f, _)| *f == id) {
                        found.push((id, Vec::new()));
                    }
                }
                updates(Update::History(found));
            } else {
                eprintln!(
                    "hapanel: history request {id} failed: {}",
                    error_text(message)
                );
            }
        } else if !success {
            eprintln!("hapanel: request {id} failed: {}", error_text(message));
        }
    }

    fn subscribe_entities(&mut self) {
        if let Some(old) = self.entity_subscription.take() {
            self.request(|id| protocol::unsubscribe_events(id, old));
        }
        for (old, _, _) in std::mem::take(&mut self.forecast_subscriptions) {
            self.request(|id| protocol::unsubscribe_events(id, old));
        }
        // Calendars wait for the view's next `CalendarWindow`, which follows every layout.
        let lists = std::mem::take(&mut self.todo_subscriptions)
            .into_iter()
            .chain(std::mem::take(&mut self.calendar_subscriptions));
        for (old, _) in lists {
            self.request(|id| protocol::unsubscribe_events(id, old));
        }
        // The first states of the new subscription ask again for every media card's art.
        self.art_requested.clear();
        let ids = self
            .layout
            .as_ref()
            .map(Layout::entity_ids)
            .unwrap_or_default();
        if !ids.is_empty() {
            self.entity_subscription =
                Some(self.request(|id| protocol::subscribe_entities(id, &ids)));
            self.awaiting_first_entities = true;
        }
        let todo_lists = self
            .layout
            .as_ref()
            .map(Layout::todo_lists)
            .unwrap_or_default();
        for entity_id in todo_lists {
            let id = self.request(|id| protocol::subscribe_todo_items(id, &entity_id));
            self.todo_subscriptions.push((id, entity_id));
        }
    }

    /// Replaces every calendar subscription with one per layout calendar for `start`–`end`.
    fn calendar_window(&mut self, start: &str, end: &str) {
        let Some(calendars) = self.layout.as_ref().map(Layout::calendars) else {
            return;
        };
        for (old, _) in std::mem::take(&mut self.calendar_subscriptions) {
            self.request(|id| protocol::unsubscribe_events(id, old));
        }
        for entity_id in calendars {
            let id =
                self.request(|id| protocol::subscribe_calendar_events(id, &entity_id, start, end));
            self.calendar_subscriptions.push((id, entity_id));
        }
    }

    /// Queues the art of each changed media card entity whose picture is new and on HA.
    fn want_art(&mut self, changed: &[String]) {
        let Some(layout) = &self.layout else {
            return;
        };
        for entity_id in changed {
            let media = layout
                .cards()
                .any(|card| matches!(card, Card::Media(media) if media.entity_id == *entity_id));
            if !media {
                continue;
            }
            let Some(path) = self
                .entities
                .get(entity_id)
                .and_then(|state| state.text("entity_picture"))
                .filter(|path| path.starts_with('/'))
            else {
                continue;
            };
            if self.art_requested.get(entity_id).is_some_and(|p| p == path) {
                continue;
            }
            self.art_requested
                .insert(entity_id.clone(), path.to_owned());
            self.art_wanted.push((entity_id.clone(), path.to_owned()));
        }
    }

    /// Clears a failed fetch so the next state update retries it, unless newer art superseded it.
    pub(super) fn art_failed(&mut self, entity_id: &str, path: &str) {
        if self.art_requested.get(entity_id).is_some_and(|p| p == path) {
            self.art_requested.remove(entity_id);
        }
    }

    fn event(&mut self, id: u64, event: Option<&Value>, updates: &dyn Fn(Update)) {
        let Some(event) = event.filter(|event| event.is_object()) else {
            eprintln!("hapanel: ignoring event {id} without a body");
            return;
        };
        if self.entity_subscription == Some(id) {
            let replace = std::mem::take(&mut self.awaiting_first_entities);
            let changed = self.entities.apply(event, replace);
            if replace {
                self.request_trends();
            }
            self.want_art(&changed);
            // Also on later changes: a weather entity may load after the panel connects.
            if changed.iter().any(|id| id.starts_with("weather.")) {
                self.subscribe_forecasts();
            }
            if !changed.is_empty() {
                let states = changed
                    .into_iter()
                    .map(|id| {
                        let state = self.entities.get(&id).cloned();
                        (id, state)
                    })
                    .collect();
                updates(Update::States(states));
            }
        } else if self.lovelace_subscription == Some(id) {
            let ours = match (event.pointer("/data/url_path"), self.dashboard) {
                (None | Some(Value::Null), None) => true,
                (Some(Value::String(url_path)), Some(dashboard)) => url_path == dashboard,
                _ => false,
            };
            if ours {
                self.load_layout();
            }
        } else if let Some((_, entity_id)) = self.todo_subscriptions.iter().find(|(s, _)| *s == id)
        {
            updates(Update::TodoItems {
                entity_id: entity_id.clone(),
                items: event.clone(),
            });
        } else if let Some((_, entity_id)) =
            self.calendar_subscriptions.iter().find(|(s, _)| *s == id)
        {
            updates(Update::CalendarEvents {
                entity_id: entity_id.clone(),
                events: event.clone(),
            });
        } else if let Some((_, entity_id, _)) = self
            .forecast_subscriptions
            .iter()
            .find(|(subscription, _, _)| *subscription == id)
            && let Some((kind, entries)) = weather::parse(event)
        {
            updates(Update::Forecast {
                entity_id: entity_id.clone(),
                kind,
                entries,
            });
        }
        // Any other id is a subscription already replaced; its events are stale.
    }

    /// Subscribes to each forecast the layout shows that its weather entity supports, unless
    /// already subscribed.
    pub(super) fn subscribe_forecasts(&mut self) {
        if self.awaiting_first_entities || self.entity_subscription.is_none() {
            return;
        }
        let forecasts = self
            .layout
            .as_ref()
            .map(Layout::forecasts)
            .unwrap_or_default();
        for (entity_id, kind) in forecasts {
            let features = self
                .entities
                .get(&entity_id)
                .and_then(|e| e.attribute("supported_features"))
                .and_then(Value::as_u64)
                .unwrap_or(0);
            let subscribed = self
                .forecast_subscriptions
                .iter()
                .any(|(_, id, k)| *id == entity_id && *k == kind);
            if subscribed || features & kind.feature_bit() == 0 {
                continue;
            }
            let id = self.request(|id| protocol::subscribe_forecast(id, &entity_id, kind.name()));
            self.forecast_subscriptions.push((id, entity_id, kind));
        }
    }

    pub(super) fn request_trends(&mut self) {
        let trends = self.layout.as_ref().map(Layout::trends).unwrap_or_default();
        let Some(hours) = trends.iter().map(|(_, hours)| *hours).max() else {
            return;
        };
        let ids: Vec<String> = trends.into_iter().map(|(id, _)| id).collect();
        self.request_history(&ids, hours);
    }

    fn request_history(&mut self, entity_ids: &[String], hours: u32) {
        let start = chrono::Utc::now().timestamp() - i64::from(hours) * 3600;
        let start = history::iso_time(start);
        let id = self.request(|id| protocol::history(id, entity_ids, &start));
        self.history_requests.push((id, entity_ids.to_vec()));
    }

    fn in_layout(&self, entity_id: &str) -> bool {
        self.layout
            .as_ref()
            .is_some_and(|layout| layout.cards().any(|c| c.entity_ids().contains(&entity_id)))
    }

    pub(super) fn command(&mut self, command: Command) {
        if !self.authenticated {
            eprintln!("hapanel: not connected, dropped {command:?}");
            return;
        }
        match command {
            Command::Tap {
                generation,
                page,
                section,
                card,
            } => self.tap(generation, page, section, card),
            Command::Call {
                entity_id,
                service,
                data,
            } => {
                if !(controls::allowed(&entity_id, &service)
                    && controls::data_allowed(&entity_id, &service, &data)
                    && self.in_layout(&entity_id))
                {
                    eprintln!("hapanel: refused {service} on {entity_id}");
                    return;
                }
                let (domain, _) = entity_id.split_once('.').unwrap_or_default();
                let target = serde_json::json!({ "entity_id": entity_id });
                self.request(|id| {
                    protocol::call_service(id, domain, &service, &target, Some(&data))
                });
            }
            Command::History { entity_id, hours } => {
                if self.in_layout(&entity_id) {
                    self.request_history(&[entity_id], hours.clamp(1, 24 * 7));
                }
            }
            Command::CalendarWindow { start, end } => self.calendar_window(&start, &end),
        }
    }

    fn tap(&mut self, generation: u64, page: usize, section: usize, card: usize) {
        if generation != *self.layout_generation {
            eprintln!(
                "hapanel: dropped a tap on {page}/{section}/{card} for layout {generation}; \
                 the current one is {}",
                self.layout_generation
            );
            return;
        }
        let Some(Card::Tile(tile)) = self
            .layout
            .as_ref()
            .and_then(|layout| layout.pages.get(page))
            .and_then(|page| page.sections.get(section))
            .and_then(|section| section.cards.get(card))
            .cloned()
        else {
            return;
        };
        match tile.action {
            TapAction::Toggle => {
                let target = serde_json::json!({"entity_id": tile.entity_id});
                self.request(|id| {
                    protocol::call_service(id, "homeassistant", "toggle", &target, None)
                });
            }
            TapAction::Call {
                domain,
                service,
                target,
                data,
            } => {
                self.request(|id| {
                    protocol::call_service(id, &domain, &service, &target, Some(&data))
                });
            }
            TapAction::None | TapAction::MoreInfo => {}
        }
    }

    pub(super) fn ping(&mut self, now: Instant) {
        let id = self.request(protocol::ping);
        self.pending_ping = Some((id, now));
    }
}

/// Removes the subscription `id` from `subscriptions`, returning its entity.
fn take(subscriptions: &mut Vec<(u64, String)>, id: u64) -> Option<String> {
    let at = subscriptions.iter().position(|(s, _)| *s == id)?;
    Some(subscriptions.swap_remove(at).1)
}

fn error_text(message: &Value) -> String {
    let error = message.get("error");
    let field = |name| error.and_then(|e| e.get(name)).and_then(Value::as_str);
    format!(
        "{} ({})",
        field("code").unwrap_or("no code"),
        field("message").unwrap_or("no message")
    )
}
