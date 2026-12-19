package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

const archImage = "docker.io/library/archlinux:base-devel"

// buildArchInContainer builds the Arch package where makepkg is missing: in
// the archlinux:base-devel image with rootless podman, through
// scripts/ci-arch-package.sh. The container works on a copy of the
// repository so that the checkout stays clean; the package lands in out.
func buildArchInContainer(root, version, out string) error {
	work, err := os.MkdirTemp("", "hlab-arch-")
	if err != nil {
		return err
	}
	defer func() {
		// Files may belong to a subordinate uid after a failed build.
		_ = exec.Command("podman", "unshare", "rm", "-rf", work).Run()
		_ = os.RemoveAll(work)
	}()
	copyCmd := exec.Command("sh", "-c", `git -C "$1" ls-files -z --cached --others --exclude-standard | rsync -a --from0 --files-from=- "$1"/ "$2"/`, "sh", root, work)
	if b, err := copyCmd.CombinedOutput(); err != nil {
		return fmt.Errorf("copy repository: %w: %s", err, b)
	}
	cmd := exec.Command("podman", "run", "--rm",
		"--userns=keep-id:uid=1000,gid=1000", "--user", "0", "--passwd=false",
		"-v", work+":/w", "-w", "/w", archImage,
		"scripts/ci-arch-package.sh", version)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("podman run: %w", err)
	}
	name := "hlab-" + version + "-1-x86_64.pkg.tar.zst"
	data, err := os.ReadFile(filepath.Join(work, "bin", name))
	if err != nil {
		return errors.New("the container built no " + name)
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, name), data, 0o644); err != nil {
		return err
	}
	fmt.Println("built", filepath.Join(out, name))
	return nil
}
