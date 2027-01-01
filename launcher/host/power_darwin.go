package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"syscall"
)

// keepAwake: 서버 프로그램이 켜져 있는 동안 잠자기를 막는다
func keepAwake() { exec.Command("/usr/bin/caffeinate", "-i", "-w", fmt.Sprint(os.Getpid())).Start() }

func totalMemoryGB() int {
	s, err := syscall.Sysctl("hw.memsize")
	if err != nil {
		return 0
	}
	b := make([]byte, 8) // Sysctl 은 끝의 0 바이트를 잘라 버린다
	copy(b, s)
	return int((binary.LittleEndian.Uint64(b) + 1<<29) >> 30)
}
