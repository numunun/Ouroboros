#!/usr/bin/env python3
"""빌드한 맥용 서버 프로그램을 처음부터 끝까지 시험한다. 먼저 scripts/build_release.sh.
진짜 Paper 대신 FakePaper.java 를 쓰고, 모두 임시 폴더에서 한다. 사용: scripts/test_host.py [장면마다 부를 명령]"""
import hashlib, http.server, json, os, pathlib, signal, subprocess, sys, tempfile, threading, time, urllib.error, urllib.request, zipfile

ROOT = pathlib.Path(__file__).resolve().parent.parent
HOME = pathlib.Path(os.environ.get("JAVA_HOME") or subprocess.check_output(["/usr/libexec/java_home", "-v", "25"], text=True).strip())
T = pathlib.Path(tempfile.mkdtemp(prefix="ouroboros-host-"))
SERVER = T / "data/server"
GAME, WEB = 25591, 25590
failed = 0


def check(name, ok, detail=""):
    global failed
    failed += not ok
    print(("통과 " if ok else "실패 ") + name, "" if ok else detail, flush=True)


def wait(action, seconds=15):
    end = time.time() + seconds
    while time.time() < end:
        try:
            if result := action():
                return result
        except OSError:
            pass
        time.sleep(0.05)
    return None


# 가짜 Paper 와 내려받기 목록
(T / "classes").mkdir()
subprocess.run([HOME / "bin/javac", "-d", T / "classes", ROOT / "scripts/FakePaper.java"], check=True)
subprocess.run([HOME / "bin/jar", "cfe", T / "paper.jar", "FakePaper", "-C", T / "classes", "."], check=True)
jar = (T / "paper.jar").read_bytes()


class Api(http.server.BaseHTTPRequestHandler):
    builds = [101, 102]

    def do_GET(self):
        if self.path == "/v3/projects/paper/versions/26.4.1/builds":
            body = json.dumps([{"id": b, "downloads": {"server:default": {"name": f"paper-26.4.1-{b}.jar", "size": len(jar),
                     "url": f"http://127.0.0.1:{self.server.server_port}/{b}.jar", "checksums": {"sha256": hashlib.sha256(jar).hexdigest()}}}} for b in self.builds]).encode()
        else:
            body = jar
        self.send_response(200)
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *a):
        pass


api = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Api)
threading.Thread(target=api.serve_forever, daemon=True).start()

# 포트만 미리 정해 둔다. 이 컴퓨터에서 켜져 있을지 모르는 진짜 서버와 겹치지 않게.
(SERVER / "plugins/Ouroboros").mkdir(parents=True)
(SERVER / "server.properties").write_text(f"server-port={GAME}\n")
(SERVER / "plugins/Ouroboros/config.yml").write_text(f"web:\n  enabled: true\n  port: {WEB}\n")
(SERVER / "plugins/Ouroboros-0.9.0.jar").write_text("옛 플러그인")

env = {**os.environ, "OB_DATA_DIR": str(T / "data"), "OB_NO_WINDOW": "1", "OB_PAPER_API": f"http://127.0.0.1:{api.server_port}", "JAVA_HOME": str(HOME)}
lock = T / "data/host.lock"


def launch():
    global app, page, base, token
    app = subprocess.Popen([ROOT / "build/app/Ouroboros Server.app/Contents/MacOS/ouroboros-server"], env=env)
    page = wait(lambda: lock.exists() and lock.read_text())
    base, token = page.split("/?t=")


def state():
    return json.load(urllib.request.urlopen(f"{base}/api/state?t={token}", timeout=5))


def post(path, **body):
    try:
        urllib.request.urlopen(urllib.request.Request(base + path, json.dumps(body).encode(), {"X-Token": token}), timeout=30)
        return ""
    except urllib.error.HTTPError as e:
        return e.read().decode()


def reach(name, test, seconds=15):
    s = wait(lambda: (s := state()) and test(s) and s, seconds)
    check(name, bool(s), state())
    return s or state()


def scene(name):
    if len(sys.argv) > 1:
        subprocess.run([*sys.argv[1:], page, name])


app = None
try:
    launch()
    check("약관 동의부터", state()["phase"] == "setup" and not (SERVER / "eula.txt").exists())
    scene("setup")
    check("동의 없이는 거절", "동의" in post("/api/start") and "동의" in post("/api/setup", agree=False) and not (SERVER / "eula.txt").exists())
    post("/api/setup", agree=True)
    s = reach("서버 켜짐", lambda s: s["phase"] == "on")
    check("가장 새 Paper", s["paper"] == "26.4.1 빌드 102", s["paper"])
    check("플러그인 교체", [p.name for p in (SERVER / "plugins").glob("*.jar")] == [next((ROOT / "build/release").glob("*.jar")).name])
    check("웹사이트와 런처", all((SERVER / "plugins/Ouroboros/web" / f).read_bytes() == (ROOT / "build/release/web" / f).read_bytes()
                                for f in ("index.html", "manifest.json", "manifest.json.sig", "download/Ouroboros-Mac.dmg", "download/Ouroboros-Windows.zip")))
    check("있던 설정은 그대로", f"port: {WEB}" in (SERVER / "plugins/Ouroboros/config.yml").read_text() and s["web_port"] == str(WEB) and s["game_port"] == str(GAME))

    post("/api/command", text="join Steve")
    reach("들어온 사람", lambda s: s["players"] == ["Steve"])
    for name in ("Noor", "Stranger", "Noor"):
        post("/api/command", text="knock " + name)
    reach("거절된 사람이 한 번씩만 보임", lambda s: s["knocks"] == ["Stranger", "Noor"])
    scene("knock")
    check("모르는 이름은 허용 안 함", post("/api/answer", name="Someone", ok=True) != "" and post("/api/answer", name="Noor\nop Noor", ok=True) != "")
    post("/api/answer", name="Stranger", ok=False)
    post("/api/answer", name="Noor", ok=True)
    s = reach("들여보내기", lambda s: s["knocks"] == [] and any("Added Noor to the whitelist" in l for l in s["log"]))
    check("무시한 사람은 허용 안 함", "Noor" in s["message"] and not any("Added Stranger" in l for l in s["log"]))
    post("/api/game", what="start")
    reach("시작 못 한 이유", lambda s: s["bad"] and "최소 2명" in s["message"])
    for name in ("Alex", "Noor", "Efe", "Zuri"):
        post("/api/command", text="/join " + name)
    reach("다섯 명", lambda s: len(s["players"]) == 5 and not s["bad"])
    scene("lobby")
    post("/api/command", text="echo 한글 확인")
    reach("한글 명령과 출력", lambda s: any(l.endswith(" 한글 확인") and "echo" not in l for l in s["log"]))
    post("/api/game", what="start")
    s = reach("게임 시작", lambda s: s["in_game"])
    before = len(s["log"])
    post("/api/command", text="catch Alex Steve")
    s = reach("게임 중 경고는 보임", lambda s: any("Can't keep up" in l for l in s["log"]))
    hidden = "\n".join(l for l in s["log"][before:] if "> " not in l)
    check("게임 중에는 사람도 색도 안 보임", s["players"] == [] and not any(w in hidden for w in ("Alex", "Steve", "GOLD", "RED", "death", "빨강")), hidden)
    scene("game")
    check("게임 중 다시 시작 거절", post("/api/game", what="start") != "")

    check("켜진 채 백업", post("/api/backup") == "")
    zips = sorted((T / "data/backups").glob("*.zip"))
    names = zipfile.ZipFile(zips[-1]).namelist()
    check("백업 내용", "world/region/r.0.0.mca" in names and "plugins/Ouroboros/session.yml" in names and not any("/web/" in n or "session.lock" in n for n in names), names)

    post("/api/command", text="crash")
    reach("튕긴 것을 알아챔", lambda s: s["phase"] != "on")
    s = reach("튕기면 다시 켜짐", lambda s: s["phase"] == "on")
    check("이어 할 수 있음", s["saved"] and not s["in_game"])
    scene("saved")
    post("/api/game", what="resume")
    s = reach("이어하기", lambda s: s["in_game"])
    check("이어할 때 남은 색이 안 보임", "노랑" not in json.dumps(s, ensure_ascii=False) and "2색" not in json.dumps(s, ensure_ascii=False))
    post("/api/stop")
    reach("끄기", lambda s: s["phase"] == "off")
    check("저장하고 꺼짐", (SERVER / "stopped.txt").read_text() == "게임 저장")
    scene("off")

    Api.builds = [101, 102, 103]
    post("/api/paper")
    reach("Paper 새 버전", lambda s: s["paper"] == "26.4.1 빌드 103" and s["phase"] == "off")
    check("옛 Paper 정리", [p.name for p in SERVER.glob("paper-*.jar")] == ["paper-26.4.1-103.jar"])
    post("/api/memory", gb=3)
    post("/api/start")
    reach("다시 켜짐", lambda s: s["phase"] == "on")
    args = subprocess.run(["pgrep", "-fl", "paper-26.4.1-103.jar"], capture_output=True, text=True).stdout
    check("정한 메모리로", "-Xmx3G" in args, args)
    check("토큰 없는 요청 거부", subprocess.run(["curl", "-s", "-o", "/dev/null", "-w", "%{http_code}", base + "/api/state"], capture_output=True, text=True).stdout == "403")

    (SERVER / "stopped.txt").unlink()
    app.send_signal(signal.SIGTERM)   # 컴퓨터를 끄는 경우
    app.wait(20)
    check("갑자기 끝나도 서버를 저장하고 끔", (SERVER / "stopped.txt").exists() and not lock.exists())
    check("남은 서버 없음", subprocess.run(["pgrep", "-f", "paper-26.4.1-103.jar"], capture_output=True).returncode == 1)

    import socket
    with socket.create_server(("", GAME)):
        launch()
        post("/api/start")
        reach("포트가 겹치면 알려 줌", lambda s: s["bad"] and str(GAME) in s["message"])
    post("/api/quit")
    app.wait(10)
finally:
    if app and app.poll() is None:
        app.terminate()
        app.wait(30)
print("시험 폴더:", T)
sys.exit(1 if failed else 0)
