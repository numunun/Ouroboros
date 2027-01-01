// Ouroboros 서버
//
// 운영자가 자기 컴퓨터에서 꼬리잡기 서버를 여는 프로그램. 자바, Paper, 플러그인, 웹사이트를 알아서 갖추고
// 서버를 켜고 끄고, 튕기면 다시 켜고, 월드를 백업한다.
// 운영자도 참가자일 수 있으므로 게임이 시작되면 인원, 이름, 진행 상황을 보여 주지 않는다 (console.go).
package main

import (
	"embed"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"io"

	"ouroboros/launcher/kit"
	"ouroboros/launcher/ui"
)

// 빌드할 때 -ldflags "-X main.version=... -X main.minecraft=... -X main.webPort=..." 로 넣는다.
var (
	version   = "dev"
	minecraft = "26.4.1"
	webPort   = "25580"
	host      = "" // distribution.json 의 host. 비어 있으면 같은 공유기에서 쓰는 주소만 보여 준다
)

//go:embed index.html
var indexHTML []byte

//go:embed seg/*.webp
var segFS embed.FS

const maxPlayers = 16

type Config struct {
	MemoryGB int  `json:"memory_gb"`
	HTTPS    bool `json:"https"` // 운영자가 Let's Encrypt 약관에 동의하고 켬
}

type Host struct {
	dir      string
	java     string
	backupMu sync.Mutex

	mu      sync.Mutex
	cfg     Config
	st      State
	con     console
	players map[string]bool
	knocks  []string // 허용 목록에 없어 거절된 사람. 최근 사람이 뒤
	stdin   io.WriteCloser
	cmd     *exec.Cmd
	exited  chan struct{} // 지금 켜진 서버가 꺼지면 닫힌다
	stop    bool          // 운영자가 끄라고 함. 다시 켜지 않는다
	asked   time.Time     // 게임 시작이나 이어하기를 누른 시각
	waiters map[chan string]bool
	secure  *secure // https 를 켰을 때만
}

type State struct {
	Phase     string   `json:"phase"` // setup off preparing starting on stopping
	Message   string   `json:"message"`
	Bad       bool     `json:"bad"`
	Done      int64    `json:"done"`
	Total     int64    `json:"total"`
	InGame    bool     `json:"in_game"`
	Saved     bool     `json:"saved"`   // 이어 갈 수 있는 게임이 있음
	Players   []string `json:"players"` // 게임 중에는 비운다
	Knocks    []string `json:"knocks"`  // 들어오려다 거절된 사람
	Max       int      `json:"max"`
	Address   string   `json:"address"` // 같은 공유기에서
	Host      string   `json:"host"`    // 어디서나. 아직 정하지 않았으면 비어 있다
	GamePort  string   `json:"game_port"`
	WebPort   string   `json:"web_port"`
	MemoryGB  int      `json:"memory_gb"`
	TotalGB   int      `json:"total_gb"`
	Paper     string   `json:"paper"`
	Version   string   `json:"version"`
	Backup    string   `json:"backup"`
	HTTPS     string   `json:"https"` // "" 꺼짐, wait 받는 중, fail 못 받음, on
	HTTPSNote string   `json:"https_note"`
	Confirm   bool     `json:"confirm"` // 서버가 켜진 채 창을 닫아서 물어보는 중
	Log       []string `json:"log"`
}

func main() {
	h := &Host{players: map[string]bool{}, waiters: map[chan string]bool{}}
	h.con.names = map[string]bool{}
	h.dir = dataDir()
	os.MkdirAll(h.dir, 0o755)
	if f, err := os.OpenFile(filepath.Join(h.dir, "host.log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644); err == nil {
		log.SetOutput(f)
	}
	log.Printf("host %s, %s/%s, %s", version, runtime.GOOS, runtime.GOARCH, h.dir)
	if v := os.Getenv("OB_PAPER_API"); v != "" { // 시험용
		paperAPI = v
	}
	if v := os.Getenv("OB_HOST"); v != "" { // 시험용
		host = v
	}
	if v := os.Getenv("OB_HTTPS_PORTS"); v != "" { // 시험용
		httpsPort, httpPort, _ = strings.Cut(v, ",")
	}

	lock := filepath.Join(h.dir, "host.lock")
	win := ui.Window{Title: "Ouroboros 서버", DataDir: h.dir, Closed: h.closed, Terminate: func() { h.shutdown(time.Minute) }}
	if url := ui.Other(lock); url != "" {
		ui.ShowOther(url, win)
		return
	}
	images := map[string][]byte{}
	images["/seg/off.webp"], _ = segFS.ReadFile("seg/off.webp")
	for i := range maxPlayers {
		name := fmt.Sprintf("seg/%d.webp", i)
		images["/"+name], _ = segFS.ReadFile(name)
	}
	page, err := ui.Listen(lock, indexHTML, images)
	if err != nil {
		log.Fatal(err)
	}

	b, _ := os.ReadFile(filepath.Join(h.dir, "host.json"))
	json.Unmarshal(b, &h.cfg)
	total := totalMemoryGB()
	if h.cfg.MemoryGB == 0 {
		h.cfg.MemoryGB = max(2, min(6, total/2))
	}
	h.st = State{Phase: "off", Message: "준비됐어요.", Max: maxPlayers, TotalGB: total, Version: version}
	if !h.agreed() {
		h.st.Phase, h.st.Message = "setup", ""
	}

	if h.cfg.HTTPS {
		if err := h.secureOn(); err != nil {
			h.st.HTTPS, h.st.HTTPSNote = "fail", err.Error()
		}
	}

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() { <-sig; h.shutdown(3 * time.Minute); page.Exit() }()
	keepAwake()
	h.routes(page)
	page.Serve()
	win.Run(page)
}

func dataDir() string {
	if v := os.Getenv("OB_DATA_DIR"); v != "" { // 시험용
		return v
	}
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "windows": // 월드가 커질 수 있어서 계정을 따라다니는 폴더(Roaming)에는 두지 않는다
		return filepath.Join(os.Getenv("LOCALAPPDATA"), "ouroboros-server")
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", "ouroboros-server")
	}
	return filepath.Join(home, ".ouroboros-server")
}

// closed: 서버가 켜진 채 창을 닫으면 다시 띄워서 물어본다
func (h *Host) closed() (quit, again bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.cmd == nil {
		return true, false
	}
	h.st.Confirm = true
	return false, true
}

func (h *Host) routes(l *ui.Local) {
	l.State(func() any { return h.state() })
	l.Post("/api/setup", func(b map[string]any) error {
		if b["agree"] != true {
			return errors.New("이용 약관에 동의해야 서버를 열 수 있어요.")
		}
		if err := h.agree(); err != nil {
			return explain(err, "서버 폴더에 쓰지 못했어요.")
		}
		return h.begin()
	})
	l.Post("/api/start", func(map[string]any) error { return h.begin() })
	l.Post("/api/stop", func(map[string]any) error { go h.shutdown(3 * time.Minute); return nil })
	l.Post("/api/quit", func(map[string]any) error {
		go func() { h.shutdown(3 * time.Minute); time.Sleep(300 * time.Millisecond); l.Exit() }()
		return nil
	})
	l.Post("/api/keep", func(map[string]any) error {
		h.mu.Lock()
		h.st.Confirm = false
		h.mu.Unlock()
		return nil
	})
	l.Post("/api/game", func(b map[string]any) error {
		what := fmt.Sprint(b["what"])
		if what != "start" && what != "resume" && what != "stop" {
			return errors.New("할 수 없는 일이에요.")
		}
		return h.game(what)
	})
	l.Post("/api/answer", func(b map[string]any) error { return h.answer(fmt.Sprint(b["name"]), b["ok"] == true) })
	l.Post("/api/command", func(b map[string]any) error { return h.command(fmt.Sprint(b["text"])) })
	l.Post("/api/memory", func(b map[string]any) error {
		gb, _ := b["gb"].(float64)
		if gb < 2 || gb > 64 {
			return errors.New("메모리는 2GB부터예요.")
		}
		h.mu.Lock()
		defer h.mu.Unlock()
		h.cfg.MemoryGB = int(gb)
		return h.saveConfig()
	})
	l.Post("/api/https", func(b map[string]any) error { return h.setSecure(b["on"] == true) })
	l.Post("/api/backup", func(map[string]any) error {
		if err := h.backup(); err != nil {
			return explain(err, "백업하지 못했어요. 디스크에 빈자리가 있는지 확인해 주세요.")
		}
		return nil
	})
	l.Post("/api/paper", func(map[string]any) error {
		if !h.enter("off", "preparing") {
			return errors.New("서버를 끄고 눌러 주세요.")
		}
		go func() { h.rest(h.fetchPaper(), "Paper가 최신이에요.") }()
		return nil
	})
	l.Post("/api/open", func(b map[string]any) error {
		switch b["what"] {
		case "folder":
			return kit.OpenURL(h.server())
		case "letsencrypt":
			return kit.OpenURL("https://letsencrypt.org/repository/")
		case "eula":
			return kit.OpenURL("https://aka.ms/MinecraftEULA")
		}
		return errors.New("열 수 없어요.")
	})
}

// saveConfig 는 h.mu 를 잡은 채로 부른다
func (h *Host) saveConfig() error {
	out, _ := json.MarshalIndent(h.cfg, "", "  ")
	return explain(os.WriteFile(filepath.Join(h.dir, "host.json"), out, 0o644), "설정을 저장하지 못했어요.")
}

var webPortPattern = regexp.MustCompile(`(?m)^web:[^\n]*\n(?:[ \t]+[^\n]*\n)*?[ \t]+port:[ \t]*(\d+)`)

func (h *Host) ports() (game, web string) {
	web = webPort
	b, _ := os.ReadFile(h.server("plugins", "Ouroboros", "config.yml"))
	if m := webPortPattern.FindSubmatch(b); m != nil {
		web = string(m[1])
	}
	return h.property("server-port", "25565"), web
}

func (h *Host) state() State {
	game, web := h.ports()
	paper := h.paper()
	backups, _ := filepath.Glob(filepath.Join(h.dir, "backups", "ouroboros-*.zip"))
	sort.Strings(backups)
	_, saveErr := os.Stat(h.server("plugins", "Ouroboros", "session.yml"))

	h.mu.Lock()
	defer h.mu.Unlock()
	s := h.st
	s.InGame = h.con.inGame
	s.Saved = saveErr == nil && !s.InGame
	s.Players = []string{}
	if s.Phase == "on" && !s.InGame {
		for p := range h.players {
			s.Players = append(s.Players, p)
		}
		sort.Strings(s.Players)
	}
	s.Knocks = append([]string{}, h.knocks...)
	s.Address, s.Host, s.GamePort, s.WebPort, s.MemoryGB = lanAddress(), host, game, web, h.cfg.MemoryGB
	if paper.Build > 0 {
		s.Paper = fmt.Sprintf("%s 빌드 %d", paper.Minecraft, paper.Build)
	}
	if len(backups) > 0 {
		if t, err := time.ParseInLocation("20060102-150405", strings.TrimSuffix(strings.TrimPrefix(filepath.Base(backups[len(backups)-1]), "ouroboros-"), ".zip"), time.Local); err == nil {
			s.Backup = t.Format("1월 2일 15:04")
		}
	}
	s.Log = append([]string{}, h.st.Log...)
	return s
}

// lanAddress: 같은 공유기를 쓰는 사람이 들어올 주소. 연결은 실제로 일어나지 않는다 (UDP)
func lanAddress() string {
	c, err := net.Dial("udp4", "192.0.2.1:9")
	if err != nil {
		return "127.0.0.1"
	}
	defer c.Close()
	return c.LocalAddr().(*net.UDPAddr).IP.String()
}
