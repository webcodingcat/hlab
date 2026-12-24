//go:build e2e && linux

package pkgvm

import (
	"bufio"
	"context"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"fmt"
	"hash"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// imageMaxAge is the age after which a cached image is downloaded again.
const imageMaxAge = 7 * 24 * time.Hour

// Sum is the hash of a checksums file.
type Sum int

const (
	SHA256 Sum = iota
	SHA512
)

func (s Sum) hash() hash.Hash {
	if s == SHA512 {
		return sha512.New()
	}
	return sha256.New()
}

// Image is a cloud image the harness downloads and caches.
type Image struct {
	// Name is the cache subfolder and the VM's instance name, e.g. "arch",
	// "debian-13", "ubuntu-26.04".
	Name string
	// URL is the qcow2 image; its file name is the name in the sums file.
	URL string
	// SumsURL is the checksums file with "<hex> [*]<file>" lines.
	SumsURL string
	Sum     Sum
}

func (img Image) file() string {
	return path.Base(img.URL)
}

// CachedImage returns the image in the user's cache, downloaded and checked
// against its checksums file when missing or older than a week. A failed
// refresh keeps a cached image.
func CachedImage(img Image) (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(cache, "hlab-e2e", img.Name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	file := filepath.Join(dir, img.file())
	fi, statErr := os.Stat(file)
	if statErr == nil && time.Since(fi.ModTime()) < imageMaxAge {
		return file, nil
	}
	if err := download(img, file); err != nil {
		if statErr == nil {
			fmt.Fprintf(os.Stderr, "pkgvm: refreshing the image %s failed, using the cached one: %v\n", img.Name, err)
			return file, nil
		}
		return "", err
	}
	return file, nil
}

// sumFor is the checksum the sums text names for file, or "".
func sumFor(sums, file string) string {
	want := ""
	sc := bufio.NewScanner(strings.NewReader(sums))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == file {
			want = strings.ToLower(f[0])
		}
	}
	return want
}

func download(img Image, dest string) error {
	ctx, cancel := context.WithTimeout(context.Background(), DownloadTimeout)
	defer cancel()
	sums, err := fetch(ctx, img.SumsURL)
	if err != nil {
		return err
	}
	want := sumFor(string(sums), img.file())
	if want == "" {
		return fmt.Errorf("%s names no checksum for %s", img.SumsURL, img.file())
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, img.URL, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("download %s: %w", img.URL, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: %s", img.URL, resp.Status)
	}
	tmp, err := os.CreateTemp(filepath.Dir(dest), img.file()+".part-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	h := img.Sum.hash()
	_, err = io.Copy(io.MultiWriter(tmp, h), resp.Body)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("download %s: %w", img.URL, err)
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		return fmt.Errorf("%s: checksum %s, want %s", img.file(), got, want)
	}
	return os.Rename(tmp.Name(), dest)
}

func fetch(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download %s: %w", url, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download %s: %s", url, resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 1<<20))
}
