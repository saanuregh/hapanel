# Working on hapanel

`hapanel` is a native full-screen Home Assistant wall panel kiosk written in Go and LVGL `v9.6.0`.

## Architecture & design rules

- Single-column portrait layout (`432x898` logical; scaled by `HAPANEL_SCALE_FACTOR` / `--scale` /
  `scale_factor`).
- **Only `internal/ui` and `internal/feedback` import `"C"`:** All other 9 packages under
  `internal/` (`config`, `sys`, `graph`, `icons`, `art`, `look`, `dashboard`, `ha`, `view`) are
  pure Go and test under `CGO_ENABLED=0 go test` + `go test -race`. `internal/feedback` wraps only
  `<linux/input.h>` force-feedback ioctls and `alsa-lib` PCM playback behind testable Go interfaces.
- **Unidirectional Cgo boundary:** Zero `//export` C→Go callbacks. C pushes user actions into a
  64-entry event ring buffer drained by Go *after* `lv_timer_handler()` returns. C never retains
  Go pointers past function return; persistent C data is freed in `LV_EVENT_DELETE`.
- **Single OS-locked UI thread (`runtime.LockOSThread()`):** All Go→LVGL calls run on one locked
  OS thread while `LV_USE_OS=LV_OS_PTHREAD` + `LV_DRAW_SW_DRAW_UNIT_CNT=4` parallelizes software
  draw tasks across cores during redraws (sleeping at 0% idle CPU). Go goroutines wake the UI
  thread via an `eventfd` mailbox (`internal/ui/ui.go`). Kiosk DRM uses direct `libinput_udev`
  (`seat0`) + `LV_INDEV_MODE_EVENT` in one `poll()` loop for 0% idle CPU.
- **LVGL v9.6.0 renderer guard:** Keep `LV_USE_DRAW_OPENGLES 0` and `LV_USE_DRAW_NANOVG 0` in
  `internal/ui/lv_conf.h` (both break ThorVG vectors / 3-stop gradients / partial redraw). Both
  `hapanel` (`FBDEV`) and `hapanel-egl` (`EGL`) render via `LV_USE_DRAW_SW` + `LV_USE_THORVG` +
  `LV_USE_FREETYPE` (with `memfd_create` embedded fonts) for 100% pixel parity with `headless`.
- **Dark theme only:** Colours and type scale come from `internal/ui/theme.c` (`UI_COL_*` /
  `UI_TEXT_*`), never arbitrary literals (except component artwork: weather sky, analog clock).
- Keep source files under ~600 lines.

## Build, test, and screenshots

```sh
nix develop -c go test -race ./...
nix develop -c go vet ./...
nix fmt
nix flake check -L
```

After UI changes, compare deterministic 19-screen renders against `HEAD`:

```sh
python3 examples/screens.py diff /tmp/hapanel-diff
```

To regenerate `assets/icons.txt` after updating `assets/fonts/MaterialDesignIcons.ttf`:

```sh
python3 scripts/update-fonts.py
```
