package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"crypto/sha256"
	"encoding/hex"
)

func TestNormalizeManifestURL(t *testing.T) {
	for in, want := range map[string]string{
		"play.example.com":                "http://play.example.com:25580/manifest.json",
		" play.example.com:8080 ":         "http://play.example.com:8080/manifest.json",
		"https://example.com/":            "https://example.com/manifest.json",
		"https://example.com/a/list.json": "https://example.com/a/list.json",
	} {
		if got, err := normalizeManifestURL(in); err != nil || got != want {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
	for _, in := range []string{"", "  ", "ftp://x.com", "http://", "a b"} {
		if got, err := normalizeManifestURL(in); err == nil {
			t.Errorf("%q 를 받아들임: %q", in, got)
		}
	}
}

func TestSafeRel(t *testing.T) {
	for _, p := range []string{"mods/a.jar", "config/x.json"} {
		if !safeRel(p) {
			t.Errorf("%q 거부", p)
		}
	}
	for _, p := range []string{"", ".", "..", "../a", "/a", "a/../../b", `a\b`, "C:/a", "a//b", "./a"} {
		if safeRel(p) {
			t.Errorf("%q 허용", p)
		}
	}
}

func signed(t *testing.T, key ed25519.PrivateKey, m map[string]any) ([]byte, []byte) {
	t.Helper()
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return b, []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(key, b)) + "\n")
}

func TestManifestChecks(t *testing.T) {
	pub, key, _ := ed25519.GenerateKey(nil)
	k := base64.StdEncoding.EncodeToString(pub)
	base := func() map[string]any {
		return map[string]any{"schema": 1, "version_id": "fabric-loader-0.20.1-26.4.1", "version_json": map[string]any{"id": "x"}}
	}
	body, sig := signed(t, key, base())
	if _, err := parseManifest(body, sig, k); err != nil {
		t.Fatal(err)
	}
	if _, err := parseManifest(append(body, ' '), sig, k); err == nil {
		t.Error("바뀐 목록을 받아들임")
	}
	if _, err := parseManifest(body, sig, ""); err == nil {
		t.Error("공개키 없이 받아들임")
	}
	for name, change := range map[string]func(map[string]any){
		"버전 이름으로 밖에 쓰기": func(m map[string]any) { m["version_id"] = "../../x" },
		"파일 경로로 밖에 쓰기":  func(m map[string]any) { m["files"] = []any{map[string]any{"path": "../x"}} },
		"모르는 형식":        func(m map[string]any) { m["schema"] = 2 },
	} {
		m := base()
		change(m)
		b, s := signed(t, key, m)
		if _, err := parseManifest(b, s, k); err == nil {
			t.Error(name)
		}
	}
}

// 서버에서 목록을 받아 가짜 .minecraft 에 설치하는 전체 흐름
func TestPipeline(t *testing.T) {
	pub, key, _ := ed25519.GenerateKey(nil)
	publicKey = base64.StdEncoding.EncodeToString(pub)
	jar := []byte("menu mod")
	sum := sha256.Sum256(jar)
	m := map[string]any{"schema": 1, "name": "Ouroboros", "version_id": "fabric-loader-0.20.1-26.4.1",
		"version_json": map[string]any{"id": "fabric-loader-0.20.1-26.4.1", "inheritsFrom": "26.4.1"},
		"server":       map[string]any{"host": "play.example.com", "port": 25570}, "java": map[string]any{"memory_gb": 5},
		"managed_dirs": []string{"mods"},
		"files":        []any{map[string]any{"path": "mods/menu.jar", "sha256": hex.EncodeToString(sum[:]), "size": len(jar), "urls": []string{"files/mods/menu.jar"}}}}
	body, sig := signed(t, key, m)
	mux := http.NewServeMux()
	mux.HandleFunc("/manifest.json", func(w http.ResponseWriter, r *http.Request) { w.Write(body) })
	mux.HandleFunc("/manifest.json.sig", func(w http.ResponseWriter, r *http.Request) { w.Write(sig) })
	mux.HandleFunc("/files/mods/menu.jar", func(w http.ResponseWriter, r *http.Request) { w.Write(jar) })
	srv := httptest.NewServer(mux)
	defer srv.Close()

	mc, data := t.TempDir(), t.TempDir()
	t.Setenv("OB_MC_DIR", mc)
	t.Setenv("OB_NO_LAUNCH", "1")
	t.Setenv("OB_MC_RUNNING", "0")
	a := &App{dataDir: data, gameDir: filepath.Join(data, "game"), cfg: Config{ManifestURL: srv.URL + "/manifest.json"}}
	old := a.gamePath("mods/old.jar")
	os.MkdirAll(filepath.Dir(old), 0o755)
	os.WriteFile(old, []byte("old"), 0o644)

	t.Setenv("OB_MC_APP", "0")
	a.run(true)
	if a.st.Phase != "nomc" {
		t.Fatalf("마인크래프트가 없을 때: %s %s", a.st.Phase, a.st.Message)
	}
	profiles := filepath.Join(mc, "launcher_profiles.json")
	os.WriteFile(profiles, []byte(`{"profiles":{"mine":{"name":"내 프로필"}},"version":3}`), 0o644)
	a.run(true)
	if a.st.Phase != "done" {
		t.Fatalf("%s %s", a.st.Phase, a.st.Message)
	}

	if b, _ := os.ReadFile(a.gamePath("mods/menu.jar")); string(b) != string(jar) {
		t.Error("모드를 받지 않음")
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Error("목록에 없는 모드가 남음")
	}
	if b, _ := os.ReadFile(filepath.Join(mc, "versions", "fabric-loader-0.20.1-26.4.1", "fabric-loader-0.20.1-26.4.1.json")); !strings.Contains(string(b), `"inheritsFrom":"26.4.1"`) {
		t.Errorf("Fabric 버전 정보: %s", b)
	}
	if b, _ := os.ReadFile(a.gamePath("config/ouroboros-menu.json")); string(b) != `{"address":"play.example.com:25570"}` {
		t.Errorf("시작 화면 주소: %s", b)
	}
	var root struct {
		Version  int                       `json:"version"`
		Profiles map[string]map[string]any `json:"profiles"`
	}
	b, _ := os.ReadFile(profiles)
	json.Unmarshal(b, &root)
	p := root.Profiles["ouroboros"]
	if root.Version != 3 || root.Profiles["mine"]["name"] != "내 프로필" || p["lastVersionId"] != "fabric-loader-0.20.1-26.4.1" ||
		p["gameDir"] != a.gameDir || !strings.HasPrefix(p["javaArgs"].(string), "-Xmx5G") {
		t.Errorf("프로필: %s", b)
	}

	// 서명이 틀리면 아무것도 바꾸지 않는다
	sig = []byte("AAAA")
	os.WriteFile(old, []byte("old"), 0o644)
	a.run(false)
	if _, err := os.Stat(old); a.st.Phase != "error" || err != nil {
		t.Errorf("서명이 틀린 목록을 따름: %s", a.st.Phase)
	}
}

// 주소가 정해진 배포판은 예전에 저장한 주소를 쓰지 않는다
func TestFixedAddress(t *testing.T) {
	defer func(old string) { defaultManifestURL = old }(defaultManifestURL)
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "launcher.json"), []byte(`{"manifest_url":"http://old.example.test/manifest.json","memory_gb":6}`), 0o644)
	for fixed, want := range map[string]string{
		"":                                       "http://old.example.test/manifest.json",
		"http://play.example.test/manifest.json": "http://play.example.test/manifest.json",
	} {
		defaultManifestURL = fixed
		a := &App{dataDir: dir}
		a.loadConfig()
		if a.cfg.ManifestURL != want || a.cfg.MemoryGB != 6 {
			t.Errorf("%q: %+v", fixed, a.cfg)
		}
	}
}
