//go:build darwin

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func fakeApp(t *testing.T, dir, id, content string) string {
	t.Helper()
	app := filepath.Join(dir, "Ouroboros.app")
	os.MkdirAll(filepath.Join(app, "Contents", "MacOS"), 0o755)
	os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), []byte("<string>"+id+"</string>"), 0o644)
	os.WriteFile(filepath.Join(app, "Contents", "MacOS", "x"), []byte(content), 0o755)
	return app
}

func content(app string) string {
	b, _ := os.ReadFile(filepath.Join(app, "Contents", "MacOS", "x"))
	return string(b)
}

func TestCopyBundle(t *testing.T) {
	src, apps := fakeApp(t, t.TempDir(), bundleID, "새것"), filepath.Join(t.TempDir(), "Applications")
	dest, err := copyBundle(src, apps)
	if err != nil || content(dest) != "새것" || content(src) != "새것" {
		t.Fatalf("처음 옮기기: %v", err)
	}
	os.WriteFile(filepath.Join(dest, "Contents", "MacOS", "x"), []byte("옛것"), 0o755)
	if _, err := copyBundle(src, apps); err != nil || content(dest) != "새것" {
		t.Fatalf("옛 버전 바꾸기: %v", err)
	}
	if left, _ := os.ReadDir(apps); len(left) != 1 {
		t.Errorf("찌꺼기가 남음: %v", left)
	}
}

func TestCopyBundleKeepsOtherApp(t *testing.T) {
	src, apps := fakeApp(t, t.TempDir(), bundleID, "새것"), t.TempDir()
	other := fakeApp(t, apps, "com.example.other", "남의 앱")
	if _, err := copyBundle(src, apps); err == nil || content(other) != "남의 앱" {
		t.Errorf("이름이 같은 다른 앱을 건드림: %v", err)
	}
}
