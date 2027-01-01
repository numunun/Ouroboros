// Package ui: 런처와 서버 프로그램이 함께 쓰는 화면.
// 이 컴퓨터 안에서만 열리는 작은 웹 서버에 화면을 두고, 자체 창(맥 WKWebView, 윈도우 WebView2)으로 보여 준다.
package ui

import (
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path"
	"strings"
	"sync"
	"time"
)

//go:embed fonts/*.woff
var fonts embed.FS

var types = map[string]string{".png": "image/png", ".webp": "image/webp"}

// Local 은 주소에 든 토큰을 아는 화면만 쓸 수 있는 로컬 서버.
type Local struct {
	URL    string // 토큰이 든 화면 주소
	lock   string
	token  string
	hosts  map[string]bool
	ln     net.Listener
	mux    *http.ServeMux
	mu     sync.Mutex
	last   time.Time
	polled bool
}

// Listen 은 빈 포트를 잡고, 두 번째로 켠 쪽이 찾아올 수 있게 lock 파일에 화면 주소를 적는다.
func Listen(lock string, page []byte, images map[string][]byte) (*Local, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	b := make([]byte, 16)
	rand.Read(b)
	port := ln.Addr().(*net.TCPAddr).Port
	l := &Local{lock: lock, token: hex.EncodeToString(b), ln: ln, mux: http.NewServeMux(),
		hosts: map[string]bool{fmt.Sprintf("127.0.0.1:%d", port): true, fmt.Sprintf("localhost:%d", port): true}}
	l.URL = fmt.Sprintf("http://127.0.0.1:%d/?t=%s", port, l.token)
	if err := os.WriteFile(lock, []byte(l.URL), 0o600); err != nil {
		return nil, err
	}
	l.mux.HandleFunc("/", l.guard(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; script-src 'self' 'unsafe-inline'")
		w.Write(page)
	}))
	for p, data := range images {
		l.mux.HandleFunc(p, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", types[path.Ext(p)])
			w.Header().Set("Cache-Control", "max-age=3600")
			w.Write(data)
		})
	}
	l.mux.HandleFunc("/fonts/", func(w http.ResponseWriter, r *http.Request) {
		b, err := fonts.ReadFile(strings.TrimPrefix(r.URL.Path, "/"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "font/woff")
		w.Header().Set("Cache-Control", "max-age=86400")
		w.Write(b)
	})
	l.mux.HandleFunc("/api/ping", l.guard(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) }))
	l.mux.HandleFunc("/api/show", l.guard(func(w http.ResponseWriter, r *http.Request) { show(); w.Write([]byte("ok")) }))
	return l, nil
}

func (l *Local) guard(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !l.hosts[r.Host] || (r.URL.Query().Get("t") != l.token && r.Header.Get("X-Token") != l.token) {
			http.Error(w, "forbidden", 403)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		h(w, r)
	}
}

// State 는 화면이 계속 물어보는 상태.
func (l *Local) State(get func() any) {
	l.mux.HandleFunc("/api/state", l.guard(func(w http.ResponseWriter, r *http.Request) {
		l.mu.Lock()
		l.last, l.polled = time.Now(), true
		l.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(get())
	}))
}

// Post 는 화면의 단추. 오류 문장은 그대로 화면에 나온다.
func (l *Local) Post(path string, h func(body map[string]any) error) {
	l.mux.HandleFunc(path, l.guard(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "POST only", 405)
			return
		}
		var body map[string]any
		json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body)
		if err := h(body); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		w.Write([]byte("{}"))
	}))
}

func (l *Local) Serve() {
	go func() { log.Fatal((&http.Server{Handler: l.mux}).Serve(l.ln)) }()
}

// Exit 은 lock 파일을 지우고 끝낸다.
func (l *Local) Exit() {
	os.Remove(l.lock)
	os.Exit(0)
}

// Other 는 이미 켜져 있는 쪽의 화면 주소. 없으면 빈 문자열.
func Other(lock string) string {
	b, err := os.ReadFile(lock)
	if err != nil {
		return ""
	}
	url := strings.TrimSpace(string(b))
	if !call(url, "ping", 2*time.Second) {
		return ""
	}
	return url
}

// ShowOther 는 이미 켜진 쪽의 창을 앞으로 부른다.
func ShowOther(url string, w Window) {
	if !call(url, "show", 3*time.Second) {
		w.browser(url)
	}
}

func call(url, what string, timeout time.Duration) bool {
	c := http.Client{Timeout: timeout}
	resp, err := c.Get(strings.Replace(url, "/?t=", "/api/"+what+"?t=", 1))
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == 200
}
