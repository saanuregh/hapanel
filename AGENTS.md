# Working on hapanel

`hapanel` is a native full-screen Home Assistant wall panel kiosk written in pure Go with
[MyGo](https://github.com/egoist/mygo) (`CGO_ENABLED=0` end-to-end, with direct Linux DRM/KMS +
`evdev`/`libinput` backend and pure-Go `gotext` text rendering).

## Architecture & design rules

- Single-column portrait layout (`432x898` logical; scaled by `HAPANEL_SCALE_FACTOR` / `--scale` /
  `scale_factor`).
- **Pure Go (`CGO_ENABLED=0`) across all packages:** All packages under `internal/` (`config`,
  `sys`, `graph`, `icons`, `art`, `look`, `dashboard`, `ha`, `feedback`, `view`, `ui`) build and
  test under `CGO_ENABLED=0 go test ./...` and `CGO_ENABLED=0 go test -tags mygo_drm ./...`.
  `internal/feedback` drives Linux evdev `FF_RUMBLE` haptics via pure-Go syscalls on all Linux
  builds (including `-tags mygo_drm`) and loads `libasound.so.2` via `purego` for ALSA/PipeWire PCM
  playback on non-static builds (`hapanel-egl` / default).
- **Single OS-locked UI thread (`runtime.LockOSThread()`):** All UI updates run on one OS-locked
  thread; background goroutines (`ha.Run`, watchdog, stats) post closures via `Panel.Mailbox()`
  (`internal/ui/panel.go`) to wake either the live MyGo event loop or the headless `RunLoop`.
- **Two build profiles:**
  - Default (`CGO_ENABLED=0`): runs in a desktop window when a display server is present, or
    directly on Linux DRM/KMS (`libinput`/`evdev`, CPU dumb buffers by default or GBM/EGL GLES 3.0
    via `HAPANEL_GPU=1`).
  - Static kiosk (`CGO_ENABLED=0 -tags mygo_drm`): 100% static binary with zero `.so` / `purego`
    dependencies (pure-Go DRM dumb buffers + `evdev` + pure-Go `gotext`).
- **Dark theme only:** Colours, opacities, and type tokens live in `internal/ui/theme.go`
  (`rgb*`/`col*`/`opa*`), never arbitrary literals (except component artwork: weather sky, analog
  clock).
- **Embedded fonts:** Four static subsetted Inter weight instances (`assets/fonts/Inter-*.ttf`,
  400/500/600/700 with `tnum` preserved) and the full Material Design Icons font
  (`assets/fonts/MaterialDesignIcons.ttf`, 7,430 `mdi:*` icons).
- Keep non-test source files under ~600 lines.

## Build, test, and screenshots

```sh
CGO_ENABLED=0 go test ./...
CGO_ENABLED=0 go test -tags mygo_drm ./...
go test -race ./...
CGO_ENABLED=0 go vet ./...
CGO_ENABLED=0 go vet -tags mygo_drm ./...
nix fmt
```

After UI changes, compare deterministic 19-screen renders against `HEAD`:

```sh
python3 examples/screens.py diff /tmp/hapanel-diff
```

To regenerate `assets/icons.txt` (or re-subset static `Inter-*.ttf` weights from
`InterVariable.ttf`):

```sh
nix develop -c python3 scripts/update-fonts.py
nix develop -c python3 scripts/update-fonts.py --subset-inter /path/to/InterVariable.ttf
```
