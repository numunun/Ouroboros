#!/usr/bin/env python3
"""ring.html 을 크롬으로 그려 그림 파일로 저장한다.
사용: brand/render.py <저장할 파일(.png/.webp)> [size=1600] [tilt=0.62] [zoom=0.86] [fat=1] ..."""
import base64, html, pathlib, re, subprocess, sys, tempfile

CHROME = "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"


def dump(page, budget=1000, **options):
    """페이지를 크롬으로 열어 <pre id="out"> 에 적힌 결과를 돌려준다."""
    url = (pathlib.Path(__file__).parent / page).resolve().as_uri() + "?" + "&".join(f"{k}={v}" for k, v in options.items())
    with tempfile.TemporaryDirectory() as profile:
        dom = subprocess.run([CHROME, "--headless=new", f"--user-data-dir={profile}", "--use-angle=metal", "--no-first-run",
                              "--allow-file-access-from-files", f"--virtual-time-budget={budget}", "--dump-dom", url],
                             capture_output=True, text=True, timeout=120).stdout
    text = html.unescape(re.search(r'<pre id="out"[^>]*>(.*?)</pre>', dom, re.S).group(1))
    if not text or text.startswith("ERROR"):
        sys.exit(f"그리기 실패: {text[:800]}")
    return text


def render(dest, **options):
    dest = pathlib.Path(dest)
    options.setdefault("type", dest.suffix[1:])
    data = base64.b64decode(dump("ring.html", **options).split(",", 1)[1])
    dest.parent.mkdir(parents=True, exist_ok=True)
    dest.write_bytes(data)
    print(dest, len(data) // 1024, "KB")


def shot(page, dest, width, height, scale=1):
    """페이지를 그대로 찍는다. 배경이 없는 곳은 투명하다."""
    file, mark, query = page.partition("?")
    dest = pathlib.Path(dest).resolve()
    dest.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory() as profile:
        subprocess.run([CHROME, "--headless=new", f"--user-data-dir={profile}", "--no-first-run", "--hide-scrollbars",
                        "--allow-file-access-from-files", "--default-background-color=00000000", "--virtual-time-budget=2000",
                        f"--force-device-scale-factor={scale}", f"--window-size={width},{height}", f"--screenshot={dest}",
                        (pathlib.Path(__file__).parent / file).resolve().as_uri() + mark + query], capture_output=True, timeout=60, check=True)
    print(dest, dest.stat().st_size // 1024, "KB")


if __name__ == "__main__":
    render(sys.argv[1], **dict(a.split("=", 1) for a in sys.argv[2:]))
