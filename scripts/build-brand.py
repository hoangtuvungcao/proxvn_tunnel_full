#!/usr/bin/env python3
"""Render ProxVN's monochrome SVG brand assets with CairoSVG and Pillow.

Run from any directory: python3 scripts/build-brand.py
Install render dependencies with: python3 -m pip install cairosvg pillow
logo.svg and og.svg are canonical; favicon and fileserver copies stay identical.
All exports keep a neutral palette; the square mark retains transparent corners.
"""

from __future__ import annotations

import io
import shutil
import subprocess
import tempfile
from pathlib import Path

import cairosvg
from PIL import Image, ImageDraw, ImageFont


ROOT = Path(__file__).resolve().parent.parent
ASSETS = ROOT / "src/frontend/assets/img"
WINDOWS_RESOURCE_DIRS = (
    ROOT / "src/backend/cmd/client",
    ROOT / "src/backend/cmd/server",
)


def preview_font(size: int, *, bold: bool = False) -> ImageFont.ImageFont:
    """Use the same local font for each render without a network font request."""
    name = "DejaVuSans-Bold.ttf" if bold else "DejaVuSans.ttf"
    try:
        return ImageFont.truetype(name, size)
    except OSError:
        return ImageFont.load_default(size=size)


def render_ico(source: bytes, target: Path, sizes: tuple[int, ...]) -> None:
    """Render a multi-resolution ICO file from SVG source bytes."""
    frames = [
        Image.open(io.BytesIO(cairosvg.svg2png(bytestring=source, output_width=s, output_height=s))).convert("RGBA")
        for s in sizes
    ]
    frames[0].save(
        target,
        format="ICO",
        append_images=frames[1:],
        sizes=[(s, s) for s in sizes],
    )


def compile_windows_resource(target_dir: Path) -> bool:
    """Rebuild rsrc_windows.syso from proxvn.ico when mingw windres is installed."""
    windres = shutil.which("x86_64-w64-mingw32-windres")
    if not windres:
        return False
    with tempfile.NamedTemporaryFile("w", suffix=".rc", dir=target_dir, encoding="utf-8") as rc:
        rc.write('1 ICON "proxvn.ico"\n')
        rc.flush()
        subprocess.run(
            [windres, "-F", "pe-x86-64", "-i", rc.name, "-o", str(target_dir / "rsrc_windows.syso")],
            cwd=target_dir,
            check=True,
        )
    return True


def main() -> None:
    source = (ASSETS / "logo.svg").read_bytes()
    for destination in (
        ROOT / "src/frontend/favicon.svg",
        ROOT / "src/backend/cmd/fileserver/static/logo.svg",
    ):
        destination.write_bytes(source)
    for size in (192, 512):
        rendered = cairosvg.svg2png(bytestring=source, output_width=size, output_height=size)
        Image.open(io.BytesIO(rendered)).save(ASSETS / f"icon-{size}.png", optimize=True)
    render_ico(source, ROOT / "src/frontend/favicon.ico", (48, 32, 16))
    for resource_dir in WINDOWS_RESOURCE_DIRS:
        render_ico(source, resource_dir / "proxvn.ico", (256, 128, 64, 48, 32, 16))
        compile_windows_resource(resource_dir)
    render_ico(source, ROOT / "src/frontend/favicon.ico", (48, 32, 16))
    for resource_dir in WINDOWS_RESOURCE_DIRS:
        render_ico(source, resource_dir / "proxvn.ico", (256, 128, 64, 48, 32, 16))
        compile_windows_resource(resource_dir)
    rendered = cairosvg.svg2png(url=str(ASSETS / "og.svg"), output_width=1200, output_height=630)
    Image.open(io.BytesIO(rendered)).convert("RGB").save(ASSETS / "og.png", optimize=True)

    # A compact contact sheet makes 16/24/32 px legibility easy to inspect.
    sheet = Image.new("RGB", (960, 400), "#fafafa")
    draw = ImageDraw.Draw(sheet)
    draw.rectangle((480, 0, 959, 399), fill="#101010")
    for start, ink, muted, mode in (
        (0, "#141414", "#616161", "LIGHT"),
        (480, "#fafafa", "#a3a3a3", "DARK"),
    ):
        draw.text((start + 32, 28), mode, fill=muted, font=preview_font(12, bold=True))
        draw.text((start + 32, 58), "ProxVN", fill=ink, font=preview_font(32, bold=True))
        draw.text((start + 32, 103), "Connected P / monochrome identity", fill=muted,
                  font=preview_font(14))
        for x, size in ((32, 16), (120, 24), (216, 32), (340, 64)):
            bitmap = cairosvg.svg2png(bytestring=source, output_width=size, output_height=size)
            mark = Image.open(io.BytesIO(bitmap)).convert("RGBA")
            sheet.paste(mark, (start + x, 210 - size // 2), mark)
            draw.text((start + x, 258), f"{size}px", fill=muted, font=preview_font(12))
        draw.line((start + 32, 307, start + 448, 307), fill="#d4d4d4" if start == 0 else "#303030")
        draw.text((start + 32, 333), "#141414 / #FFFFFF / NEUTRAL GRAYS", fill=muted,
                  font=preview_font(12))
    preview = ROOT / "docs/brand-preview.png"
    preview.parent.mkdir(parents=True, exist_ok=True)
    sheet.save(preview, optimize=True)
    print("Rendered logo copies, 192/512 icons, 1200×630 social image, brand preview.")


if __name__ == "__main__":
    main()
