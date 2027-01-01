package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"

	"ouroboros/launcher/kit"
)

// PaperAPI 는 Paper 내려받기 목록 주소 (시험할 때 바꾼다).
var paperAPI = "https://fill.papermc.io"

type paperInfo struct {
	Minecraft string `json:"minecraft"`
	Build     int    `json:"build"`
	File      string `json:"file"`
}

func (h *Host) server(parts ...string) string {
	return filepath.Join(append([]string{h.dir, "server"}, parts...)...)
}

// agreed: 운영자가 마인크래프트 이용 약관에 동의했는지. 이 파일은 운영자가 화면에서 직접 동의했을 때만 쓴다.
func (h *Host) agreed() bool {
	b, _ := os.ReadFile(h.server("eula.txt"))
	return property(string(b), "eula", "") == "true"
}

func (h *Host) agree() error {
	if err := os.MkdirAll(h.server(), 0o755); err != nil {
		return err
	}
	return os.WriteFile(h.server("eula.txt"), []byte("# https://aka.ms/MinecraftEULA\neula=true\n"), 0o644)
}

// prepare 는 켜기 전에 필요한 것을 모두 맞춘다. 이미 있으면 바로 끝난다.
func (h *Host) prepare() error {
	java := filepath.Join(h.dir, "java")
	if err := os.MkdirAll(java, 0o755); err != nil {
		return explain(err, "서버 폴더를 만들지 못했어요.")
	}
	if h.java = kit.FindJava(java); h.java == "" {
		h.say("자바를 받는 중")
		bin, err := kit.FetchJava(java, h.progress)
		if err != nil {
			return explain(err, "자바를 받지 못했어요. 인터넷 연결을 확인하고 다시 해 주세요.")
		}
		h.java = bin
	}
	if p := h.paper(); p.Minecraft != minecraft {
		if err := h.fetchPaper(); err != nil {
			return err
		}
	}
	h.say("플러그인과 웹사이트를 넣는 중")
	if err := h.installPayload(); err != nil {
		return explain(err, "플러그인을 넣지 못했어요. 디스크에 빈자리가 있는지 확인해 주세요.")
	}
	return explain(h.defaults(), "서버 설정 파일을 쓰지 못했어요.")
}

func (h *Host) paper() (p paperInfo) {
	b, _ := os.ReadFile(filepath.Join(h.dir, "paper.json"))
	json.Unmarshal(b, &p)
	if _, err := os.Stat(h.server(p.File)); err != nil || p.File == "" {
		return paperInfo{}
	}
	return p
}

// fetchPaper 는 이 마인크래프트 버전의 가장 새 Paper 를 받는다. 지금 것이 가장 새것이면 그대로 둔다.
func (h *Host) fetchPaper() error {
	h.say("마인크래프트 서버를 받는 중")
	const failed = "마인크래프트 서버(Paper)를 받지 못했어요. 인터넷 연결을 확인하고 다시 해 주세요."
	b, err := kit.GetBytes(fmt.Sprintf("%s/v3/projects/paper/versions/%s/builds", paperAPI, minecraft), 8<<20)
	if err != nil {
		return explain(err, failed)
	}
	var builds []struct {
		ID        int
		Downloads map[string]struct {
			Name, URL string
			Size      int64
			Checksums struct{ Sha256 string }
		}
	}
	if err := json.Unmarshal(b, &builds); err != nil {
		return explain(err, failed)
	}
	old, best := h.paper(), -1
	for i, x := range builds {
		if x.Downloads["server:default"].URL != "" && (best < 0 || x.ID > builds[best].ID) {
			best = i
		}
	}
	if best < 0 {
		return explain(errors.New("빌드 없음"), failed)
	}
	if old.Minecraft == minecraft && old.Build >= builds[best].ID {
		return nil
	}
	d := builds[best].Downloads["server:default"]
	if d.Name != filepath.Base(d.Name) || !strings.HasSuffix(d.Name, ".jar") {
		return explain(fmt.Errorf("파일 이름이 이상함: %q", d.Name), failed)
	}
	var done int64
	if err := kit.Download(d.URL, h.server(d.Name), d.Checksums.Sha256, func(n int64) { done += n; h.progress(done, d.Size) }); err != nil {
		return explain(err, failed)
	}
	b, _ = json.Marshal(paperInfo{minecraft, builds[best].ID, d.Name})
	if err := os.WriteFile(filepath.Join(h.dir, "paper.json"), b, 0o644); err != nil {
		return explain(err, failed)
	}
	if old.File != "" && old.File != d.Name {
		os.Remove(h.server(old.File))
	}
	return nil
}

// installPayload 는 이 프로그램에 든 플러그인과 웹사이트를 서버에 넣는다.
// 설정(config.yml)과 진행 중인 게임(session.yml)은 건드리지 않는다.
func (h *Host) installPayload() error {
	data := payload
	if p := os.Getenv("OB_PAYLOAD"); p != "" { // 시험용
		data, _ = os.ReadFile(p)
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return err
	}
	plugins := h.server("plugins")
	var jar string
	own := ownProtocolLib(plugins)
	for _, f := range z.File {
		if f.FileInfo().IsDir() {
			continue
		}
		dest := filepath.Join(plugins, "Ouroboros", filepath.FromSlash(f.Name)) // web/...
		if !strings.Contains(f.Name, "/") {
			dest = filepath.Join(plugins, f.Name)
			if f.Name != protocolLib {
				jar = f.Name
			} else if own {
				continue
			}
		}
		if !filepath.IsLocal(filepath.FromSlash(f.Name)) {
			return fmt.Errorf("잘못된 경로: %s", f.Name)
		}
		in, err := f.Open()
		if err != nil {
			return err
		}
		b, err := io.ReadAll(in)
		in.Close()
		if err != nil {
			return err
		}
		if now, err := os.ReadFile(dest); err == nil && bytes.Equal(now, b) {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(dest+".part", b, 0o644); err != nil {
			return err
		}
		if err := os.Rename(dest+".part", dest); err != nil {
			return err
		}
	}
	if jar == "" {
		return errors.New("플러그인이 들어 있지 않음")
	}
	old, _ := filepath.Glob(filepath.Join(plugins, "Ouroboros-*.jar")) // 옛 버전이 같이 켜지지 않게
	for _, p := range old {
		if filepath.Base(p) != jar {
			log.Printf("옛 플러그인 지움: %s", p)
			os.Remove(p)
		}
	}
	return nil
}

const protocolLib = "ProtocolLib.jar"

// ownProtocolLib: 운영자가 다른 이름으로 직접 넣은 ProtocolLib 이 있으면 그것을 쓴다. 둘이 같이 있으면 겹친다.
func ownProtocolLib(plugins string) bool {
	found, _ := filepath.Glob(filepath.Join(plugins, "ProtocolLib*.jar"))
	for _, p := range found {
		if filepath.Base(p) != protocolLib {
			return true
		}
	}
	return false
}

// defaults 는 처음 만들 때만 설정 파일을 쓴다. 나머지 항목은 서버와 플러그인이 켜지면서 채운다.
func (h *Host) defaults() error {
	files := map[string]string{
		h.server("server.properties"): "motd=" + escape("§6§lOUROBOROS§r §7마인크래프트 원형 꼬리잡기") +
			"\nmax-players=20\nserver-port=25565\nspawn-protection=0" +
			"\nwhite-list=true" + // 모르는 사람은 막고, 들어오려고 하면 화면에서 들여보낸다
			"\nhide-online-players=true\n", // 서버 목록에서 누가 들어와 있는지 보이지 않게
		h.server("plugins", "Ouroboros", "config.yml"): fmt.Sprintf("web:\n  enabled: true\n  port: %s\n", webPort),
	}
	for p, text := range files {
		if _, err := os.Stat(p); err == nil {
			continue
		}
		if err := errors.Join(os.MkdirAll(filepath.Dir(p), 0o755), os.WriteFile(p, []byte(text), 0o644)); err != nil {
			return err
		}
	}
	return nil
}

func (h *Host) property(key, fallback string) string {
	b, _ := os.ReadFile(h.server("server.properties"))
	return property(string(b), key, fallback)
}

func property(text, key, fallback string) string {
	for _, l := range strings.Split(text, "\n") {
		if k, v, ok := strings.Cut(l, "="); ok && strings.TrimSpace(k) == key {
			return strings.TrimSpace(v)
		}
	}
	return fallback
}

// escape: server.properties 의 한글은 \u 로 적어야 깨지지 않는다
func escape(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r < 0x80 {
			b.WriteRune(r)
		} else {
			fmt.Fprintf(&b, `\u%04x`, r)
		}
	}
	return b.String()
}

// explain: 화면엔 알아듣기 쉬운 문장만, 자세한 원인은 host.log 에
func explain(err error, msg string) error {
	if err == nil {
		return nil
	}
	log.Printf("%s 원인: %v", msg, err)
	return errors.New(msg)
}
