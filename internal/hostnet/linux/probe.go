//go:build linux

package linux

import (
	"bufio"
	"compress/gzip"
	"context"
	"crypto/rand"
	"encoding/hex"
	"io"
	"net/netip"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/google/nftables"
	"github.com/vishvananda/netlink"
	"golang.org/x/sys/unix"

	"github.com/webcodingcat/hlab/internal/hostnet"
	"github.com/webcodingcat/hlab/internal/platform/qemu"
	"github.com/webcodingcat/hlab/internal/profile"
	"github.com/webcodingcat/hlab/internal/sysint"
	syslinux "github.com/webcodingcat/hlab/internal/sysint/linux"
)

// ReadProbe fills Probe from the host: PATH,
// /dev/net/tun, the kernel config, a throwaway bridge and table (as root,
// only when the config does not decide), netlink addresses and routes, and
// the other profile's unit.
func ReadProbe(ctx context.Context, cfg hostnet.Config, tag string) Probe {
	var p Probe
	_, err := exec.LookPath("qemu-system-x86_64")
	p.QEMU = err == nil
	if p.QEMU {
		p.QEMUVersion = readQEMUVersion(ctx)
	}
	_, err = exec.LookPath("qemu-img")
	p.QEMUImg = err == nil
	var st unix.Stat_t
	p.Tun = unix.Stat("/dev/net/tun", &st) == nil && st.Mode&unix.S_IFMT == unix.S_IFCHR

	conf := readKernelConfig()
	p.BridgeVLAN = configFeature(conf, "CONFIG_BRIDGE_VLAN_FILTERING")
	p.NFTBridge = configFeature(conf, "CONFIG_NF_TABLES_BRIDGE")
	if p.NFTBridge == FeaturePresent {
		p.NFTBridge = configFeature(conf, "CONFIG_NF_TABLES")
	}
	if os.Geteuid() == 0 {
		name := tag + "chk" + randHex()
		if p.BridgeVLAN == FeatureUnknown {
			p.BridgeVLAN = probeBridgeVLAN(name)
		}
		if p.NFTBridge == FeatureUnknown {
			p.NFTBridge = probeNFTBridge(name)
		}
	}

	p.Overlaps = readOverlaps(cfg)

	other := profile.Other().ServiceName
	if state, err := syslinux.NewServiceControl(other).State(ctx); err == nil &&
		(state == sysint.StateRunning || state == sysint.StateStarting) {
		p.OtherProfileUnit = other
	}
	return p
}

// readQEMUVersion runs qemu-system-x86_64 --version; "" when it fails.
func readQEMUVersion(ctx context.Context) string {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "qemu-system-x86_64", "--version").Output()
	if err != nil {
		return ""
	}
	v, _ := qemu.ParseVersion(string(out))
	return v
}

func randHex() string {
	b := make([]byte, 2)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// readKernelConfig returns the options of the running kernel's config, or
// nil when no config is readable.
func readKernelConfig() map[string]string {
	if f, err := os.Open("/proc/config.gz"); err == nil {
		defer func() { _ = f.Close() }()
		if zr, err := gzip.NewReader(f); err == nil {
			return parseConfig(zr)
		}
	}
	var u unix.Utsname
	if unix.Uname(&u) == nil {
		if f, err := os.Open("/boot/config-" + unix.ByteSliceToString(u.Release[:])); err == nil {
			defer func() { _ = f.Close() }()
			return parseConfig(f)
		}
	}
	return nil
}

// parseConfig maps option to value; "# CONFIG_X is not set" gives "n".
func parseConfig(r io.Reader) map[string]string {
	m := map[string]string{}
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := sc.Text()
		if rest, ok := strings.CutPrefix(line, "# CONFIG_"); ok {
			if name, ok := strings.CutSuffix(rest, " is not set"); ok {
				m["CONFIG_"+name] = "n"
			}
			continue
		}
		if k, v, ok := strings.Cut(line, "="); ok && strings.HasPrefix(k, "CONFIG_") {
			m[k] = v
		}
	}
	return m
}

func configFeature(conf map[string]string, opt string) Feature {
	if conf == nil {
		return FeatureUnknown
	}
	switch conf[opt] {
	case "y", "m":
		return FeaturePresent
	}
	return FeatureMissing
}

// probeBridgeVLAN creates a bridge with VLAN filtering and reads it back.
func probeBridgeVLAN(name string) Feature {
	on := true
	br := &netlink.Bridge{LinkAttrs: netlink.LinkAttrs{Name: name}, VlanFiltering: &on}
	if err := netlink.LinkAdd(br); err != nil {
		return FeatureUnknown
	}
	defer func() {
		if l, err := netlink.LinkByName(name); err == nil {
			_ = netlink.LinkDel(l)
		}
	}()
	l, err := netlink.LinkByName(name)
	if err != nil {
		return FeatureUnknown
	}
	if b, ok := l.(*netlink.Bridge); ok && b.VlanFiltering != nil && *b.VlanFiltering {
		return FeaturePresent
	}
	return FeatureMissing
}

// probeNFTBridge adds and deletes a bridge table of a unique name.
func probeNFTBridge(name string) Feature {
	c, err := nftables.New()
	if err != nil {
		return FeatureUnknown
	}
	t := c.AddTable(&nftables.Table{Family: nftables.TableFamilyBridge, Name: name})
	if err := c.Flush(); err != nil {
		return FeatureMissing
	}
	c.DelTable(t)
	_ = c.Flush()
	return FeaturePresent
}

// readOverlaps lists the host's IPv4 addresses and routes inside the public
// range, leaving out the cloud's own interface and routes (protocol 98).
func readOverlaps(cfg hostnet.Config) []Overlap {
	var out []Overlap
	links, err := netlink.LinkList()
	if err != nil {
		return nil
	}
	own := cfg.SwitchName + "-host"
	names := map[int]string{}
	for _, l := range links {
		names[l.Attrs().Index] = l.Attrs().Name
	}
	addrs, _ := netlink.AddrList(nil, syscall.AF_INET)
	for _, a := range addrs {
		if a.IPNet == nil || names[a.LinkIndex] == own {
			continue
		}
		if p, ok := prefixOf(a.IPNet.String()); ok && p.Masked().Overlaps(cfg.PublicRange) {
			out = append(out, Overlap{Interface: names[a.LinkIndex], Prefix: p})
		}
	}
	routes, _ := netlink.RouteList(nil, syscall.AF_INET)
	for _, r := range routes {
		if r.Dst == nil || r.Protocol == 98 || names[r.LinkIndex] == own {
			continue
		}
		if p, ok := prefixOf(r.Dst.String()); ok && p.Bits() > 0 && p.Masked().Overlaps(cfg.PublicRange) {
			out = append(out, Overlap{Interface: names[r.LinkIndex], Prefix: p, Route: true})
		}
	}
	return out
}

func prefixOf(s string) (netip.Prefix, bool) {
	p, err := netip.ParsePrefix(s)
	return p, err == nil && p.Addr().Is4()
}
