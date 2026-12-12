#!/usr/bin/env python3
"""Regenerates assets/icons.txt from assets/fonts/MaterialDesignIcons.ttf.

Reads the OpenType cmap table so every `mdi:<name>` glyph present in the bundled font is
exported in sorted order as `<name> <HEX>`.
"""

import pathlib

from fontTools.ttLib import TTFont

ROOT = pathlib.Path(__file__).resolve().parent.parent
FONT = ROOT / "assets" / "fonts" / "MaterialDesignIcons.ttf"
OUT = ROOT / "assets" / "icons.txt"


def main() -> int:
    font = TTFont(FONT)
    cmap = font.getBestCmap() or {}
    entries: dict[str, int] = {}
    for codepoint, name in sorted(cmap.items()):
        if not (0xF0000 <= codepoint <= 0xFFFFD):
            continue
        if not name or name.startswith(".") or name == ".notdef":
            continue
        # Some MDI TTFs reuse a post-table name on a secondary codepoint (e.g. music-note);
        # keep the lowest (canonical) codepoint.
        entries.setdefault(name, codepoint)

    lines = [
        "# Generated from assets/fonts/MaterialDesignIcons.ttf by scripts/update-fonts.py.",
        "# Sorted by icon name (without the `mdi:` prefix): `<name> <HEX>`.",
    ]
    for name in sorted(entries):
        lines.append(f"{name} {entries[name]:05X}")
    OUT.write_text("\n".join(lines) + "\n", encoding="utf-8")
    print(f"wrote {len(entries)} icons to {OUT.relative_to(ROOT)}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
