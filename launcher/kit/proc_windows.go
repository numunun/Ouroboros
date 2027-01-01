//go:build windows

package kit

import (
	"os/exec"
	"strings"
	"syscall"
)

// HideWindow 는 자식 프로세스의 검은 콘솔 창이 뜨지 않게 한다.
func HideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
}

// ProcessRunning 은 실행 파일 이름(예: MinecraftLauncher.exe)의 프로세스가 있는지.
func ProcessRunning(names ...string) bool {
	cmd := exec.Command("tasklist", "/FO", "CSV", "/NH")
	HideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return false
	}
	low := strings.ToLower(string(out))
	for _, n := range names {
		if strings.Contains(low, "\""+strings.ToLower(n)+"\"") {
			return true
		}
	}
	return false
}
