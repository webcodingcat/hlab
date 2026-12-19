//go:build e2e && linux

package debpkg

import (
	"fmt"
	"strings"
	"testing"
)

// TestDebPackage runs the rows of the package test in the order of the
// test map on each image; the image is the outer subtest. The images run
// in parallel when the host has the memory for both VMs.
func TestDebPackage(t *testing.T) {
	parallel, why := bothFit()
	t.Logf("images in parallel: %v (%s)", parallel, why)
	for _, img := range images {
		t.Run(img.Name, func(t *testing.T) {
			if parallel {
				t.Parallel()
			}
			rows := []struct {
				id string
				f  func(t *testing.T, v func(t *testing.T) *vm)
			}{
				{"DEB-01", testDEB01},
				{"DEB-06", testDEB06},
				{"DEB-03", testDEB03},
				{"DEB-04", testDEB04},
				{"DEB-05", testDEB05},
			}
			get := func(t *testing.T) *vm { return testVM(t, img) }
			for _, row := range rows {
				t.Run(row.id, logged(func(t *testing.T) { row.f(t, get) }))
			}
		})
	}
}

// testDEB01: `apt install -y ./hlab_0.0.1-1_amd64.deb` on the fresh image
// installs hlab with its dependencies, creates the group hlab without
// members, installs the menu entry of the tray with its icon and prints
// how to join the group.
func testDEB01(t *testing.T, get func(t *testing.T) *vm) {
	v := get(t)
	out := v.installed(t)

	r := v.Must(t, userSudo, cmdTimeout, `dpkg-query -W -f='${db:Status-Abbrev} ${Version}' hlab`)
	if got, want := strings.TrimSpace(r.Stdout), "ii  "+pkgOld+"-1"; got != want {
		t.Errorf("dpkg-query hlab = %q, want %q", got, want)
	}
	// No installed package, hlab included, lacks a dependency.
	if r, err := v.Run(userSudo, cmdTimeout, "sudo apt-get check"); err != nil || r.ExitCode != 0 {
		t.Errorf("dependencies are missing: %v\n%s", err, r)
	}

	r = v.Must(t, userSudo, cmdTimeout, "getent group hlab")
	fields := strings.Split(strings.TrimSpace(r.Stdout), ":")
	if len(fields) != 4 || fields[0] != "hlab" {
		t.Errorf("getent group hlab = %q, want one group entry", r.Stdout)
	} else if fields[3] != "" {
		t.Errorf("the group hlab has members %q, want none", fields[3])
	}

	const desktop = "/usr/share/applications/com.webcodingcat.hlab-tray.desktop"
	r = v.Must(t, userSudo, cmdTimeout, "sed -n 's/^Icon=//p' "+desktop)
	icon := strings.TrimSpace(r.Stdout)
	if icon == "" {
		t.Errorf("%s names no icon", desktop)
	} else {
		r = v.Must(t, userSudo, cmdTimeout, fmt.Sprintf(
			"find /usr/share/icons /usr/share/pixmaps -name %q 2>/dev/null; true", icon+".*"))
		if strings.TrimSpace(r.Stdout) == "" {
			t.Errorf("the icon %q of %s is not installed", icon, desktop)
		}
	}

	if !strings.Contains(out, "sudo usermod -aG hlab") {
		t.Errorf("apt install does not print the join command `sudo usermod -aG hlab` on stdout:\n%s", out)
	}
}

// testDEB06: with the cloud running, `hlab ca trust on` as a member puts
// the hlab CA into the system bundle and `openssl verify` accepts it;
// `hlab ca trust off` removes it from the bundle and its anchor file.
func testDEB06(t *testing.T, get func(t *testing.T) *vm) {
	v := get(t)
	v.cloudRunning(t)
	v.exportCA(t)
	if v.inBundle(t) {
		t.Fatalf("the hlab CA is in %s before trust is switched on", bundle)
	}
	const anchors = "ls /usr/local/share/ca-certificates/ | grep -i hlab; true"

	v.Must(t, userMember, cmdTimeout, "hlab ca trust on")
	if !v.inBundle(t) {
		t.Errorf("after hlab ca trust on the hlab CA is not in %s", bundle)
	}
	if r, err := v.Run(userMember, cmdTimeout, "openssl verify "+caFile); err != nil || r.ExitCode != 0 {
		t.Errorf("after hlab ca trust on openssl verify rejects the hlab CA: %v\n%s", err, r)
	}
	if r := v.Must(t, userSudo, cmdTimeout, anchors); strings.TrimSpace(r.Stdout) == "" {
		t.Errorf("after hlab ca trust on there is no anchor file of hlab in /usr/local/share/ca-certificates")
	}

	v.Must(t, userMember, cmdTimeout, "hlab ca trust off")
	if v.inBundle(t) {
		t.Errorf("after hlab ca trust off the hlab CA is still in %s", bundle)
	}
	if r, err := v.Run(userMember, cmdTimeout, "openssl verify "+caFile); err == nil && r.ExitCode == 0 {
		t.Errorf("after hlab ca trust off openssl verify still accepts the hlab CA:\n%s", r)
	}
	if r := v.Must(t, userSudo, cmdTimeout, anchors); strings.TrimSpace(r.Stdout) != "" {
		t.Errorf("after hlab ca trust off the anchor file remains:\n%s", r.Stdout)
	}
}

// testDEB03: the newer package installed over the older one while the
// cloud runs keeps settings.toml and a project, and after a stop and start
// the cloud runs the new version with them.
func testDEB03(t *testing.T, get func(t *testing.T) *vm) {
	v := get(t)
	v.cloudRunning(t)
	if got := v.CloudVersion(t); got != pkgOld {
		t.Fatalf("the running cloud has version %q before the upgrade, want %q", got, pkgOld)
	}

	const settings = "/etc/hlab/settings.toml"
	v.Must(t, userSudo, cmdTimeout,
		`printf '[cloud]\nstop_behaviour = "shutdown"\n\n[logging]\nlevel = "debug"\n' | sudo tee `+settings+` >/dev/null`)
	// hlabd or the tray may rewrite the file with all settings, so the kept
	// values are checked, not the text.
	kept := []string{`stop_behaviour = "shutdown"`, `level = "debug"`}
	v.Must(t, userMember, cmdTimeout, `hlab project create "Debpkg Upgrade"`)

	if _, err := v.aptInstall(pkgNew); err != nil {
		t.Fatal(err)
	}
	r := v.Must(t, userSudo, cmdTimeout, `dpkg-query -W -f='${Version}' hlab`)
	if got, want := strings.TrimSpace(r.Stdout), pkgNew+"-1"; got != want {
		t.Fatalf("hlab has version %q after the upgrade, want %q", got, want)
	}
	checkKept := func(when string) {
		t.Helper()
		got := v.Must(t, userSudo, cmdTimeout, "sudo cat "+settings).Stdout
		for _, k := range kept {
			if !strings.Contains(got, k) {
				t.Errorf("%s: settings.toml lacks %s:\n%s", when, k, got)
			}
		}
		r := v.Must(t, userMember, cmdTimeout, "hlab project list")
		if !strings.Contains(r.Stdout, "debpkg-upgrade") {
			t.Errorf("%s: hlab project list lacks debpkg-upgrade:\n%s", when, r)
		}
	}
	checkKept("after the upgrade")

	v.Must(t, userMember, stopTimeout, "hlab cloud stop")
	if err := v.WaitCloudState("stopped", stopTimeout); err != nil {
		t.Fatal(err)
	}
	deadline := v.StartDeadline()
	v.Must(t, userMember, deadline, "hlab cloud start")
	if err := v.WaitCloudState("running", deadline); err != nil {
		t.Fatal(err)
	}
	if got := v.CloudVersion(t); got != pkgNew {
		t.Errorf("the cloud runs version %q after the restart, want %q", got, pkgNew)
	}
	checkKept("after the restart")
}

// testDEB04: `apt remove -y hlab` with the cloud running and the CA
// trusted removes what the cloud added to the host, the service and the
// CA, and keeps the user data.
func testDEB04(t *testing.T, get func(t *testing.T) *vm) {
	v := get(t)
	v.removed(t)

	absent := []struct {
		what string
		cmd  string
	}{
		{"QEMU process", "pgrep -a qemu-system; true"},
		{"hlab link", `ip -o link show | awk -F': ' '{print $2}' | grep '^hlab'; true`},
		{"protocol-98 route", "ip route show table all proto 98; ip -6 route show table all proto 98"},
		{"resolver link entry", "resolvectl status --no-pager | grep -i -e hlab -e hetzner.internal; true"},
		{"nftables table", "sudo nft list tables | grep -w hlab; true"},
		{"unit", "systemctl list-unit-files --no-legend 'hlabd*'; systemctl list-units --all --no-legend 'hlabd*'"},
		{"CA anchor or link", "ls /usr/local/share/ca-certificates/ /etc/ssl/certs/ | grep -i hlab; true"},
		{"/run/hlab", "ls -d /run/hlab 2>/dev/null; true"},
	}
	for _, a := range absent {
		r := v.Must(t, userSudo, cmdTimeout, a.cmd)
		if s := strings.TrimSpace(r.Stdout); s != "" {
			t.Errorf("after apt remove a %s remains:\n%s", a.what, s)
		}
	}
	if v.inBundle(t) {
		t.Errorf("after apt remove the hlab CA is still in %s", bundle)
	}

	for _, f := range []string{"/etc/hlab/settings.toml", "/var/lib/hlab/state.db"} {
		if r, err := v.Run(userSudo, cmdTimeout, "sudo test -f "+f); err != nil || r.ExitCode != 0 {
			t.Errorf("apt remove did not keep %s: %v\n%s", f, err, r)
		}
	}
}

// testDEB05: after `apt purge -y hlab` no path named *hlab* remains
// outside /proc and /sys, apart from the test's own package files, and the
// group hlab still exists.
func testDEB05(t *testing.T, get func(t *testing.T) *vm) {
	v := get(t)
	v.removed(t)
	v.Must(t, userSudo, removeTimeout, "sudo DEBIAN_FRONTEND=noninteractive apt purge -y hlab")

	r := v.Must(t, userSudo, removeTimeout,
		`sudo find / \( -path /proc -o -path /sys \) -prune -o -iname '*hlab*' -print`)
	testFiles := map[string]bool{v.pkg(pkgOld): true, v.pkg(pkgNew): true}
	var left []string
	for _, p := range strings.Split(strings.TrimSpace(r.Stdout), "\n") {
		if p != "" && !testFiles[p] {
			left = append(left, p)
		}
	}
	if len(left) > 0 {
		t.Errorf("after apt purge these paths remain:\n%s", strings.Join(left, "\n"))
	}

	if r, err := v.Run(userSudo, cmdTimeout, "getent group hlab"); err != nil || r.ExitCode != 0 {
		t.Errorf("the group hlab is gone: %v\n%s", err, r)
	}
}
