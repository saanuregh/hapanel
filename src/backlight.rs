//! Screen brightness control: sets daytime brightness on startup, dims at night while idle,
//! and fades back up on touch.

use std::cell::RefCell;
use std::fs::OpenOptions;
use std::path::{Path, PathBuf};
use std::rc::{Rc, Weak};
use std::time::Duration;

use crate::files;

/// How a change of level is spread out, so it fades rather than jumps.
const STEPS: u32 = 20;
const STEP: Duration = Duration::from_millis(50);

fn max_brightness(dir: &Path) -> Option<u32> {
    files::read(dir, "max_brightness")?
        .trim()
        .parse::<u32>()
        .ok()
        .filter(|&m| m > 0)
}

/// Scans `<root>/sys/class/backlight/*` sorted by name for the first valid device whose
/// `brightness` file is writable. Returns `Err` with an actionable hint if a backlight exists
/// but none can be written.
pub fn discover(root: &Path) -> Result<Option<PathBuf>, String> {
    let dir = root.join("sys/class/backlight");
    let Ok(entries) = std::fs::read_dir(&dir) else {
        return Ok(None);
    };
    let mut paths: Vec<PathBuf> = entries.flatten().map(|e| e.path()).collect();
    paths.sort();

    let mut first_unwritable: Option<PathBuf> = None;
    for path in paths {
        if max_brightness(&path).is_none() {
            continue;
        }
        let brightness = path.join("brightness");
        if OpenOptions::new().write(true).open(&brightness).is_ok() {
            return Ok(Some(path));
        }
        if first_unwritable.is_none() {
            first_unwritable = Some(brightness);
        }
    }
    if let Some(path) = first_unwritable {
        return Err(format!(
            "backlight {} is not writable (add the user to the `video` group and install contrib/99-hapanel-backlight.rules)",
            path.display()
        ));
    }
    Ok(None)
}

/// Converts a `0..=100` percentage to a hardware level, clamping non-zero percentages to at least
/// `1` so low-`max_brightness` panels never turn completely off unless `percent == 0`.
pub fn target_level(max: u32, percent: u8) -> u32 {
    if percent == 0 || max == 0 {
        return 0;
    }
    let scaled = (f64::from(max) * f64::from(percent.min(100)) / 100.0).round() as u32;
    scaled.clamp(1, max)
}

/// The levels written on the way from `from` to `to`, ending exactly at `to`.
pub fn fade(from: u32, to: u32, steps: u32) -> Vec<u32> {
    (1..=steps)
        .map(|i| {
            let t = f64::from(i) / f64::from(steps);
            (f64::from(from) + (f64::from(to) - f64::from(from)) * t).round() as u32
        })
        .collect()
}

/// A Linux backlight (`/sys/class/backlight/<name>`) the panel may write.
pub struct Backlight {
    dir: PathBuf,
    max: u32,
    timer: Rc<slint::Timer>,
    /// The levels still to write, in order.
    pending: Rc<RefCell<Vec<u32>>>,
}

impl Backlight {
    /// None when the directory has no readable `max_brightness > 0`.
    pub fn open(dir: PathBuf) -> Option<Backlight> {
        let max = max_brightness(&dir)?;
        Some(Backlight {
            dir,
            max,
            timer: Rc::default(),
            pending: Rc::default(),
        })
    }

    /// Fades to `percent` (`0..=100`) of the maximum, from wherever the screen is now.
    pub fn fade_to(&self, percent: u8) {
        let to = target_level(self.max, percent);
        let from = files::read(&self.dir, "actual_brightness")
            .or_else(|| files::read(&self.dir, "brightness"))
            .and_then(|level| level.trim().parse().ok());
        if from == Some(to) {
            self.pending.borrow_mut().clear();
            self.timer.stop();
            return;
        }
        let from = from.unwrap_or(to);
        *self.pending.borrow_mut() = fade(from, to, STEPS);
        let pending = self.pending.clone();
        let file = self.dir.join("brightness");
        // Weak, so the timer's own callback does not keep it alive.
        let timer: Weak<slint::Timer> = Rc::downgrade(&self.timer);
        self.timer.start(slint::TimerMode::Repeated, STEP, move || {
            let mut pending = pending.borrow_mut();
            if !pending.is_empty() {
                let level = pending.remove(0);
                if let Err(error) = std::fs::write(&file, level.to_string()) {
                    eprintln!(
                        "hapanel: setting the backlight in {}: {error}",
                        file.display()
                    );
                    pending.clear();
                }
            }
            // Stopped once done: a running timer would wake the panel every 50 ms.
            if pending.is_empty()
                && let Some(timer) = timer.upgrade()
            {
                timer.stop();
            }
        });
    }
}

#[cfg(test)]
mod tests {
    use std::os::unix::fs::PermissionsExt;

    use super::*;

    #[test]
    fn a_fade_moves_evenly_and_ends_on_the_target() {
        assert_eq!(fade(400, 160, 4), [340, 280, 220, 160]);
        assert_eq!(fade(160, 410, 2), [285, 410]);
        assert_eq!(fade(300, 300, 3), [300, 300, 300]);
    }

    #[test]
    fn target_level_clamps_nonzero_percentages_to_at_least_one() {
        assert_eq!(target_level(4095, 10), 410);
        assert_eq!(target_level(4095, 4), 164);
        assert_eq!(target_level(10, 4), 1);
        assert_eq!(target_level(10, 0), 0);
        assert_eq!(target_level(31, 100), 31);
    }

    #[test]
    fn opens_only_a_backlight_with_a_positive_maximum() {
        let tree = files::scratch::Tree::new("backlight", &[("max_brightness", "4095")]);
        assert_eq!(Backlight::open(tree.0.clone()).map(|b| b.max), Some(4095));
        let zero = files::scratch::Tree::new("backlight-zero", &[("max_brightness", "0")]);
        assert!(Backlight::open(zero.0.clone()).is_none());
        let empty = files::scratch::Tree::new("backlight-empty", &[]);
        assert!(Backlight::open(empty.0.clone()).is_none());
    }

    #[test]
    fn discover_picks_first_writable_sorted_and_hints_when_unwritable() {
        let tree = files::scratch::Tree::new(
            "backlight-auto",
            &[
                ("sys/class/backlight/a_zero/max_brightness", "0"),
                ("sys/class/backlight/a_zero/brightness", "0"),
                ("sys/class/backlight/b_panel/max_brightness", "100"),
                ("sys/class/backlight/b_panel/brightness", "50"),
                ("sys/class/backlight/c_other/max_brightness", "255"),
                ("sys/class/backlight/c_other/brightness", "100"),
            ],
        );
        assert_eq!(
            discover(&tree.0).unwrap(),
            Some(tree.0.join("sys/class/backlight/b_panel"))
        );

        let ro = files::scratch::Tree::new(
            "backlight-ro",
            &[
                ("sys/class/backlight/panel/max_brightness", "100"),
                ("sys/class/backlight/panel/brightness", "50"),
            ],
        );
        let bfile = ro.0.join("sys/class/backlight/panel/brightness");
        std::fs::set_permissions(&bfile, std::fs::Permissions::from_mode(0o444)).unwrap();
        let err = discover(&ro.0).unwrap_err();
        assert!(err.contains("video"), "{err}");
        // Restore write bit so TempDir cleanup succeeds cleanly.
        std::fs::set_permissions(&bfile, std::fs::Permissions::from_mode(0o644)).unwrap();
    }
}
