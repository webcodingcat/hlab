// Command package builds the Linux packages of hlab: the release binaries of
// hlabd, hlab, hlab-tray (cgo) and hlab-agent (static) go into a staging
// folder with the catalogs and the icon. For -format arch (the default)
// makepkg turns packaging/arch into <out>/hlab-<version>-1-x86_64.pkg.tar.zst.
// For -format deb, dpkg-deb builds <out>/hlab_<version>-1_amd64.deb; without
// -here that happens in a debian:13 container run by podman. Run it from the
// repository root (`task package VERSION=x.y.z`); the frontend must be built.
//
// Usage: package [-format arch|deb] [-here] [-out dir] <version>
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
)

var versionPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)

func main() {
	out := flag.String("out", "bin", "output folder of the package")
	format := flag.String("format", "arch", "package format: arch or deb")
	here := flag.Bool("here", false, "build the deb in this system instead of a podman container")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: package [-format arch|deb] [-here] [-out dir] <version>")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(flag.Arg(0), *format, *here, *out); err != nil {
		fmt.Fprintln(os.Stderr, "package:", err)
		os.Exit(1)
	}
}

func run(version, format string, here bool, out string) error {
	if !versionPattern.MatchString(version) {
		return fmt.Errorf("version %q is not of the form x.y.z", version)
	}
	if format != "arch" && format != "deb" {
		return fmt.Errorf("format %q is not arch or deb", format)
	}
	containerArch := false
	if format == "arch" {
		if _, err := exec.LookPath("makepkg"); err != nil {
			if _, perr := exec.LookPath("podman"); perr != nil {
				return errors.New("neither makepkg nor podman found on PATH; build the package on Arch Linux or install podman")
			}
			containerArch = true
		}
	}
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		return errors.New("run from the repository root")
	}
	if out, err = filepath.Abs(out); err != nil {
		return err
	}
	if containerArch && !here {
		return buildArchInContainer(root, version, out)
	}
	if format == "deb" && !here {
		return buildDebInContainer(root, version, out)
	}
	staging, err := os.MkdirTemp("", "hlab-package-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(staging) }()

	if err := buildBinaries(version, staging, format == "deb"); err != nil {
		return err
	}
	catalogs, err := filepath.Glob(filepath.Join(root, "catalog", "*.json"))
	if err != nil || len(catalogs) == 0 {
		return errors.New("no catalog/*.json found")
	}
	for _, c := range catalogs {
		if err := copyFile(c, filepath.Join(staging, "catalog", filepath.Base(c))); err != nil {
			return err
		}
	}
	icon := filepath.Join(root, "ui", "frontend", "src", "assets", "app-icon.svg")
	if err := copyFile(icon, filepath.Join(staging, "hlab-tray.svg")); err != nil {
		return err
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}

	if format == "deb" {
		return buildDeb(root, version, staging, out)
	}

	cmd := exec.Command("makepkg", "-f", "--nodeps")
	cmd.Dir = filepath.Join(root, "packaging", "arch")
	cmd.Env = append(os.Environ(), "PKGDEST="+out, "HLAB_VERSION="+version, "HLAB_STAGING="+staging, "BUILDDIR="+filepath.Join(staging, "build"))
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("makepkg: %w", err)
	}
	fmt.Println("built", filepath.Join(out, "hlab-"+version+"-1-x86_64.pkg.tar.zst"))
	return nil
}

// buildBinaries builds the four binaries into dir; reproducible makes the
// build independent of git and of a newer local toolchain (the deb build in
// a container without git).
func buildBinaries(version, dir string, reproducible bool) error {
	ldflags := "-X github.com/webcodingcat/hlab/internal/version.Version=" + version +
		" -X github.com/webcodingcat/hlab/internal/profile.Name=release"
	builds := []struct{ out, pkg, cgo string }{
		{"hlabd", "./cmd/hlabd", "0"},
		{"hlab", "./cmd/hlab", "0"},
		{"hlab-tray", "./cmd/hlab-tray", "1"},
		{"hlab-agent", "./cmd/hlab-agent", "0"},
	}
	for _, b := range builds {
		cmd := exec.Command("go", "build", "-ldflags", ldflags, "-o", filepath.Join(dir, b.out), b.pkg)
		cmd.Env = append(os.Environ(), "GOOS=linux", "GOARCH=amd64", "CGO_ENABLED="+b.cgo)
		if reproducible {
			cmd.Env = append(cmd.Env, "GOFLAGS=-buildvcs=false", "GOTOOLCHAIN=local")
		}
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("go build %s: %w", b.pkg, err)
		}
	}
	return nil
}

func copyFile(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0o644)
}
