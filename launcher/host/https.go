package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log"
	"math/rand/v2"
	"net"
	"net/http"
	"net/http/httputil"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"golang.org/x/crypto/acme"
	"golang.org/x/crypto/acme/autocert"
)

// https: 웹사이트를 https://주소 로도 연다.
//
// Let's Encrypt 의 무료 인증서를 받아 certs 폴더에 두고, 만료 30일 전부터 알아서 새로 받는다.
// Let's Encrypt 는 공유기가 이 컴퓨터로 넘겨 주는 443번(또는 80번) 포트로 주소의 주인을 확인한다.
// 운영자가 화면에서 이용 약관에 동의하고 켰을 때만 돌아간다.
// 런처가 파일을 받는 http 주소(web.port)는 그대로 둔다. 그쪽은 목록의 서명으로 확인한다.

var httpsPort, httpPort = "443", "80" // 시험할 때 바꾼다

type secure struct {
	domain  string
	manager *autocert.Manager
	ready   atomic.Bool // 인증서가 있음
	ctx     context.Context
	stop    context.CancelFunc
}

// acmeClient: 그냥 두면 발급 한도에 걸렸을 때 이유도 알리지 않고 5분을 기다린다.
// 한도는 바로 돌려받아 화면에 보여 주고, 언제 다시 할지는 certRetry 가 정한다.
func acmeClient(directory string) *acme.Client {
	return &acme.Client{DirectoryURL: directory, RetryBackoff: func(n int, _ *http.Request, res *http.Response) time.Duration {
		if res != nil && res.StatusCode == http.StatusTooManyRequests || n > 5 {
			return 0
		}
		return time.Duration(n) * time.Second
	}}
}

// certDomain: 인증서를 받을 수 있는 이름이면 그대로, 아니면 ""
func certDomain(host string) string {
	if net.ParseIP(host) != nil || !strings.Contains(host, ".") {
		return ""
	}
	return strings.ToLower(host)
}

// secureOn 은 https 를 켠다. 이미 켜져 있으면 그대로 둔다.
func (h *Host) secureOn() error {
	domain := certDomain(host)
	if domain == "" {
		return errors.New("인증서를 받을 수 있는 서버 주소가 없어요.")
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.secure != nil {
		return nil
	}
	s := &secure{domain: domain, manager: &autocert.Manager{
		Prompt:     autocert.AcceptTOS, // 운영자가 화면에서 동의한 다음에만 여기까지 온다
		HostPolicy: autocert.HostWhitelist(domain),
		Cache:      autocert.DirCache(filepath.Join(h.dir, "certs")),
		Client:     acmeClient(autocert.DefaultACMEDirectory),
	}}
	s.ctx, s.stop = context.WithCancel(context.Background())

	ln, err := net.Listen("tcp", ":"+httpsPort)
	if err != nil {
		return explain(err, httpsPort+"번 포트를 다른 프로그램이 쓰고 있어서 https를 켜지 못했어요.")
	}
	site := h.site()
	servers := []*http.Server{s.server(site)}
	go servers[0].Serve(tls.NewListener(ln, s.tls()))
	// 80번은 없어도 된다. 있으면 주소만 친 사람을 https 로 보내 준다.
	if plain, err := net.Listen("tcp", ":"+httpPort); err == nil {
		servers = append(servers, s.server(s.manager.HTTPHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			name, _, _ := strings.Cut(r.Host, ":")
			if s.ready.Load() && strings.EqualFold(name, domain) {
				http.Redirect(w, r, "https://"+domain+r.URL.RequestURI(), http.StatusFound)
			} else {
				site.ServeHTTP(w, r)
			}
		}))))
		go servers[1].Serve(plain)
	} else {
		log.Printf("%s번 포트는 쓰지 못함: %v", httpPort, err)
	}
	context.AfterFunc(s.ctx, func() {
		for _, x := range servers {
			x.Close()
		}
	})
	h.secure, h.st.HTTPS, h.st.HTTPSNote = s, "wait", "인증서를 받는 중"
	go h.obtain(s)
	return nil
}

func (h *Host) secureOff() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.secure != nil {
		h.secure.stop()
	}
	h.secure, h.st.HTTPS, h.st.HTTPSNote = nil, "", ""
}

// setSecure 는 운영자의 선택을 저장하고 켜거나 끈다.
func (h *Host) setSecure(on bool) error {
	if on {
		if err := h.secureOn(); err != nil {
			return err
		}
	} else {
		h.secureOff()
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.cfg.HTTPS = on
	return h.saveConfig()
}

func (s *secure) server(handler http.Handler) *http.Server {
	return &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: time.Minute, MaxHeaderBytes: 16 << 10,
		ErrorLog: log.New(io.Discard, "", 0)} // 아무 이름으로나 두드려 보는 접속의 오류로 기록이 차지 않게
}

// tls: 인증서가 아직 없을 때는 Let's Encrypt 의 확인 요청에만 답한다.
// 그러지 않으면 누가 접속할 때마다 인증서를 새로 청해서 시간당 횟수를 다 써 버린다.
func (s *secure) tls() *tls.Config {
	cfg := s.manager.TLSConfig()
	cfg.MinVersion = tls.VersionTLS12
	cfg.GetCertificate = func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
		challenge := len(hello.SupportedProtos) == 1 && hello.SupportedProtos[0] == acme.ALPNProto
		if !challenge && !s.ready.Load() {
			return nil, errors.New("인증서가 아직 없음")
		}
		return s.manager.GetCertificate(hello)
	}
	return cfg
}

// site 는 플러그인의 웹서버를 그대로 보여 준다. 읽기만 된다.
func (h *Host) site() http.Handler {
	proxy := &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			_, web := h.ports()
			r.Out.URL.Scheme, r.Out.URL.Host = "http", "127.0.0.1:"+web
		},
		ErrorLog: log.New(io.Discard, "", 0),
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			w.WriteHeader(http.StatusServiceUnavailable)
			io.WriteString(w, "지금은 서버가 꺼져 있어요.\n")
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "GET only", http.StatusMethodNotAllowed)
			return
		}
		proxy.ServeHTTP(w, r)
	})
}

// obtain 은 첫 손님을 기다리지 않고 인증서를 준비한다. 안 되면 기다렸다가 다시 한다.
func (h *Host) obtain(s *secure) {
	tell := func(phase, note string) {
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.secure == s { // 그 사이 껐으면 그만
			h.st.HTTPS, h.st.HTTPSNote = phase, note
		}
	}
	for {
		// 보통 브라우저처럼 물어본다. 빈 질문이면 autocert 가 옛 방식(RSA) 인증서를 따로 받는다.
		c, err := s.manager.GetCertificate(&tls.ClientHelloInfo{ServerName: s.domain,
			CipherSuites:     []uint16{tls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256},
			SignatureSchemes: []tls.SignatureScheme{tls.ECDSAWithP256AndSHA256},
			SupportedCurves:  []tls.CurveID{tls.X25519, tls.CurveP256}})
		if err == nil && c.Leaf == nil {
			err = errors.New("인증서를 읽지 못함")
		}
		if err == nil {
			s.ready.Store(true)
			log.Printf("https 준비됨: %s, %s 까지", s.domain, c.Leaf.NotAfter.Local().Format(time.DateOnly))
			tell("on", "켜짐. 인증서는 알아서 새로 받아요")
			return
		}
		wait, why := certRetry(err, time.Now())
		log.Printf("인증서를 받지 못함, %s 뒤에 다시: %v", wait.Round(time.Second), err)
		tell("fail", fmt.Sprintf("%s %s에 다시 해 볼게요.", why, time.Now().Add(wait).Format("15:04")))
		select {
		case <-s.ctx.Done():
			return
		case <-time.After(wait):
		}
		tell("wait", "인증서를 다시 받는 중")
	}
}

// certRetry: 얼마나 기다릴지와 화면에 보여 줄 이유.
// kro.kr 은 쓰는 사람 모두가 발급 횟수를 나눠 써서, 한도에 걸리면 Let's Encrypt 가 알려 준 때에 바로 다시 한다.
func certRetry(err error, now time.Time) (time.Duration, string) {
	text := strings.ToLower(err.Error())
	var ae *acme.Error
	var wait time.Duration
	limited := strings.Contains(text, "ratelimited") || strings.Contains(text, "too many")
	if errors.As(err, &ae) {
		if d, ok := acme.RateLimit(ae); ok {
			wait, limited = d, true
		}
	}
	if limited {
		const layout = "2006-01-02 15:04:05 MST"
		if _, rest, ok := strings.Cut(err.Error(), "retry after "); wait <= 0 && ok && len(rest) >= len(layout) {
			if t, err := time.Parse(layout, rest[:len(layout)]); err == nil {
				wait = t.Sub(now)
			}
		}
		if wait <= 0 {
			wait = 30 * time.Minute
		}
		// 한 자리가 비면 먼저 청한 사람이 받는다. 알려 준 때를 넘기자마자 청한다.
		// 1분보다 일찍은 안 된다. autocert 가 실패를 1분 동안 기억해서 청하지도 않고 돌려준다.
		wait = min(max(wait, time.Minute), 4*time.Hour) + time.Second + rand.N(2*time.Second)
		return wait, "이 주소(kro.kr)를 쓰는 사람이 많아 지금은 인증서를 받을 수 없어요."
	}
	switch {
	case strings.Contains(text, "nxdomain") || strings.Contains(text, "dns problem"):
		return time.Hour, "인증 기관이 서버 주소를 찾지 못했어요."
	case strings.Contains(text, "unauthorized") || strings.Contains(text, "connection") || strings.Contains(text, "timeout") || strings.Contains(text, "fetching"):
		return time.Hour, "인증 기관이 이 컴퓨터에 닿지 못했어요. 공유기에서 443번(TCP)이 열려 있는지, 방화벽이 이 프로그램을 허용하는지 확인해 주세요."
	}
	return time.Hour, "인증서를 받지 못했어요."
}
