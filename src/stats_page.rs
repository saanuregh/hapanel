//! Fills the "Panel stats" page while it is shown, and reads nothing while it is not.

use std::cell::RefCell;
use std::path::PathBuf;
use std::rc::Rc;
use std::time::Duration;

use slint::{Model, TimerMode, VecModel};

use crate::stats::{Row, Sampler, rows};
use crate::strip::read_battery;
use crate::{PanelWindow, StatTile, icons};

const EVERY: Duration = Duration::from_secs(5);
/// CPU use needs two samples, so the first refresh comes sooner than the rest.
const FIRST: Duration = Duration::from_secs(1);

/// `root` is `/` in the app; tests pass a fixture tree.
pub fn watch(window: &PanelWindow, root: PathBuf, battery_dir: Option<PathBuf>) {
    let shown = Rc::new(VecModel::<StatTile>::default());
    window.set_stats(shown.clone().into());
    let sampler = Rc::new(RefCell::new(Sampler::default()));
    let fill = {
        let sampler = sampler.clone();
        Rc::new(move || {
            let stats = sampler.borrow_mut().sample(&root);
            let battery = battery_dir.as_deref().and_then(read_battery);
            let list = rows(&stats, battery.as_ref(), battery_dir.is_some());
            let count = list.len();
            for (i, row) in list.into_iter().enumerate() {
                let row = tile(row);
                // Only rows whose text or icon changed are redrawn.
                match shown.row_data(i) {
                    Some(old) if old == row => {}
                    Some(_) => shown.set_row_data(i, row),
                    None => shown.push(row),
                }
            }
            while shown.row_count() > count {
                shown.remove(shown.row_count() - 1);
            }
        })
    };
    let first = slint::Timer::default();
    let every = slint::Timer::default();
    window.on_stats_shown_changed(move |is_shown| {
        if !is_shown {
            first.stop();
            every.stop();
            return;
        }
        // CPU use is measured from this visit's first sample, not from the last visit.
        *sampler.borrow_mut() = Sampler::default();
        fill();
        let again = fill.clone();
        first.start(TimerMode::SingleShot, FIRST, move || again());
        let again = fill.clone();
        every.start(TimerMode::Repeated, EVERY, move || again());
    });
}

pub fn tile(row: Row) -> StatTile {
    StatTile {
        label: row.label.into(),
        value: row.value.into(),
        glyph: icons::named(row.icon).into(),
        tone: row.tone,
    }
}
