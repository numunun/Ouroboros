package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

// 운영자가 직접 넣은 ProtocolLib 은 지우지도, 겹치게 하지도 않는다
func TestProtocolLibIsPutOnce(t *testing.T) {
	pack := filepath.Join(t.TempDir(), "payload.zip")
	f, _ := os.Create(pack)
	z := zip.NewWriter(f)
	for _, name := range []string{"ProtocolLib.jar", "Ouroboros-2.0.0.jar", "web/index.html"} {
		w, _ := z.Create(name)
		w.Write([]byte("새 " + name))
	}
	z.Close()
	f.Close()
	t.Setenv("OB_PAYLOAD", pack)

	for _, x := range []struct {
		before string
		want   []string
	}{
		{"Ouroboros-1.0.0.jar", []string{"Ouroboros-2.0.0.jar", "ProtocolLib.jar"}},
		{"ProtocolLib.jar", []string{"Ouroboros-2.0.0.jar", "ProtocolLib.jar"}},
		{"ProtocolLib-5.6.0.jar", []string{"Ouroboros-2.0.0.jar", "ProtocolLib-5.6.0.jar"}},
	} {
		h := &Host{dir: t.TempDir()}
		os.MkdirAll(h.server("plugins"), 0o755)
		os.WriteFile(h.server("plugins", x.before), []byte("옛것"), 0o644)
		if err := h.installPayload(); err != nil {
			t.Fatal(err)
		}
		got, _ := filepath.Glob(h.server("plugins", "*.jar"))
		if len(got) != len(x.want) || filepath.Base(got[0]) != x.want[0] || filepath.Base(got[1]) != x.want[1] {
			t.Errorf("%s: %v", x.before, got)
		}
		if b, _ := os.ReadFile(h.server("plugins", "ProtocolLib.jar")); len(b) > 0 && string(b) != "새 ProtocolLib.jar" {
			t.Errorf("%s: 옛 ProtocolLib 이 남음", x.before)
		}
	}
}
