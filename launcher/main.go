// Ouroboros 런처
//
// 하는 일: 서버의 서명된 목록(manifest)대로 시작 화면 모드를 맞추고 → 공식 마인크래프트 런처에
// Fabric 과 'Ouroboros' 프로필(별도 게임 폴더)을 넣고 → 공식 런처를 연다. 로그인과 실행은 공식 런처가 한다.
// 게임 현황은 묻지도 보여 주지도 않는다.
package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"time"

	"ouroboros/launcher/kit"
	"ouroboros/launcher/ui"
)

// 빌드할 때 -ldflags "-X main.defaultManifestURL=... -X main.publicKey=... -X main.version=..." 로 넣는다.
var (
	defaultManifestURL = ""
	publicKey          = ""
	webPort            = "25580" // 주소만 넣었을 때 붙일 포트 (플러그인 설정 web.port)
	version            = "dev"
)

//go:embed index.html
var indexHTML []byte

//go:embed icon.png
var iconPNG []byte

//go:embed ring.webp
var ringWebP []byte

// 주황 조각이 빠진 고리와 그 조각 (응용 프로그램 폴더로 옮기는 장면)
//
//go:embed ring_open.webp
var ringOpenWebP []byte

//go:embed piece.webp
var pieceWebP []byte

const appDirName = "ouroboros"

const defaultMemoryGB = 4

type Config struct {
	ManifestURL string `json:"manifest_url,omitempty"` // 정해 둔 주소가 없는 판에서만 쓴다
	MemoryGB    int    `json:"memory_gb"`
	Joined      bool   `json:"joined"` // 고리가 이어지는 장면을 이미 보여 줬는지
}

type App struct {
	mu      sync.Mutex
	dataDir string
	gameDir string
	cfg     Config
	st      State
	busy    bool

	manifest *Manifest
	cancel   bool
}

type State struct {
	Phase     string `json:"phase"` // needurl idle checking downloading close_launcher launching done error nomc nologin
	Message   string `json:"message"`
	Done      int64  `json:"done"`
	Total     int64  `json:"total"`
	Notice    string `json:"notice"`
	Address   string `json:"address"`
	Fixed     bool   `json:"fixed"` // 주소가 정해져 있어 바꿀 수 없음
	Minecraft string `json:"minecraft"`
	MemoryGB  int    `json:"memory_gb"`
	Version   string `json:"launcher_version"`
	Scene     string `json:"scene"`         // move: 응용 프로그램 폴더로 옮길 차례, join: 제자리에서 처음 켬
	InstallT  string `json:"install_title"` // 설치 안내 (윈도우: 설치함, 맥: 응용 프로그램으로 옮기기)
	InstallX  string `json:"install_text"`
}

func main() {
	a := &App{}
	a.dataDir = dataDir()
	a.gameDir = filepath.Join(a.dataDir, "game")
	os.MkdirAll(a.gameDir, 0o755)
	if f, err := os.OpenFile(filepath.Join(a.dataDir, "launcher.log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644); err == nil {
		log.SetOutput(f)
	}
	log.Printf("launcher %s, %s/%s, data=%s", version, runtime.GOOS, runtime.GOARCH, a.dataDir)
	if v := os.Getenv("OB_MANIFEST_URL"); v != "" { // 시험용
		defaultManifestURL = v
	}
	a.loadConfig()

	// 윈도우: 받은 자리에서 켰으면 설치 폴더로 옮겨 설치하고 그쪽을 켠다
	if selfInstall() {
		return
	}

	// 이미 켜져 있으면 그 창만 다시 띄우고 끝낸다
	lock := filepath.Join(a.dataDir, "launcher.lock")
	win := ui.Window{Title: "Ouroboros", DataDir: a.dataDir, Closed: func() (bool, bool) {
		a.mu.Lock()
		defer a.mu.Unlock()
		return !a.busy, false // 받는 중인 일이 끝날 때까지 기다렸다 종료
	}}
	if url := ui.Other(lock); url != "" {
		ui.ShowOther(url, win)
		return
	}
	page, err := ui.Listen(lock, indexHTML, map[string][]byte{"/icon.png": iconPNG, "/ring.webp": ringWebP,
		"/ring_open.webp": ringOpenWebP, "/piece.webp": pieceWebP})
	if err != nil {
		log.Fatal(err)
	}

	a.st = State{Phase: "checking", Version: version, MemoryGB: a.cfg.MemoryGB}
	a.st.InstallT, a.st.InstallX = installNote()
	if needsMove() {
		a.st.Scene = "move"
	} else if !a.cfg.Joined {
		a.st.Scene = "join"
	}
	if a.st.MemoryGB == 0 {
		a.st.MemoryGB = defaultMemoryGB // 목록에 값이 있으면 그걸로 바뀐다
	}
	if a.cfg.ManifestURL == "" {
		a.st.Phase = "needurl"
	} else if a.st.Scene != "move" { // 옮길 차례면 "나중에"를 눌렀을 때 시작한다
		go a.run(false)
	}
	a.routes(page)
	page.Serve()
	win.Run(page)
}

func dataDir() string {
	if v := os.Getenv("OB_DATA_DIR"); v != "" { // 시험용
		return v
	}
	return appDir(appDirName)
}

func appDir(name string) string {
	if runtime.GOOS == "windows" {
		return filepath.Join(os.Getenv("APPDATA"), name)
	}
	home, _ := os.UserHomeDir()
	if runtime.GOOS == "darwin" {
		return filepath.Join(home, "Library", "Application Support", name)
	}
	return filepath.Join(home, "."+name)
}

func (a *App) loadConfig() {
	a.cfg = Config{ManifestURL: defaultManifestURL}
	if b, err := os.ReadFile(filepath.Join(a.dataDir, "launcher.json")); err == nil {
		var c Config
		if json.Unmarshal(b, &c) == nil {
			if defaultManifestURL == "" { // 정해 둔 주소가 있으면 예전에 저장한 주소는 쓰지 않는다
				a.cfg.ManifestURL = c.ManifestURL
			}
			a.cfg.MemoryGB, a.cfg.Joined = c.MemoryGB, c.Joined
		}
	}
}

func (a *App) saveConfig() {
	c := a.cfg
	if defaultManifestURL != "" {
		c.ManifestURL = ""
	}
	b, _ := json.MarshalIndent(c, "", "  ")
	os.WriteFile(filepath.Join(a.dataDir, "launcher.json"), b, 0o644)
}

// address: 목록의 서버 주소, 없으면 목록을 받은 주소의 호스트
func (a *App) address() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.addressLocked()
}

func (a *App) addressLocked() string {
	host, port := "", 0
	if a.manifest != nil {
		host, port = a.manifest.Server.Host, a.manifest.Server.Port
	}
	if host == "" {
		if u, err := url.Parse(a.cfg.ManifestURL); err == nil {
			host = u.Hostname()
		}
	}
	if host == "" || port == 0 || port == 25565 {
		return host
	}
	return net.JoinHostPort(host, strconv.Itoa(port))
}

func (a *App) set(phase, msg string) {
	a.mu.Lock()
	a.st.Phase, a.st.Message = phase, msg
	a.st.Done, a.st.Total = 0, 0
	a.mu.Unlock()
	log.Printf("[%s] %s", phase, msg)
}

func (a *App) routes(l *ui.Local) {
	l.State(func() any {
		a.mu.Lock()
		defer a.mu.Unlock()
		s := a.st
		s.Address, s.Fixed = a.addressLocked(), defaultManifestURL != ""
		return s
	})
	l.Post("/api/url", func(b map[string]any) error {
		if defaultManifestURL != "" {
			return fmt.Errorf("서버 주소는 바꿀 수 없어요.")
		}
		u, err := normalizeManifestURL(fmt.Sprint(b["url"]))
		if err != nil {
			return err
		}
		a.mu.Lock()
		if a.busy {
			a.mu.Unlock()
			return fmt.Errorf("작업 중에는 바꿀 수 없어요.")
		}
		a.cfg.ManifestURL = u
		a.manifest = nil
		a.saveConfig()
		a.mu.Unlock()
		go a.run(false)
		return nil
	})
	l.Post("/api/memory", func(b map[string]any) error {
		gb, _ := b["gb"].(float64)
		if gb < 2 || gb > 32 {
			return fmt.Errorf("메모리는 2GB에서 32GB까지예요.")
		}
		a.mu.Lock()
		a.cfg.MemoryGB = int(gb)
		a.st.MemoryGB = int(gb)
		a.saveConfig()
		a.mu.Unlock()
		return nil
	})
	l.Post("/api/play", func(b map[string]any) error {
		go a.run(true)
		return nil
	})
	l.Post("/api/check", func(b map[string]any) error {
		go a.run(false)
		return nil
	})
	l.Post("/api/cancel", func(b map[string]any) error {
		a.mu.Lock()
		a.cancel = true
		a.mu.Unlock()
		return nil
	})
	l.Post("/api/open", func(b map[string]any) error {
		what := fmt.Sprint(b["what"])
		switch {
		case what == "gamedir":
			return kit.OpenURL(a.gameDir)
		case what == "minecraft":
			return kit.OpenURL("https://www.minecraft.net/download")
		case what == "mclauncher":
			return startOfficialLauncher()
		}
		return fmt.Errorf("열 수 없음")
	})
	l.Post("/api/move", func(b map[string]any) error {
		a.mu.Lock()
		ok := a.st.Scene == "move" && !a.busy
		a.busy = a.busy || ok
		a.mu.Unlock()
		if !ok {
			return fmt.Errorf("지금은 옮길 수 없어요. 잠시 뒤 다시 해 주세요.")
		}
		err := moveToApplications()
		a.mu.Lock()
		a.busy = false
		a.mu.Unlock()
		if err == nil {
			go func() { time.Sleep(1200 * time.Millisecond); l.Exit() }() // 화면이 이어진 고리를 보여 줄 시간
		}
		return err
	})
	l.Post("/api/joined", func(b map[string]any) error {
		a.mu.Lock()
		defer a.mu.Unlock()
		a.cfg.Joined, a.st.Scene = true, ""
		a.saveConfig()
		return nil
	})
	l.Post("/api/quit", func(b map[string]any) error {
		go func() { time.Sleep(300 * time.Millisecond); l.Exit() }()
		return nil
	})
}
