package main

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"ouroboros/launcher/kit"
)

const profileKey = "ouroboros"

// minecraftDir: 공식 런처의 .minecraft 폴더 (한 번은 공식 런처를 실행해 로그인했어야 함)
func minecraftDir() (string, error) {
	var dir string
	switch {
	case os.Getenv("OB_MC_DIR") != "": // 시험용
		dir = os.Getenv("OB_MC_DIR")
	case runtime.GOOS == "windows":
		dir = filepath.Join(os.Getenv("APPDATA"), ".minecraft")
	case runtime.GOOS == "darwin":
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, "Library", "Application Support", "minecraft")
	default:
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".minecraft")
	}
	for _, f := range profileFiles(dir) {
		if _, err := os.Stat(f); err == nil {
			return dir, nil
		}
	}
	return "", fmt.Errorf("마인크래프트 공식 런처가 없어요. minecraft.net 에서 설치하고 한 번 로그인한 다음 다시 눌러 주세요.")
}

// errNoMinecraft: 게임 시작을 눌렀는데 공식 마인크래프트 런처가 없거나 아직 로그인 전.
// 화면에 안내를 띄운다 (phase nomc / nologin).
type errNoMinecraft struct{ installed bool }

func (e *errNoMinecraft) Error() string {
	if e.installed {
		return "마인크래프트 런처를 한 번 켜서 로그인해 주세요"
	}
	return "마인크래프트가 설치되어 있지 않아요"
}

func (e *errNoMinecraft) phase() string {
	if e.installed {
		return "nologin"
	}
	return "nomc"
}

// checkMinecraft: 공식 런처의 .minecraft 폴더. 없으면 런처가 깔려 있는지에 따라 다른 안내.
func checkMinecraft() (string, error) {
	if dir, err := minecraftDir(); err == nil {
		return dir, nil
	}
	return "", &errNoMinecraft{installed: officialLauncherFound()}
}

// officialLauncherFound: 공식 마인크래프트 런처가 깔려 있는지 (로그인은 아직 안 했어도).
func officialLauncherFound() bool {
	if v := os.Getenv("OB_MC_APP"); v != "" { // 시험용: 1 있음, 0 없음
		return v == "1"
	}
	switch runtime.GOOS {
	case "windows":
		for _, p := range []string{
			filepath.Join(os.Getenv("ProgramFiles(x86)"), `Minecraft Launcher\MinecraftLauncher.exe`),
			filepath.Join(os.Getenv("ProgramFiles"), `Minecraft Launcher\MinecraftLauncher.exe`),
			filepath.Join(os.Getenv("LOCALAPPDATA"), `Packages\Microsoft.4297127D64EC6_8wekyb3d8bbwe`), // Microsoft Store / Xbox 앱
			`C:\XboxGames\Minecraft Launcher`,
		} {
			if _, err := os.Stat(p); err == nil {
				return true
			}
		}
		return false
	case "darwin":
		home, _ := os.UserHomeDir()
		for _, p := range []string{"/Applications/Minecraft.app", filepath.Join(home, "Applications", "Minecraft.app")} {
			if _, err := os.Stat(p); err == nil {
				return true
			}
		}
		out, _ := exec.Command("mdfind", "kMDItemCFBundleIdentifier == 'com.mojang.minecraftlauncher'").Output()
		return strings.TrimSpace(string(out)) != ""
	}
	return true
}

func profileFiles(mc string) []string {
	return []string{filepath.Join(mc, "launcher_profiles.json"), filepath.Join(mc, "launcher_profiles_microsoft_store.json")}
}

// installVersion: 목록에 들어 있는 Fabric 버전 정보를 공식 런처의 versions 폴더에 넣는다.
// Fabric 설치기가 하는 일이 이것뿐이라 자바나 설치기가 필요 없다. 라이브러리는 공식 런처가 받는다.
func installVersion(mc string, m *Manifest) error {
	dir := filepath.Join(mc, "versions", m.VersionID)
	dest := filepath.Join(dir, m.VersionID+".json")
	if b, err := os.ReadFile(dest); err == nil && json.Valid(b) {
		return nil // 이미 있음 (다른 프로필이 같이 쓸 수도 있어서 건드리지 않는다)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(dest, m.VersionJSON, 0o644)
}

// writeMenuConfig: 시작 화면 모드가 읽는 서버 주소
func writeMenuConfig(gameDir, addr string) error {
	dir := filepath.Join(gameDir, "config")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	b, _ := json.Marshal(map[string]string{"address": addr})
	return os.WriteFile(filepath.Join(dir, "ouroboros-menu.json"), b, 0o644)
}

func launcherRunning() bool {
	if v := os.Getenv("OB_MC_RUNNING"); v != "" { // 시험용: 1 켜짐, 0 꺼짐
		return v == "1"
	}
	if runtime.GOOS == "windows" {
		return kit.ProcessRunning("MinecraftLauncher.exe")
	}
	return kit.ProcessRunning("Minecraft.app/Contents/MacOS/launcher")
}

func writeProfile(mc, gameDir string, m *Manifest, memGB int) error {
	minGB := 2
	if memGB < minGB {
		minGB = memGB
	}
	args := strings.TrimSpace(fmt.Sprintf("-Xmx%dG -Xms%dG %s", memGB, minGB, m.Java.Args))
	now := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	wrote := 0
	for _, pf := range profileFiles(mc) {
		b, err := os.ReadFile(pf)
		if err != nil {
			continue
		}
		var root map[string]any
		if err := json.Unmarshal(b, &root); err != nil {
			return friendly(err, "마인크래프트 런처 설정 파일을 읽지 못했어요.")
		}
		profiles, _ := root["profiles"].(map[string]any)
		if profiles == nil {
			profiles = map[string]any{}
			root["profiles"] = profiles
		}
		p, _ := profiles[profileKey].(map[string]any)
		if p == nil {
			p = map[string]any{"created": now}
		}
		p["name"] = m.Name
		p["type"] = "custom"
		p["lastVersionId"] = m.VersionID
		p["gameDir"] = gameDir
		p["javaArgs"] = args
		p["icon"] = "data:image/png;base64," + base64.StdEncoding.EncodeToString(iconPNG)
		p["lastUsed"] = now
		profiles[profileKey] = p
		out, _ := json.MarshalIndent(root, "", "  ")
		os.WriteFile(pf+".ouroboros-backup", b, 0o644)
		if err := os.WriteFile(pf, out, 0o644); err != nil {
			return err
		}
		wrote++
	}
	if wrote == 0 {
		return fmt.Errorf("마인크래프트 런처를 한 번 켰다 끈 다음 다시 눌러 주세요.")
	}
	log.Printf("프로필 저장 (메모리 %dGB)", memGB)
	return nil
}

func startOfficialLauncher() error {
	if os.Getenv("OB_NO_LAUNCH") != "" { // 시험용
		return nil
	}
	switch runtime.GOOS {
	case "windows":
		for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles"} {
			p := filepath.Join(os.Getenv(env), `Minecraft Launcher\MinecraftLauncher.exe`)
			if _, err := os.Stat(p); err == nil {
				return exec.Command(p).Start()
			}
		}
		// Microsoft Store / Xbox 앱으로 설치한 런처
		return exec.Command("explorer.exe", `shell:AppsFolder\Microsoft.4297127D64EC6_8wekyb3d8bbwe!Minecraft`).Start()
	case "darwin":
		if exec.Command("open", "-a", "Minecraft").Run() == nil {
			return nil
		}
		return exec.Command("open", "-b", "com.mojang.minecraftlauncher").Run()
	}
	return fmt.Errorf("이 OS 에서는 직접 열어 주세요")
}

// writeServersDat: 게임 폴더의 멀티플레이 서버 목록에 우리 서버를 넣는다 (이미 있으면 그대로).
func writeServersDat(gameDir, name, addr string) error {
	p := filepath.Join(gameDir, "servers.dat")
	if b, err := os.ReadFile(p); err == nil && bytes.Contains(b, []byte(addr)) {
		return nil
	}
	var buf bytes.Buffer
	str := func(s string) {
		binary.Write(&buf, binary.BigEndian, uint16(len(s)))
		buf.WriteString(s)
	}
	buf.WriteByte(10) // TAG_Compound ""
	str("")
	buf.WriteByte(9) // TAG_List "servers"
	str("servers")
	buf.WriteByte(10)
	binary.Write(&buf, binary.BigEndian, int32(1))
	buf.WriteByte(8)
	str("name")
	str(name)
	buf.WriteByte(8)
	str("ip")
	str(addr)
	buf.WriteByte(0) // 서버 항목 끝
	buf.WriteByte(0) // 루트 끝
	return os.WriteFile(p, buf.Bytes(), 0o644)
}
