package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"ouroboros/launcher/kit"
)

type FileEntry struct {
	Path   string   `json:"path"`
	Sha256 string   `json:"sha256"`
	Size   int64    `json:"size"`
	URLs   []string `json:"urls"`
}

// Manifest 는 서버가 서명해서 내보내는 목록 (scripts/make_manifest.py 가 만든다)
type Manifest struct {
	Schema      int             `json:"schema"`
	Name        string          `json:"name"`
	Version     string          `json:"version"`
	Minecraft   string          `json:"minecraft"`
	VersionID   string          `json:"version_id"`
	VersionJSON json.RawMessage `json:"version_json"`
	Server      struct {
		Host string `json:"host"`
		Port int    `json:"port"`
	} `json:"server"`
	Java struct {
		MemoryGB int    `json:"memory_gb"`
		Args     string `json:"args"`
	} `json:"java"`
	Notice      string      `json:"notice"`
	ManagedDirs []string    `json:"managed_dirs"`
	Files       []FileEntry `json:"files"`
}

var errCancel = errors.New("취소함")

// friendly: 화면엔 알아듣기 쉬운 문장만, 자세한 원인은 launcher.log 에
func friendly(err error, msg string) error {
	log.Printf("%s 원인: %v", msg, err)
	return errors.New(msg)
}

func normalizeManifestURL(s string) (string, error) {
	bad := errors.New("주소를 알아볼 수 없어요. 운영자에게 받은 주소를 그대로 넣어 주세요.")
	s = strings.TrimSpace(s)
	if s == "" {
		return "", errors.New("주소를 넣어 주세요.")
	}
	if !strings.Contains(s, "://") {
		if !strings.Contains(s, ":") {
			s += ":" + webPort
		}
		s = "http://" + s
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return "", bad
	}
	if u.Path == "" || u.Path == "/" {
		u.Path = "/manifest.json"
	}
	return u.String(), nil
}

func fetchManifest(murl string) (*Manifest, error) {
	body, err := kit.GetBytes(murl, 8<<20)
	if err != nil {
		if defaultManifestURL != "" {
			return nil, friendly(err, "서버에 연결하지 못했어요. 서버가 꺼져 있거나 인터넷이 끊겼을 수 있어요.")
		}
		return nil, friendly(err, "서버에 연결하지 못했어요. 서버가 꺼져 있거나 주소가 틀렸을 수 있어요.")
	}
	sig, err := kit.GetBytes(murl+".sig", 4096)
	if err != nil {
		return nil, friendly(err, "서버에서 받은 파일 목록이 온전하지 않아요. 잠시 뒤 다시 시도해 주세요.")
	}
	return parseManifest(body, sig, publicKey)
}

// parseManifest: 서명이 맞을 때만 내용을 읽는다. 공개키 없이 빌드된 런처는 아무것도 설치하지 않는다.
func parseManifest(body, sigB64 []byte, key string) (*Manifest, error) {
	pub, err1 := base64.StdEncoding.DecodeString(key)
	sig, err2 := base64.StdEncoding.DecodeString(strings.TrimSpace(string(sigB64)))
	if err1 != nil || err2 != nil || len(pub) != ed25519.PublicKeySize || !ed25519.Verify(pub, body, sig) {
		return nil, errors.New("파일 목록의 서명이 맞지 않아서 설치를 멈췄어요. 런처가 오래됐다면 새 런처를 받아 주세요.")
	}
	var m Manifest
	if err := json.Unmarshal(body, &m); err != nil {
		return nil, friendly(err, "서버에서 받은 파일 목록을 읽지 못했어요.")
	}
	if m.Schema != 1 {
		return nil, errors.New("런처가 오래돼서 서버 목록을 읽지 못해요. 새 런처를 받아 주세요.")
	}
	if !versionName.MatchString(m.VersionID) || strings.Contains(m.VersionID, "..") || !json.Valid(m.VersionJSON) {
		return nil, errors.New("파일 목록의 버전 정보가 잘못돼서 멈췄어요.")
	}
	for _, f := range m.Files {
		if !safeRel(f.Path) {
			return nil, fmt.Errorf("파일 목록에 잘못된 경로가 있어서 멈췄어요 (%s)", f.Path)
		}
	}
	return &m, nil
}

var versionName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]*$`)

// safeRel: 게임 폴더 안을 가리키는 상대 경로만 허용
func safeRel(p string) bool {
	if p == "" || strings.HasPrefix(p, "/") || strings.ContainsAny(p, `\:`) {
		return false
	}
	return path.Clean(p) == p && p != "." && p != ".." && !strings.HasPrefix(p, "../")
}

func resolveURL(base, ref string) string {
	b, err1 := url.Parse(base)
	r, err2 := url.Parse(ref)
	if err1 != nil || err2 != nil {
		return ref
	}
	return b.ResolveReference(r).String()
}

// ---- 전체 흐름

func (a *App) run(play bool) {
	a.mu.Lock()
	if a.busy {
		a.mu.Unlock()
		return
	}
	a.busy, a.cancel = true, false
	murl := a.cfg.ManifestURL
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		a.busy = false
		a.mu.Unlock()
	}()
	if murl == "" {
		a.set("needurl", "")
		return
	}
	err := a.pipeline(murl, play)
	var nomc *errNoMinecraft
	switch {
	case err == nil:
	case errors.As(err, &nomc):
		a.set(nomc.phase(), nomc.Error())
	case errors.Is(err, errCancel):
		a.set("idle", "취소했어요")
	default:
		a.set("error", err.Error())
	}
}

func (a *App) canceled() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cancel
}

func (a *App) pipeline(murl string, play bool) error {
	if play { // 마인크래프트가 없으면 아무것도 받기 전에 멈춤
		if _, err := checkMinecraft(); err != nil {
			return err
		}
	}
	a.set("checking", "서버에 연결하는 중")
	m, err := fetchManifest(murl)
	if err != nil {
		return err
	}
	a.mu.Lock()
	a.manifest = m
	a.st.Notice, a.st.Minecraft = m.Notice, m.Minecraft
	if a.cfg.MemoryGB == 0 && m.Java.MemoryGB > 0 {
		a.st.MemoryGB = m.Java.MemoryGB
	}
	mem := a.st.MemoryGB
	a.mu.Unlock()

	changed, err := a.syncFiles(m, murl)
	if err != nil {
		return err
	}
	if !play {
		if changed > 0 {
			a.set("idle", "새 파일을 받았어요. 바로 시작할 수 있어요")
		} else {
			a.set("idle", "바로 시작할 수 있어요")
		}
		return nil
	}

	mc, err := checkMinecraft()
	if err != nil {
		return err
	}
	if err := a.waitLauncherClosed(); err != nil {
		return err
	}
	a.set("launching", "마인크래프트 런처에 프로필을 넣는 중")
	if err := installVersion(mc, m); err != nil {
		return friendly(err, "Fabric을 설치하지 못했어요. 디스크 공간을 확인해 주세요.")
	}
	if err := writeProfile(mc, a.gameDir, m, mem); err != nil {
		return err
	}
	if addr := a.address(); addr != "" {
		if err := writeMenuConfig(a.gameDir, addr); err != nil {
			return friendly(err, "서버 주소를 저장하지 못했어요. 디스크 공간을 확인해 주세요.")
		}
		if err := writeServersDat(a.gameDir, m.Name, addr); err != nil {
			log.Printf("servers.dat: %v", err)
		}
	}
	options := filepath.Join(a.gameDir, "options.txt")
	if _, err := os.Stat(options); os.IsNotExist(err) {
		os.WriteFile(options, []byte("lang:ko_kr\n"), 0o644)
	}
	a.set("launching", "마인크래프트 런처를 여는 중")
	if err := startOfficialLauncher(); err != nil {
		return friendly(err, fmt.Sprintf("마인크래프트 런처를 열지 못했어요. 직접 열어서 %s 프로필로 플레이해 주세요.", m.Name))
	}
	a.set("done", fmt.Sprintf("마인크래프트 런처에서 %s 프로필로 플레이를 누르세요", m.Name))
	return nil
}

// waitLauncherClosed: 켜져 있는 공식 런처는 끌 때 프로필 파일을 덮어쓰므로 닫힐 때까지 기다린다
func (a *App) waitLauncherClosed() error {
	if !launcherRunning() {
		return nil
	}
	a.set("close_launcher", "마인크래프트 런처를 닫아 주세요. 닫으면 이어서 진행해요")
	for launcherRunning() {
		if a.canceled() {
			return errCancel
		}
		time.Sleep(time.Second)
	}
	time.Sleep(2 * time.Second) // 런처가 설정 파일을 다 쓸 시간
	return nil
}

// syncFiles: 목록과 다른 파일만 받고, 관리하는 폴더에서 목록에 없는 파일은 치운다. 받은 개수를 돌려준다.
func (a *App) syncFiles(m *Manifest, murl string) (int, error) {
	a.set("checking", "설치된 파일을 확인하는 중")
	want := map[string]bool{}
	var todo []FileEntry
	var total int64
	for _, f := range m.Files {
		want[f.Path] = true
		if sha, _ := kit.FileHash(a.gamePath(f.Path)); !strings.EqualFold(sha, f.Sha256) {
			todo = append(todo, f)
			total += f.Size
		}
	}
	for _, d := range m.ManagedDirs {
		if !safeRel(d) {
			continue
		}
		dir := a.gamePath(d)
		os.MkdirAll(dir, 0o755)
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if e.Type().IsRegular() && !want[d+"/"+e.Name()] {
				log.Printf("목록에 없는 파일 삭제: %s/%s", d, e.Name())
				os.Remove(filepath.Join(dir, e.Name()))
			}
		}
	}
	if len(todo) == 0 {
		return 0, nil
	}
	a.set("downloading", "파일을 받는 중")
	a.mu.Lock()
	a.st.Total = total
	a.mu.Unlock()
	for _, f := range todo {
		if a.canceled() {
			return 0, errCancel
		}
		if err := a.download(f, murl); err != nil {
			return 0, friendly(err, "파일을 다 받지 못했어요. 인터넷 연결을 확인하고 다시 시도해 주세요.")
		}
	}
	return len(todo), nil
}

func (a *App) download(f FileEntry, murl string) error {
	err := fmt.Errorf("%s 받을 곳이 없음", f.Path)
	for _, u := range f.URLs {
		err = kit.Download(resolveURL(murl, u), a.gamePath(f.Path), f.Sha256, func(n int64) {
			a.mu.Lock()
			a.st.Done += n
			a.mu.Unlock()
		})
		if err == nil {
			return nil
		}
		log.Printf("받기 실패 %s: %v", u, err)
	}
	return err
}

func (a *App) gamePath(rel string) string {
	return filepath.Join(a.gameDir, filepath.FromSlash(rel))
}
