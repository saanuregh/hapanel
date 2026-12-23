# hapanel

A fast, native full-screen Home Assistant wall panel kiosk for Linux, built in pure **Go**
(`CGO_ENABLED=0`) with [MyGo](https://github.com/egoist/mygo).

`hapanel` renders directly to Linux DRM/KMS + `evdev`/`libinput` with **no browser, no compositor,
and no Cgo** — keeping memory (~42–46 MiB RSS) and idle CPU (~0.03%) low on recycled phones,
tablets, and single-board computers.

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
  - Single self-contained static binary (~17.5 MiB stripped with `-tags mygo_drm`, zero `.so`
    dependencies) with embedded Inter (static 400/500/600/700 subsets) + full Material Design Icons
    (7,430 `mdi:*` icons)
  - Optional automatic screen brightness dimming at night while idle
  - Optional Linux `evdev` haptic (`FF_RUMBLE`) and synthesized ALSA/PipeWire speaker feedback, with
    live volume control (Stats page slider + hardware Volume Up/Down keys with HUD), saved state
    (`state.json`), and automatic night muting
  - Built-in host stats page (CPU, memory, temperature, Wi-Fi, uptime, auto-detected battery, RSS),
    opt-out via `--no-stats`
  - Hardened `systemd` service (`DynamicUser`, `LoadCredential`, `WatchdogSec=60`, `MemoryMax=256M`),
    reusable NixOS module, and `.deb` packages via `nfpm`

## Quick start (preview on your laptop)

Create a Long-Lived Access Token in Home Assistant (Profile → Security) and save it to a file
(`chmod 600 ~/.config/hapanel/token`), then run in a desktop window:

```sh
# With Nix:
nix run github:saanuregh/hapanel#desktop -- \
  --url https://homeassistant.local:8123 \
  --token-file ~/.config/hapanel/token

# Or with Make + Go (CGO_ENABLED=0):
make build
./build/hapanel \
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
# scale_factor = 2.5
# stats = true
# battery = "auto"
# haptics = "auto"

# [backlight]
# device = "auto"
# day_percent = 80
# night_percent = 15

# [audio]
# device = "default"
# volume = 40          # initial volume (overridden by live changes saved in state.json unless --audio-volume/HAPANEL_AUDIO_VOLUME is set)
# mute_at_night = true
```

Raw tokens are never accepted on the command line or in environment variables so they cannot leak
through process lists. Always pass a token file or use systemd `LoadCredential=ha-token:...`.

### Renderer and display scale

- **Software DRM (default, `hapanel`):** KMS dumb buffers with dirty-rect partial redraws and zero
  Mesa/GPU driver dependencies (`-tags mygo_drm` produces a 100% static binary).
- **EGL DRM (`hapanel-egl` / `--gpu` / `HAPANEL_GPU=1` / `gpu = true` / `MYGO_GPU=1`):** OpenGL ES
  3.0 + GBM scanout with identical rendering.
- **Scale factor:** Set via `--scale 2.5`, `HAPANEL_SCALE_FACTOR=2.5`, or `scale_factor = 2.5` in
  `config.toml`.

## Installing on NixOS

Add `hapanel` as a flake input and import `hapanel.nixosModules.default`:

```nix
{
  services.hapanel = {
    enable = true;
    url = "https://homeassistant.local:8123";
    tokenFile = "/var/lib/panel/ha-token";
    dashboard = "dashboard-panel";
    renderer = "software"; # or "egl"
    scaleFactor = 2.5;
    backlight = {
      enable = true;
      dayPercent = 80;
      nightPercent = 15;
    };
    haptics = "auto";
    audio = {
      enable = true;
      volume = 40;
      muteAtNight = true;
    };
  };
}
```

## Installing on Debian / Raspberry Pi OS / other Linux

1. Build the static kiosk binary (requires only `go` — zero C toolchain or system dev headers needed!):
   ```sh
   make build-drm
   sudo install -m 755 build/hapanel-drm /usr/local/bin/hapanel
   ```
   Or build a native `.deb` package on Debian/Ubuntu/Raspberry Pi OS with `make deb`
   (uses `nfpm.yaml` and requires `nfpm`).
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
# Enter dev shell (Go + fontTools + nfpm):
nix develop

# Run pure-Go tests and vet (default and static mygo_drm):
CGO_ENABLED=0 go test ./...
CGO_ENABLED=0 go test -tags mygo_drm ./...
go test -race ./...
CGO_ENABLED=0 go vet ./...

# Render deterministic screenshots of all 19 cards, sheets, and weather skies:
python3 examples/screens.py render /tmp/hapanel-screens
```

## License

MIT — see [`LICENSE`](LICENSE). Bundled fonts (Inter and Material Design Icons) carry their own
open-source licenses documented in [`assets/fonts/LICENSES.md`](assets/fonts/LICENSES.md).
