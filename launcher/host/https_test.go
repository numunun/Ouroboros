package main

import (
	"crypto/tls"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/acme"
	"golang.org/x/crypto/acme/autocert"
)

func TestCertDomain(t *testing.T) {
	for in, want := range map[string]string{"Ouroboros.kro.kr": "ouroboros.kro.kr", "192.168.0.5": "", "::1": "", "localhost": "", "": ""} {
		if got := certDomain(in); got != want {
			t.Errorf("%q → %q, 원하는 값 %q", in, got, want)
		}
	}
}

func TestCertRetry(t *testing.T) {
	now := time.Date(2027, 1, 2, 3, 0, 0, 0, time.UTC)
	limited := func(after string) error {
		return &acme.Error{StatusCode: 429, ProblemType: "urn:ietf:params:acme:error:rateLimited", Detail: "too many certificates (50) already issued for \"kro.kr\", " + after, Header: http.Header{}}
	}
	for _, c := range []struct {
		err      error
		min, max time.Duration
		says     string
	}{
		{limited("retry after 2027-01-02 03:40:00 UTC: see"), 40*time.Minute + time.Second, 40*time.Minute + 3*time.Second, "사람이 많아"},
		{limited("retry after 2027-01-05 03:40:00 UTC: see"), 4*time.Hour + time.Second, 4*time.Hour + 3*time.Second, "사람이 많아"},
		{limited("see docs"), 30*time.Minute + time.Second, 30*time.Minute + 3*time.Second, "사람이 많아"},
		{limited("retry after 2027-01-02 03:00:05 UTC: see"), time.Minute + time.Second, time.Minute + 3*time.Second, "사람이 많아"},
		{errors.New("acme: authorization error: 400 urn:ietf:params:acme:error:connection: Timeout during connect"), time.Hour, time.Hour, "443번"},
		{errors.New("DNS problem: NXDOMAIN looking up A"), time.Hour, time.Hour, "찾지 못했어요"},
		{errors.New("무엇인지 모름"), time.Hour, time.Hour, "받지 못했어요"},
	} {
		wait, why := certRetry(c.err, now)
		if wait < c.min || wait > c.max || !strings.Contains(why, c.says) {
			t.Errorf("%v → %v %q", c.err, wait, why)
		}
	}
}

// 인증서가 없을 때 누가 접속한다고 새로 청하면 시간당 횟수를 다 쓴다
func TestNoIssueOnVisit(t *testing.T) {
	s := &secure{domain: "play.example.test", manager: &autocert.Manager{
		Prompt: autocert.AcceptTOS, HostPolicy: autocert.HostWhitelist("play.example.test"),
		Client: &acme.Client{DirectoryURL: "http://127.0.0.1:1/"}}}
	if _, err := s.tls().GetCertificate(&tls.ClientHelloInfo{ServerName: s.domain, SupportedProtos: []string{"h2", "http/1.1"}}); err == nil || !strings.Contains(err.Error(), "아직 없음") {
		t.Errorf("인증서 없이 접속: %v", err)
	}
	if _, err := s.tls().GetCertificate(&tls.ClientHelloInfo{ServerName: s.domain, SupportedProtos: []string{acme.ALPNProto}}); err == nil || strings.Contains(err.Error(), "아직 없음") {
		t.Errorf("확인 요청은 autocert 로 넘어가야 한다: %v", err)
	}
}

// 한도에 걸렸을 때 오래 기다리지 않고 바로 이유를 보여 준다
func TestLimitIsToldAtOnce(t *testing.T) {
	var ca *httptest.Server
	ca = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Replay-Nonce", "n")
		switch r.URL.Path {
		case "/":
			io.WriteString(w, `{"newNonce":"`+ca.URL+`/nonce","newAccount":"`+ca.URL+`/account","newOrder":"`+ca.URL+`/order"}`)
		case "/account":
			w.Header().Set("Location", ca.URL+"/account/1")
			w.WriteHeader(http.StatusCreated)
			io.WriteString(w, `{"status":"valid"}`)
		case "/order":
			w.Header().Set("Retry-After", "7200")
			w.Header().Set("Content-Type", "application/problem+json")
			w.WriteHeader(http.StatusTooManyRequests)
			io.WriteString(w, `{"type":"urn:ietf:params:acme:error:rateLimited","detail":"too many certificates (50) already issued for \"kro.kr\"","status":429}`)
		}
	}))
	defer ca.Close()
	m := &autocert.Manager{Prompt: autocert.AcceptTOS, HostPolicy: autocert.HostWhitelist("play.example.test"), Client: acmeClient(ca.URL + "/")}
	began := time.Now()
	_, err := m.GetCertificate(&tls.ClientHelloInfo{ServerName: "play.example.test"})
	if err == nil || time.Since(began) > 3*time.Second {
		t.Fatalf("%v 걸림: %v", time.Since(began), err)
	}
	if wait, why := certRetry(err, time.Now()); wait < 2*time.Hour || wait > 2*time.Hour+3*time.Second || !strings.Contains(why, "사람이 많아") {
		t.Errorf("%v %q (%v)", wait, why, err)
	}
}

func TestSiteIsReadOnly(t *testing.T) {
	w := httptest.NewRecorder()
	(&Host{dir: t.TempDir()}).site().ServeHTTP(w, httptest.NewRequest("POST", "/", nil))
	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST → %d", w.Code)
	}
}
