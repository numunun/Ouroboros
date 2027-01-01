//go:build !windows

package main

import (
	"bytes"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
)

const bundleID = "io.github.numunun.ouroboros.launcher"

func selfInstall() bool { return false }

func installNote() (string, string) { return "", "" }

// appBundle: 실행 파일이 들어 있는 .app 폴더. 앱으로 묶이지 않았으면 빈 문자열.
func appBundle() string {
	exe, err := os.Executable()
	if err != nil || runtime.GOOS != "darwin" {
		return ""
	}
	app := filepath.Dir(filepath.Dir(filepath.Dir(exe)))
	if !strings.HasSuffix(app, ".app") {
		return ""
	}
	return app
}

// appFolders: 옮겨 갈 곳. 모두가 쓰는 폴더에 쓸 권한이 없으면 사용자 폴더.
func appFolders() []string {
	if v := os.Getenv("OB_APPS_DIR"); v != "" { // 시험용
		return []string{v}
	}
	dirs := []string{"/Applications"}
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, "Applications"))
	}
	return dirs
}

// needsMove: 맥에서 응용 프로그램 폴더가 아닌 곳(dmg 안, 다운로드 폴더)에서 켰는지
func needsMove() bool {
	app := appBundle()
	if app == "" || os.Getenv("OB_NO_INSTALL") != "" {
		return false
	}
	for _, d := range appFolders() {
		if strings.HasPrefix(app, d+"/") {
			return false
		}
	}
	return true
}

// moveToApplications: 자기 자신을 응용 프로그램 폴더에 복사하고, 이 프로세스가 끝나면 그쪽을 켜도록 해 둔다.
// 받은 자리의 원본은 지우지 않는다.
func moveToApplications() error {
	app := appBundle()
	if app == "" {
		return errors.New("앱으로 묶이지 않은 상태라 옮길 수 없어요.")
	}
	var last error
	for _, dir := range appFolders() {
		dest, err := copyBundle(app, dir)
		if err == nil {
			log.Printf("옮김: %s", dest)
			return reopenAfterExit(dest)
		}
		log.Printf("%s 로 옮기지 못함: %v", dir, err)
		last = err
	}
	return friendly(last, "응용 프로그램 폴더로 옮기지 못했어요. Finder에서 직접 끌어다 놓아 주세요.")
}

// copyBundle: dir 에 새로 복사한 다음 이름을 바꿔 끼운다. 도중에 실패하면 원래 있던 앱을 그대로 둔다.
func copyBundle(app, dir string) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	dest := filepath.Join(dir, filepath.Base(app))
	_, err := os.Lstat(dest)
	exists := err == nil
	if exists && !isOurApp(dest) {
		return "", fmt.Errorf("%s 에 이름이 같은 다른 앱이 있음", dest)
	}
	work, err := os.MkdirTemp(dir, ".ouroboros-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(work)
	fresh, old := filepath.Join(work, "new.app"), filepath.Join(work, "old.app")
	if out, err := exec.Command("/usr/bin/ditto", app, fresh).CombinedOutput(); err != nil {
		return "", fmt.Errorf("ditto: %v %s", err, out)
	}
	if !isOurApp(fresh) {
		return "", errors.New("복사한 앱이 온전하지 않음")
	}
	if exists {
		if err := os.Rename(dest, old); err != nil {
			return "", err
		}
	}
	if err := os.Rename(fresh, dest); err != nil {
		if exists {
			if back := os.Rename(old, dest); back != nil {
				return "", fmt.Errorf("%v, 되돌리기도 실패: %v", err, back)
			}
		}
		return "", err
	}
	return dest, nil
}

func isOurApp(app string) bool {
	b, err := os.ReadFile(filepath.Join(app, "Contents", "Info.plist"))
	return err == nil && bytes.Contains(b, []byte("<string>"+bundleID+"</string>"))
}

func reopenAfterExit(app string) error {
	open, target := "/usr/bin/open", app
	if os.Getenv("OB_DATA_DIR") != "" { // 시험용: open 은 환경 변수를 넘기지 않아서 직접 켠다
		exe, _ := os.Executable()
		open, target = "/usr/bin/env", filepath.Join(app, "Contents", "MacOS", filepath.Base(exe))
	}
	cmd := exec.Command("/bin/sh", "-c", `while kill -0 "$1" 2>/dev/null; do sleep 0.1; done; exec "$2" "$3"`,
		"sh", fmt.Sprint(os.Getpid()), open, target)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return cmd.Start()
}
