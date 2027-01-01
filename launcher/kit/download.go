// Package kit: 런처가 쓰는 도구 (다운로드, 해시, 주소 열기, 프로세스 확인).
package kit

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const UserAgent = "ouroboros/1.0"

var Client = &http.Client{Timeout: 0, Transport: &http.Transport{
	Proxy:                 http.ProxyFromEnvironment,
	ResponseHeaderTimeout: 30 * time.Second,
	IdleConnTimeout:       60 * time.Second,
	MaxIdleConnsPerHost:   8,
}}

// Get 은 GET 요청 (상태 코드 200 아니면 오류).
func Get(url string) (*http.Response, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", UserAgent)
	resp, err := Client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != 200 {
		resp.Body.Close()
		return nil, fmt.Errorf("%s: HTTP %d", url, resp.StatusCode)
	}
	return resp, nil
}

// GetBytes 는 작은 파일(목록, 서명)을 통째로 받는다.
func GetBytes(url string, limit int64) ([]byte, error) {
	resp, err := Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(io.LimitReader(resp.Body, limit))
}

// FileHash 는 파일의 sha256 을 16진 문자열로.
func FileHash(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Download 는 url 을 dest 로 받는다. 임시 파일에 받은 뒤 sha256 이 맞을 때만 바꿔 넣는다.
// progress 는 받은 바이트 수만큼 불린다 (nil 가능).
func Download(url, dest, want string, progress func(int64)) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	var last error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(attempt) * 2 * time.Second)
		}
		got, err := downloadOnce(url, dest, want, progress)
		if err == nil {
			return nil
		}
		if got > 0 && progress != nil {
			progress(-got) // 다시 받으니 진행률 되돌림
		}
		last = err
	}
	return last
}

func downloadOnce(url, dest, want string, progress func(int64)) (int64, error) {
	resp, err := Get(url)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	tmp := dest + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return 0, err
	}
	h := sha256.New()
	var got int64
	buf := make([]byte, 256*1024)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				f.Close()
				os.Remove(tmp)
				return got, werr
			}
			h.Write(buf[:n])
			got += int64(n)
			if progress != nil {
				progress(int64(n))
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			os.Remove(tmp)
			return got, rerr
		}
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return got, err
	}
	if sum := hex.EncodeToString(h.Sum(nil)); !strings.EqualFold(sum, want) {
		os.Remove(tmp)
		return got, fmt.Errorf("%s: 해시 불일치 (파일이 바뀌었거나 손상됨)", filepath.Base(dest))
	}
	os.Remove(dest)
	return got, os.Rename(tmp, dest)
}

// CopyFile 은 src 를 dest 로 복사 (임시 파일 → 이름 바꾸기).
func CopyFile(src, dest string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	tmp := dest + ".part"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	os.Remove(dest)
	return os.Rename(tmp, dest)
}
