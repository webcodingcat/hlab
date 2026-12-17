//go:build e2e && linux

package archpkg

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// deleteHeading is the line hlabd uninstall-cleanup prints before the
// command that deletes what the removal kept.
const deleteHeading = "To delete the kept settings, state and logs of HLab, run:"

// TestPackage runs the rows of the package test in the order of the test
// map; each row brings up what it needs through the harness's once-steps.
func TestPackage(t *testing.T) {
	t.Run("LPKG-01", logged(testLPKG01))
	t.Run("LLIFE-01", logged(testLLIFE01))
	t.Run("LPKG-02", logged(testLPKG02))
	t.Run("LPKG-03", logged(testLPKG03))
	t.Run("LPKG-04", logged(testLPKG04))
}

// testLPKG01: `pacman -U` on the fresh VM installs the package with its
// dependencies, creates the group hlab without members, installs the menu
// entry of the tray with its icon and prints how to join the group.
func testLPKG01(t *testing.T) {
	v := testVM(t)
	out := v.installed(t)

	v.must(t, userSudo, cmdTimeout, "pacman -Q hlab")
	// Every dependency of every installed package, hlab's included, is
	// present.
	if r, err := v.run(userSudo, cmdTimeout, "pacman -Dk"); err != nil || r.ExitCode != 0 {
		t.Errorf("dependencies of the package are missing: %v\n%s", err, r)
	}

	r := v.must(t, userSudo, cmdTimeout, "getent group hlab")
	fields := strings.Split(strings.TrimSpace(r.Stdout), ":")
	if len(fields) != 4 || fields[0] != "hlab" {
		t.Errorf("getent group hlab = %q, want one group entry", r.Stdout)
	} else if fields[3] != "" {
		t.Errorf("the group hlab has members %q, want none", fields[3])
	}

	const desktop = "/usr/share/applications/com.webcodingcat.hlab-tray.desktop"
	r = v.must(t, userSudo, cmdTimeout, "sed -n 's/^Icon=//p' "+desktop)
	icon := strings.TrimSpace(r.Stdout)
	if icon == "" {
		t.Errorf("%s names no icon", desktop)
	} else {
		r = v.must(t, userSudo, cmdTimeout, fmt.Sprintf(
			"find /usr/share/icons /usr/share/pixmaps -name %q 2>/dev/null; true", icon+".*"))
		if strings.TrimSpace(r.Stdout) == "" {
			t.Errorf("the icon %q of %s is not installed", icon, desktop)
		}
	}

	if !strings.Contains(out, "sudo usermod -aG hlab") {
		t.Errorf("pacman -U does not print the join command `sudo usermod -aG hlab`:\n%s", out)
	}
}

// testLLIFE01: a member of hlab uses the cloud with hlab without a
// password; the SSH session has no terminal and no input, so a password
// prompt (sudo or polkit) would fail the command.
func testLLIFE01(t *testing.T) {
	v := testVM(t)
	v.memberAdded(t)

	deadline := v.startDeadline()
	v.must(t, userMember, deadline, "hlab cloud start")
	if err := v.waitCloudState("running", deadline); err != nil {
		t.Fatal(err)
	}
	r := v.must(t, userMember, cmdTimeout, "hlab cloud status")
	if !strings.Contains(r.Stdout, "state: running") {
		t.Errorf("hlab cloud status as a member:\n%s", r)
	}
	r = v.must(t, userMember, cmdTimeout, `hlab project create "Archpkg Member"`)
	if !strings.Contains(r.Stdout, "archpkg-member") {
		t.Errorf("hlab project create as a member:\n%s", r)
	}
	r = v.must(t, userMember, cmdTimeout, "hlab project list")
	if !strings.Contains(r.Stdout, "archpkg-member") {
		t.Errorf("hlab project list as a member lacks archpkg-member:\n%s", r)
	}
	v.must(t, userMember, stopTimeout, "hlab cloud stop")
	if err := v.waitCloudState("stopped", stopTimeout); err != nil {
		t.Fatal(err)
	}

	t.Run("sudo", logged(testLLIFE01Sudo))
}

// testLLIFE01Sudo: a sudo user outside the group starts and stops the
// cloud with `sudo hlab`.
func testLLIFE01Sudo(t *testing.T) {
	v := testVM(t)
	v.installed(t)

	r := v.must(t, userSudo, cmdTimeout, "id -nG")
	for _, g := range strings.Fields(r.Stdout) {
		if g == "hlab" {
			t.Fatalf("%s is in the group hlab; the row needs a user outside it", userSudo)
		}
	}

	deadline := v.startDeadline()
	v.must(t, userSudo, deadline, "sudo hlab cloud start")
	if err := v.waitCloudState("running", deadline); err != nil {
		t.Fatal(err)
	}
	v.must(t, userSudo, stopTimeout, "sudo hlab cloud stop")
	if err := v.waitCloudState("stopped", stopTimeout); err != nil {
		t.Fatal(err)
	}
}

// testLPKG02: the newer package installed over the older one while the
// cloud runs keeps settings.toml and the projects, and after a stop and
// start the cloud runs the new version with them.
func testLPKG02(t *testing.T) {
	v := testVM(t)
	v.cloudRunning(t)
	if got := cloudVersion(t, v); got != pkgOld {
		t.Fatalf("the running cloud has version %q before the upgrade, want %q", got, pkgOld)
	}

	const settings = "/etc/hlab/settings.toml"
	v.must(t, userSudo, cmdTimeout,
		`printf '[cloud]\nstop_behaviour = "shutdown"\n\n[logging]\nlevel = "debug"\n' | sudo tee `+settings+` >/dev/null`)
	// hlabd or the tray may rewrite the file with all settings, so the kept
	// values are checked, not the text.
	kept := []string{`stop_behaviour = "shutdown"`, `level = "debug"`}
	v.must(t, userMember, cmdTimeout, `hlab project create "Archpkg Upgrade"`)

	v.must(t, userSudo, installTimeout, "sudo pacman -U --noconfirm "+v.pkg(pkgNew))
	r := v.must(t, userSudo, cmdTimeout, "pacman -Q hlab")
	if !strings.Contains(r.Stdout, pkgNew) {
		t.Fatalf("pacman -Q hlab after the upgrade: %s", r)
	}
	checkKept := func(when string) {
		t.Helper()
		got := v.must(t, userSudo, cmdTimeout, "sudo cat "+settings).Stdout
		for _, k := range kept {
			if !strings.Contains(got, k) {
				t.Errorf("%s: settings.toml lacks %s:\n%s", when, k, got)
			}
		}
		r := v.must(t, userMember, cmdTimeout, "hlab project list")
		if !strings.Contains(r.Stdout, "archpkg-upgrade") {
			t.Errorf("%s: hlab project list lacks archpkg-upgrade:\n%s", when, r)
		}
	}
	checkKept("after the upgrade")

	v.must(t, userMember, stopTimeout, "hlab cloud stop")
	if err := v.waitCloudState("stopped", stopTimeout); err != nil {
		t.Fatal(err)
	}
	deadline := v.startDeadline()
	v.must(t, userMember, deadline, "hlab cloud start")
	if err := v.waitCloudState("running", deadline); err != nil {
		t.Fatal(err)
	}
	if got := cloudVersion(t, v); got != pkgNew {
		t.Errorf("the cloud runs version %q after the restart, want %q", got, pkgNew)
	}
	checkKept("after the restart")
}

// testLPKG03: `pacman -R` with the cloud running and the CA trusted removes
// what the cloud added to the host and the service, keeps the user data and
// prints the delete command.
func testLPKG03(t *testing.T) {
	v := testVM(t)
	out := v.removed(t)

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
		{"trust anchor", "ls /etc/ca-certificates/trust-source/anchors/ | grep -i hlab; trust list | grep -i 'HLab CA'; true"},
		{"/run/hlab", "ls -d /run/hlab 2>/dev/null; true"},
	}
	for _, a := range absent {
		r := v.must(t, userSudo, cmdTimeout, a.cmd)
		if s := strings.TrimSpace(r.Stdout); s != "" {
			t.Errorf("after pacman -R a %s remains:\n%s", a.what, s)
		}
	}

	for _, f := range []string{"/etc/hlab/settings.toml", "/var/lib/hlab/state.db"} {
		if r, err := v.run(userSudo, cmdTimeout, "sudo test -f "+f); err != nil || r.ExitCode != 0 {
			t.Errorf("pacman -R did not keep %s: %v\n%s", f, err, r)
		}
	}

	if deleteCommand(out) == "" {
		t.Errorf("pacman -R does not print %q and the command after it:\n%s", deleteHeading, out)
	}
}

// testLPKG04: after `pacman -R` and the printed command no path named
// *hlab* remains outside /proc and /sys, apart from the test's own package
// files, and the group hlab still exists.
func testLPKG04(t *testing.T) {
	v := testVM(t)
	out := v.removed(t)
	cmd := deleteCommand(out)
	if cmd == "" {
		t.Fatalf("pacman -R printed no delete command:\n%s", out)
	}
	// The tray folders stand in for those of userMember, who has no sudo;
	// userSudo runs the command with userMember's home, as a member with
	// sudo rights would run it in their own session.
	v.must(t, userSudo, removeTimeout, "HOME=/home/"+userMember+" bash -c "+shellQuote(cmd))

	r := v.must(t, userSudo, removeTimeout,
		`sudo find / \( -path /proc -o -path /sys \) -prune -o -iname '*hlab*' -print`)
	testFiles := map[string]bool{v.pkg(pkgOld): true, v.pkg(pkgNew): true}
	var left []string
	for _, p := range strings.Split(strings.TrimSpace(r.Stdout), "\n") {
		if p != "" && !testFiles[p] {
			left = append(left, p)
		}
	}
	if len(left) > 0 {
		t.Errorf("after the printed command these paths remain:\n%s", strings.Join(left, "\n"))
	}

	if r, err := v.run(userSudo, cmdTimeout, "getent group hlab"); err != nil || r.ExitCode != 0 {
		t.Errorf("the group hlab is gone: %v\n%s", err, r)
	}
}

// cloudVersion is the version `hlab cloud status --output json` reports.
func cloudVersion(t *testing.T, v *vm) string {
	t.Helper()
	r := v.must(t, userMember, cmdTimeout, "hlab cloud status --output json")
	var st struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(r.Stdout)), &st); err != nil {
		t.Fatalf("hlab cloud status --output json: %v\n%s", err, r)
	}
	return st.Version
}

// deleteCommand is the command printed after deleteHeading in the output
// of `pacman -R`, or "" when there is none.
func deleteCommand(out string) string {
	lines := strings.Split(out, "\n")
	for i, l := range lines {
		if !strings.Contains(l, deleteHeading) {
			continue
		}
		for _, next := range lines[i+1:] {
			if j := strings.Index(next, "sudo rm -rf"); j >= 0 {
				return strings.TrimSpace(next[j:])
			}
			if strings.TrimSpace(next) != "" {
				return ""
			}
		}
	}
	return ""
}

// shellQuote quotes s as one word for a POSIX shell.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
