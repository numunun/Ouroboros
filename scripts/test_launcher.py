#!/usr/bin/env python3
"""빌드한 맥 런처를 처음부터 끝까지 시험한다. 먼저 scripts/build_release.sh.
플러그인의 웹서버로 build/release/web 을 내보내고, 임시 폴더의 가짜 .minecraft 에 설치해 본다.
실제 마인크래프트 설정은 건드리지 않는다. 사용: scripts/test_launcher.py [단계마다 부를 명령]"""
import hashlib, json, os, pathlib, subprocess, sys, tempfile, time, urllib.error, urllib.request

ROOT = pathlib.Path(__file__).resolve().parent.parent
WEB = ROOT / "build/release/web"
JAVA = pathlib.Path(os.environ.get("JAVA_HOME") or subprocess.check_output(["/usr/libexec/java_home", "-v", "25"], text=True).strip()) / "bin/java"
PORT = 25580
T = pathlib.Path(tempfile.mkdtemp(prefix="ouroboros-test-"))
failed = 0


def check(name, ok, detail=""):
    global failed
    failed += not ok
    print(("통과 " if ok else "실패 ") + name, "" if ok else detail, flush=True)


def get(path):
    try:
        with urllib.request.urlopen(f"http://127.0.0.1:{PORT}{path}", timeout=5) as r:
            return r.status, r.read()
    except urllib.error.HTTPError as e:
        return e.code, b""


def wait(action, seconds=15):
    end = time.time() + seconds
    while time.time() < end:
        try:
            if result := action():
                return result
        except OSError:
            pass
        time.sleep(0.1)
    return None


(T / "mc").mkdir()
# 배포판에 진짜 서버 주소가 들어 있으면, 시험이 그 서버에 접속하지 않게 OB_MANIFEST_URL 로 이 컴퓨터를 보게 한다.
# 예전에 저장한 주소는 무시해야 하므로 아무도 없는 주소를 적어 둔다.
HOST = json.loads((ROOT / "distribution.json").read_text())["host"]
FIRST = "error" if HOST else "needurl"
if HOST:
    for d in ("data", "data2"):
        (T / d).mkdir()
        (T / d / "launcher.json").write_text('{"manifest_url": "http://127.0.0.1:1/manifest.json"}')
env = {**os.environ, "OB_DATA_DIR": str(T / "data"), "OB_MC_DIR": str(T / "mc"), "OB_NO_WINDOW": "1", "OB_NO_LAUNCH": "1", "OB_MC_RUNNING": "0", "OB_MC_APP": "0", "OB_NO_INSTALL": "1"}
if HOST:
    env["OB_MANIFEST_URL"] = f"http://127.0.0.1:{PORT}/manifest.json"
jar = next((ROOT / "build/release").glob("Ouroboros-*.jar"))
server = app = None


def serve():
    global server
    server = subprocess.Popen([JAVA, "-cp", jar, ROOT / "scripts/Serve.java", WEB, str(PORT)], stdout=subprocess.DEVNULL)


try:
    binary = (ROOT / "build/app/Ouroboros.app/Contents/MacOS/ouroboros-launcher").read_bytes()
    check("정해 둔 주소가 들어 있음", not HOST or f"http://{HOST}:".encode() in binary)

    app = subprocess.Popen([ROOT / "build/app/Ouroboros.app/Contents/MacOS/ouroboros-launcher"], env=env)
    page = wait(lambda: (T / "data/launcher.lock").exists() and (T / "data/launcher.lock").read_text())
    base, token = page.split("/?t=")

    def state():
        return json.load(urllib.request.urlopen(f"{base}/api/state?t={token}", timeout=5))

    def post(path, **body):
        try:
            urllib.request.urlopen(urllib.request.Request(base + path, json.dumps(body).encode(), {"X-Token": token}), timeout=5)
            return ""
        except urllib.error.HTTPError as e:
            return e.read().decode()

    def reach(phase):
        s = wait(lambda: (s := state())["phase"] == phase and s)
        check("상태 " + phase, bool(s), state())
        if len(sys.argv) > 1 and s:
            subprocess.run([*sys.argv[1:], page, phase])

    reach(FIRST)   # 서버가 꺼져 있을 때
    if HOST:
        check("주소는 바꿀 수 없음", state()["fixed"] and "바꿀 수 없어요" in post("/api/url", url="127.0.0.1:1") and state()["address"] == "127.0.0.1")
        check("오류에서 주소를 탓하지 않음", "주소" not in state()["message"], state()["message"])
    serve()
    check("웹사이트", bool(wait(lambda: get("/")[0] == 200)))
    for path in ("/status.json", "/download/", "/files/mods/", "/../../../secrets/launcher_ed25519.key", "/..%2f..%2f..%2fsecrets/launcher_ed25519.key"):
        check("보이지 않음 " + path, get(path)[0] == 404)
    if HOST:
        post("/api/check")
    else:
        check("이상한 주소 거부", "알아볼 수 없어요" in post("/api/url", url="ftp://x"))
        post("/api/url", url="127.0.0.1:1")
        reach("error")
        post("/api/url", url="127.0.0.1")
    reach("idle")
    post("/api/play")
    reach("nomc")
    (T / "mc/launcher_profiles.json").write_text('{"profiles": {"mine": {"name": "기존 프로필"}}, "version": 3}')
    post("/api/play")
    reach("done")
    try:
        urllib.request.urlopen(base + "/api/state")
        check("토큰 없는 요청 거부", False)
    except urllib.error.HTTPError as e:
        check("토큰 없는 요청 거부", e.code == 403)

    manifest = json.loads(get("/manifest.json")[1])
    game = T / "data/game"
    check("모드 내용이 목록과 같음", all(hashlib.sha256((game / f["path"]).read_bytes()).hexdigest() == f["sha256"] for f in manifest["files"]))
    version = json.loads((T / "mc/versions" / manifest["version_id"] / f"{manifest['version_id']}.json").read_text())
    check("Fabric 버전", version["id"] == manifest["version_id"] and version["inheritsFrom"] == manifest["minecraft"])
    profiles = json.loads((T / "mc/launcher_profiles.json").read_text())["profiles"]
    check("프로필", profiles["mine"]["name"] == "기존 프로필" and profiles["ouroboros"]["lastVersionId"] == manifest["version_id"] and profiles["ouroboros"]["gameDir"] == str(game))
    post("/api/joined")
    saved = json.loads((T / "data/launcher.json").read_text())
    check("고리 장면은 한 번만", state()["scene"] == "" and saved["joined"])
    check("정해 둔 주소는 저장하지 않음", not HOST or "manifest_url" not in saved, saved)
    check("시작 화면 주소", json.loads((game / "config/ouroboros-menu.json").read_text())["address"] == (manifest["server"]["host"] or "127.0.0.1"))
    # 응용 프로그램 폴더 밖에서 켠 경우: 스스로 옮기고, 옮긴 쪽이 다시 켜진다
    source = ROOT / "build/app/Ouroboros.app"
    lock, apps = T / "data2/launcher.lock", T / "Applications"
    env2 = {k: v for k, v in env.items() if k != "OB_NO_INSTALL"} | {"OB_DATA_DIR": str(T / "data2"), "OB_APPS_DIR": str(apps)}
    mover = subprocess.Popen([source / "Contents/MacOS/ouroboros-launcher"], env=env2)
    page = wait(lambda: lock.exists() and lock.read_text())
    base, token = page.split("/?t=")
    reach("checking" if HOST else "needurl")   # 옮기기 전에는 서버에 접속하지 않는다
    check("옮길 차례", state()["scene"] == "move")
    if len(sys.argv) > 1:
        subprocess.run([*sys.argv[1:], page, "move"])   # 여기서 조각을 끌어 끼울 수도 있다
    if mover.poll() is None and not (apps / "Ouroboros.app").exists():
        check("옮기기 요청", post("/api/move") == "")
    mover.wait(15)
    page = wait(lambda: lock.exists() and lock.read_text() != page and lock.read_text())
    check("옮긴 쪽이 다시 켜짐", bool(page))
    base, token = page.split("/?t=")
    check("고리를 이을 차례", state()["scene"] == "join")
    check("옮긴 앱의 서명", subprocess.run(["codesign", "--verify", "--deep", apps / "Ouroboros.app"]).returncode == 0)
    check("옮긴 자리에서 실행 중", str(apps) in subprocess.run(["pgrep", "-fl", "ouroboros-launcher"], capture_output=True, text=True).stdout)
    check("원본은 그대로", source.exists() and [p.name for p in apps.iterdir()] == ["Ouroboros.app"])
    post("/api/quit")
finally:
    for p in (app, server):
        if p:
            p.terminate()
            p.wait(10)
print("시험 폴더:", T)
sys.exit(1 if failed else 0)
