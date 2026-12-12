//! The detail sheet: opening it, keeping it current, and its controls.

use serde_json::{Value, json};

use super::{OpenSheet, Target, View};
use crate::client::Command;
use crate::dashboard::Card;
use crate::entities::domain;
use crate::sheet;

impl View {
    pub(super) fn open_entity(&mut self, entity_id: &str, name: Option<String>) {
        self.sheet = Some(OpenSheet {
            target: Target::Entity {
                entity_id: entity_id.to_owned(),
                name,
            },
            swatches: Vec::new(),
            history: false,
        });
        self.send(Command::History {
            entity_id: entity_id.to_owned(),
            hours: 24,
        });
        self.show_sheet();
    }

    pub(super) fn show_sheet(&mut self) {
        let Some(window) = self.window() else {
            return;
        };
        let Some(open) = &self.sheet else {
            return;
        };
        let time = self.now();
        let (data, swatches) = match &open.target {
            Target::Entity { entity_id, name } => {
                let history = open
                    .history
                    .then(|| self.history.get(entity_id).map_or(&[][..], Vec::as_slice));
                sheet::entity(
                    entity_id,
                    name.as_deref(),
                    self.states.get(entity_id),
                    history,
                    time,
                )
            }
            Target::Weather {
                page,
                section,
                card,
            } => {
                let Some(Card::Weather(card)) = self
                    .section(*page, *section)
                    .and_then(|s| s.cards.get(*card))
                else {
                    return;
                };
                let data = sheet::weather(
                    card,
                    self.states.get(&card.entity_id),
                    self.states.get("sun.sun"),
                    &self.forecasts,
                    time as i64,
                );
                (data, Vec::new())
            }
        };
        if let Some(open) = &mut self.sheet {
            open.swatches = swatches;
        }
        window.set_sheet(data);
        window.set_sheet_open(true);
    }

    fn sheet_entity(&self) -> Option<String> {
        match &self.sheet.as_ref()?.target {
            Target::Entity { entity_id, .. } => Some(entity_id.clone()),
            Target::Weather { .. } => None,
        }
    }

    pub(super) fn sheet_call(&self, service: &str, data: Value) {
        if let Some(entity_id) = self.sheet_entity() {
            self.send(Command::Call {
                entity_id,
                service: service.into(),
                data,
            });
        }
    }

    pub(super) fn sheet_level(&self, level: f32) {
        let Some(entity_id) = self.sheet_entity() else {
            return;
        };
        let percent = (level.clamp(0.0, 1.0) * 100.0).round() as u32;
        match (percent, domain(&entity_id)) {
            (0, _) => self.sheet_call("turn_off", json!({})),
            (_, "light") => self.sheet_call("turn_on", json!({ "brightness_pct": percent })),
            (_, "fan") => self.sheet_call("set_percentage", json!({ "percentage": percent })),
            _ => {}
        }
    }

    pub(super) fn sheet_preset(&self, index: i32) {
        let Some(entity_id) = self.sheet_entity() else {
            return;
        };
        let preset = self
            .states
            .get(&entity_id)
            .and_then(|s| s.attribute("preset_modes"))
            .and_then(Value::as_array)
            .and_then(|p| p.get(usize::try_from(index).ok()?))
            .and_then(Value::as_str)
            .map(str::to_owned);
        if let Some(preset) = preset {
            self.sheet_call("set_preset_mode", json!({ "preset_mode": preset }));
        }
    }

    pub(super) fn sheet_swatch(&self, index: i32) {
        let data = self
            .sheet
            .as_ref()
            .and_then(|s| s.swatches.get(usize::try_from(index).ok()?))
            .map(|s| s.data.clone());
        if let Some(data) = data {
            self.sheet_call("turn_on", data);
        }
    }
}
