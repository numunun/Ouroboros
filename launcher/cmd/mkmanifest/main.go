// mkmanifest: 런처가 따르는 목록(manifest.json)을 만들고 서명한다. scripts/build_release.sh 가 부른다.
//
//	mkmanifest key  <비밀 열쇠>                                  공개키를 출력 (열쇠가 없으면 새로 만듦)
//	mkmanifest make <비밀 열쇠> <distribution.json> <웹 폴더>      <웹 폴더>/files 안의 파일로 목록을 만듦
//
// 비밀 열쇠를 잃어버리거나 바꾸면 이미 나눠 준 런처는 새 목록을 거부한다. 그때는 런처를 다시 나눠 줘야 한다.
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type distribution struct {
	Name         string `json:"name"`
	Host         string `json:"host"`
	GamePort     int    `json:"game_port"`
	Minecraft    string `json:"minecraft"`
	FabricLoader string `json:"fabric_loader"`
	MemoryGB     int    `json:"memory_gb"`
	JavaArgs     string `json:"java_args"`
	Notice       string `json:"notice"`
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "mkmanifest:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	switch {
	case len(args) == 2 && args[0] == "key":
		key, err := loadKey(args[1])
		if err != nil {
			return err
		}
		fmt.Println(base64.StdEncoding.EncodeToString(key.Public().(ed25519.PublicKey)))
		return nil
	case len(args) == 4 && args[0] == "make":
		return makeManifest(args[1], args[2], args[3])
	}
	return errors.New("사용: mkmanifest key <열쇠> | mkmanifest make <열쇠> <distribution.json> <웹 폴더>")
}

func loadKey(path string) (ed25519.PrivateKey, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		seed := make([]byte, ed25519.SeedSize)
		if _, err := rand.Read(seed); err != nil {
			return nil, err
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, err
		}
		b = []byte(base64.StdEncoding.EncodeToString(seed) + "\n")
		if err := os.WriteFile(path, b, 0o600); err != nil {
			return nil, err
		}
		fmt.Fprintln(os.Stderr, "새 서명 열쇠를 만들었습니다:", path)
	} else if err != nil {
		return nil, err
	}
	seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(b)))
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, fmt.Errorf("서명 열쇠 파일이 잘못됨: %s", path)
	}
	return ed25519.NewKeyFromSeed(seed), nil
}

func makeManifest(keyPath, distPath, web string) error {
	key, err := loadKey(keyPath)
	if err != nil {
		return err
	}
	var d distribution
	b, err := os.ReadFile(distPath)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, &d); err != nil {
		return fmt.Errorf("%s: %w", distPath, err)
	}
	profile, id, err := fabricProfile(d.Minecraft, d.FabricLoader)
	if err != nil {
		return err
	}
	files, err := listFiles(web)
	if err != nil {
		return err
	}
	out, err := json.MarshalIndent(map[string]any{
		"schema": 1, "name": d.Name, "version": time.Now().Format("2006.01.02-1504"),
		"minecraft": d.Minecraft, "version_id": id, "version_json": profile,
		"server":       map[string]any{"host": strings.TrimSpace(d.Host), "port": d.GamePort},
		"java":         map[string]any{"memory_gb": d.MemoryGB, "args": d.JavaArgs},
		"notice":       d.Notice,
		"managed_dirs": []string{"mods"},
		"files":        files,
	}, "", " ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(web, "manifest.json"), out, 0o644); err != nil {
		return err
	}
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(key, out)) + "\n"
	fmt.Printf("목록: 파일 %d개, %s\n", len(files), id)
	return os.WriteFile(filepath.Join(web, "manifest.json.sig"), []byte(sig), 0o644)
}

// fabricProfile: Fabric 설치기가 쓰는 것과 같은 버전 정보를 공식 주소에서 받는다
func fabricProfile(minecraft, loader string) (json.RawMessage, string, error) {
	url := fmt.Sprintf("https://meta.fabricmc.net/v2/versions/loader/%s/%s/profile/json", minecraft, loader)
	client := http.Client{Timeout: 30 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, "", err
	}
	var p struct {
		ID           string `json:"id"`
		InheritsFrom string `json:"inheritsFrom"`
	}
	if resp.StatusCode != 200 || json.Unmarshal(b, &p) != nil || p.ID == "" || p.InheritsFrom != minecraft {
		return nil, "", fmt.Errorf("Fabric %s (마인크래프트 %s) 정보를 받지 못함: HTTP %d", loader, minecraft, resp.StatusCode)
	}
	return b, p.ID, nil
}

// listFiles: <웹 폴더>/files 아래 모든 파일. 그 안의 위치가 곧 게임 폴더 안의 위치다.
func listFiles(web string) ([]map[string]any, error) {
	root := filepath.Join(web, "files")
	files := []map[string]any{}
	err := filepath.WalkDir(root, func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() || strings.HasPrefix(e.Name(), ".") { // 점으로 시작하는 파일은 웹서버가 내보내지 않는다
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		sum := sha256.Sum256(b)
		files = append(files, map[string]any{"path": rel, "sha256": hex.EncodeToString(sum[:]), "size": len(b), "urls": []string{"files/" + rel}})
		return nil
	})
	return files, err
}
