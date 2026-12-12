# hapanel

A fast, native full-screen Home Assistant wall panel kiosk for Linux, built with Rust and
[Slint](https://slint.dev).

`hapanel` renders directly to DRM/KMS + `libinput` with **no browser and no compositor** — keeping
memory and CPU use low on recycled phones, tablets, and single-board computers.

<p align="center">
  <img src="docs/screenshots/home.png" alt="Home view: weather, clocks, lights, sensor graph, and energy distribution" width="205">
  <img src="docs/screenshots/media.png" alt="Media player with album art, calendar grid, and to-do list" width="205">
  <img src="docs/screenshots/weather.png" alt="Weather detail sheet with 24-hour curve and 7-day forecast" width="205">
  <img src="docs/screenshots/sheet-light.png" alt="Light detail sheet with brightness slider, colour swatches, and 24-hour history" width="205">
</p>

## Features

- **Native Home Assistant WebSocket client**: connects over `wss://` or `ws://`, subscribes only to
  entities shown on the dashboard, and reloads automatically when the Lovelace dashboard changes.
- **Built-in Lovelace card support**:
  - Tiles, lights, fans, switches, buttons, sensors (with sparkline trend graphs), entities, glance,
    and auto-grouped stacks/grids
  - Weather forecast card (24-hour curve + animated sky backdrop) and 7-day weather detail sheet
  - Digital and analog clock cards
  - Distribution / energy breakdown bars
  - Media player controls with album art
  - Calendar month grid + upcoming events
  - To-do lists with tap-to-complete
  - Detail sheets for lights (brightness + color/Kelvin swatches), fans (speed + presets), switches,
    and 24-hour numeric/state history
- **Zero-config kiosk ergonomics**:
  - Offline builds with bundled Inter + full Material Design Icons (7,430 `mdi:*` icons)
  - Optional automatic screen brightness dimming at night while idle
  - Built-in host stats page (CPU, memory, temperature, Wi-Fi, uptime, auto-detected battery, RSS),
    opt-out via `--no-stats`
  - Hardened `systemd` service (`DynamicUser`, `LoadCredential`, `WatchdogSec=60`, `MemoryMax=256M`)
    and reusable NixOS module

## Quick start (preview on your laptop)

Create a Long-Lived Access Token in Home Assistant (Profile → Security) and save it to a file
(`chmod 600 ~/.config/hapanel/token`), then run in a desktop window:

```sh
# With Nix:
nix run github:saanuregh/hapanel#desktop -- \
  --url https://homeassistant.local:8123 \
  --token-file ~/.config/hapanel/token

# Or with Cargo:
cargo run --no-default-features --features desktop -- \
  --url https://homeassistant.local:8123 \
  --token-file ~/.config/hapanel/token
```

## Configuration

Settings load with precedence **CLI flags > `HAPANEL_*` env vars > TOML config file > systemd
`CREDENTIALS_DIRECTORY/ha-token` > defaults**.

By default, `hapanel` looks for `$XDG_CONFIG_HOME/hapanel/config.toml` (falling back to
`~/.config/hapanel/config.toml`), then `/etc/hapanel/config.toml`. Pass `-c / --config <PATH>` or
`HAPANEL_CONFIG` to override.

See [`contrib/config.toml.example`](contrib/config.toml.example) for a complete template:

```toml
url = "https://homeassistant.local:8123"
# dashboard = "dashboard-panel"
# stats = true
# battery = "auto"

# [backlight]
# device = "auto"
# day_percent = 80
# night_percent = 15
```

Raw tokens are never accepted on the command line or in environment variables so they cannot leak
through process lists. Always pass a token file or use systemd `LoadCredential=ha-token:...`.

### Renderer and display scale

`hapanel` uses Slint's standard environment variables for the LinuxKMS backend:

- `SLINT_BACKEND=linuxkms-femtovg` (GPU, default) or `SLINT_BACKEND=linuxkms-software` (CPU fallback
  for boards without Mesa/GBM)
- `SLINT_SCALE_FACTOR=2.5` (adjust logical UI scale for high-DPI screens)

## Installing on NixOS

Add `hapanel` as a flake input and import `hapanel.nixosModules.default`:

```nix
{
  services.hapanel = {
    enable = true;
    url = "https://homeassistant.local:8123";
    tokenFile = "/var/lib/hapanel/ha-token";
    dashboard = "dashboard-panel";
    scaleFactor = 2.5;
    backlight = {
      enable = true;
      dayPercent = 80;
      nightPercent = 15;
    };
  };
}
```

## Installing on Debian / Raspberry Pi OS / other Linux

1. Build the kiosk binary (requires `pkg-config`, `libfontconfig`, `libfreetype`, `libdrm`,
   `libgbm`, `libinput`, `libxkbcommon`, `libudev` headers):
   ```sh
   cargo build --release
   sudo install -m 755 target/release/hapanel /usr/local/bin/hapanel
   ```
2. Create `/etc/hapanel/token` (`chmod 600`) and copy `contrib/config.toml.example` to
   `/etc/hapanel/config.toml`.
3. Install `contrib/hapanel.service` to `/etc/systemd/system/hapanel.service` (and
   `contrib/99-hapanel-backlight.rules` to `/etc/udev/rules.d/` if enabling backlight control).
4. Disable `getty@tty1` so the console login prompt does not paint over the screen, then enable
   `hapanel.service`:
   ```sh
   sudo systemctl disable --now getty@tty1
   sudo systemctl enable --now hapanel.service
   ```

## Development

```sh
# Enter dev shell (or use your local Rust toolchain):
nix develop

# Run tests and clippy:
SLINT_EMIT_DEBUG_INFO=1 cargo test --no-default-features
cargo clippy --all-targets -- -D warnings

# Render deterministic screenshots of all cards and weather skies:
python3 examples/screens.py render /tmp/hapanel-screens
```

## License

MIT — see [`LICENSE`](LICENSE). Bundled fonts (Inter and Material Design Icons) carry their own
open-source licenses documented in [`assets/fonts/LICENSES.md`](assets/fonts/LICENSES.md).
