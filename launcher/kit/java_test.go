//go:build !windows

package kit

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func targz(files map[string]string) []byte {
	var b bytes.Buffer
	g := gzip.NewWriter(&b)
	t := tar.NewWriter(g)
	for name, text := range files {
		t.WriteHeader(&tar.Header{Name: name, Typeflag: tar.TypeReg, Mode: 0o755, Size: int64(len(text))})
		t.Write([]byte(text))
	}
	t.Close()
	g.Close()
	return b.Bytes()
}

func TestFetchJava(t *testing.T) {
	fake := "#!/bin/sh\necho 'openjdk version \"25.0.5\"' >&2\n"
	for _, home := range []string{"jdk-25-jre/Contents/Home", "jdk-25-jre"} { // 맥, 리눅스
		data := targz(map[string]string{home + "/bin/java": fake})
		sum := sha256.Sum256(data)
		var srv *httptest.Server
		srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/jre.tar.gz" {
				w.Write(data)
				return
			}
			fmt.Fprintf(w, `[{"binary":{"package":{"link":"%s/jre.tar.gz","checksum":"%s","name":"jre.tar.gz","size":%d}}}]`, srv.URL, hex.EncodeToString(sum[:]), len(data))
		}))
		JavaAPI = srv.URL
		dir := t.TempDir()
		var got int64
		bin, err := FetchJava(dir, func(done, total int64) { got = done })
		if err != nil || got != int64(len(data)) {
			t.Fatalf("%s: %v (%d)", home, err, got)
		}
		if again := FindJava(dir); again != bin {
			t.Errorf("받아 둔 자바를 다시 못 찾음: %q != %q", again, bin)
		}
		srv.Close()
	}
}

func TestUntarStaysInside(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "x.tar.gz")
	os.WriteFile(p, targz(map[string]string{"../밖.txt": "x"}), 0o644)
	if err := untar(p, filepath.Join(dir, "안")); err == nil {
		t.Error("밖으로 나가는 경로를 받아들임")
	}
	if _, err := os.Stat(filepath.Join(dir, "밖.txt")); err == nil {
		t.Error("밖에 파일이 생김")
	}
}
