package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
)

// debFile is one file of the package tree: where it comes from (relative to
// the staging folder when stage is set, else to the repository root), where
// it goes, and its mode.
type debFile struct {
	src, dst string
	stage    bool
	mode     os.FileMode
}

var debFiles = []debFile{
	{"hlab", "usr/bin/hlab", true, 0o755},
	{"hlabd", "usr/bin/hlabd", true, 0o755},
	{"hlab-tray", "usr/bin/hlab-tray", true, 0o755},
	{"hlab-agent", "usr/lib/hlab/hlab-agent", true, 0o755},
	{"hlab-tray.svg", "usr/share/icons/hicolor/scalable/apps/hlab-tray.svg", true, 0o644},
	{"hlab-tray.svg", "usr/share/icons/hicolor/scalable/apps/com.webcodingcat.hlab-tray.svg", true, 0o644},
	{"packaging/arch/hlabd.service", "usr/lib/systemd/system/hlabd.service", false, 0o644},
	{"packaging/arch/49-hlab.rules", "usr/share/polkit-1/rules.d/49-hlab.rules", false, 0o644},
	{"packaging/arch/hlab.sysusers", "usr/lib/sysusers.d/hlab.conf", false, 0o644},
	{"packaging/arch/hlab.tmpfiles", "usr/lib/tmpfiles.d/hlab.conf", false, 0o644},
	{"packaging/arch/90-hlab.conf", "usr/lib/NetworkManager/conf.d/90-hlab.conf", false, 0o644},
	{"packaging/arch/com.webcodingcat.hlab-tray.desktop", "usr/share/applications/com.webcodingcat.hlab-tray.desktop", false, 0o644},
	{"packaging/deb/hlab.needrestart.conf", "etc/needrestart/conf.d/hlab.conf", false, 0o644},
	{"packaging/deb/conffiles", "DEBIAN/conffiles", false, 0o644},
	{"packaging/deb/postinst", "DEBIAN/postinst", false, 0o755},
	{"packaging/deb/prerm", "DEBIAN/prerm", false, 0o755},
	{"packaging/deb/postrm", "DEBIAN/postrm", false, 0o755},
}

// buildDeb turns the staging folder into <out>/hlab_<version>-1_amd64.deb.
func buildDeb(root, version, staging, out string) error {
	tree := filepath.Join(staging, "tree")
	for _, f := range debFiles {
		src := filepath.Join(root, f.src)
		if f.stage {
			src = filepath.Join(staging, f.src)
		}
		dst := filepath.Join(tree, f.dst)
		if err := copyFile(src, dst); err != nil {
			return err
		}
		if err := os.Chmod(dst, f.mode); err != nil {
			return err
		}
	}
	catalogs, err := filepath.Glob(filepath.Join(staging, "catalog", "*.json"))
	if err != nil {
		return err
	}
	for _, c := range catalogs {
		if err := copyFile(c, filepath.Join(tree, "usr/share/hlab/catalog", filepath.Base(c))); err != nil {
			return err
		}
	}

	shlibs, err := shlibDeps(filepath.Join(tree, "usr/bin/hlab-tray"), staging)
	if err != nil {
		return err
	}
	depends, err := debDepends(shlibs)
	if err != nil {
		return err
	}
	var bytesTotal int64
	err = filepath.WalkDir(tree, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Dir(p) == filepath.Join(tree, "DEBIAN") {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		bytesTotal += info.Size()
		return nil
	})
	if err != nil {
		return err
	}
	control := debControl(version, (bytesTotal+1023)/1024, depends)
	if err := os.WriteFile(filepath.Join(tree, "DEBIAN", "control"), []byte(control), 0o644); err != nil {
		return err
	}

	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	deb := filepath.Join(out, "hlab_"+version+"-1_amd64.deb")
	cmd := exec.Command("dpkg-deb", "--root-owner-group", "--build", tree, deb)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("dpkg-deb: %w", err)
	}
	fmt.Println("built", deb)
	return nil
}

// shlibDeps runs dpkg-shlibdeps -O on the tray in a throw-away folder with
// the two-paragraph debian/control the tool insists on.
func shlibDeps(binary, staging string) (string, error) {
	dir := filepath.Join(staging, "shlibs")
	if err := os.MkdirAll(filepath.Join(dir, "debian"), 0o755); err != nil {
		return "", err
	}
	control := "Source: hlab\n\nPackage: hlab\nArchitecture: amd64\n"
	if err := os.WriteFile(filepath.Join(dir, "debian", "control"), []byte(control), 0o644); err != nil {
		return "", err
	}
	cmd := exec.Command("dpkg-shlibdeps", "-O", binary)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return "", errors.New("dpkg-shlibdeps: " + err.Error() + "\n" + stderr.String())
	}
	return stdout.String(), nil
}
