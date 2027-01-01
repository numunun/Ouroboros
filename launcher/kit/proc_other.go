//go:build !windows

package kit

import (
	"os/exec"
)

func HideWindow(cmd *exec.Cmd) {}

// ProcessRunning 은 명령줄에 names 중 하나가 들어간 프로세스가 있는지 (pgrep -f).
func ProcessRunning(names ...string) bool {
	for _, n := range names {
		if exec.Command("pgrep", "-f", n).Run() == nil {
			return true
		}
	}
	return false
}
