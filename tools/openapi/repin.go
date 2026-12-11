package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	releaseTag = "openapi-pins"
	assetBase  = "https://github.com/webcodingcat/hlab/releases/download/" + releaseTag + "/"
	repo       = "webcodingcat/hlab"
)

const releaseNotes = "Hetzner's published OpenAPI descriptions, copied unchanged from " +
	"docs.hetzner.cloud for HLab's tests. They are not covered by HLab's Apache-2.0 licence. " +
	"Assets are named <name>-<sha256>.json and are never replaced or deleted, so every " +
	"commit keeps finding its pin."

// repin downloads every description from its lock's source, uploads it to
// the release openapi-pins unless the asset exists, and rewrites the lock.
func repin() error {
	type job struct {
		l    lock
		data []byte
		name string
	}
	var jobs []job
	for _, p := range pins {
		raw, err := os.ReadFile(p.lock)
		if err != nil {
			return fmt.Errorf("read %s (run from the repository root): %w", p.lock, err)
		}
		var l lock
		if err := json.Unmarshal(raw, &l); err != nil {
			return fmt.Errorf("parse %s: %w", p.lock, err)
		}
		if l.Source == "" {
			return fmt.Errorf("%s needs the field source (Hetzner's address of the description)", p.lock)
		}
		data, err := download(l.Source)
		if err != nil {
			return err
		}
		h := sum(data)
		jobs = append(jobs, job{l, data, strings.TrimSuffix(p.cache, ".json") + "-" + h + ".json"})
	}

	if err := ensureRelease(); err != nil {
		return err
	}
	existing, err := assetNames()
	if err != nil {
		return err
	}

	dir, err := os.MkdirTemp("", "openapi-repin")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	for _, j := range jobs {
		if existing[j.name] {
			continue
		}
		f := filepath.Join(dir, j.name)
		if err := os.WriteFile(f, j.data, 0o644); err != nil {
			return err
		}
		if out, err := exec.Command("gh", "release", "upload", releaseTag, f, "--repo", repo).CombinedOutput(); err != nil {
			return fmt.Errorf("upload %s: %w: %s", j.name, err, out)
		}
	}
	existing, err = assetNames()
	if err != nil {
		return err
	}
	for _, j := range jobs {
		if !existing[j.name] {
			return fmt.Errorf("the release %s has no asset %s after the upload", releaseTag, j.name)
		}
	}

	for i, j := range jobs {
		p := pins[i]
		n := j
		n.l.URL = assetBase + j.name
		n.l.SHA256 = sum(j.data)
		changed := n.l.SHA256 != strings.ToLower(j.l.SHA256)
		out, err := json.MarshalIndent(n.l, "", "  ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(p.lock, append(out, '\n'), 0o644); err != nil {
			return err
		}
		if _, err := run(p.lock, p.cache); err != nil {
			return err
		}
		if changed {
			fmt.Printf("%s: pin changed to %s\n", p.lock, n.l.SHA256)
		} else {
			fmt.Printf("%s: pin unchanged (%s)\n", p.lock, n.l.SHA256)
		}
	}
	return nil
}

// ensureRelease creates the release openapi-pins if it does not exist.
func ensureRelease() error {
	if err := exec.Command("gh", "release", "view", releaseTag, "--repo", repo).Run(); err == nil {
		return nil
	}
	out, err := exec.Command("gh", "release", "create", releaseTag, "--repo", repo, "--latest=false",
		"--prerelease", "--title", "Pinned Hetzner OpenAPI descriptions", "--notes", releaseNotes).CombinedOutput()
	if err != nil {
		return fmt.Errorf("create release %s: %w: %s", releaseTag, err, out)
	}
	return nil
}

func assetNames() (map[string]bool, error) {
	out, err := exec.Command("gh", "release", "view", releaseTag, "--repo", repo, "--json", "assets").Output()
	if err != nil {
		return nil, fmt.Errorf("gh release view %s: %w", releaseTag, err)
	}
	var v struct {
		Assets []struct{ Name string } `json:"assets"`
	}
	if err := json.Unmarshal(out, &v); err != nil {
		return nil, err
	}
	m := map[string]bool{}
	for _, a := range v.Assets {
		m[a.Name] = true
	}
	return m, nil
}
