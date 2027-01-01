//go:build windows

package main

import (
	"encoding/base64"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf16"

	"ouroboros/launcher/kit"
)

const installExe = "Ouroboros.exe"

func installDir() string {
	return filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "Ouroboros")
}

// selfInstall: 다운로드 폴더 등에서 켠 런처를 %LOCALAPPDATA%\Programs\Ouroboros 에 설치하고
// (이미 있으면 새 것으로 바꾸고) 시작 메뉴·바탕 화면 바로가기를 만든 뒤, 설치한 쪽을 켜고 true 를 돌려준다.
// 이미 설치한 곳에서 켰거나 설치에 실패하면 false (그냥 이 자리에서 계속 실행).
func selfInstall() bool {
	if os.Getenv("OB_NO_INSTALL") != "" || os.Getenv("LOCALAPPDATA") == "" {
		return false
	}
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	if e, err := filepath.EvalSymlinks(exe); err == nil {
		exe = e
	}
	dir := installDir()
	target := filepath.Join(dir, installExe)
	if strings.EqualFold(filepath.Clean(exe), filepath.Clean(target)) {
		return false
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		log.Printf("설치 폴더를 못 만듦: %v", err)
		return false
	}
	cur, _ := kit.FileHash(exe)
	old, _ := kit.FileHash(target)
	fresh := old == ""
	if cur != old {
		tmp := target + ".new"
		if err := kit.CopyFile(exe, tmp); err != nil {
			log.Printf("설치 복사 실패: %v", err)
			return false
		}
		os.Remove(target + ".old")
		if !fresh {
			if err := os.Rename(target, target+".old"); err != nil { // 켜져 있는 옛 런처도 이름은 바꿀 수 있다
				os.Remove(tmp)
				log.Printf("옛 런처를 못 바꿈: %v", err)
				return false
			}
		}
		if err := os.Rename(tmp, target); err != nil {
			os.Rename(target+".old", target)
			log.Printf("설치 실패: %v", err)
			return false
		}
	}
	makeShortcuts(target, dir, fresh)
	args := []string{"--installed"}
	if fresh {
		args = append(args, "--fresh")
	}
	cmd := exec.Command(target, args...)
	cmd.Dir = dir
	if err := cmd.Start(); err != nil {
		log.Printf("설치한 런처를 못 켬: %v", err)
		return false
	}
	log.Printf("%s 에 설치하고 그쪽을 켬", target)
	return true
}

// makeShortcuts: 시작 메뉴는 늘, 바탕 화면은 처음 설치할 때만 (지운 사람에게 다시 만들지 않게)
func makeShortcuts(target, dir string, desktop bool) {
	ps := `$w=New-Object -ComObject WScript.Shell
$l=@([Environment]::GetFolderPath('Programs'))
if($env:OB_DESK -eq '1'){$l+=[Environment]::GetFolderPath('Desktop')}
foreach($d in $l){ if($d){ $s=$w.CreateShortcut((Join-Path $d 'Ouroboros.lnk')); $s.TargetPath=$env:OB_T; $s.WorkingDirectory=$env:OB_D; $s.IconLocation=$env:OB_T+',0'; $s.Description='Ouroboros 런처'; $s.Save() } }`
	u := utf16.Encode([]rune(ps))
	b := make([]byte, len(u)*2)
	for i, c := range u {
		b[2*i], b[2*i+1] = byte(c), byte(c>>8)
	}
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass",
		"-EncodedCommand", base64.StdEncoding.EncodeToString(b))
	desk := "0"
	if desktop {
		desk = "1"
	}
	cmd.Env = append(os.Environ(), "OB_T="+target, "OB_D="+dir, "OB_DESK="+desk)
	kit.HideWindow(cmd)
	done := make(chan error, 1)
	if err := cmd.Start(); err != nil {
		log.Printf("바로가기 못 만듦: %v", err)
		return
	}
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			log.Printf("바로가기 못 만듦: %v", err)
		}
	case <-time.After(20 * time.Second):
		cmd.Process.Kill()
		log.Printf("바로가기 만들기가 너무 오래 걸려서 멈춤")
	}
}

// installNote: 설치 직후 화면에 한 번 보여 줄 안내 (제목, 내용)
func installNote() (string, string) {
	for _, a := range os.Args[1:] {
		if a == "--fresh" {
			return "설치했어요", "이제 시작 메뉴나 바탕 화면의 'Ouroboros'로 켜면 돼요. 받은 zip 과 풀어 둔 폴더는 지워도 돼요."
		}
	}
	for _, a := range os.Args[1:] {
		if a == "--installed" {
			return "새 런처로 바꿨어요", "시작 메뉴나 바탕 화면의 'Ouroboros'로 켜면 돼요. 받은 zip 과 풀어 둔 폴더는 지워도 돼요."
		}
	}
	return "", ""
}

// 윈도우는 처음 켤 때 selfInstall 이 알아서 설치한다
func needsMove() bool           { return false }
func moveToApplications() error { return nil }
