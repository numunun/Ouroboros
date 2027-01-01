#!/usr/bin/env python3
"""시작 화면 모드의 그림(글자판, 고리, 아이콘)을 만든다. 사용: brand/render_menu.py"""
import base64, json, pathlib, struct, zlib

from render import dump, render

OUT = pathlib.Path(__file__).resolve().parent.parent / "client-mod/src/main/resources/assets/ouroboros_menu"


def chunk(kind, data):
    return struct.pack(">I", len(data)) + kind + data + struct.pack(">I", zlib.crc32(kind + data))


def white_png(size, alpha):
    """모두 흰색이고 투명도만 다른 PNG. 투명한 곳도 흰색이라 가장자리가 어두워지지 않는다."""
    rows = b"".join(b"\0" + b"".join(b"\xff" + alpha[i:i + 1] for i in range(y * size, (y + 1) * size)) for y in range(size))
    return b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", size, size, 8, 4, 0, 0, 0)) + chunk(b"IDAT", zlib.compress(rows, 9)) + chunk(b"IEND", b"")


gui = OUT / "textures/gui"
gui.mkdir(parents=True, exist_ok=True)
info, alpha = dump("atlas.html", budget=5000).split("\n", 1)
meta = json.loads(info)
(gui / "atlas.png").write_bytes(white_png(meta["size"], base64.b64decode(alpha)))
(OUT / "atlas.json").write_text(json.dumps(meta, ensure_ascii=False, separators=(",", ":")))
print("atlas.png", (gui / "atlas.png").stat().st_size // 1024, "KB")
for size in (1024, 512):
    render(gui / f"ring_{size}.png", size=size, ss=4, zoom=0.8, spin=2.5)
render(OUT / "icon.png", size=128, ss=4, tilt=0, zoom=0.9, fat=1.25)
