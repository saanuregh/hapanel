//! The host's own numbers for the "Panel stats" page.

use std::path::{Path, PathBuf};

use crate::StatTone;
use crate::files::read;
use crate::strip::{Battery, battery_text};

#[derive(Debug, Clone, Default, PartialEq)]
pub struct Stats {
    pub cpu_percent: Option<f32>,
    pub memory_used_mib: Option<u64>,
    pub memory_total_mib: Option<u64>,
    pub cpu_celsius: Option<f32>,
    pub wifi_percent: Option<u8>,
    pub uptime_seconds: Option<u64>,
    pub app_memory_mib: Option<u64>,
}

/// Keeps the previous `/proc/stat` reading so CPU use covers the time between samples, and the
/// CPU thermal zones, found once because they do not change while the app runs.
#[derive(Debug, Default)]
pub struct Sampler {
    previous: Option<(u64, u64)>,
    cpu_zones: Option<Vec<PathBuf>>,
}

impl Sampler {
    pub fn sample(&mut self, root: &Path) -> Stats {
        let (memory_used_mib, memory_total_mib) = memory(root);
        Stats {
            cpu_percent: self.cpu_percent(root),
            memory_used_mib,
            memory_total_mib,
            cpu_celsius: cpu_celsius(self.cpu_zones.get_or_insert_with(|| cpu_zones(root))),
            wifi_percent: wifi_percent(root),
            uptime_seconds: uptime_seconds(root),
            app_memory_mib: app_memory_mib(root),
        }
    }

    fn cpu_percent(&mut self, root: &Path) -> Option<f32> {
        let current = cpu_jiffies(root);
        let previous = std::mem::replace(&mut self.previous, current);
        let ((busy, total), (old_busy, old_total)) = (current?, previous?);
        let total = total.checked_sub(old_total).filter(|&t| t > 0)?;
        let busy = busy.saturating_sub(old_busy);
        Some(100.0 * busy as f32 / total as f32)
    }
}

/// Busy and total jiffies; guest time is left out because user and nice already include it.
fn cpu_jiffies(root: &Path) -> Option<(u64, u64)> {
    let text = read(root, "proc/stat")?;
    let line = text
        .lines()
        .find(|line| line.split_whitespace().next() == Some("cpu"))?;
    let fields: Vec<u64> = line
        .split_whitespace()
        .skip(1)
        .take(8)
        .map(str::parse)
        .collect::<Result<_, _>>()
        .ok()?;
    if fields.len() < 5 {
        return None;
    }
    let total: u64 = fields.iter().sum();
    Some((total - fields[3] - fields[4], total))
}

fn kilobytes(text: &str, key: &str) -> Option<u64> {
    text.lines()
        .find_map(|line| line.strip_prefix(key)?.strip_prefix(':'))?
        .split_whitespace()
        .next()?
        .parse()
        .ok()
}

fn memory(root: &Path) -> (Option<u64>, Option<u64>) {
    let Some(text) = read(root, "proc/meminfo") else {
        return (None, None);
    };
    let total = kilobytes(&text, "MemTotal");
    let available = kilobytes(&text, "MemAvailable");
    let used = total
        .zip(available)
        .map(|(t, a)| t.saturating_sub(a) / 1024);
    (used, total.map(|t| t / 1024))
}

/// Temperature files for CPU sensors across Linux thermal zones and hwmon, in priority order:
/// 1. `thermal_zone*` whose type starts with `cpu` or equals `x86_pkg_temp` / `tcpu`
/// 2. `thermal_zone*` with `soc-thermal`, `soc_thermal`, `pkg-temp-0`, or `acpitz`
/// 3. `hwmon*` named `coretemp`, `k10temp`, `zenpower`, or `cpu_thermal` (`temp*_input` files)
fn cpu_zones(root: &Path) -> Vec<PathBuf> {
    let thermal = root.join("sys/class/thermal");
    if let Ok(entries) = std::fs::read_dir(&thermal) {
        let mut tier1 = Vec::new();
        let mut tier2 = Vec::new();
        for entry in entries.flatten() {
            if !entry
                .file_name()
                .to_string_lossy()
                .starts_with("thermal_zone")
            {
                continue;
            }
            let zone = entry.path();
            let Some(kind) = read(&zone, "type").map(|s| s.trim().to_ascii_lowercase()) else {
                continue;
            };
            if kind.starts_with("cpu") || matches!(kind.as_str(), "x86_pkg_temp" | "tcpu") {
                tier1.push(zone.join("temp"));
            } else if matches!(
                kind.as_str(),
                "soc-thermal" | "soc_thermal" | "pkg-temp-0" | "acpitz"
            ) {
                tier2.push(zone.join("temp"));
            }
        }
        if !tier1.is_empty() {
            return tier1;
        }
        if !tier2.is_empty() {
            return tier2;
        }
    }
    let Ok(entries) = std::fs::read_dir(root.join("sys/class/hwmon")) else {
        return Vec::new();
    };
    let mut hwmon_temps = Vec::new();
    for entry in entries.flatten() {
        let dir = entry.path();
        let Some(name) = read(&dir, "name").map(|s| s.trim().to_ascii_lowercase()) else {
            continue;
        };
        if !matches!(
            name.as_str(),
            "coretemp" | "k10temp" | "zenpower" | "cpu_thermal"
        ) {
            continue;
        }
        if let Ok(files) = std::fs::read_dir(&dir) {
            for file in files.flatten() {
                let fname = file.file_name();
                let fname = fname.to_string_lossy();
                if fname.starts_with("temp") && fname.ends_with("_input") {
                    hwmon_temps.push(file.path());
                }
            }
        }
    }
    hwmon_temps
}

fn cpu_celsius(temp_files: &[PathBuf]) -> Option<f32> {
    temp_files
        .iter()
        .filter_map(|path| {
            std::fs::read_to_string(path)
                .ok()?
                .trim()
                .parse::<i64>()
                .ok()
        })
        .max()
        .map(|millidegrees| millidegrees as f32 / 1000.0)
}

fn wifi_percent(root: &Path) -> Option<u8> {
    let text = read(root, "proc/net/wireless")?;
    let (_, rest) = text
        .lines()
        .filter_map(|line| line.split_once(':'))
        .find(|(name, _)| !name.contains('|') && name.trim() != "lo")?;
    let quality: f32 = rest
        .split_whitespace()
        .nth(1)?
        .trim_end_matches('.')
        .parse()
        .ok()?;
    Some((quality / 70.0 * 100.0).clamp(0.0, 100.0).round() as u8)
}

fn uptime_seconds(root: &Path) -> Option<u64> {
    let seconds: f64 = read(root, "proc/uptime")?
        .split_whitespace()
        .next()?
        .parse()
        .ok()?;
    (seconds.is_finite() && seconds >= 0.0).then_some(seconds as u64)
}

fn app_memory_mib(root: &Path) -> Option<u64> {
    kilobytes(&read(root, "proc/self/status")?, "VmRSS").map(|kb| kb / 1024)
}

fn thousands(value: u64) -> String {
    let digits = value.to_string();
    let mut text = String::new();
    for (index, digit) in digits.chars().enumerate() {
        if index > 0 && (digits.len() - index).is_multiple_of(3) {
            text.push(',');
        }
        text.push(digit);
    }
    text
}

fn duration(seconds: u64) -> String {
    let (days, hours, minutes) = (seconds / 86400, seconds / 3600 % 24, seconds / 60 % 60);
    if days > 0 {
        format!("{days} d {hours} h")
    } else if hours > 0 {
        format!("{hours} h {minutes} min")
    } else {
        format!("{minutes} min")
    }
}

#[derive(Debug, Clone, PartialEq)]
pub struct Row {
    pub label: &'static str,
    pub value: String,
    /// A name from assets/icons.txt.
    pub icon: &'static str,
    /// Only a reading worth noticing gets a colour.
    pub tone: StatTone,
}

/// Generic Linux CPU thermal warning thresholds (°C).
const CPU_WARM: f32 = 70.0;
const CPU_HOT: f32 = 85.0;
const BATTERY_LOW: u8 = 20;
const WIFI_WEAK: u8 = 30;

pub fn rows(stats: &Stats, battery: Option<&Battery>, has_battery: bool) -> Vec<Row> {
    let memory = stats
        .memory_used_mib
        .zip(stats.memory_total_mib)
        .map(|(used, total)| format!("{} / {} MiB", thousands(used), thousands(total)));
    let temperature_tone = match stats.cpu_celsius {
        Some(c) if c >= CPU_HOT => StatTone::Bad,
        Some(c) if c >= CPU_WARM => StatTone::Warn,
        _ => StatTone::Plain,
    };
    let (battery_icon, battery_tone) = match battery {
        Some(b) if b.charging => ("battery-charging", StatTone::Good),
        Some(b) if b.percent <= BATTERY_LOW => ("battery-alert-variant-outline", StatTone::Warn),
        _ => ("battery", StatTone::Plain),
    };
    let wifi_icon = match stats.wifi_percent {
        None => "wifi-off",
        Some(p) if p >= 80 => "wifi-strength-4",
        Some(p) if p >= 55 => "wifi-strength-3",
        Some(p) if p >= WIFI_WEAK => "wifi-strength-2",
        Some(p) if p >= 10 => "wifi-strength-1",
        Some(_) => "wifi-strength-outline",
    };
    let wifi_tone = match stats.wifi_percent {
        Some(p) if p < WIFI_WEAK => StatTone::Warn,
        _ => StatTone::Plain,
    };
    let battery = Some(battery_text(battery)).filter(|text| !text.is_empty());
    let mut items = vec![
        (
            "CPU",
            stats.cpu_percent.map(|p| format!("{p:.0}%")),
            "gauge",
            StatTone::Plain,
        ),
        ("Memory", memory, "memory", StatTone::Plain),
        (
            "CPU temperature",
            stats.cpu_celsius.map(|c| format!("{c:.0}°C")),
            if temperature_tone == StatTone::Plain {
                "thermometer"
            } else {
                "thermometer-alert"
            },
            temperature_tone,
        ),
        (
            "Wi-Fi",
            stats.wifi_percent.map(|p| format!("{p}%")),
            wifi_icon,
            wifi_tone,
        ),
        (
            "Uptime",
            stats.uptime_seconds.map(duration),
            "timer-outline",
            StatTone::Plain,
        ),
    ];
    if has_battery {
        items.push(("Battery", battery, battery_icon, battery_tone));
    }
    items.push((
        "This app",
        stats
            .app_memory_mib
            .map(|m| format!("{} MiB", thousands(m))),
        "application-outline",
        StatTone::Plain,
    ));
    items
        .into_iter()
        .map(|(label, value, icon, tone)| Row {
            label,
            value: value.unwrap_or_else(|| "\u{2014}".to_owned()),
            icon,
            tone,
        })
        .collect()
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::files::scratch::Tree;

    fn fixture(files: &[(&str, &str)]) -> Tree {
        Tree::new("panel-stats", files)
    }

    const WIRELESS: &str =
        "Inter-| sta-|   Quality        |   Discarded packets               | Missed | WE
 face | tus | link level noise |  nwid  crypt   frag  retry   misc | beacon | 22
 wlan0: 0000   70.  -18.  -256        0      0      0      0     15        0";

    #[test]
    fn cpu_percent_needs_two_samples() {
        let mut sampler = Sampler::default();
        let first = fixture(&[(
            "proc/stat",
            "cpu  7926 2 11242 2609431 660 3166 1178 0 0 0\ncpu0 1 2 3 4 5 6 7 8 0 0",
        )]);
        assert_eq!(sampler.sample(&first.0).cpu_percent, None);
        // +100 busy (user 50, system 30, irq 20), +300 idle/iowait, guest columns ignored.
        let second = fixture(&[(
            "proc/stat",
            "cpu  7976 2 11272 2609631 760 3186 1178 0 999 999",
        )]);
        assert_eq!(sampler.sample(&second.0).cpu_percent, Some(25.0));
        assert_eq!(sampler.sample(&second.0).cpu_percent, None);
    }

    #[test]
    fn reads_memory_temperature_wifi_uptime_and_app_memory() {
        let root = fixture(&[
            (
                "proc/meminfo",
                "MemTotal:        5658688 kB\nMemFree:          100000 kB\nMemAvailable:    4990440 kB",
            ),
            ("sys/class/thermal/thermal_zone0/type", "cpu0-thermal"),
            ("sys/class/thermal/thermal_zone0/temp", "41100"),
            ("sys/class/thermal/thermal_zone1/type", "cpu7-thermal"),
            ("sys/class/thermal/thermal_zone1/temp", "59100"),
            ("sys/class/thermal/thermal_zone2/type", "gpu-top-thermal"),
            ("sys/class/thermal/thermal_zone2/temp", "86800"),
            ("sys/class/thermal/thermal_zone3/type", "qcom-battery"),
            ("sys/class/thermal/thermal_zone3/temp", "97500"),
            ("sys/class/thermal/cooling_device0/type", "cpu"),
            ("proc/net/wireless", WIRELESS),
            ("proc/uptime", "3294.75 26094.40"),
            (
                "proc/self/status",
                "Name:\tpanel\nVmRSS:\t   19876 kB\nThreads:\t4",
            ),
        ]);
        let stats = Sampler::default().sample(&root.0);
        assert_eq!(stats.memory_total_mib, Some(5526));
        assert_eq!(stats.memory_used_mib, Some(652));
        assert_eq!(stats.cpu_celsius, Some(59.1));
        assert_eq!(stats.wifi_percent, Some(100));
        assert_eq!(stats.uptime_seconds, Some(3294));
        assert_eq!(stats.app_memory_mib, Some(19));
    }

    #[test]
    fn wifi_quality_scales_to_seventy() {
        let wireless = WIRELESS.replace("70.", "35.");
        let root = fixture(&[("proc/net/wireless", &wireless)]);
        assert_eq!(Sampler::default().sample(&root.0).wifi_percent, Some(50));
        let header_only: String = WIRELESS.lines().take(2).collect::<Vec<_>>().join("\n");
        let root = fixture(&[("proc/net/wireless", &header_only)]);
        assert_eq!(Sampler::default().sample(&root.0).wifi_percent, None);
    }

    #[test]
    fn missing_or_malformed_files_give_none() {
        let root = fixture(&[
            ("proc/stat", "cpu  x y"),
            ("proc/uptime", "soon"),
            ("proc/meminfo", "MemTotal: lots kB"),
        ]);
        let mut sampler = Sampler::default();
        sampler.sample(&root.0);
        assert_eq!(sampler.sample(&root.0), Stats::default());
        assert_eq!(
            Sampler::default().sample(Path::new("/nonexistent/panel")),
            Stats::default()
        );
    }

    fn row(rows: &[Row], label: &str) -> Row {
        rows.iter().find(|r| r.label == label).cloned().unwrap()
    }

    fn value(rows: &[Row], label: &str) -> String {
        row(rows, label).value
    }

    #[test]
    fn rows_format_each_value() {
        let stats = Stats {
            cpu_percent: Some(12.4),
            memory_used_mib: Some(640),
            memory_total_mib: Some(5526),
            cpu_celsius: Some(43.4),
            wifi_percent: Some(100),
            uptime_seconds: Some(42 * 60 + 5),
            app_memory_mib: Some(19),
        };
        let battery = Battery {
            percent: 79,
            charging: true,
            celsius: Some(38.0),
        };
        let rows = rows(&stats, Some(&battery), true);
        let labels: Vec<&str> = rows.iter().map(|r| r.label).collect();
        assert_eq!(
            labels,
            [
                "CPU",
                "Memory",
                "CPU temperature",
                "Wi-Fi",
                "Uptime",
                "Battery",
                "This app"
            ]
        );
        assert_eq!(value(&rows, "CPU"), "12%");
        assert_eq!(value(&rows, "Memory"), "640 / 5,526 MiB");
        assert_eq!(value(&rows, "CPU temperature"), "43°C");
        assert_eq!(value(&rows, "Wi-Fi"), "100%");
        assert_eq!(value(&rows, "Uptime"), "42 min");
        assert_eq!(value(&rows, "Battery"), battery_text(Some(&battery)));
        assert_eq!(value(&rows, "This app"), "19 MiB");
    }

    #[test]
    fn uptime_formats_each_range() {
        let uptime = |seconds| {
            value(
                &rows(
                    &Stats {
                        uptime_seconds: Some(seconds),
                        ..Stats::default()
                    },
                    None,
                    false,
                ),
                "Uptime",
            )
        };
        assert_eq!(uptime(59), "0 min");
        assert_eq!(uptime(3294), "54 min");
        assert_eq!(uptime(3600 + 23 * 60), "1 h 23 min");
        assert_eq!(uptime(3 * 86400 + 4 * 3600 + 59), "3 d 4 h");
    }

    #[test]
    fn rows_without_values_show_a_dash_and_omit_battery_when_absent() {
        let with_bat = rows(&Stats::default(), None, true);
        assert_eq!(with_bat.len(), 7);
        assert!(
            with_bat.iter().all(|r| r.value == "\u{2014}"),
            "{with_bat:?}"
        );

        let without_bat = rows(&Stats::default(), None, false);
        assert_eq!(without_bat.len(), 6);
        assert!(without_bat.iter().all(|r| r.label != "Battery"));
    }

    #[test]
    fn thermal_detection_falls_back_to_soc_and_hwmon() {
        let tier2 = fixture(&[
            ("sys/class/thermal/thermal_zone0/type", "gpu-thermal"),
            ("sys/class/thermal/thermal_zone0/temp", "90000"),
            ("sys/class/thermal/thermal_zone1/type", "soc-thermal"),
            ("sys/class/thermal/thermal_zone1/temp", "51200"),
        ]);
        assert_eq!(Sampler::default().sample(&tier2.0).cpu_celsius, Some(51.2));

        let tier3 = fixture(&[
            ("sys/class/hwmon/hwmon0/name", "nvme"),
            ("sys/class/hwmon/hwmon0/temp1_input", "80000"),
            ("sys/class/hwmon/hwmon1/name", "k10temp"),
            ("sys/class/hwmon/hwmon1/temp1_input", "62500"),
            ("sys/class/hwmon/hwmon1/temp2_input", "64000"),
        ]);
        assert_eq!(Sampler::default().sample(&tier3.0).cpu_celsius, Some(64.0));
    }

    #[test]
    fn every_icon_is_in_the_font() {
        let battery = |percent, charging| Battery {
            percent,
            charging,
            celsius: None,
        };
        for wifi in [None, Some(0), Some(15), Some(40), Some(60), Some(90)] {
            for battery in [None, Some(battery(10, false)), Some(battery(50, true))] {
                let stats = Stats {
                    wifi_percent: wifi,
                    cpu_celsius: Some(80.0),
                    ..Stats::default()
                };
                for r in rows(&stats, battery.as_ref(), true) {
                    assert!(crate::icons::glyph(r.icon).is_some(), "{}", r.icon);
                }
            }
        }
    }

    #[test]
    fn readings_worth_noticing_are_tinted() {
        let tone = |stats: Stats, battery: Option<Battery>, label| {
            row(&rows(&stats, battery.as_ref(), true), label).tone
        };
        let celsius = |c| Stats {
            cpu_celsius: Some(c),
            ..Stats::default()
        };
        assert_eq!(
            tone(celsius(65.0), None, "CPU temperature"),
            StatTone::Plain
        );
        assert_eq!(tone(celsius(72.0), None, "CPU temperature"), StatTone::Warn);
        assert_eq!(tone(celsius(88.0), None, "CPU temperature"), StatTone::Bad);
        let battery = |percent, charging| {
            Some(Battery {
                percent,
                charging,
                celsius: None,
            })
        };
        assert_eq!(
            tone(Stats::default(), battery(15, true), "Battery"),
            StatTone::Good
        );
        assert_eq!(
            tone(Stats::default(), battery(15, false), "Battery"),
            StatTone::Warn
        );
        assert_eq!(
            tone(Stats::default(), battery(60, false), "Battery"),
            StatTone::Plain
        );
        let wifi = |p| Stats {
            wifi_percent: Some(p),
            ..Stats::default()
        };
        assert_eq!(tone(wifi(20), None, "Wi-Fi"), StatTone::Warn);
        assert_eq!(tone(wifi(70), None, "Wi-Fi"), StatTone::Plain);
    }
}
