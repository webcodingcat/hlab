// Command openapi downloads the frozen Hetzner OpenAPI descriptions named
// in api/openapi.lock (Cloud API) and api/hetzner-openapi.lock (Hetzner API,
// Storage Boxes), checks each SHA-256 against its pin and caches them at
// <user cache dir>/hlab/openapi/cloud.spec.json and hetzner.spec.json,
// where the API tests read them. The lock's url is the project's own copy
// (an asset of the GitHub release openapi-pins). Run it from the repository
// root (`task openapi`); `task openapi:repin` renews the pins (repin.go).
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// pins are the lock files and the cache file name of each description.
var pins = []struct{ lock, cache string }{
	{"api/openapi.lock", "cloud.spec.json"},
	{"api/hetzner-openapi.lock", "hetzner.spec.json"},
}

type lock struct {
	URL    string `json:"url"`
	Source string `json:"source"`
	SHA256 string `json:"sha256"`
}

func main() {
	repinFlag := flag.Bool("repin", false, "download Hetzner's current descriptions, upload them to the release openapi-pins and rewrite the lock files")
	flag.Parse()
	if *repinFlag {
		if err := repin(); err != nil {
			fmt.Fprintln(os.Stderr, "openapi:", err)
			os.Exit(1)
		}
		return
	}
	for _, p := range pins {
		path, err := run(p.lock, p.cache)
		if err != nil {
			fmt.Fprintln(os.Stderr, "openapi:", err)
			os.Exit(1)
		}
		fmt.Println("cached", path)
	}
}

// run caches the description pinned in lockPath as name.
func run(lockPath, name string) (string, error) {
	raw, err := os.ReadFile(lockPath)
	if err != nil {
		return "", fmt.Errorf("read %s (run from the repository root): %w", lockPath, err)
	}
	var l lock
	if err := json.Unmarshal(raw, &l); err != nil {
		return "", fmt.Errorf("parse %s: %w", lockPath, err)
	}
	if l.URL == "" || l.SHA256 == "" {
		return "", fmt.Errorf("%s needs url and sha256", lockPath)
	}

	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	dest := filepath.Join(cache, "hlab", "openapi", name)
	if data, err := os.ReadFile(dest); err == nil && sum(data) == strings.ToLower(l.SHA256) {
		return dest, nil
	}

	data, err := download(l.URL)
	if err != nil {
		return "", err
	}
	if got := sum(data); got != strings.ToLower(l.SHA256) {
		return "", fmt.Errorf("%s: the copy at %s does not match the pin in %s "+
			"(downloaded SHA-256 %s, pinned SHA-256 %s); "+
			"to renew the pin run task openapi:repin (see docs/development/releasing.md)",
			name, l.URL, lockPath, got, l.SHA256)
	}

	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return "", err
	}
	tmp := dest + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, dest); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	return dest, nil
}

// download fetches url with up to three attempts and a growing pause on a
// network error, HTTP 429 or 5xx; every attempt has its own deadline.
func download(url string) ([]byte, error) {
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(attempt) * 2 * time.Second)
		}
		var data []byte
		var retry bool
		data, retry, err = downloadOnce(url)
		if err == nil {
			return data, nil
		}
		if !retry {
			break
		}
	}
	return nil, err
}

func downloadOnce(url string) (data []byte, retry bool, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, false, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, true, fmt.Errorf("download %s: %w", url, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		retry = resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500
		return nil, retry, fmt.Errorf("download %s: %s", url, resp.Status)
	}
	data, err = io.ReadAll(resp.Body)
	if err != nil {
		return nil, true, fmt.Errorf("download %s: %w", url, err)
	}
	return data, false, nil
}

func sum(data []byte) string {
	s := sha256.Sum256(data)
	return hex.EncodeToString(s[:])
}
