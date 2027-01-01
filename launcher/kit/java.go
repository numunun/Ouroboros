package kit

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
)

// JavaMajorWanted 는 마인크래프트 26.x 서버가 요구하는 자바 버전.
const JavaMajorWanted = 25

// JavaAPI 는 Eclipse Temurin 목록 주소 (시험할 때 바꾼다).
var JavaAPI = "https://api.adoptium.net"

func javaBin(home string) string {
	if runtime.GOOS == "windows" {
		return filepath.Join(home, "bin", "java.exe")
	}
	return filepath.Join(home, "bin", "java")
}

var javaVersion = regexp.MustCompile(`version "(\d+)`)

func javaMajor(bin string) int {
	cmd := exec.Command(bin, "-version")
	HideWindow(cmd)
	out, err := cmd.CombinedOutput()
	m := javaVersion.FindStringSubmatch(string(out))
	if err != nil || m == nil {
		return 0
	}
	major, _ := strconv.Atoi(m[1])
	return major
}

// FindJava 는 dir 에 받아 둔 자바, 이 컴퓨터에 깔린 자바 순으로 맞는 버전을 찾는다.
func FindJava(dir string) string {
	homes := []string{}
	if b, err := os.ReadFile(filepath.Join(dir, "home.txt")); err == nil {
		homes = append(homes, filepath.Join(dir, strings.TrimSpace(string(b))))
	}
	homes = append(homes, os.Getenv("JAVA_HOME"))
	if runtime.GOOS == "darwin" {
		out, _ := exec.Command("/usr/libexec/java_home", "-v", strconv.Itoa(JavaMajorWanted)).Output()
		homes = append(homes, strings.TrimSpace(string(out)))
	}
	for _, h := range homes {
		if h == "" {
			continue
		}
		if bin := javaBin(h); javaMajor(bin) == JavaMajorWanted {
			return bin
		}
	}
	return ""
}

// FetchJava 는 Eclipse Temurin 실행 환경을 dir 에 받아 풀고 실행 파일 경로를 돌려준다.
func FetchJava(dir string, progress func(done, total int64)) (string, error) {
	osName := map[string]string{"windows": "windows", "darwin": "mac", "linux": "linux"}[runtime.GOOS]
	arch := map[string]string{"amd64": "x64", "arm64": "aarch64"}[runtime.GOARCH]
	b, err := GetBytes(fmt.Sprintf("%s/v3/assets/latest/%d/hotspot?architecture=%s&image_type=jre&os=%s&vendor=eclipse",
		JavaAPI, JavaMajorWanted, arch, osName), 4<<20)
	if err != nil {
		return "", err
	}
	var assets []struct {
		Binary struct {
			Package struct {
				Link, Checksum, Name string
				Size                 int64
			}
		}
	}
	if err := json.Unmarshal(b, &assets); err != nil || len(assets) == 0 {
		return "", errors.New("자바 목록을 읽지 못함")
	}
	pkg := assets[0].Binary.Package
	archive := filepath.Join(dir, "java.download")
	defer os.Remove(archive)
	var done int64
	err = Download(pkg.Link, archive, pkg.Checksum, func(n int64) {
		done += n
		progress(done, pkg.Size)
	})
	if err != nil {
		return "", err
	}
	name := fmt.Sprintf("java%d", JavaMajorWanted)
	dest := filepath.Join(dir, name)
	if err := os.RemoveAll(dest); err != nil { // 풀다 만 것이 남아 있을 때
		return "", err
	}
	if strings.HasSuffix(pkg.Name, ".zip") {
		err = Unzip(archive, dest)
	} else {
		err = untar(archive, dest)
	}
	if err != nil {
		return "", err
	}
	// 압축 안의 폴더 이름과 깊이는 운영체제마다 다르다
	for _, pattern := range []string{"*", filepath.Join("*", "Contents", "Home"), "."} {
		ms, _ := filepath.Glob(javaBin(filepath.Join(dest, pattern)))
		for _, bin := range ms {
			if javaMajor(bin) == JavaMajorWanted {
				home, _ := filepath.Rel(dir, filepath.Dir(filepath.Dir(bin)))
				return bin, os.WriteFile(filepath.Join(dir, "home.txt"), []byte(home), 0o644)
			}
		}
	}
	return "", errors.New("받은 자바가 실행되지 않음")
}

// inside 는 압축 안의 경로가 root 밖으로 나가지 않는지 확인한다.
func inside(root, name string) (string, error) {
	if !filepath.IsLocal(filepath.FromSlash(name)) {
		return "", fmt.Errorf("잘못된 압축 경로: %s", name)
	}
	return filepath.Join(root, filepath.FromSlash(name)), nil
}

func writeFrom(p string, r io.Reader, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode|0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, r)
	return errors.Join(err, out.Close())
}

// Unzip 은 archive 를 dest 에 푼다.
func Unzip(archive, dest string) error {
	z, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer z.Close()
	for _, f := range z.File {
		if f.FileInfo().IsDir() {
			continue
		}
		p, err := inside(dest, f.Name)
		if err != nil {
			return err
		}
		in, err := f.Open()
		if err != nil {
			return err
		}
		err = writeFrom(p, in, f.Mode().Perm())
		in.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func untar(archive, dest string) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	for tr := tar.NewReader(gz); ; {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if h.Typeflag != tar.TypeReg && h.Typeflag != tar.TypeSymlink {
			continue
		}
		p, err := inside(dest, h.Name)
		if err != nil {
			return err
		}
		if h.Typeflag == tar.TypeReg {
			if err := writeFrom(p, tr, os.FileMode(h.Mode).Perm()); err != nil {
				return err
			}
			continue
		}
		if _, err := inside(dest, filepath.ToSlash(filepath.Join(filepath.Dir(h.Name), h.Linkname))); err != nil || filepath.IsAbs(h.Linkname) {
			continue // 밖을 가리키는 링크는 만들지 않는다
		}
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.Symlink(h.Linkname, p); err != nil {
			return err
		}
	}
}
