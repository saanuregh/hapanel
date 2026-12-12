//! Redraws what an update changed: only the rows that show it, and only on the pages Slint has
//! built, the current page and its neighbours (ui/panel.slint). Other pages are marked stale and
//! redrawn when they come within reach.

use slint::Model;

use super::cards::{self, keep_lists, named_among};
use super::{Target, View};
use crate::dashboard::{Card, Section};

impl View {
    /// Redraws the rows that show any of `ids`, and the sheet when it shows one of them.
    pub(super) fn refresh_entities(&mut self, ids: &[String]) {
        let Some(layout) = &self.layout else {
            return;
        };
        let mut touched = Vec::new();
        for (p, page) in layout.pages.iter().enumerate() {
            for (s, section) in page.sections.iter().enumerate() {
                let changed = changed_cards(section, ids);
                if changed.contains(&true) {
                    touched.push((p, s, changed));
                }
            }
        }
        let current = self.current_page();
        for (p, s, changed) in &touched {
            if built(current, *p) {
                self.refresh_section(*p, *s, |row| row.iter().any(|&i| changed[i]));
            } else if let Some(page) = self.pages.get_mut(*p) {
                page.stale = true;
            }
        }
        let mut pages: Vec<usize> = touched.iter().map(|(p, ..)| *p).collect();
        pages.dedup();
        for p in pages {
            let moving = self.moving(p);
            if let Some(mut page) = self.pages_model.row_data(p)
                && page.moving != moving
            {
                page.moving = moving;
                self.pages_model.set_row_data(p, page);
            }
        }
        let sheet_shows = self
            .sheet
            .as_ref()
            .is_some_and(|sheet| match &sheet.target {
                Target::Entity { entity_id, .. } => ids.contains(entity_id),
                &Target::Weather {
                    page,
                    section,
                    card,
                } => self
                    .section(page, section)
                    .and_then(|s| s.cards.get(card))
                    .is_some_and(|card| card_shows(card, ids)),
            });
        if sheet_shows {
            self.show_sheet();
        }
    }

    pub(super) fn refresh_all(&mut self) {
        // Live states append points between history loads, so the minute also trims them.
        self.trim_history();
        // At midnight the calendars move to the new day.
        self.reset_calendars(false);
        self.expire_ticks();
        if let Some(window) = self.window() {
            self.show_sky(&window);
        }
        let current = self.current_page();
        for p in 0..self.pages.len() {
            if built(current, p) {
                self.refresh_page(p);
            } else {
                self.pages[p].stale = true;
            }
        }
        if self.sheet.is_some() {
            self.show_sheet();
        }
    }

    /// Catches up the stale pages Slint builds now that `page` is shown.
    pub(super) fn page_changed(&mut self, page: i32) {
        let current = usize::try_from(page).unwrap_or(0);
        for p in 0..self.pages.len() {
            if self.pages[p].stale && built(current, p) {
                self.refresh_page(p);
            }
        }
        self.reset_calendars(true);
        self.update_progress();
    }

    pub(super) fn current_page(&self) -> usize {
        self.window()
            .and_then(|window| usize::try_from(window.get_current_page()).ok())
            .unwrap_or(0)
    }

    fn refresh_page(&mut self, page: usize) {
        for s in 0..self.pages[page].models.len() {
            self.refresh_section(page, s, |_| true);
        }
        self.pages[page].stale = false;
    }

    /// Rebuilds the section's rows that `dirty` picks by their cards' indices, and sets only the
    /// cells that changed.
    fn refresh_section(&self, page: usize, section: usize, dirty: impl Fn(&[usize]) -> bool) {
        let (Some(found), Some(models)) = (self.section(page, section), self.pages.get(page))
        else {
            return;
        };
        let Some(model) = models.models.get(section) else {
            return;
        };
        // Rows and spans change only with a layout reload, which rebuilds the models.
        for (cells, row) in model.cells.iter().zip(cards::rows(found)) {
            if !dirty(&row) {
                continue;
            }
            for (c, card) in self.row(found, &row).into_iter().enumerate() {
                if let Some(old) = cells.row_data(c) {
                    let card = keep_lists(&old, card);
                    if old != card {
                        cells.set_row_data(c, card);
                    }
                }
            }
        }
        let data = self.section_data(page, section, model);
        if models.sections.row_data(section).as_ref() != Some(&data) {
            models.sections.set_row_data(section, data);
        }
    }
}

/// Whether Slint has built `page` while `current` is shown (ui/panel.slint).
fn built(current: usize, page: usize) -> bool {
    page.abs_diff(current) <= 1
}

fn card_shows(card: &Card, ids: &[String]) -> bool {
    card.entity_ids()
        .iter()
        .any(|id| ids.iter().any(|x| x == id))
}

/// Per card of `section`, whether `ids` change what it draws: it shows one of them, or it is named
/// together with a tile that does (`named_among`).
fn changed_cards(section: &Section, ids: &[String]) -> Vec<bool> {
    let shows: Vec<bool> = section.cards.iter().map(|c| card_shows(c, ids)).collect();
    let renamed: Vec<&str> = section
        .cards
        .iter()
        .zip(&shows)
        .filter(|(_, shows)| **shows)
        .filter_map(|(card, _)| named_among(card))
        .collect();
    section
        .cards
        .iter()
        .zip(shows)
        .map(|(card, shows)| shows || named_among(card).is_some_and(|k| renamed.contains(&k)))
        .collect()
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::dashboard::parse_layout;
    use serde_json::json;

    #[test]
    fn a_change_reaches_its_cards_and_the_tiles_named_with_them() {
        let layout = parse_layout(&json!({"views": [{"cards": [
            {"type": "tile", "entity": "sensor.t"},
            {"type": "tile", "entity": "sensor.h"},
            {"type": "tile", "entity": "sensor.named", "name": "Named"},
            {"type": "tile", "entity": "light.desk"},
            {"type": "weather-forecast", "entity": "weather.home"},
            {"type": "distribution", "entities": ["sensor.pc", "sensor.t"]},
            {"type": "clock"},
        ]}]}))
        .unwrap();
        let section = &layout.pages[0].sections[0];
        let changed = |id: &str| changed_cards(section, &[id.to_owned()]);
        assert_eq!(
            changed("sensor.t"),
            [true, true, false, false, false, true, false]
        );
        assert_eq!(
            changed("sensor.named"),
            [false, false, true, false, false, false, false]
        );
        assert_eq!(
            changed("sun.sun"),
            [false, false, false, false, true, false, false]
        );
        assert_eq!(changed("sensor.other"), [false; 7]);
    }
}
