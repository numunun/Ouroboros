package main

import (
	"archive/zip"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"time"
)

const keepBackups = 5

// worlds: 백업할 폴더. 월드와 진행 중인 게임.
func (h *Host) worlds() []string {
	dirs, _ := filepath.Glob(h.server(h.property("level-name", "world") + "*"))
	return append(dirs, h.server("plugins", "Ouroboros"))
}

// backup 은 월드와 플러그인 자료를 backups 에 압축한다. 서버가 켜져 있으면 잠시 저장을 멈춘다.
func (h *Host) backup() error {
	h.backupMu.Lock()
	defer h.backupMu.Unlock()
	if _, err := os.Stat(h.server(h.property("level-name", "world"))); err != nil {
		return nil // 아직 월드가 없다
	}
	if h.send("save-off") {
		defer h.send("save-on")
		h.waitLine("Saved the game", 2*time.Minute, func() { h.send("save-all flush") })
	}
	dir := filepath.Join(h.dir, "backups")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	name := filepath.Join(dir, "ouroboros-"+time.Now().Format("20060102-150405")+".zip")
	if err := zipFolders(h.server(), h.worlds(), name+".part"); err != nil {
		os.Remove(name + ".part")
		return err
	}
	if err := os.Rename(name+".part", name); err != nil {
		return err
	}
	old, _ := filepath.Glob(filepath.Join(dir, "ouroboros-????????-??????.zip"))
	sort.Strings(old)
	for ; len(old) > keepBackups; old = old[1:] {
		os.Remove(old[0])
	}
	return nil
}

func zipFolders(root string, folders []string, dest string) error {
	f, err := os.Create(dest)
	if err != nil {
		return err
	}
	z := zip.NewWriter(f)
	web := filepath.Join(root, "plugins", "Ouroboros", "web") // 이 프로그램이 다시 넣어 준다
	for _, folder := range folders {
		err = errors.Join(err, filepath.WalkDir(folder, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if p == web {
				return filepath.SkipDir
			}
			if !d.Type().IsRegular() || d.Name() == "session.lock" {
				return nil
			}
			rel, _ := filepath.Rel(root, p)
			w, err := z.Create(filepath.ToSlash(rel))
			if err != nil {
				return err
			}
			in, err := os.Open(p)
			if err != nil {
				return err
			}
			defer in.Close()
			_, err = io.Copy(w, in)
			return err
		}))
	}
	return errors.Join(err, z.Close(), f.Close())
}
