package kit

import (
	"os/exec"
	"runtime"
)

// OpenURL 은 기본 브라우저(또는 파일 탐색기)로 연다.
func OpenURL(u string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", u)
	case "darwin":
		cmd = exec.Command("open", u)
	default:
		cmd = exec.Command("xdg-open", u)
	}
	HideWindow(cmd)
	return cmd.Start()
}
