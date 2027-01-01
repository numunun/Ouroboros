#!/bin/bash
# 나눠 줄 것을 모두 만든다 (맥에서 실행. Java 25, Go, Xcode 명령행 도구 필요)
#   build/release/Ouroboros-<버전>.jar   서버 plugins/ 에 넣는 플러그인
#   build/release/server/                운영자가 쓰는 서버 프로그램 (위아래 둘이 다 들어 있다)
#   build/release/web/                   서버 plugins/Ouroboros/web/ 에 넣는 웹사이트, 런처, 모드, 서명된 목록
# 서버 주소는 distribution.json 의 host. 비어 있으면 런처가 처음 켤 때 물어본다.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"; cd "$ROOT"
export PATH="/opt/homebrew/bin:/usr/local/go/bin:$PATH"
export JAVA_HOME="${JAVA_HOME:-$(/usr/libexec/java_home -v 25)}"
command -v go >/dev/null || { echo "Go 가 필요합니다: brew install go"; exit 1; }
NAME=Ouroboros
KEY="$ROOT/secrets/launcher_ed25519.key"
TMP="$ROOT/build/release-tmp"; OUT="$ROOT/build/release"; WEB="$OUT/web"
rm -rf "$TMP" "$OUT"; mkdir -p "$TMP/win" "$TMP/mac" "$WEB/download" "$WEB/files/mods" "$OUT/server"

# 추적기 발광에 쓰는 ProtocolLib. 진짜 서버에서 시험한 파일만 넣는다.
# 개발 버전은 같은 주소의 파일이 계속 바뀐다. 새것을 쓰려면 시험한 뒤 아래 확인값을 바꾼다.
PLIB="$ROOT/libs/ProtocolLib.jar"
PLIB_SHA=f6f38464909815453005a28ce621fea43539ad6a76b7aa3041c52a7ee8018937   # 5.5.0-SNAPSHOT-aeb7494
if [ ! -f "$PLIB" ]; then
  mkdir -p "$ROOT/libs"
  curl -fsSL -o "$PLIB.part" https://github.com/dmulloy2/ProtocolLib/releases/download/dev-build/ProtocolLib.jar
  mv "$PLIB.part" "$PLIB"
fi
[ "$(shasum -a 256 "$PLIB" | cut -d' ' -f1)" = "$PLIB_SHA" ] || { echo "libs/ProtocolLib.jar 가 시험한 파일과 다릅니다"; exit 1; }

echo "[1/5] 플러그인과 시작 화면 모드"
./gradlew -q build
./gradlew -q -p client-mod build
JAR="$(ls -t build/libs/$NAME-*.jar | head -1)"; cp "$JAR" "$OUT/"
cp "$(ls -t client-mod/build/libs/ouroboros-menu-*.jar | head -1)" "$WEB/files/mods/"

echo "[2/5] 웹사이트와 서명된 목록"
cp -R web/. "$WEB/"
cd launcher
go build -trimpath -o "$TMP/mkmanifest" ./cmd/mkmanifest
PUB="$("$TMP/mkmanifest" key "$KEY")"
"$TMP/mkmanifest" make "$KEY" "$ROOT/distribution.json" "$WEB"

echo "[3/5] 런처"
read -r HOST PORT < <(python3 -c "import json; d=json.load(open('$ROOT/distribution.json')); print(d['host'].strip() or '-', d['web_port'])")
URL=""; [ "$HOST" = "-" ] || URL="http://$HOST:$PORT/manifest.json"
VER="$(date +%Y.%m.%d)"
LD="-s -w -X main.version=$VER -X main.publicKey=$PUB -X main.webPort=$PORT -X main.defaultManifestURL=$URL"
export MACOSX_DEPLOYMENT_TARGET=11.0

windows_exe() { # 폴더 이름 ldflags 나머지
  go run github.com/akavel/rsrc@v0.10.2 -ico "$1/assets/icon.ico" -arch amd64 -o "$1/rsrc_windows_amd64.syso"
  CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "$3 -H windowsgui" "${@:4}" -o "$TMP/win/$2.exe" "./$1"
}

mac_app() { # 폴더 앱이름 실행파일 꾸러미ID 둘곳 ldflags 나머지
  local app="$5/$2.app" set="$TMP/$3.iconset" arch
  for arch in arm64:arm64 amd64:x86_64; do
    CGO_ENABLED=1 GOOS=darwin GOARCH=${arch%%:*} CC="clang -arch ${arch##*:}" CXX="clang++ -arch ${arch##*:}" \
      go build -trimpath -ldflags "$6" "${@:7}" -o "$TMP/$3-${arch%%:*}" "./$1" 2>"$TMP/mac.log" || { cat "$TMP/mac.log"; exit 1; }
  done
  mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources" "$set"
  lipo -create -output "$app/Contents/MacOS/$3" "$TMP/$3-arm64" "$TMP/$3-amd64"
  for s in 16 32 128 256 512; do
    sips -z $s $s "$1/assets/icon_1024.png" --out "$set/icon_${s}x${s}.png" >/dev/null
    sips -z $((s*2)) $((s*2)) "$1/assets/icon_1024.png" --out "$set/icon_${s}x${s}@2x.png" >/dev/null
  done
  iconutil -c icns "$set" -o "$app/Contents/Resources/icon.icns"
  cat > "$app/Contents/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>CFBundleName</key><string>$2</string>
  <key>CFBundleDisplayName</key><string>$2</string>
  <key>CFBundleIdentifier</key><string>$4</string>
  <key>CFBundleVersion</key><string>$VER</string>
  <key>CFBundleShortVersionString</key><string>$VER</string>
  <key>CFBundleExecutable</key><string>$3</string>
  <key>CFBundleIconFile</key><string>icon</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>LSMinimumSystemVersion</key><string>11.0</string>
  <key>NSHighResolutionCapable</key><true/>
  <key>NSAppTransportSecurity</key><dict><key>NSAllowsLocalNetworking</key><true/></dict>
</dict></plist>
EOF
  codesign --force --deep -s - "$app"
}

windows_exe . "$NAME" "$LD"
mac_app . "$NAME" ouroboros-launcher io.github.numunun.ouroboros.launcher "$TMP/mac" "$LD"
APP="$TMP/mac/$NAME.app"

echo "[4/5] 압축 파일과 설치 창"
(cd "$TMP/win" && zip -qr "$WEB/download/$NAME-Windows.zip" .)
ln -s /Applications "$TMP/mac/응용 프로그램"
mkdir "$TMP/mac/.background"; cp assets/dmg.tiff "$TMP/mac/.background/dmg.tiff"
hdiutil create -quiet -volname "$NAME" -srcfolder "$TMP/mac" -fs HFS+ -format UDRW -ov "$TMP/rw.dmg"
MNT="$(hdiutil attach -noautoopen "$TMP/rw.dmg" | sed -n 's#.*\(/Volumes/.*\)#\1#p' | head -1)"
# 아이콘 자리와 배경은 Finder 만 정할 수 있다. 막혀 있으면 기본 모양으로 둔다.
osascript >/dev/null 2>"$TMP/finder.log" <<OSA || echo "  (설치 창 꾸미기 생략: Finder 제어가 허용되지 않음)"
with timeout of 20 seconds
  tell application "Finder" to tell disk "$(basename "$MNT")"
    open
    set current view of container window to icon view
    set toolbar visible of container window to false
    set statusbar visible of container window to false
    set pathbar visible of container window to false
    set the bounds of container window to {200, 120, 960, 618}
    set opts to the icon view options of container window
    set arrangement of opts to not arranged
    set icon size of opts to 96
    set text size of opts to 13
    set background picture of opts to file ".background:dmg.tiff"
    set position of item "$NAME.app" of container window to {485, 210}
    set position of item "응용 프로그램" of container window to {650, 210}
    update without registering applications
    delay 1
    close
  end tell
end timeout
OSA
sync; hdiutil detach -quiet "$MNT" || { sleep 2; hdiutil detach -force -quiet "$MNT"; }
hdiutil convert -quiet "$TMP/rw.dmg" -format UDZO -imagekey zlib-level=9 -ov -o "$WEB/download/$NAME-Mac.dmg"
python3 - "$WEB/download" "$VER" "$NAME" <<'PY'
import json, os, sys
folder, version, name = sys.argv[1:]
info = lambda f: {"file": f, "size": os.path.getsize(f"{folder}/{f}")}
json.dump({"version": version, "windows": info(f"{name}-Windows.zip"), "mac": info(f"{name}-Mac.dmg")}, open(f"{folder}/launcher.json", "w"))
PY

echo "[5/5] 서버 프로그램"
# 플러그인과 웹사이트를 통째로 넣는다. 운영자는 이 프로그램 하나만 있으면 된다.
(cd "$OUT" && rm -f "$ROOT/launcher/host/payload.zip" && zip -qr "$ROOT/launcher/host/payload.zip" "$(basename "$JAR")" web && zip -qj "$ROOT/launcher/host/payload.zip" "$PLIB")
HLD="-s -w -X main.host=${HOST#-} -X main.version=$VER-$(date +%H%M) -X main.webPort=$PORT -X main.minecraft=$(python3 -c "import json; print(json.load(open('$ROOT/distribution.json'))['minecraft'])")"
SERVER="$NAME Server"
rm -f "$TMP/win/"*
windows_exe host "$SERVER" "$HLD" -tags payload
mac_app host "$SERVER" ouroboros-server io.github.numunun.ouroboros.server "$TMP/server" "$HLD" -tags payload
(cd "$TMP/win" && zip -qr "$OUT/server/$NAME-Server-Windows.zip" .)
ditto -c -k --keepParent "$TMP/server/$SERVER.app" "$OUT/server/$NAME-Server-Mac.zip"
mkdir -p "$ROOT/build/app"; rm -rf "$ROOT/build/app/"*.app; cp -R "$APP" "$TMP/server/$SERVER.app" "$ROOT/build/app/"   # 이 맥에서 시험할 때 쓴다
rm -rf "$TMP"
echo; (cd "$OUT" && find . -type f | sort | xargs ls -la | awk '{print $5, $9}')
[ -n "$URL" ] && echo "런처 기본 주소: $URL" || echo "런처 기본 주소 없음: 처음 켤 때 물어봅니다 (distribution.json 의 host)"
