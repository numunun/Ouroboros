package main

import (
	"runtime"
	"syscall"
	"unsafe"
)

var kernel32 = syscall.NewLazyDLL("kernel32.dll")

// keepAwake: 서버 프로그램이 켜져 있는 동안 절전을 막는다. 스레드에 걸리는 설정이라 그 스레드를 계속 살려 둔다.
func keepAwake() {
	go func() {
		runtime.LockOSThread()
		const continuous, systemRequired = 0x80000000, 0x00000001
		kernel32.NewProc("SetThreadExecutionState").Call(continuous | systemRequired)
		select {}
	}()
}

func totalMemoryGB() int {
	var st struct {
		Length, Load uint32
		TotalPhys    uint64
		_            [6]uint64
	}
	st.Length = uint32(unsafe.Sizeof(st))
	if r, _, _ := kernel32.NewProc("GlobalMemoryStatusEx").Call(uintptr(unsafe.Pointer(&st))); r == 0 {
		return 0
	}
	return int((st.TotalPhys + 1<<29) >> 30)
}
