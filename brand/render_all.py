#!/usr/bin/env python3
"""모든 그림을 다시 만든다 (맥, 크롬 필요). 결과 파일은 저장소에 들어 있어서, 디자인을 바꿨을 때만 돌리면 된다."""
import pathlib, shutil, struct, subprocess

from render import render, shot

ROOT = pathlib.Path(__file__).resolve().parent.parent
TMP, LAUNCHER = ROOT / "build/brand", ROOT / "launcher"

render(ROOT / "web/ring.webp", size=1600, ss=3, zoom=0.8, quality=0.88, spin=2.5)
render(ROOT / "web/icon.png", size=256, ss=4, tilt=0, zoom=0.9, fat=1.25)
shutil.copy(ROOT / "web/ring.webp", LAUNCHER / "ring.webp")
shutil.copy(ROOT / "web/icon.png", LAUNCHER / "icon.png")

# 맥에서 앱을 옮기는 장면: 주황 조각이 빠진 고리와, 그 조각만. 겹치면 ring.webp 와 같은 자리에 놓인다.
ORANGE, ALL = 1 << 1, (1 << 16) - 1
render(LAUNCHER / "ring_open.webp", size=1200, ss=3, zoom=0.8, quality=0.86, spin=2.5, hide=ORANGE)
render(LAUNCHER / "piece.webp", size=1200, ss=3, zoom=0.8, quality=0.86, spin=2.5, hide=ALL - ORANGE)
render(TMP / "ring_gap.png", size=902, ss=3, tilt=0, zoom=0.86, spin=2.5, hide=0b111)  # 설치 창: 폴더가 들어갈 만큼 세 조각

render(TMP / "ring_icon.png", size=1400, ss=2, tilt=0, zoom=0.9, fat=1.25)
shot("icon.html", LAUNCHER / "assets/icon_1024.png", 1024, 1024)

shot("icon.html?light", LAUNCHER / "host/assets/icon_1024.png", 1024, 1024)


def windows_icon(source, dest):
    """PNG 여러 장을 담은 ico. 맥 아이콘의 바깥 여백은 잘라 낸다."""
    images = []
    subprocess.run(["sips", "-c", "824", "824", source, "--out", TMP / "crop.png"], check=True, capture_output=True)
    for size in (16, 24, 32, 48, 64, 128, 256):
        out = TMP / f"ico_{size}.png"
        subprocess.run(["sips", "-z", str(size), str(size), TMP / "crop.png", "--out", out], check=True, capture_output=True)
        images.append((size, out.read_bytes()))
    offset, head, body = 6 + 16 * len(images), struct.pack("<HHH", 0, 1, len(images)), b""
    for size, data in images:
        head += struct.pack("<BBBBHHII", size % 256, size % 256, 0, 0, 1, 32, len(data), offset + len(body))
        body += data
    dest.write_bytes(head + body)


windows_icon(LAUNCHER / "assets/icon_1024.png", LAUNCHER / "assets/icon.ico")
windows_icon(LAUNCHER / "host/assets/icon_1024.png", LAUNCHER / "host/assets/icon.ico")

# 서버 프로그램: 들어온 사람 수만큼 켜지는 고리 조각 16개. 겹치면 고리 하나가 된다.
# 꺼진 고리는 통째로 한 장이다. 조각을 반투명하게 겹치면 겹친 자리가 비치고 색마다 밝기가 달라 보인다.
render(LAUNCHER / "host/seg/off.webp", size=840, ss=3, tilt=0, zoom=0.83, quality=0.9, gray=1)
for i in range(16):
    render(LAUNCHER / f"host/seg/{i}.webp", size=840, ss=3, tilt=0, zoom=0.83, quality=0.86, hide=ALL - (1 << i))

for scale in (1, 2):
    shot("dmg.html", TMP / f"dmg@{scale}x.png", 760, 470, scale)
subprocess.run(["tiffutil", "-cathidpicheck", TMP / "dmg@1x.png", TMP / "dmg@2x.png", "-out", LAUNCHER / "assets/dmg.tiff"], check=True, capture_output=True)

import render_menu  # noqa: E402,F401  시작 화면 모드의 그림
