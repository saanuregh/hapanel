# Working on hapanel

`hapanel` is a native full-screen Home Assistant wall panel kiosk written in Rust and Slint.

## Layout & design rules

- Single-column portrait layout (`preferred-width: 432px`, `preferred-height: 898px` for desktop
  preview; full-screen scaled by `SLINT_SCALE_FACTOR` on LinuxKMS).
- Text sizes come from `Theme.text-caption` … `Theme.text-display` in `ui/theme.slint`, never
  literals (except icon glyphs and clock digits). Small text is no dimmer than `Theme.muted`.
- Dark theme only. Colours come from `Theme`, except component artwork (weather sky, analog clock).
- Every user action goes through the `Actions` global (`ui/actions.slint`), which counts touches for
  the idle/rest timers, and Rust handles its callbacks.
- Kinds and options are Slint enums in `ui/data.slint`, used directly from Rust.
- On the GPU renderer (`femtovg`), the screen redraws in full on every frame, so the page must stay
  still at rest: stop timers when done and update list models in place (`format::update_in_place`).
- Avoid rounded `clip`, opacity layers, and drop shadows: each allocates a GPU texture and can
  exhaust memory on constrained devices (`MemoryMax=256M`).
- Slint traps: `row` is reserved; a component root cannot take a transform; `stop()` then `start()`
  on a `Timer` in one handler does nothing (use `restart()` on a running timer); since edition 1.19
  an `if`/`for` child counts toward its parent's size.

## Build, test, and screenshots

```sh
SLINT_EMIT_DEBUG_INFO=1 cargo test --no-default-features
cargo clippy --all-targets -- -D warnings
cargo clippy --no-default-features --features desktop --all-targets -- -D warnings
nix fmt
nix flake check -L
```

After UI changes, compare deterministic renders against `HEAD`:

```sh
python3 examples/screens.py diff /tmp/hapanel-diff
```

To regenerate `assets/icons.txt` after updating `assets/fonts/MaterialDesignIcons.ttf`:

```sh
python3 scripts/update-fonts.py
```
