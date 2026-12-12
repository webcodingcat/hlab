//go:build linux

package agent

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// scsiDevices lists the SCSI devices as H:C:T:L entries.
const scsiDevices = "/sys/bus/scsi/devices"

// diskWait bounds the wait for a hot-added disk to appear.
const diskWait = 30 * time.Second

// findDisk returns /dev/sdX of the disk (SCSI type 0) at lun. The SCSI host
// number varies between boots (E7), so only the LUN is compared; the
// appliance has disks on one controller only. A freshly hot-added disk may
// take a moment to appear, so findDisk waits for it with a deadline.
func findDisk(ctx context.Context, lun int) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, diskWait)
	defer cancel()
	for {
		dev, err := lookupDisk(lun)
		if err == nil {
			return dev, nil
		}
		select {
		case <-ctx.Done():
			return "", fmt.Errorf("disk at LUN %d: %w", lun, err)
		case <-time.After(500 * time.Millisecond):
		}
	}
}

func lookupDisk(lun int) (string, error) {
	entries, err := os.ReadDir(scsiDevices)
	if err != nil {
		return "", err
	}
	var found []string
	for _, e := range entries {
		parts := strings.Split(e.Name(), ":")
		if len(parts) != 4 {
			continue
		}
		if l, err := strconv.Atoi(parts[3]); err != nil || l != lun {
			continue
		}
		dir := filepath.Join(scsiDevices, e.Name())
		typ, err := os.ReadFile(filepath.Join(dir, "type"))
		if err != nil || strings.TrimSpace(string(typ)) != "0" {
			continue
		}
		blocks, err := os.ReadDir(filepath.Join(dir, "block"))
		if err != nil || len(blocks) == 0 {
			continue
		}
		found = append(found, "/dev/"+blocks[0].Name())
	}
	switch len(found) {
	case 0:
		return "", errors.New("not found")
	case 1:
		return found[0], nil
	default:
		return "", fmt.Errorf("several disks: %s", strings.Join(found, ", "))
	}
}

// run executes a command and returns its output; on failure the error
// carries the command's output.
func run(ctx context.Context, name string, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, bytes.TrimSpace(out))
	}
	return string(out), nil
}

// mkfs formats the whole disk at lun with fsType (ext4 or xfs).
func mkfs(ctx context.Context, lun int, fsType string) error {
	dev, err := findDisk(ctx, lun)
	if err != nil {
		return err
	}
	switch fsType {
	case "ext4":
		_, err = run(ctx, "mkfs.ext4", "-F", dev)
	case "xfs":
		if _, lerr := exec.LookPath("mkfs.xfs"); lerr != nil {
			return errors.New("mkfs.xfs is not installed on the appliance (package xfsprogs missing)")
		}
		_, err = run(ctx, "mkfs.xfs", "-f", dev)
	default:
		err = fmt.Errorf("unsupported filesystem %q", fsType)
	}
	return err
}

// partition is one partition of a disk as blkid reports it.
type partition struct {
	dev      string
	typ      string // filesystem type, "ext4", "vfat", "" if none
	uuid     string // filesystem UUID (vfat: volume ID "ABCD-1234")
	label    string // filesystem label, "" if none
	partUUID string
}

// partitions lists the partitions of disk dev (/dev/sdX) with their
// identifiers.
func partitions(ctx context.Context, dev string) ([]partition, error) {
	name := filepath.Base(dev)
	entries, err := os.ReadDir(filepath.Join("/sys/block", name))
	if err != nil {
		return nil, err
	}
	var parts []partition
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), name) {
			continue
		}
		p := partition{dev: "/dev/" + e.Name()}
		// No cache: the identifiers change during the job.
		out, err := exec.CommandContext(ctx, "blkid", "-c", "/dev/null", "-o", "export", p.dev).Output()
		if err != nil {
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 2 { // 2: nothing found
				return nil, fmt.Errorf("blkid %s: %w", p.dev, err)
			}
		}
		sc := bufio.NewScanner(bytes.NewReader(out))
		for sc.Scan() {
			k, v, _ := strings.Cut(sc.Text(), "=")
			switch k {
			case "TYPE":
				p.typ = v
			case "UUID":
				p.uuid = v
			case "LABEL":
				p.label = v
			case "PARTUUID":
				p.partUUID = v
			}
		}
		parts = append(parts, p)
	}
	if len(parts) == 0 {
		return nil, fmt.Errorf("%s has no partitions", dev)
	}
	return parts, nil
}

// newUUID returns a random (version 4) UUID in lower case.
func newUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

// New labels of the rescue disk's filesystems, set only where the image has
// a label (ext4 takes up to 16 characters, vfat up to 11).
const (
	rescueRootLabel = "hlab-rescue"
	rescueESPLabel  = "HLABRESCUE"
)

// addLabel records the references to a changed label for RewriteIDs: the
// LABEL= form of fstab and the --label form of grub's search. The bare
// label is not replaced, as short words would match unrelated text.
func addLabel(ids map[string]string, old, label string) {
	ids["LABEL="+old] = "LABEL=" + label
	ids["--label "+old] = "--label " + label
}

// newVolumeID returns a random vfat volume ID as fatlabel takes it
// ("ABCD1234") and as blkid shows it ("ABCD-1234").
func newVolumeID() (arg, shown string, err error) {
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", "", err
	}
	arg = fmt.Sprintf("%X", b[:])
	return arg, arg[:4] + "-" + arg[4:], nil
}

// rescuePrepare gives the copy of the Debian image at lun new partition
// GUIDs, a new root filesystem UUID, a new ESP volume ID and new labels
// where labels exist, and rewrites fstab and every grub.cfg to them, so
// no identifier of the rescue disk matches the server's disk. Its
// initramfs gets scsiOrderScript, so the server disk is sda in rescue, and
// its legacy BIOS boot code is installed again.
func rescuePrepare(ctx context.Context, lun int) error {
	dev, err := findDisk(ctx, lun)
	if err != nil {
		return err
	}
	before, root, esp, err := imagePartitions(ctx, dev)
	if err != nil {
		return err
	}

	if _, err := run(ctx, "sgdisk", "-G", dev); err != nil {
		return err
	}
	if _, err := run(ctx, "blockdev", "--rereadpt", dev); err != nil {
		return err
	}
	after, err := partitions(ctx, dev)
	if err != nil {
		return err
	}
	ids := map[string]string{}
	for _, a := range after {
		for _, b := range before {
			if a.dev == b.dev && b.partUUID != "" && a.partUUID != "" && a.partUUID != b.partUUID {
				ids[b.partUUID] = a.partUUID
			}
		}
	}
	if _, ok := ids[root.partUUID]; !ok {
		return fmt.Errorf("%s: root PARTUUID unchanged after sgdisk -G", root.dev)
	}

	// A metadata_csum filesystem must be clean before tune2fs changes its
	// UUID. Exit code 1 means errors were corrected.
	if out, err := exec.CommandContext(ctx, "e2fsck", "-f", "-p", root.dev).CombinedOutput(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() > 1 {
			return fmt.Errorf("e2fsck %s: %w: %s", root.dev, err, bytes.TrimSpace(out))
		}
	}
	fsUUID, err := newUUID()
	if err != nil {
		return err
	}
	if _, err := run(ctx, "tune2fs", "-U", fsUUID, root.dev); err != nil {
		return err
	}
	ids[root.uuid] = fsUUID
	if root.label != "" && root.label != rescueRootLabel {
		if _, err := run(ctx, "tune2fs", "-L", rescueRootLabel, root.dev); err != nil {
			return err
		}
		addLabel(ids, root.label, rescueRootLabel)
	}

	volArg, volID, err := newVolumeID()
	if err != nil {
		return err
	}
	if _, err := run(ctx, "fatlabel", "-i", esp.dev, volArg); err != nil {
		return err
	}
	if esp.uuid != "" {
		ids[esp.uuid] = volID
	}
	if esp.label != "" && esp.label != rescueESPLabel {
		if _, err := run(ctx, "fatlabel", esp.dev, rescueESPLabel); err != nil {
			return err
		}
		addLabel(ids, esp.label, rescueESPLabel)
	}

	return withMounts(ctx, root.dev, esp.dev, func(rootDir, espDir string) error {
		files := []string{filepath.Join(rootDir, "etc", "fstab")}
		for _, dir := range []string{filepath.Join(rootDir, "boot", "grub"), espDir} {
			found, err := grubConfigs(dir)
			if err != nil {
				return err
			}
			files = append(files, found...)
		}
		for _, f := range files {
			if err := rewriteFile(f, ids); err != nil {
				return err
			}
		}
		return installSCSIOrder(ctx, rootDir, dev)
	})
}

// scsiOrderScript is the initramfs-tools local-top script of the rescue
// system. The sd driver probes disks in parallel, so the rescue disk (LUN
// 63 on Hyper-V, target 1 LUN 0 on QEMU, E63) can take sda before the
// server disk at LUN 0. Before the root
// filesystem is mounted, the script rebinds the disks to sd one at a time
// with LUN 0 first; a bind probes synchronously and takes the lowest free
// name, so the server disk becomes sda.
const scsiOrderScript = `#!/bin/sh
# hlab rescue: the server disk at SCSI LUN 0 becomes /dev/sda.
PREREQ=""
prereqs() { echo "$PREREQ"; }
case "$1" in
prereqs) prereqs; exit 0 ;;
esac

sd=/sys/bus/scsi/drivers/sd

# disk_at prints the SCSI address of a disk bound to sd that matches the
# address pattern $1 and is not $2.
disk_at() {
	for d in "$sd"/$1; do
		if [ -d "$d/block" ] && [ "${d##*/}" != "$2" ]; then
			echo "${d##*/}"
			return
		fi
	done
}

i=0
while :; do
	rescue=$(disk_at '*:*:*:63')
	[ -n "$rescue" ] || rescue=$(disk_at '*:*:1:0')
	zero=$(disk_at '*:*:*:0' "$rescue")
	[ -n "$zero" ] && [ -n "$rescue" ] && break
	i=$((i + 1))
	[ "$i" -ge 30 ] && exit 0
	sleep 1
done
[ -e "$sd/$zero/block/sda" ] && exit 0

echo "hlab: rebinding the SCSI disks so that LUN 0 is sda" > /dev/kmsg
disks=""
for d in "$sd"/*:*:*:*; do
	disks="$disks ${d##*/}"
done
for a in $disks; do
	echo "$a" > "$sd/unbind"
done
echo "$zero" > "$sd/bind"
for a in $disks; do
	[ "$a" = "$zero" ] || echo "$a" > "$sd/bind"
done
udevadm settle || true
exit 0
`

// scsiOrderPath is where scsiOrderScript goes in the image.
const scsiOrderPath = "etc/initramfs-tools/scripts/local-top/hlab-scsi-order"

// installSCSIOrder adds scsiOrderScript to the image mounted at rootDir and
// rebuilds the image's initramfs with the image's own tools in a chroot.
// The legacy BIOS boot code of the image on disk dev finds /boot/grub by
// the old root filesystem UUID, so where the image has it, it is installed
// again for the new UUID: servers with legacy BIOS boot the rescue disk
// through it (E68).
func installSCSIOrder(ctx context.Context, rootDir, dev string) (err error) {
	if err := os.WriteFile(filepath.Join(rootDir, scsiOrderPath), []byte(scsiOrderScript), 0o755); err != nil {
		return err
	}
	for _, d := range []string{"dev", "proc", "sys"} {
		target := filepath.Join(rootDir, d)
		if _, err := run(ctx, "mount", "--bind", "/"+d, target); err != nil {
			return err
		}
		defer func() {
			if _, uerr := run(context.Background(), "umount", target); uerr != nil && err == nil {
				err = uerr
			}
		}()
	}
	if _, err := run(ctx, "chroot", rootDir, "update-initramfs", "-u", "-k", "all"); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(rootDir, "usr", "lib", "grub", "i386-pc")); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	_, err = run(ctx, "chroot", rootDir, "grub-install", "--target=i386-pc", dev)
	return err
}

// imagePartitions returns the partitions of the image disk dev with its
// ext4 root and vfat ESP. The kernel reads the partition table of a
// hot-added disk after the disk itself appears, so imagePartitions waits
// for both partitions with a deadline and asks the kernel to reread the
// table while they are missing.
func imagePartitions(ctx context.Context, dev string) (parts []partition, root, esp *partition, err error) {
	ctx, cancel := context.WithTimeout(ctx, diskWait)
	defer cancel()
	for {
		parts, err = partitions(ctx, dev)
		if err == nil {
			root, esp = nil, nil
			for i := range parts {
				switch parts[i].typ {
				case "ext4":
					root = &parts[i]
				case "vfat":
					esp = &parts[i]
				}
			}
			if root != nil && esp != nil {
				return parts, root, esp, nil
			}
			err = fmt.Errorf("%s: no ext4 root or no vfat ESP partition", dev)
		}
		// Fails while the kernel still scans the disk; the next round retries.
		_, _ = run(ctx, "blockdev", "--rereadpt", dev)
		select {
		case <-ctx.Done():
			return nil, nil, nil, err
		case <-time.After(500 * time.Millisecond):
		}
	}
}

// withMounts mounts root and ESP on temporary folders, calls fn and
// unmounts both again.
func withMounts(ctx context.Context, rootDev, espDev string, fn func(rootDir, espDir string) error) (err error) {
	base, err := os.MkdirTemp("", "rescue-prepare-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(base) }()
	rootDir, espDir := filepath.Join(base, "root"), filepath.Join(base, "esp")
	for _, d := range []string{rootDir, espDir} {
		if err := os.Mkdir(d, 0o700); err != nil {
			return err
		}
	}
	for _, m := range [][2]string{{rootDev, rootDir}, {espDev, espDir}} {
		if _, err := run(ctx, "mount", m[0], m[1]); err != nil {
			return err
		}
		dir := m[1]
		defer func() {
			// Unmount even when ctx has ended, so the disk can be detached.
			if _, uerr := run(context.Background(), "umount", dir); uerr != nil && err == nil {
				err = uerr
			}
		}()
	}
	return fn(rootDir, espDir)
}

// grubConfigs returns every file named grub.cfg below dir.
func grubConfigs(dir string) ([]string, error) {
	var found []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if !d.IsDir() && strings.EqualFold(d.Name(), "grub.cfg") {
			found = append(found, path)
		}
		return nil
	})
	return found, err
}

// rewriteFile applies RewriteIDs to the file at path, keeping its mode.
func rewriteFile(path string, ids map[string]string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	out := RewriteIDs(string(data), ids)
	if out == string(data) {
		return nil
	}
	return os.WriteFile(path, []byte(out), info.Mode().Perm())
}

// FindDisk returns /dev/sdX of the disk at SCSI lun, waiting a moment for
// it to appear.
func FindDisk(ctx context.Context, lun int) (string, error) {
	return findDisk(ctx, lun)
}
