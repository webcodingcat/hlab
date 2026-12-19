package uninstall

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/webcodingcat/hlab/internal/sysint"
)

// linuxStopWait is how long RunLinux waits for the unit to stop.
const linuxStopWait = 3 * time.Minute

// stopOverrideFile is cloud.StopOverrideFile (cloud imports more than this
// package may).
const stopOverrideFile = "uninstall-stop"

// LinuxHost is the host network of the Linux cleanup.
type LinuxHost interface {
	Down(ctx context.Context) error
	TrustCA(ctx context.Context, pem []byte, on bool) error
}

// LinuxOptions names what RunLinux removes.
type LinuxOptions struct {
	Paths   sysint.Paths
	RunDir  string // folder of the management socket
	Tag     string
	Service sysint.ServiceControl
	Host    LinuxHost
	// NewHypervisor opens the hypervisor for the data folder of settings.toml.
	NewHypervisor func(dataFolder string) (Hypervisor, error)
}

// RunLinux stops the unit (with the "shutdown" override when it runs),
// removes the host network and the CA trust, deletes the VMs and the bridge
// of the profile and the run folder. Config, state, logs and data folder
// stay. Every step runs after an earlier one failed; the joined error names
// each failure. It returns the data folder of settings.toml.
func RunLinux(ctx context.Context, o LinuxOptions) (string, error) {
	var errs []error
	dataFolder := filepath.Join(o.Paths.State, "data")
	if s, err := loadDataFolder(o.Paths.Config); err == nil && s != "" {
		dataFolder = s
	}

	if err := stopUnit(ctx, o); err != nil {
		errs = append(errs, fmt.Errorf("stop service: %w", err))
	}
	if err := o.Host.Down(ctx); err != nil {
		errs = append(errs, fmt.Errorf("remove host network: %w", err))
	}
	caPath := filepath.Join(o.Paths.CA, "ca.pem")
	switch pemData, err := os.ReadFile(caPath); {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		errs = append(errs, fmt.Errorf("read %s: %w", caPath, err))
	default:
		if err := o.Host.TrustCA(ctx, pemData, false); err != nil {
			errs = append(errs, fmt.Errorf("remove CA trust: %w", err))
		}
	}

	hv, err := o.NewHypervisor(dataFolder)
	if err != nil {
		errs = append(errs, fmt.Errorf("open hypervisor: %w", err))
	} else {
		vms, err := hv.VMs(ctx, o.Tag+"-")
		if err != nil && !notFound(err) {
			errs = append(errs, fmt.Errorf("list VMs: %w", err))
		}
		for _, name := range vms {
			if !ProfileVM(o.Tag, name) {
				continue
			}
			if err := hv.DeleteVM(ctx, name); err != nil && !notFound(err) {
				errs = append(errs, fmt.Errorf("delete VM %s: %w", name, err))
			}
		}
		if err := hv.DeleteSwitch(ctx, o.Tag); err != nil && !notFound(err) {
			errs = append(errs, fmt.Errorf("delete bridge %s: %w", o.Tag, err))
		}
	}

	if o.RunDir != "" {
		if err := os.RemoveAll(o.RunDir); err != nil {
			errs = append(errs, fmt.Errorf("delete %s: %w", o.RunDir, err))
		}
	}
	return dataFolder, errors.Join(errs...)
}

// stopUnit stops a running unit with the "shutdown" override and waits
// until it has stopped.
func stopUnit(ctx context.Context, o LinuxOptions) error {
	st, err := o.Service.State(ctx)
	if err != nil {
		return err
	}
	if st == sysint.StateStopped {
		return nil
	}
	override := filepath.Join(o.Paths.State, stopOverrideFile)
	if err := os.WriteFile(override, []byte("shutdown"), 0o644); err != nil {
		return fmt.Errorf("write stop override %s: %w", override, err)
	}
	defer func() { _ = os.Remove(override) }()
	if err := o.Service.Stop(ctx); err != nil {
		return err
	}
	deadline := time.Now().Add(linuxStopWait)
	for {
		st, err := o.Service.State(ctx)
		if err != nil {
			return err
		}
		if st == sysint.StateStopped {
			return nil
		}
		if time.Now().After(deadline) {
			return errors.New("the service did not stop in time")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
}

// loadDataFolder reads data_folder of <config>/settings.toml.
func loadDataFolder(config string) (string, error) {
	p := filepath.Join(config, "settings.toml")
	if _, err := os.Stat(p); err != nil {
		return "", err
	}
	f, _ := readSettings(config)
	return f, nil
}

// DeleteCommand is the command that removes what the cleanup keeps: config,
// state, logs, the tray's per-user folders and a data folder outside the
// state folder.
func DeleteCommand(p sysint.Paths, dataFolder string) string {
	paths := []string{shQuote(p.Config), shQuote(p.State), shQuote(p.Logs), "~/.cache/hlab-tray", "~/.local/share/hlab-tray"}
	state := filepath.Clean(p.State)
	df := filepath.Clean(dataFolder)
	if dataFolder != "" && df != state && !strings.HasPrefix(df, state+string(filepath.Separator)) {
		paths = append(paths, shQuote(dataFolder))
	}
	return "sudo rm -rf " + strings.Join(paths, " ")
}

// shQuote quotes s for a POSIX shell when it holds anything but safe characters.
func shQuote(s string) string {
	safe := s != ""
	for _, r := range s {
		letter := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
		if !letter && !strings.ContainsRune("/._-+=:,@%", r) {
			safe = false
			break
		}
	}
	if safe {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// PurgeEntry is one line of the purge list: Op "rm-rf" deletes the path
// with everything below it, Op "rmdir" deletes the folder only when empty.
type PurgeEntry struct {
	Op   string
	Path string
}

// PurgeList is what `apt purge` deletes: config, state and logs folders;
// for a data folder outside the state folder its hlab folders (hlabDirs,
// as on Windows) as rm-rf and the folder itself as rmdir, never "/" or a
// relative path; ~/.cache/hlab-tray and ~/.local/share/hlab-tray below
// each of homes (absolute, deduplicated).
func PurgeList(p sysint.Paths, dataFolder string, homes []string) []PurgeEntry {
	var out []PurgeEntry
	seen := map[string]bool{}
	add := func(op, p string) {
		p = path.Clean(p)
		if p == "/" || !path.IsAbs(p) || seen[op+" "+p] {
			return
		}
		seen[op+" "+p] = true
		out = append(out, PurgeEntry{op, p})
	}
	for _, d := range []string{p.Config, p.State, p.Logs} {
		add("rm-rf", d)
	}
	if dataFolder != "" && path.IsAbs(dataFolder) && !insideSlash(p.State, dataFolder) {
		for _, d := range hlabDirs {
			add("rm-rf", path.Join(dataFolder, d))
		}
		add("rmdir", dataFolder)
	}
	for _, h := range homes {
		if h == "" || !path.IsAbs(h) {
			continue
		}
		add("rm-rf", path.Join(h, ".cache", "hlab-tray"))
		add("rm-rf", path.Join(h, ".local", "share", "hlab-tray"))
	}
	return out
}

// insideSlash reports whether path lies in dir or is dir, both slash paths.
func insideSlash(dir, p string) bool {
	d, p := path.Clean(dir), path.Clean(p)
	return p == d || strings.HasPrefix(p, strings.TrimRight(d, "/")+"/")
}

// WritePurgeList writes entries as "<op> <path>\n" lines to file (mode
// 0600, written to a temp file and renamed).
func WritePurgeList(file string, entries []PurgeEntry) error {
	var b strings.Builder
	for _, e := range entries {
		fmt.Fprintf(&b, "%s %s\n", e.Op, e.Path)
	}
	tmp := file + ".tmp"
	if err := os.WriteFile(tmp, []byte(b.String()), 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, file); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
