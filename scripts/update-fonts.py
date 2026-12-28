#!/usr/bin/env python3
"""Regenerates assets/icons.txt from assets/fonts/MaterialDesignIcons.ttf,
and optionally instances/subsets InterVariable.ttf into the four static
weight TTFs (400, 500, 600, 700) used by hapanel.

Usage:
  python3 scripts/update-fonts.py
  python3 scripts/update-fonts.py --subset-inter /path/to/InterVariable.ttf
"""

import argparse
import pathlib

from fontTools import subset
from fontTools.ttLib import TTFont
from fontTools.varLib import instancer

ROOT = pathlib.Path(__file__).resolve().parent.parent
FONTS_DIR = ROOT / "assets" / "fonts"
ICON_FONT = FONTS_DIR / "MaterialDesignIcons.ttf"
OUT = ROOT / "assets" / "icons.txt"

INTER_WEIGHTS = [
    ("Inter-Regular.ttf", 400),
    ("Inter-Medium.ttf", 500),
    ("Inter-SemiBold.ttf", 600),
    ("Inter-Bold.ttf", 700),
]
INTER_UNICODES = (
    "U+0020-007E,U+00A0-017F,U+2000-206F,"
    "U+20A0-20CF,U+2100-214F,U+2190-21FF,U+2200-22FF"
)


def update_icons() -> None:
    font = TTFont(ICON_FONT)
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


def subset_inter(src: pathlib.Path) -> None:
    unicodes = subset.parse_unicodes(INTER_UNICODES)
    total = 0
    for filename, wght in INTER_WEIGHTS:
        font = TTFont(src)
        coords = {a.axisTag: a.defaultValue for a in font["fvar"].axes}
        coords["wght"] = wght
        instancer.instantiateVariableFont(font, coords, inplace=True)
        opts = subset.Options()
        opts.layout_features = ["kern", "liga", "calt", "tnum"]
        opts.name_IDs = [1, 2, 4, 6, 16, 17]
        opts.drop_tables += ["DSIG"]
        sub = subset.Subsetter(options=opts)
        sub.populate(unicodes=unicodes)
        sub.subset(font)
        dst = FONTS_DIR / filename
        font.save(dst)
        sz = dst.stat().st_size
        total += sz
        print(f"wrote {dst.relative_to(ROOT)} ({sz} B, wght={wght})")
    print(f"total Inter static subsets: {total} B")


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--subset-inter",
        type=pathlib.Path,
        help="Instance and subset an InterVariable.ttf into assets/fonts/Inter-*.ttf",
    )
    args = parser.parse_args()
    if args.subset_inter:
        subset_inter(args.subset_inter)
    update_icons()
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
