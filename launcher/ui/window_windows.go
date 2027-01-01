//go:build windows

package ui

import (
	"path/filepath"
	"runtime"
	"syscall"

	webview2 "github.com/jchv/go-webview2"
)

func init() { runtime.LockOSThread() } // 창은 메인 스레드에서

var user32 = syscall.NewLazyDLL("user32.dll")

// dpiScale: 고해상도 화면에서 흐리지 않게 DPI 를 직접 다루고, 배율(1.0, 1.25, 1.5 ...)을 돌려준다
func dpiScale() float64 {
	if p := user32.NewProc("SetProcessDpiAwarenessContext"); p.Find() == nil {
		p.Call(^uintptr(3)) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 (-4)
	} else {
		user32.NewProc("SetProcessDPIAware").Call()
	}
	if p := user32.NewProc("GetDpiForSystem"); p.Find() == nil {
		if d, _, _ := p.Call(); d >= 96 {
			return float64(d) / 96
		}
	}
	return 1
}

func (o Window) native(url string) bool {
	s := dpiScale()
	w := webview2.NewWithOptions(webview2.WebViewOptions{
		AutoFocus: true,
		DataPath:  filepath.Join(o.DataDir, "webview2"),
		WindowOptions: webview2.WindowOptions{
			Title:  o.Title,
			Width:  uint(1000 * s),
			Height: uint(680 * s),
			IconId: 1, // rsrc 로 넣은 exe 아이콘
			Center: true,
		},
	})
	if w == nil {
		return false
	}
	defer w.Destroy()
	hwnd := uintptr(w.Window())
	front := func() {
		user32.NewProc("ShowWindow").Call(hwnd, 9) // SW_RESTORE
		user32.NewProc("SetForegroundWindow").Call(hwnd)
	}
	front()
	setFront(func() { w.Dispatch(front) })
	defer setFront(nil)
	w.Navigate(url)
	w.Run()
	return true
}
