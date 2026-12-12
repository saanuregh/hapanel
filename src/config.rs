//! Startup configuration: CLI flags, `HAPANEL_*` environment variables, optional TOML file,
//! Home Assistant URL normalization, and token loading.

use std::path::{Path, PathBuf};

use serde::Deserialize;

use crate::client::art;

const DEFAULT_DAY_PERCENT: u8 = 100;
const DEFAULT_NIGHT_PERCENT: u8 = 20;

#[derive(Debug, Clone, PartialEq, Eq)]
pub enum DeviceSelect {
    Off,
    Auto,
    Path(PathBuf),
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct BacklightConfig {
    pub device: DeviceSelect,
    pub day_percent: u8,
    pub night_percent: u8,
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Config {
    pub ws_url: String,
    pub token_file: PathBuf,
    pub dashboard: Option<String>,
    pub stats: bool,
    pub battery: DeviceSelect,
    pub backlight: Option<BacklightConfig>,
    pub warnings: Vec<String>,
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub enum CliAction {
    Run(Config),
    Help(String),
    Version(String),
}

#[derive(Debug, Default, Deserialize)]
#[serde(deny_unknown_fields)]
struct FileConfig {
    url: Option<String>,
    token_file: Option<PathBuf>,
    dashboard: Option<String>,
    stats: Option<bool>,
    battery: Option<String>,
    backlight: Option<FileBacklight>,
}

#[derive(Debug, Default, Deserialize)]
#[serde(deny_unknown_fields)]
struct FileBacklight {
    device: Option<String>,
    day_percent: Option<u8>,
    night_percent: Option<u8>,
}

#[derive(Default)]
struct CliOverrides {
    config_path: Option<PathBuf>,
    url: Option<String>,
    token_file: Option<PathBuf>,
    dashboard: Option<String>,
    no_stats: bool,
    battery: Option<String>,
    backlight_device: Option<String>,
    day_percent: Option<u8>,
    night_percent: Option<u8>,
    help: bool,
    version: bool,
}

pub fn help_text() -> String {
    format!(
        "\
hapanel {version} — native full-screen Home Assistant kiosk

USAGE:
    hapanel [OPTIONS]

OPTIONS:
    -c, --config <PATH>            TOML config file (default: $XDG_CONFIG_HOME/hapanel/config.toml or /etc/hapanel/config.toml)
        --url <URL>                Home Assistant URL (https://, http://, wss://, or ws://)
        --token-file <PATH>        File containing a Home Assistant long-lived access token
        --dashboard <PATH>         Home Assistant dashboard url_path (omit for default)
        --no-stats                 Hide the host stats page
        --battery <auto|off|PATH>  Power supply sysfs dir (default: auto)
        --backlight <auto|off|PATH> Backlight sysfs dir (opt-in; default: off)
        --day-brightness <1-100>   Daytime backlight percentage
        --night-brightness <0-100> Nighttime backlight percentage (<= day)
    -h, --help                     Print help and exit
    -V, --version                  Print version and exit

ENVIRONMENT:
    HAPANEL_CONFIG, HAPANEL_URL, HAPANEL_TOKEN_FILE, HAPANEL_DASHBOARD,
    HAPANEL_STATS, HAPANEL_BATTERY, HAPANEL_BACKLIGHT,
    HAPANEL_DAY_BRIGHTNESS, HAPANEL_NIGHT_BRIGHTNESS,
    CREDENTIALS_DIRECTORY (reads ha-token when no token file is set)
",
        version = env!("CARGO_PKG_VERSION")
    )
}

pub fn version_text() -> String {
    format!("hapanel {}", env!("CARGO_PKG_VERSION"))
}

/// Normalizes a Home Assistant HTTP(S) or WS(S) URL to a validated WebSocket endpoint URL.
pub fn parse_ha_url(raw: &str) -> Result<String, String> {
    let trimmed = raw.trim();
    if trimmed.is_empty() {
        return Err("Home Assistant URL is empty".into());
    }
    if trimmed
        .chars()
        .any(|c| c.is_whitespace() || c.is_control() || matches!(c, '?' | '#'))
    {
        return Err(format!(
            "invalid Home Assistant URL {trimmed:?}: must not contain whitespace, query, or fragment"
        ));
    }
    let (ws_scheme, rest) = if let Some(rest) = trimmed.strip_prefix("https://") {
        ("wss://", rest)
    } else if let Some(rest) = trimmed.strip_prefix("http://") {
        ("ws://", rest)
    } else if let Some(rest) = trimmed.strip_prefix("wss://") {
        ("wss://", rest)
    } else if let Some(rest) = trimmed.strip_prefix("ws://") {
        ("ws://", rest)
    } else {
        return Err(format!(
            "invalid Home Assistant URL {trimmed:?}: expected https://, http://, wss://, or ws://"
        ));
    };

    let (authority, path) = match rest.find('/') {
        Some(idx) => (&rest[..idx], &rest[idx..]),
        None => (rest, ""),
    };
    let clean_path = path.trim_end_matches('/');
    let ws_path = if clean_path.ends_with("/api/websocket") {
        clean_path.to_owned()
    } else {
        format!("{clean_path}/api/websocket")
    };
    let ws_url = format!("{ws_scheme}{authority}{ws_path}");
    if art::base(&ws_url).is_none() {
        return Err(format!(
            "invalid Home Assistant URL {trimmed:?}: missing host, userinfo not allowed, or bad port"
        ));
    }
    Ok(ws_url)
}

/// Reads and trims a token file; rejects missing, unreadable, or empty files without logging bytes.
pub fn read_token(path: &Path) -> Result<String, String> {
    let raw = std::fs::read_to_string(path)
        .map_err(|error| format!("reading token file {}: {error}", path.display()))?;
    let token = raw.trim();
    if token.is_empty() {
        return Err(format!("token file {} is empty", path.display()));
    }
    Ok(token.to_owned())
}

/// Loads configuration using the real process arguments, environment, and filesystem.
pub fn load_process() -> Result<CliAction, String> {
    let args: Vec<String> = std::env::args().skip(1).collect();
    load(
        &args,
        &|key| std::env::var(key).ok(),
        &|path| path.exists(),
        &|path| std::fs::read_to_string(path),
    )
}

pub fn load(
    args: &[String],
    env: &dyn Fn(&str) -> Option<String>,
    fs_exists: &dyn Fn(&Path) -> bool,
    read_file: &dyn Fn(&Path) -> Result<String, std::io::Error>,
) -> Result<CliAction, String> {
    let cli = parse_args(args)?;
    if cli.help {
        return Ok(CliAction::Help(help_text()));
    }
    if cli.version {
        return Ok(CliAction::Version(version_text()));
    }

    let config_path = cli
        .config_path
        .or_else(|| non_empty_env(env, "HAPANEL_CONFIG").map(PathBuf::from))
        .or_else(|| discover_config(env, fs_exists));
    let file_cfg = match config_path {
        Some(path) => {
            let text = read_file(&path)
                .map_err(|error| format!("reading config {}: {error}", path.display()))?;
            toml::from_str::<FileConfig>(&text)
                .map_err(|error| format!("parsing config {}: {error}", path.display()))?
        }
        None => FileConfig::default(),
    };

    let raw_url = cli
        .url
        .or_else(|| non_empty_env(env, "HAPANEL_URL"))
        .or(file_cfg.url)
        .ok_or_else(|| {
            "Home Assistant URL not set (use --url, HAPANEL_URL, or `url` in config.toml)"
                .to_owned()
        })?;
    let ws_url = parse_ha_url(&raw_url)?;

    let token_file = cli
        .token_file
        .or_else(|| non_empty_env(env, "HAPANEL_TOKEN_FILE").map(PathBuf::from))
        .or(file_cfg.token_file)
        .or_else(|| {
            non_empty_env(env, "CREDENTIALS_DIRECTORY").map(|dir| PathBuf::from(dir).join("ha-token"))
        })
        .ok_or_else(|| {
            "token file not set (use --token-file, HAPANEL_TOKEN_FILE, `token_file` in config.toml, or systemd LoadCredential=ha-token:...)".to_owned()
        })?;

    let dashboard = cli
        .dashboard
        .or_else(|| non_empty_env(env, "HAPANEL_DASHBOARD"))
        .or(file_cfg.dashboard)
        .filter(|d| !d.trim().is_empty());

    let env_stats = match non_empty_env(env, "HAPANEL_STATS") {
        Some(val) => Some(parse_bool(&val, "HAPANEL_STATS")?),
        None => None,
    };
    let stats = if cli.no_stats {
        false
    } else {
        env_stats.or(file_cfg.stats).unwrap_or(true)
    };

    let battery_raw = cli
        .battery
        .or_else(|| non_empty_env(env, "HAPANEL_BATTERY"))
        .or(file_cfg.battery);
    let battery = match battery_raw {
        Some(raw) => parse_device(&raw, "battery")?,
        None => DeviceSelect::Auto,
    };

    let env_day = match non_empty_env(env, "HAPANEL_DAY_BRIGHTNESS") {
        Some(val) => Some(parse_percent(&val, "HAPANEL_DAY_BRIGHTNESS")?),
        None => None,
    };
    let env_night = match non_empty_env(env, "HAPANEL_NIGHT_BRIGHTNESS") {
        Some(val) => Some(parse_percent(&val, "HAPANEL_NIGHT_BRIGHTNESS")?),
        None => None,
    };
    let env_backlight = non_empty_env(env, "HAPANEL_BACKLIGHT");

    let has_table = file_cfg.backlight.is_some();
    let file_bl = file_cfg.backlight.unwrap_or_default();
    let device_raw = cli.backlight_device.or(env_backlight).or(file_bl.device);
    let device_opt = match device_raw {
        Some(raw) => Some(parse_device(&raw, "backlight")?),
        None => None,
    };
    let cli_brightness_set = cli.day_percent.is_some() || cli.night_percent.is_some();
    let day_opt = cli.day_percent.or(env_day).or(file_bl.day_percent);
    let night_opt = cli.night_percent.or(env_night).or(file_bl.night_percent);

    let mut warnings = Vec::new();
    let backlight = match device_opt {
        Some(DeviceSelect::Off) => {
            if cli_brightness_set {
                warnings.push(
                    "ignoring brightness flags because backlight is off; pass --backlight auto to enable"
                        .to_owned(),
                );
            }
            None
        }
        Some(device) => Some(resolve_backlight(device, day_opt, night_opt)?),
        None if has_table || day_opt.is_some() || night_opt.is_some() => {
            Some(resolve_backlight(DeviceSelect::Auto, day_opt, night_opt)?)
        }
        None => None,
    };

    Ok(CliAction::Run(Config {
        ws_url,
        token_file,
        dashboard,
        stats,
        battery,
        backlight,
        warnings,
    }))
}

fn resolve_backlight(
    device: DeviceSelect,
    day: Option<u8>,
    night: Option<u8>,
) -> Result<BacklightConfig, String> {
    let (day_percent, night_percent) = match (day, night) {
        (None, None) => (DEFAULT_DAY_PERCENT, DEFAULT_NIGHT_PERCENT),
        (Some(d), None) => (d, d),
        (None, Some(n)) => (DEFAULT_DAY_PERCENT, n),
        (Some(d), Some(n)) => (d, n),
    };
    if !(1..=100).contains(&day_percent) {
        return Err(format!(
            "day brightness must be between 1 and 100 (got {day_percent})"
        ));
    }
    if night_percent > 100 {
        return Err(format!(
            "night brightness must be between 0 and 100 (got {night_percent})"
        ));
    }
    if night_percent > day_percent {
        return Err(format!(
            "night brightness ({night_percent}%) cannot exceed day brightness ({day_percent}%)"
        ));
    }
    Ok(BacklightConfig {
        device,
        day_percent,
        night_percent,
    })
}

fn discover_config(
    env: &dyn Fn(&str) -> Option<String>,
    fs_exists: &dyn Fn(&Path) -> bool,
) -> Option<PathBuf> {
    let xdg = non_empty_env(env, "XDG_CONFIG_HOME")
        .map(PathBuf::from)
        .or_else(|| non_empty_env(env, "HOME").map(|h| PathBuf::from(h).join(".config")))
        .map(|base| base.join("hapanel").join("config.toml"));
    if let Some(path) = xdg
        && fs_exists(&path)
    {
        return Some(path);
    }
    let etc = PathBuf::from("/etc/hapanel/config.toml");
    if fs_exists(&etc) {
        return Some(etc);
    }
    None
}

fn non_empty_env(env: &dyn Fn(&str) -> Option<String>, key: &str) -> Option<String> {
    env(key).filter(|v| !v.trim().is_empty())
}

fn parse_device(raw: &str, name: &str) -> Result<DeviceSelect, String> {
    let trimmed = raw.trim();
    match trimmed {
        "" => Err(format!("{name} setting cannot be empty")),
        "auto" => Ok(DeviceSelect::Auto),
        "off" => Ok(DeviceSelect::Off),
        path => Ok(DeviceSelect::Path(PathBuf::from(path))),
    }
}

fn parse_bool(raw: &str, name: &str) -> Result<bool, String> {
    match raw.trim().to_ascii_lowercase().as_str() {
        "1" | "true" | "yes" | "on" => Ok(true),
        "0" | "false" | "no" | "off" => Ok(false),
        other => Err(format!("invalid boolean for {name}: {other:?}")),
    }
}

fn parse_percent(raw: &str, name: &str) -> Result<u8, String> {
    raw.trim()
        .parse::<u8>()
        .map_err(|_| format!("invalid percentage for {name}: {raw:?} (expected integer 0..=100)"))
}

fn parse_args(args: &[String]) -> Result<CliOverrides, String> {
    let mut out = CliOverrides::default();
    let mut i = 0;
    while i < args.len() {
        let arg = args[i].as_str();
        let (flag, inline_val) = match arg.split_once('=') {
            Some((k, v)) if k.starts_with('-') => (k, Some(v)),
            _ => (arg, None),
        };
        let mut take_val = |name: &str| -> Result<String, String> {
            if let Some(v) = inline_val {
                return Ok(v.to_owned());
            }
            i += 1;
            args.get(i)
                .cloned()
                .ok_or_else(|| format!("missing value for {name}"))
        };
        match flag {
            "-h" | "--help" => {
                out.help = true;
                return Ok(out);
            }
            "-V" | "--version" => {
                out.version = true;
                return Ok(out);
            }
            "-c" | "--config" => out.config_path = Some(PathBuf::from(take_val(flag)?)),
            "--url" => out.url = Some(take_val(flag)?),
            "--token-file" => out.token_file = Some(PathBuf::from(take_val(flag)?)),
            "--dashboard" => out.dashboard = Some(take_val(flag)?),
            "--no-stats" => {
                if inline_val.is_some() {
                    return Err("--no-stats does not take a value".into());
                }
                out.no_stats = true;
            }
            "--battery" => out.battery = Some(take_val(flag)?),
            "--backlight" => out.backlight_device = Some(take_val(flag)?),
            "--day-brightness" => {
                out.day_percent = Some(parse_percent(&take_val(flag)?, flag)?);
            }
            "--night-brightness" => {
                out.night_percent = Some(parse_percent(&take_val(flag)?, flag)?);
            }
            "--token" => {
                return Err(
                    "raw --token is not supported (it leaks in process lists); use --token-file"
                        .into(),
                );
            }
            other => return Err(format!("unknown argument {other:?} (try --help)")),
        }
        i += 1;
    }
    Ok(out)
}

#[cfg(test)]
mod tests {
    use std::collections::HashMap;

    use super::*;
    use crate::files::scratch::Tree;

    fn run_load(
        args: &[&str],
        env_pairs: &[(&str, &str)],
        files: &[(&str, &str)],
    ) -> Result<CliAction, String> {
        let args: Vec<String> = args.iter().map(|s| (*s).to_owned()).collect();
        let env_map: HashMap<String, String> = env_pairs
            .iter()
            .map(|(k, v)| ((*k).to_owned(), (*v).to_owned()))
            .collect();
        let file_map: HashMap<PathBuf, String> = files
            .iter()
            .map(|(k, v)| (PathBuf::from(k), (*v).to_owned()))
            .collect();
        load(
            &args,
            &|k| env_map.get(k).cloned(),
            &|p| file_map.contains_key(p),
            &|p| {
                file_map
                    .get(p)
                    .cloned()
                    .ok_or_else(|| std::io::Error::new(std::io::ErrorKind::NotFound, "not found"))
            },
        )
    }

    #[test]
    fn normalizes_http_https_and_ws_urls() {
        assert_eq!(
            parse_ha_url("https://ha.example.com").unwrap(),
            "wss://ha.example.com/api/websocket"
        );
        assert_eq!(
            parse_ha_url("http://192.168.1.5:8123/").unwrap(),
            "ws://192.168.1.5:8123/api/websocket"
        );
        assert_eq!(
            parse_ha_url("https://example.com/ha/").unwrap(),
            "wss://example.com/ha/api/websocket"
        );
        assert_eq!(
            parse_ha_url("wss://[fd00::5]:8443/api/websocket").unwrap(),
            "wss://[fd00::5]:8443/api/websocket"
        );

        for bad in [
            "",
            "ha.local:8123",
            "ftp://ha.local",
            "https://",
            "https://user@ha.local",
            "https://[::1]@evil.com",
            "https://[::1]junk",
            "https://ha.local?x=1",
            "https://ha.local#top",
            "https://ha.local/bad path",
        ] {
            assert!(parse_ha_url(bad).is_err(), "expected error for {bad:?}");
        }
    }

    #[test]
    fn precedence_is_cli_over_env_over_toml_over_credentials() {
        let toml = r#"
url = "https://from-toml.local"
dashboard = "toml-dash"
stats = false
battery = "/sys/class/power_supply/toml-bat"
[backlight]
device = "/sys/class/backlight/toml-bl"
day_percent = 50
night_percent = 10
"#;
        let CliAction::Run(cfg) = run_load(
            &["--dashboard=cli-dash", "--day-brightness", "80"],
            &[
                ("HAPANEL_URL", "https://from-env.local"),
                ("HAPANEL_DASHBOARD", "env-dash"),
                ("HAPANEL_STATS", "true"),
                ("CREDENTIALS_DIRECTORY", "/run/cred"),
            ],
            &[("/etc/hapanel/config.toml", toml)],
        )
        .unwrap() else {
            panic!("expected Run");
        };
        assert_eq!(cfg.ws_url, "wss://from-env.local/api/websocket");
        assert_eq!(cfg.token_file, PathBuf::from("/run/cred/ha-token"));
        assert_eq!(cfg.dashboard.as_deref(), Some("cli-dash"));
        assert!(cfg.stats);
        assert_eq!(
            cfg.battery,
            DeviceSelect::Path(PathBuf::from("/sys/class/power_supply/toml-bat"))
        );
        let bl = cfg.backlight.unwrap();
        assert_eq!(
            bl.device,
            DeviceSelect::Path(PathBuf::from("/sys/class/backlight/toml-bl"))
        );
        assert_eq!((bl.day_percent, bl.night_percent), (80, 10));
    }

    #[test]
    fn xdg_config_wins_over_etc_and_explicit_missing_config_errors() {
        let CliAction::Run(cfg) = run_load(
            &[],
            &[
                ("XDG_CONFIG_HOME", "/home/u/.config"),
                ("CREDENTIALS_DIRECTORY", "/run/cred"),
            ],
            &[
                (
                    "/home/u/.config/hapanel/config.toml",
                    "url = \"https://xdg.local\"\n",
                ),
                ("/etc/hapanel/config.toml", "url = \"https://etc.local\"\n"),
            ],
        )
        .unwrap() else {
            panic!("expected Run");
        };
        assert_eq!(cfg.ws_url, "wss://xdg.local/api/websocket");

        let err = run_load(&["-c", "/nope.toml"], &[], &[]).unwrap_err();
        assert!(err.contains("/nope.toml"), "{err}");
    }

    #[test]
    fn rejects_unknown_toml_fields_raw_token_and_bad_brightness() {
        let err = run_load(
            &["--config", "/c.toml"],
            &[],
            &[("/c.toml", "url = \"https://ha.local\"\nunknown = 1\n")],
        )
        .unwrap_err();
        assert!(err.contains("unknown"), "{err}");

        assert!(run_load(&["--token", "abc"], &[], &[]).is_err());

        for bad_args in [
            &[
                "--url",
                "https://ha.local",
                "--token-file",
                "/t",
                "--day-brightness",
                "0",
            ][..],
            &[
                "--url",
                "https://ha.local",
                "--token-file",
                "/t",
                "--day-brightness",
                "0.10",
            ],
            &[
                "--url",
                "https://ha.local",
                "--token-file",
                "/t",
                "--day-brightness",
                "10",
                "--night-brightness",
                "20",
            ],
        ] {
            assert!(run_load(bad_args, &[], &[]).is_err(), "{bad_args:?}");
        }
    }

    #[test]
    fn backlight_defaults_and_off_override_rules() {
        // Default: opt-in (None).
        let CliAction::Run(cfg) = run_load(
            &["--url", "https://ha.local", "--token-file", "/t"],
            &[],
            &[],
        )
        .unwrap() else {
            panic!("expected Run");
        };
        assert!(cfg.backlight.is_none());

        // Only day set -> night == day (no dimming, no night > day error).
        let CliAction::Run(cfg) = run_load(
            &[
                "--url",
                "https://ha.local",
                "--token-file",
                "/t",
                "--day-brightness",
                "10",
            ],
            &[],
            &[],
        )
        .unwrap() else {
            panic!("expected Run");
        };
        assert_eq!(
            cfg.backlight,
            Some(BacklightConfig {
                device: DeviceSelect::Auto,
                day_percent: 10,
                night_percent: 10,
            })
        );

        // Explicit off in TOML + CLI brightness flag -> stays None with a warning.
        let CliAction::Run(cfg) = run_load(
            &["--day-brightness", "50", "--token-file", "/t"],
            &[],
            &[(
                "/etc/hapanel/config.toml",
                "url = \"https://ha.local\"\n[backlight]\ndevice = \"off\"\n",
            )],
        )
        .unwrap() else {
            panic!("expected Run");
        };
        assert!(cfg.backlight.is_none());
        assert_eq!(cfg.warnings.len(), 1);
    }

    #[test]
    fn read_token_trims_and_rejects_empty() {
        let tree = Tree::new(
            "hapanel-token",
            &[("good", "  abc123\n"), ("empty", "  \n")],
        );
        assert_eq!(read_token(&tree.0.join("good")).unwrap(), "abc123");
        let err = read_token(&tree.0.join("empty")).unwrap_err();
        assert!(err.contains("empty"), "{err}");
    }
}
