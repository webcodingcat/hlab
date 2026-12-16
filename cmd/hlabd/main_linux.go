//go:build linux

// Command hlabd is the hlab service. It runs the cloud under systemd
// (Type=notify) and logs JSON lines to hlabd.log in the profile's log folder.
package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/webcodingcat/hlab/internal/cloud"
	"github.com/webcodingcat/hlab/internal/hostnet"
	hnlinux "github.com/webcodingcat/hlab/internal/hostnet/linux"
	"github.com/webcodingcat/hlab/internal/logfile"
	"github.com/webcodingcat/hlab/internal/platform"
	"github.com/webcodingcat/hlab/internal/platform/qemu"
	"github.com/webcodingcat/hlab/internal/profile"
	"github.com/webcodingcat/hlab/internal/sysint"
	"github.com/webcodingcat/hlab/internal/sysint/linux"
	"github.com/webcodingcat/hlab/internal/transit"
	"github.com/webcodingcat/hlab/internal/uninstall"
)

func main() {
	switch {
	case len(os.Args) == 1:
		os.Exit(service())
	case len(os.Args) == 2 && os.Args[1] == "uninstall-cleanup":
		os.Exit(uninstallCleanup())
	}
	fmt.Fprintln(os.Stderr, "usage: hlabd [uninstall-cleanup]")
	os.Exit(2)
}

// uninstallCleanup is called by the package before it removes its files.
func uninstallCleanup() int {
	paths, err := linux.Paths()
	if err != nil {
		fmt.Fprintln(os.Stderr, "hlabd:", err)
		return 1
	}
	p := profile.Current()
	ctx := context.Background()
	dataFolder, err := uninstall.RunLinux(ctx, uninstall.LinuxOptions{
		Paths:   paths,
		RunDir:  filepath.Dir(p.Socket),
		Tag:     p.Tag,
		Service: linux.NewServiceControl(p.ServiceName),
		Host:    hnlinux.New(hnlinux.Options{Tag: p.Tag, StateDir: paths.State}),
		NewHypervisor: func(dataFolder string) (uninstall.Hypervisor, error) {
			return qemu.New(qemu.Options{DataDir: dataFolder, Tag: p.Tag})
		},
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "hlabd: uninstall-cleanup could not remove:\n- %s\n", strings.ReplaceAll(err.Error(), "\n", "\n- "))
	}
	fmt.Println("hlab keeps its settings, state, logs and data. To delete them:")
	fmt.Println(uninstall.DeleteCommand(paths, dataFolder))
	if err != nil {
		return 1
	}
	return 0
}

// service runs the cloud under systemd.
func service() int {
	paths, err := linux.Paths()
	if err != nil {
		fmt.Fprintln(os.Stderr, "hlabd:", err)
		return 1
	}
	// The tray reads the log and the updated catalog and writes the settings
	// and own catalog files as a member of the profile's group; this also
	// fixes files an older hlabd or another program left with other modes.
	shareErrs := []error{
		linux.ShareFolder(paths.Logs, 0o750, 0o640),
		linux.ShareFolder(paths.Config, 0o775, 0o664),
		linux.ShareFolder(filepath.Join(paths.Config, "catalog"), 0o775, 0o664),
	}
	var out io.Writer = os.Stderr
	if w, err := logfile.NewWriter(paths.Logs, "hlabd.log", logfile.MaxBytes, logfile.Keep); err == nil {
		defer func() { _ = w.Close() }()
		out = w
	}
	level := new(slog.LevelVar)
	slog.SetDefault(slog.New(slog.NewJSONHandler(out, &slog.HandlerOptions{Level: level})))
	for _, err := range shareErrs {
		if err != nil {
			slog.Warn("share folder with the profile group", "err", err)
		}
	}

	c := cloud.New(cloud.Deps{Paths: paths, Level: level, Host: linuxHost{}})
	err = linux.NewServiceHost().Run(
		func(ctx context.Context, params []string) error {
			p, err := linux.TakeStartParams(paths.Config)
			if err != nil {
				return err
			}
			return c.Start(ctx, append(params, p...))
		},
		func(ctx context.Context, reason sysint.StopReason) error { return c.Stop(ctx, reason) },
	)
	if err != nil {
		slog.Error("service ended", "err", err)
		return 1
	}
	return 0
}

// linuxHost gives the cloud the Linux parts: QEMU, the host network and the
// management socket.
type linuxHost struct{}

func (linuxHost) NewHostNet(stateDir string) hostnet.HostNet {
	return hnlinux.New(hnlinux.Options{Tag: profile.Current().Tag, StateDir: stateDir})
}

func (linuxHost) NewPlatform(dataDir, switchName string) (platform.Platform, error) {
	if err := linux.ShareDataFolder(dataDir); err != nil {
		return nil, err
	}
	return qemu.New(qemu.Options{DataDir: dataDir, Tag: switchName})
}

// Uplink: hlabd listens on the host's loopback; the appliance reaches it as
// 10.0.2.2 through QEMU's user network.
func (linuxHost) Uplink(a transit.Addrs) cloud.Uplink {
	lo := netip.MustParseAddr("127.0.0.1")
	be := netip.MustParseAddr("10.0.2.2")
	return cloud.Uplink{
		UserNet:        true,
		APIListen:      netip.AddrPortFrom(lo, a.APIListen.Port()),
		ConsoleListen:  netip.AddrPortFrom(lo, a.ConsoleListen.Port()),
		APIBackend:     netip.AddrPortFrom(be, a.APIListen.Port()),
		ConsoleBackend: netip.AddrPortFrom(be, a.ConsoleListen.Port()),
	}
}

func (linuxHost) Listen() (net.Listener, error) { return linux.ListenManagement() }

func (linuxHost) FreeDisk(dir string) (uint64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return 0, err
	}
	return st.Bavail * uint64(st.Bsize), nil
}
