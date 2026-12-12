"""Renders every screen of the made-up dashboard in fixture.py, and compares renders pixel by pixel.

Run from anywhere, outside the dev shell (it enters it to build), and write OUT outside the
repository:

    python3 examples/screens.py render OUT
    python3 examples/screens.py diff OUT [--ref REF]
    python3 examples/screens.py compare BEFORE AFTER

`render` draws this checkout's panel into OUT. `diff` draws the panel at the git ref REF (default
HEAD) into OUT/before and this checkout into OUT/after, then compares them. `compare` prints which
pictures differ and writes each changed pair side by side, at half size, into AFTER/../pairs.

The panel reads the time as fixture.NOW (SCREENSHOT_NOW), in UTC, so the same code draws the same
pixels on every run. A ref whose screenshot.rs predates SCREENSHOT_NOW cannot be compared. Both
sides build with this checkout's dev shell, so the ref keeps its own code and Cargo.lock but not
its toolchain.
"""

import argparse
import concurrent.futures
import io
import json
import os
import pathlib
import shutil
import struct
import subprocess
import sys
import tarfile
import tempfile
import zlib

import fixture

REPO = pathlib.Path(__file__).resolve().parent.parent

# Each screen: its file name and the arguments screenshot.rs takes after `<dir> <out.png>`.
SCREENS = [
    ("home", []),
    ("media", ["page:1"]),
    ("skies", ["page:2"]),
    ("office", ["page:3"]),
    ("stats", ["stats"]),
    ("weather", ["weather"]),
    ("sheet-light", ["held:0,1,0"]),
    ("sheet-fan", ["held:0,1,2"]),
    ("sheet-switch", ["held:0,1,3"]),
    ("sheet-sensor", ["sensor.temperature"]),
    ("calendar-day", ["action:1,0,2,day,10"]),
    # Each sky as the weather sheet draws it.
    *[
        (f"sky-{condition}", [f"held:2,0,{index}"])
        for index, condition in enumerate(fixture.SKIES)
    ],
]


def run(command, **options):
    return subprocess.run(command, check=True, text=True, **options)


def build(source: pathlib.Path) -> str:
    """Builds the screenshot example in `source`; returns the program's path."""
    cargo_cmd = [
        "cargo",
        "build",
        "--no-default-features",
        "--example",
        "screenshot",
        "--message-format=json",
    ]
    cmd = (
        cargo_cmd
        if shutil.which("cargo")
        else ["nix", "develop", f"git+file://{REPO}", "-c", *cargo_cmd]
    )
    output = run(cmd, cwd=source, stdout=subprocess.PIPE).stdout
    for line in output.splitlines():
        message = json.loads(line)
        if (
            message.get("reason") == "compiler-artifact"
            and message["target"]["name"] == "screenshot"
            and message.get("executable")
        ):
            return message["executable"]
    sys.exit(f"no screenshot program built in {source}")


def render(source: pathlib.Path, out: pathlib.Path) -> None:
    program = build(source)
    out.mkdir(parents=True, exist_ok=True)
    environment = {**os.environ, "TZ": "UTC", "SCREENSHOT_NOW": fixture.NOW.isoformat()}
    with tempfile.TemporaryDirectory() as data:
        fixture.write(pathlib.Path(data))
        # Each screen is its own process on the mocked clock, so they can all run at once.
        with concurrent.futures.ThreadPoolExecutor() as pool:
            renders = [
                pool.submit(
                    run,
                    [program, data, str(out / f"{name}.png"), *arguments],
                    env=environment,
                )
                for name, arguments in SCREENS
            ]
            for done in renders:
                done.result()
    print(f"rendered {len(SCREENS)} screens into {out}")


def read_png(path: pathlib.Path, data: bytes):
    """Decodes an 8-bit RGB PNG, as screenshot.rs writes them, into (width, height, rows)."""
    position, compressed, width, height = 8, b"", 0, 0
    while position < len(data):
        length, kind = struct.unpack(">I4s", data[position : position + 8])
        body = data[position + 8 : position + 8 + length]
        position += 12 + length
        if kind == b"IHDR":
            width, height, depth, color, _, _, interlace = struct.unpack(
                ">IIBBBBB", body
            )
            if (depth, color, interlace) != (8, 2, 0):
                sys.exit(f"{path}: not an 8-bit RGB PNG without interlacing")
        elif kind == b"IDAT":
            compressed += body
    raw = zlib.decompress(compressed)
    stride, rows, previous, at = width * 3, [], bytearray(width * 3), 0
    for _ in range(height):
        kind, line = raw[at], bytearray(raw[at + 1 : at + 1 + stride])
        at += 1 + stride
        if kind == 0:
            rows.append(bytes(line))
            previous = line
            continue
        for x in range(stride):
            left = line[x - 3] if x >= 3 else 0
            up = previous[x]
            corner = previous[x - 3] if x >= 3 else 0
            if kind == 1:
                line[x] = (line[x] + left) & 255
            elif kind == 2:
                line[x] = (line[x] + up) & 255
            elif kind == 3:
                line[x] = (line[x] + (left + up) // 2) & 255
            elif kind == 4:
                guess = left + up - corner
                nearest = min(
                    (abs(guess - left), 0, left),
                    (abs(guess - up), 1, up),
                    (abs(guess - corner), 2, corner),
                )[2]
                line[x] = (line[x] + nearest) & 255
        rows.append(bytes(line))
        previous = line
    return width, height, rows


def write_png(path: pathlib.Path, width: int, rows) -> None:
    def chunk(kind, body):
        return (
            struct.pack(">I", len(body))
            + kind
            + body
            + struct.pack(">I", zlib.crc32(kind + body))
        )

    header = struct.pack(">IIBBBBB", width, len(rows), 8, 2, 0, 0, 0)
    pixels = zlib.compress(b"".join(b"\0" + row for row in rows))
    path.write_bytes(
        b"\x89PNG\r\n\x1a\n"
        + chunk(b"IHDR", header)
        + chunk(b"IDAT", pixels)
        + chunk(b"IEND", b"")
    )


def compare(before: pathlib.Path, after: pathlib.Path) -> bool:
    """Prints which pictures differ; returns True when all are the same."""
    pairs = after.parent / "pairs"
    same = True
    for old in sorted(before.glob("*.png")):
        new = after / old.name
        if not new.exists():
            print(f"{old.name}: missing in {after}")
            same = False
            continue
        old_data, new_data = old.read_bytes(), new.read_bytes()
        if old_data == new_data:
            print(f"{old.name}: identical")
            continue
        width, height, old_rows = read_png(old, old_data)
        new_width, new_height, new_rows = read_png(new, new_data)
        if (width, height) != (new_width, new_height):
            print(
                f"{old.name}: size differs, {width}x{height} then {new_width}x{new_height}"
            )
            same = False
            continue
        changed = sum(
            1
            for a, b in zip(old_rows, new_rows, strict=True)
            if a != b
            for x in range(width)
            if a[3 * x : 3 * x + 3] != b[3 * x : 3 * x + 3]
        )
        if not changed:
            print(f"{old.name}: same pixels")
            continue
        same = False
        pairs.mkdir(parents=True, exist_ok=True)
        half = [
            b"".join(row[3 * x : 3 * x + 3] for x in range(0, 2 * width, 2))
            for a, b in zip(old_rows[::2], new_rows[::2], strict=True)
            for row in [a + b]
        ]
        write_png(pairs / old.name, width, half)
        print(
            f"{old.name}: {changed} pixels differ; side by side in {pairs / old.name}"
        )
    return same


def checkout(ref: str, into: pathlib.Path) -> pathlib.Path:
    """Writes the repo's files at `ref` into `into`; returns `into`."""
    archive = subprocess.run(
        ["git", "-C", str(REPO), "archive", ref],
        check=True,
        stdout=subprocess.PIPE,
    ).stdout
    with tarfile.open(fileobj=io.BytesIO(archive)) as files:
        files.extractall(into, filter="data")
    if "SCREENSHOT_NOW" not in (into / "examples" / "screenshot.rs").read_text():
        sys.exit(
            f"{ref} predates SCREENSHOT_NOW: its pictures follow the real clock, so they"
            " cannot be compared"
        )
    return into


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__.split("\n\n")[0])
    commands = parser.add_subparsers(dest="command", required=True)
    commands.add_parser("render").add_argument("out", type=pathlib.Path)
    diff = commands.add_parser("diff")
    diff.add_argument("out", type=pathlib.Path)
    diff.add_argument("--ref", default="HEAD")
    pair = commands.add_parser("compare")
    pair.add_argument("before", type=pathlib.Path)
    pair.add_argument("after", type=pathlib.Path)
    arguments = parser.parse_args()

    if arguments.command == "render":
        render(REPO, arguments.out)
    elif arguments.command == "compare":
        sys.exit(0 if compare(arguments.before, arguments.after) else 1)
    else:
        with tempfile.TemporaryDirectory() as old:
            render(checkout(arguments.ref, pathlib.Path(old)), arguments.out / "before")
        render(REPO, arguments.out / "after")
        sys.exit(0 if compare(arguments.out / "before", arguments.out / "after") else 1)


if __name__ == "__main__":
    main()
