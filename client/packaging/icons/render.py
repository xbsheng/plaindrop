#!/usr/bin/env python3
"""Regenerate the PNG and ICO previews from the original vectors.

Requires CairoSVG and Pillow. Pass --iconset DIRECTORY on macOS before running
iconutil -c icns DIRECTORY. The installed tray uses the monochrome vector.
"""
import argparse
from pathlib import Path

import cairosvg
from PIL import Image

root = Path(__file__).resolve().parent
parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("--iconset", type=Path)
args = parser.parse_args()


def render(source, destination, size):
    cairosvg.svg2png(url=str(source), write_to=str(destination), output_width=size, output_height=size)


source = root / "plaindrop.svg"
preview = root / "plaindrop.png"
render(source, preview, 512)
render(root.parent / "linux" / "plaindrop-symbolic.svg", root / "PlainDropTray.png", 72)
with Image.open(preview) as image:
    image.save(root / "plaindrop.ico", sizes=[(size, size) for size in (16, 20, 24, 32, 40, 48, 64, 128, 256)])
if args.iconset:
    args.iconset.mkdir(parents=True, exist_ok=True)
    for size in (16, 32, 128, 256, 512):
        render(source, args.iconset / f"icon_{size}x{size}.png", size)
        render(source, args.iconset / f"icon_{size}x{size}@2x.png", size * 2)
