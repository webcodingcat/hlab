//go:build e2e && linux

package e2e

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	// hostMountRoot is the folder below which the dev sudoers rule lets
	// members of hlab-dev mount CIFS shares without a password.
	hostMountRoot = "/run/hlab-dev/mnt"
	// mountWrapper is the root-owned helper of scripts/dev-setup.sh; a
	// machine whose user has not run the newer script has the older
	// sudoers rule for /usr/bin/mount instead.
	mountWrapper = "/usr/local/libexec/hlab-dev-mount"

	// mountTimeout limits one sudo mount or umount call.
	mountTimeout = time.Minute
	// cifsMissing is the failure when the running kernel cannot load cifs.
	cifsMissing = "the cifs module of the running kernel is not installed; reboot after the kernel update"
)

// requireCIFS fails the test unless the running kernel can mount cifs:
// cifs is in /proc/filesystems or the running kernel's modules are
// installed.
func requireCIFS(t *testing.T) {
	t.Helper()
	fs, err := os.ReadFile("/proc/filesystems")
	if err != nil {
		t.Fatalf("read /proc/filesystems: %v", err)
	}
	for _, line := range strings.Split(string(fs), "\n") {
		if f := strings.Fields(line); len(f) > 0 && f[len(f)-1] == "cifs" {
			return
		}
	}
	release, err := os.ReadFile("/proc/sys/kernel/osrelease")
	if err != nil {
		t.Fatalf("read kernel release: %v", err)
	}
	if _, err := os.Stat(filepath.Join("/usr/lib/modules", strings.TrimSpace(string(release)))); err != nil {
		t.Fatal(cifsMissing)
	}
}

// sudoRun runs a command through `sudo -n`, so a missing sudoers rule
// fails at once instead of waiting for a password.
func sudoRun(args ...string) (result, error) {
	r, err := command(context.Background(), mountTimeout, nil, "", "sudo", append([]string{"-n"}, args...)...)
	if err == nil && r.ExitCode != 0 {
		err = fmt.Errorf("exit code %d", r.ExitCode)
	}
	if err != nil {
		return r, fmt.Errorf("sudo -n %s: %w", strings.Join(args, " "), err)
	}
	return r, nil
}

// cifsMounted reports whether dir is a cifs mount point.
func cifsMounted(t *testing.T, dir string) bool {
	t.Helper()
	b, err := os.ReadFile("/proc/mounts")
	if err != nil {
		t.Fatalf("read /proc/mounts: %v", err)
	}
	for _, line := range strings.Split(string(b), "\n") {
		if f := strings.Fields(line); len(f) > 2 && f[1] == dir && f[2] == "cifs" {
			return true
		}
	}
	return false
}

// unmount unmounts dir through the dev sudoers rule.
func unmount(dir string) (result, error) {
	if _, err := os.Stat(mountWrapper); err == nil {
		return sudoRun(mountWrapper, "umount", filepath.Base(dir))
	}
	return sudoRun("/usr/bin/umount", dir)
}

// cifsMount mounts //<account.Server>/<share> with account's credentials
// on a new folder below hostMountRoot and returns the folder. The
// credentials file is mode 0600 in the test's temporary folder; the
// folder, the mount and the credentials are removed when the test ends.
func cifsMount(t *testing.T, account *storageBox, share string) (string, bool) {
	t.Helper()
	creds := filepath.Join(t.TempDir(), "credentials")
	content := "username=" + account.Username + "\npassword=" + account.Password + "\n"
	if err := os.WriteFile(creds, []byte(content), 0o600); err != nil {
		t.Fatalf("write credentials file: %v", err)
	}
	t.Cleanup(func() { _ = os.Remove(creds) })

	dir := filepath.Join(hostMountRoot, "lhost10-"+account.Username)
	if err := os.Mkdir(dir, 0o755); err != nil && !errors.Is(err, os.ErrExist) {
		t.Fatalf("create %s: %v", dir, err)
	}
	t.Cleanup(func() { _ = os.Remove(dir) })
	t.Cleanup(func() {
		if cifsMounted(t, dir) {
			_, _ = unmount(dir)
		}
	})

	opts := fmt.Sprintf("credentials=%s,uid=%d,gid=%d", creds, os.Getuid(), os.Getgid())
	unc := "//" + account.Server + "/" + share
	ok := eventually(t, "mount "+unc+" on "+dir, func() (result, error) {
		if _, err := os.Stat(mountWrapper); err == nil {
			return sudoRun(mountWrapper, "mount", opts, unc, filepath.Base(dir))
		}
		return sudoRun("/usr/bin/mount", "-t", "cifs", "-o", opts, unc, dir)
	})
	if ok && !cifsMounted(t, dir) {
		t.Errorf("%s is not a cifs mount after mounting %s", dir, unc)
		return dir, false
	}
	return dir, ok
}

// mountRoundTrip writes a file through the mount at dir and reads it back
// over SFTP as owner under home, then puts a file over SFTP under home and
// reads it through the mount; both keep their SHA-256.
func mountRoundTrip(t *testing.T, owner login, dir, home string) {
	t.Helper()
	tmp := t.TempDir()
	local := randomFile(t, tmp, "smb.bin", 1<<20)
	data, err := os.ReadFile(local)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	through := filepath.Join(dir, "lhost10-smb.bin")
	if err := withDeadline(uncIOTimeout, "write to "+through, func() error {
		return os.WriteFile(through, data, 0o600)
	}); err != nil {
		t.Errorf("write %s: %v", through, err)
	} else if got := hostSum(t, owner, home+"lhost10-smb.bin"); got != hex.EncodeToString(sum[:]) {
		t.Errorf("%slhost10-smb.bin over SFTP has SHA-256 %s, written through %s %x", home, got, dir, sum)
	}

	remote := home + "lhost10-sftp.bin"
	src := randomFile(t, tmp, "sftp.bin", 1<<20)
	want, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if r, err := hostSFTP(owner, fmt.Sprintf("put %s %s\n", sftpPath(src), remote)); err != nil {
		t.Errorf("sftp put %s: %v\n%s", remote, err, r)
		return
	}
	var back []byte
	read := filepath.Join(dir, "lhost10-sftp.bin")
	if err := withDeadline(uncIOTimeout, "read from "+read, func() error {
		var err error
		back, err = os.ReadFile(read)
		return err
	}); err != nil {
		t.Errorf("read %s: %v", read, err)
		return
	}
	if got, want := sha256.Sum256(back), sha256.Sum256(want); got != want {
		t.Errorf("%slhost10-sftp.bin through %s has SHA-256 %x, written over SFTP %x", home, dir, got, want)
	}
}

// checkUnmount unmounts dir and checks it is no longer a mount point.
func checkUnmount(t *testing.T, dir string) {
	t.Helper()
	if r, err := unmount(dir); err != nil {
		t.Errorf("unmount %s: %v\n%s", dir, err, r)
		return
	}
	if cifsMounted(t, dir) {
		t.Errorf("%s is still mounted after umount", dir)
	}
}

// testLHOST10: the Linux host mounts share backup of a box with the box's
// credentials and a subaccount's share named after it with the
// subaccount's credentials through the dev sudoers rule below
// /run/hlab-dev/mnt; files written through the mounts read back over SFTP
// and files put over SFTP read back through the mounts; both unmount.
func testLHOST10(t *testing.T) {
	requireCIFS(t)
	e := sharedEnv(t)
	access := map[string]bool{"reachable_externally": true, "samba_enabled": true}
	box := newTestBox(t, e, "lhost10", "bx11", access)
	sub := e.createSubaccount(t, box, "lhost10-sub", access)
	owner := passwordLogin(box, 22)

	if dir, ok := cifsMount(t, box, "backup"); ok {
		mountRoundTrip(t, owner, dir, "")
		checkUnmount(t, dir)
	}
	if dir, ok := cifsMount(t, sub, sub.Username); ok {
		mountRoundTrip(t, owner, dir, "lhost10-sub/")
		checkUnmount(t, dir)
	}
}
