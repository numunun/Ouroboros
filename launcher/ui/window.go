package ui

import (
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"ouroboros/launcher/kit"
)

// Window 는 창 하나. 자체 창을 못 만들면(윈도우에 WebView2 가 없음 등) Edge/Chrome 앱 창 → 기본 브라우저.
type Window struct {
	Title   string
	DataDir string
	// Closed 는 창이 닫힌 뒤 불린다. quit 이면 끝내고, again 이면 곧바로 창을 다시 띄운다.
	// 둘 다 아니면 1초 뒤 다시 묻는다.
	Closed func() (quit, again bool)
	// Terminate 는 맥에서 창을 거치지 않고 끝날 때(Dock 의 종료, 로그아웃) 불린다.
	Terminate func()
}

var (
	frontMu sync.Mutex
	frontFn func() // 지금 떠 있는 창을 앞으로 (없으면 nil)
	reopen  = make(chan struct{}, 1)
)

func setFront(f func()) {
	frontMu.Lock()
	frontFn = f
	frontMu.Unlock()
}

// show: 두 번째로 켠 쪽이 /api/show 를 부르면 창을 앞으로, 창이 닫혀 있으면 다시 띄운다
func show() {
	frontMu.Lock()
	f := frontFn
	frontMu.Unlock()
	if f != nil {
		f()
		return
	}
	select {
	case reopen <- struct{}{}:
	default:
	}
}

// Run 은 메인 스레드에서 창을 띄우고, 끝낼 때까지 돌아오지 않는다.
func (w Window) Run(l *Local) {
	if os.Getenv("OB_NO_WINDOW") != "" { // 시험용: 창 없이 HTTP 로만
		go w.idle(l)
		select {}
	}
	for {
		if !w.native(l.URL) {
			log.Printf("자체 창을 못 만들어서 브라우저 창으로 엽니다")
			w.browser(l.URL)
			go w.idle(l)
			select {}
		}
		log.Printf("창을 닫음")
		for {
			quit, again := w.Closed()
			if quit {
				l.Exit()
			}
			if again {
				break
			}
			select {
			case <-reopen:
			case <-time.After(time.Second):
				continue
			}
			break
		}
	}
}

// browser: Edge/Chrome '앱 모드' 창 (주소창 없는 창). 없으면 기본 브라우저.
func (w Window) browser(url string) {
	if os.Getenv("OB_NO_WINDOW") != "" { // 시험용
		return
	}
	var cands []string
	if runtime.GOOS == "windows" {
		for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles", "LOCALAPPDATA"} {
			base := os.Getenv(env)
			if base == "" {
				continue
			}
			cands = append(cands, filepath.Join(base, `Microsoft\Edge\Application\msedge.exe`),
				filepath.Join(base, `Google\Chrome\Application\chrome.exe`))
		}
	} else if runtime.GOOS == "darwin" {
		cands = []string{"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
			"/Applications/Brave Browser.app/Contents/MacOS/Brave Browser",
			"/Applications/Chromium.app/Contents/MacOS/Chromium"}
	}
	for _, c := range cands {
		if _, err := os.Stat(c); err == nil {
			cmd := exec.Command(c, "--app="+url, "--window-size=1000,680",
				"--user-data-dir="+filepath.Join(w.DataDir, "ui"), "--no-first-run", "--no-default-browser-check")
			if cmd.Start() == nil {
				go cmd.Wait()
				return
			}
		}
	}
	kit.OpenURL(url)
}

// idle: 브라우저 창이 닫히면(화면이 더 이상 상태를 묻지 않으면) 할 일이 없을 때 끝낸다.
func (w Window) idle(l *Local) {
	start := time.Now()
	reopened := false
	for range time.Tick(2 * time.Second) {
		l.mu.Lock()
		polled, last := l.polled, l.last
		l.mu.Unlock()
		if !polled {
			if !reopened && time.Since(start) > 12*time.Second && os.Getenv("OB_NO_WINDOW") == "" {
				kit.OpenURL(l.URL) // 앱 창이 안 떴으면 기본 브라우저로
				reopened = true
			}
			if time.Since(start) > 10*time.Minute {
				l.Exit()
			}
			continue
		}
		if time.Since(last) > 20*time.Second {
			if quit, _ := w.Closed(); quit {
				log.Printf("창이 닫혀서 종료")
				l.Exit()
			}
		}
	}
}
