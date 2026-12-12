//! The time for the clock card and sheets (the `Clock` global, set every second), and the battery
//! reading and text the stats page shows.

use std::path::{Path, PathBuf};
use std::rc::Rc;
use std::time::Duration;

use chrono::Timelike;
use slint::ComponentHandle;

use crate::files::read;
use crate::{Clock, PanelWindow};

#[derive(Debug, Clone, PartialEq)]
pub struct Battery {
    pub percent: u8,
    pub charging: bool,
    pub celsius: Option<f32>,
}

/// Scans `<root>/sys/class/power_supply/*` sorted by name for the first system battery
/// (`type == "Battery"`, `scope != "Device"` to ignore Bluetooth peripherals, readable `capacity`).
pub fn discover_battery(root: &Path) -> Option<PathBuf> {
    let entries = std::fs::read_dir(root.join("sys/class/power_supply")).ok()?;
    let mut paths: Vec<PathBuf> = entries.flatten().map(|e| e.path()).collect();
    paths.sort();
    paths.into_iter().find(|dir| {
        read(dir, "type").is_some_and(|t| t.trim() == "Battery")
            && read(dir, "scope").is_none_or(|s| s.trim() != "Device")
            && read(dir, "capacity").is_some_and(|c| c.trim().parse::<u8>().is_ok())
    })
}

/// Reads a Linux power-supply directory; None when its `capacity` cannot be read.
pub fn read_battery(dir: &Path) -> Option<Battery> {
    let read = |name| read(dir, name);
    let percent = read("capacity")?.trim().parse().ok()?;
    // A battery's current is negative while discharging. Some fuel gauges still report "Charging"
    // while a charge limit has switched USB input off, so current decides when present.
    let flowing_in = read("current_now")
        .and_then(|current| current.trim().parse::<i64>().ok())
        .is_none_or(|current| current > 0);
    let charging = flowing_in && read("status").is_some_and(|status| status.trim() == "Charging");
    // The kernel reports tenths of a degree.
    let celsius = read("temp")
        .and_then(|temp| temp.trim().parse::<f32>().ok())
        .map(|tenths| tenths / 10.0);
    Some(Battery {
        percent,
        charging,
        celsius,
    })
}

pub fn clock_text(hour: u32, minute: u32) -> String {
    format!("{hour:02}:{minute:02}")
}

/// Empty without a battery; charging is shown with an icon beside the text.
pub fn battery_text(battery: Option<&Battery>) -> String {
    let Some(battery) = battery else {
        return String::new();
    };
    let mut text = format!("{}%", battery.percent);
    if let Some(celsius) = battery.celsius {
        text += &format!("  {celsius:.0}°C");
    }
    text
}

/// Where the strip reads the time; `View::install` passes the view's clock.
pub type Now = Rc<dyn Fn() -> chrono::DateTime<chrono::Local>>;

/// Sets the `Clock` global from `clock` now and every second.
pub fn start(window: &PanelWindow, clock: Now) {
    tick(window.as_weak(), clock);
}

fn tick(window: slint::Weak<PanelWindow>, clock: Now) {
    let Some(shown) = window.upgrade() else {
        return;
    };
    let now = clock();
    let shown_time = shown.global::<Clock>();
    shown_time.set_hour(now.hour() as i32);
    shown_time.set_minute(now.minute() as i32);
    shown_time.set_second(now.second() as i32);
    // Re-armed from the clock each time, so the second changes on time and never drifts.
    let into_second = Duration::from_nanos(now.nanosecond().min(999_999_999).into());
    let until_next = Duration::from_secs(1).saturating_sub(into_second);
    slint::Timer::single_shot(until_next, move || tick(window, clock));
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::files::scratch::Tree;

    fn battery(percent: u8, charging: bool, celsius: Option<f32>) -> Battery {
        Battery {
            percent,
            charging,
            celsius,
        }
    }

    #[test]
    fn clock_text_is_two_digit() {
        assert_eq!(clock_text(9, 5), "09:05");
        assert_eq!(clock_text(23, 59), "23:59");
    }

    #[test]
    fn battery_text_shows_level_and_temperature() {
        assert_eq!(
            battery_text(Some(&battery(64, true, Some(38.0)))),
            "64%  38°C"
        );
        assert_eq!(
            battery_text(Some(&battery(100, false, Some(37.6)))),
            "100%  38°C"
        );
        assert_eq!(battery_text(Some(&battery(7, false, None))), "7%");
        assert_eq!(battery_text(None), "");
    }

    fn supply(files: &[(&str, &str)]) -> Tree {
        Tree::new("panel-strip", files)
    }

    #[test]
    fn reads_a_power_supply_directory() {
        let dir = supply(&[("capacity", "64"), ("status", "Charging"), ("temp", "380")]);
        assert_eq!(read_battery(&dir.0), Some(battery(64, true, Some(38.0))));
        let dir = supply(&[("capacity", "81"), ("status", "Discharging")]);
        assert_eq!(read_battery(&dir.0), Some(battery(81, false, None)));
        let dir = supply(&[("status", "Full"), ("temp", "300")]);
        assert_eq!(read_battery(&dir.0), None);
        assert_eq!(read_battery(Path::new("/nonexistent/panel")), None);
    }

    #[test]
    fn discover_battery_skips_mains_and_device_scoped_peripherals() {
        let root = supply(&[
            ("sys/class/power_supply/AC/type", "Mains"),
            ("sys/class/power_supply/hid-mouse/type", "Battery"),
            ("sys/class/power_supply/hid-mouse/scope", "Device"),
            ("sys/class/power_supply/hid-mouse/capacity", "90"),
            ("sys/class/power_supply/BAT0/type", "Battery"),
            ("sys/class/power_supply/BAT0/scope", "System"),
            ("sys/class/power_supply/BAT0/capacity", "75"),
        ]);
        assert_eq!(
            discover_battery(&root.0),
            Some(root.0.join("sys/class/power_supply/BAT0"))
        );
        let none = supply(&[("sys/class/power_supply/AC/type", "Mains")]);
        assert_eq!(discover_battery(&none.0), None);
    }

    #[test]
    fn charging_needs_current_flowing_in() {
        // Some fuel gauges say "Charging" while charger input is switched off by a charge limit;
        // current then flows out (negative).
        let held = supply(&[
            ("capacity", "79"),
            ("status", "Charging"),
            ("current_now", "-300000"),
        ]);
        assert_eq!(read_battery(&held.0), Some(battery(79, false, None)));
        let charging = supply(&[
            ("capacity", "60"),
            ("status", "Charging"),
            ("current_now", "900000"),
        ]);
        assert_eq!(read_battery(&charging.0), Some(battery(60, true, None)));
    }
}
