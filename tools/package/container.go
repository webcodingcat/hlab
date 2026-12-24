package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var toolchainPattern = regexp.MustCompile(`(?m)^toolchain (go[0-9][^\s]*)$`)

// buildDebInContainer builds the .deb in the prepared debian:13 image with
// podman: the repository read-only, the output folder and the host's Go
// module and build caches mounted.
func buildDebInContainer(root, version, out string) error {
	if _, err := exec.LookPath("podman"); err != nil {
		return errors.New("podman not found on PATH; the .deb is built in a debian:13 container (install podman)")
	}
	image, err := ensureBuildImage(root)
	if err != nil {
		return err
	}
	mod, err := goEnv(root, "GOMODCACHE")
	if err != nil {
		return err
	}
	cache, err := goEnv(root, "GOCACHE")
	if err != nil {
		return err
	}
	for _, d := range []string{out, mod, cache} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	cmd := exec.Command("podman", "run", "--rm",
		"-v", root+":/src:ro", "-v", out+":/out", "-v", mod+":/gomod", "-v", cache+":/gocache",
		"-w", "/src", "-e", "GOMODCACHE=/gomod", "-e", "GOCACHE=/gocache", "-e", "HOME=/tmp",
		image, "go", "run", "./tools/package", "-format", "deb", "-here", "-out", "/out", version)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("podman run: %w", err)
	}
	return nil
}

func goEnv(root, name string) (string, error) {
	cmd := exec.Command("go", "env", name)
	cmd.Dir = root
	b, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("go env %s: %w", name, err)
	}
	return strings.TrimSpace(string(b)), nil
}

// ensureBuildImage returns the tag of the build image, building it when
// podman does not know it.
func ensureBuildImage(root string) (string, error) {
	data, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return "", err
	}
	m := toolchainPattern.FindSubmatch(data)
	if m == nil {
		return "", errors.New("go.mod has no toolchain line")
	}
	goVersion := string(m[1])
	dir := filepath.Join(root, "packaging", "deb")
	h := sha256.New()
	for _, f := range []string{"Containerfile", "build-deps.sh"} {
		b, err := os.ReadFile(filepath.Join(dir, f))
		if err != nil {
			return "", err
		}
		h.Write(b)
	}
	tag := "localhost/hlab-debbuild:" + goVersion + "-" + hex.EncodeToString(h.Sum(nil))[:12]
	if exec.Command("podman", "image", "exists", tag).Run() == nil {
		return tag, nil
	}
	sum, err := goDownloadSHA256(goVersion + ".linux-amd64.tar.gz")
	if err != nil {
		return "", err
	}
	fmt.Println("building", tag)
	cmd := exec.Command("podman", "build", "-t", tag, "--build-arg", "GO_VERSION="+goVersion,
		"--build-arg", "GO_SHA256="+sum, "-f", filepath.Join(dir, "Containerfile"), dir)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("podman build: %w", err)
	}
	return tag, nil
}

// goDownloadSHA256 asks go.dev for the SHA-256 of a Go archive.
func goDownloadSHA256(filename string) (string, error) {
	client := &http.Client{Timeout: 2 * time.Minute}
	resp, err := client.Get("https://go.dev/dl/?mode=json&include=all")
	if err != nil {
		return "", fmt.Errorf("go.dev: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("go.dev: %s", resp.Status)
	}
	var releases []struct {
		Files []struct {
			Filename string `json:"filename"`
			Sha256   string `json:"sha256"`
		} `json:"files"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&releases); err != nil {
		return "", fmt.Errorf("go.dev: %w", err)
	}
	for _, r := range releases {
		for _, f := range r.Files {
			if f.Filename == filename {
				return f.Sha256, nil
			}
		}
	}
	return "", fmt.Errorf("go.dev lists no %s", filename)
}
