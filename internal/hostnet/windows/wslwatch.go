//go:build windows

package windows

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/webcodingcat/hlab/internal/hostnet"
)

// wslAliasPrefix starts the alias of the adapter WSL2 creates.
const wslAliasPrefix = "vEthernet (WSL"

// IPInterfaces is the part of the IP helper API the WSL watcher uses
// (NotifyIpInterfaceChange, GetIpInterfaceEntry, SetIpInterfaceEntry,
// ConvertInterfaceLuidToAlias); Options.Interfaces replaces it in tests.
type IPInterfaces interface {
	// Watch calls added with the LUID of every IPv4 interface that is added,
	// and once for each existing one, until ctx ends. It never calls added
	// from inside the system callback; a channel decouples the two.
	Watch(ctx context.Context, added func(luid uint64)) error
	Alias(luid uint64) (string, error)
	Forwarding(luid uint64) (enabled bool, err error)
	EnableForwarding(luid uint64) error
}

// WatchWSL blocks until ctx ends. For every IPv4 interface whose alias starts
// with "vEthernet (WSL" and whose forwarding is off, it first records
// {alias, "Disabled"} in the restore file, then enables forwarding, then
// calls onChange (may be nil). An adapter whose forwarding is already on is
// left alone. Errors are logged, never fatal.
func (h *HostNet) WatchWSL(ctx context.Context, onChange func(hostnet.WSLInfo)) {
	ifs := h.opts.Interfaces
	if ifs == nil {
		ifs = iphlpapi{}
	}
	handle := func(luid uint64) {
		alias, err := ifs.Alias(luid)
		if err != nil || !strings.HasPrefix(alias, wslAliasPrefix) {
			return
		}
		on, err := ifs.Forwarding(luid)
		if err != nil || on {
			return
		}
		if err := h.recordForwarding(alias); err != nil {
			slog.Error("hostnet: record WSL forwarding", "alias", alias, "err", err)
			return
		}
		if err := ifs.EnableForwarding(luid); err != nil {
			slog.Error("hostnet: enable WSL forwarding", "alias", alias, "err", err)
			return
		}
		if onChange != nil {
			onChange(hostnet.WSLInfo{Present: true, AdapterAlias: alias})
		}
	}
	if err := ifs.Watch(ctx, handle); err != nil {
		slog.Error("hostnet: watch IP interfaces", "err", err)
	}
}

// recordForwarding adds {alias, "Disabled"} to the restore file unless the
// alias is already recorded.
func (h *HostNet) recordForwarding(alias string) error {
	h.fileMu.Lock()
	defer h.fileMu.Unlock()
	var st restoreState
	data, err := os.ReadFile(h.restorePath())
	switch {
	case err == nil:
		if err := json.Unmarshal(data, &st); err != nil {
			return fmt.Errorf("decode restore file: %w", err)
		}
	case !errors.Is(err, os.ErrNotExist):
		return err
	}
	for _, f := range st.Forwarding {
		if f.Alias == alias {
			return nil
		}
	}
	st.Forwarding = append(st.Forwarding, forwarding{Alias: alias, Forwarding: "Disabled"})
	if data, err = json.Marshal(st); err != nil {
		return err
	}
	return os.WriteFile(h.restorePath(), data, 0o600)
}

var (
	iphlp      = windows.NewLazySystemDLL("iphlpapi.dll")
	procToName = iphlp.NewProc("ConvertInterfaceLuidToAlias")
	procSetIf  = iphlp.NewProc("SetIpInterfaceEntry")

	// sink receives the LUIDs of the one running Watch; the system callback
	// is created once, as callbacks are never freed.
	sinkMu   sync.Mutex
	sink     chan uint64
	callback = sync.OnceValue(func() uintptr {
		return windows.NewCallback(func(_ uintptr, row *windows.MibIpInterfaceRow, typ uint32) uintptr {
			// 1 = added, 3 = initial notification of an existing interface.
			if row == nil || row.InterfaceLuid == 0 || (typ != 1 && typ != 3) {
				return 0
			}
			sinkMu.Lock()
			defer sinkMu.Unlock()
			if sink != nil {
				select {
				case sink <- row.InterfaceLuid:
				default:
				}
			}
			return 0
		})
	})
)

// iphlpapi is IPInterfaces on the IP helper API.
type iphlpapi struct{}

func (iphlpapi) Watch(ctx context.Context, added func(luid uint64)) error {
	ch := make(chan uint64, 256)
	sinkMu.Lock()
	sink = ch
	sinkMu.Unlock()
	var h windows.Handle
	if err := windows.NotifyIpInterfaceChange(windows.AF_INET, callback(), nil, true, &h); err != nil {
		sinkMu.Lock()
		sink = nil
		sinkMu.Unlock()
		return err
	}
	defer func() {
		_ = windows.CancelMibChangeNotify2(h)
		sinkMu.Lock()
		sink = nil
		sinkMu.Unlock()
	}()
	// The initial notification of the system carries no interface, so the
	// existing ones are read from the table (after the registration, so no
	// interface is missed; one reported twice is harmless).
	for _, luid := range existingInterfaces() {
		added(luid)
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case luid := <-ch:
			added(luid)
		}
	}
}

// existingInterfaces returns the LUIDs of the IPv4 interfaces now present.
func existingInterfaces() []uint64 {
	var t *windows.MibIpInterfaceTable
	if err := windows.GetIpInterfaceTable(windows.AF_INET, &t); err != nil {
		slog.Error("hostnet: list IP interfaces", "err", err)
		return nil
	}
	defer windows.FreeMibTable(unsafe.Pointer(t))
	rows := unsafe.Slice(&t.Table[0], t.NumEntries)
	luids := make([]uint64, 0, len(rows))
	for _, r := range rows {
		luids = append(luids, r.InterfaceLuid)
	}
	return luids
}

func (iphlpapi) Alias(luid uint64) (string, error) {
	var b [257]uint16
	r, _, _ := procToName.Call(uintptr(unsafe.Pointer(&luid)), uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	if r != 0 {
		return "", fmt.Errorf("ConvertInterfaceLuidToAlias: error %d", r)
	}
	return windows.UTF16ToString(b[:]), nil
}

func (iphlpapi) Forwarding(luid uint64) (bool, error) {
	row := windows.MibIpInterfaceRow{Family: windows.AF_INET, InterfaceLuid: luid}
	if err := windows.GetIpInterfaceEntry(&row); err != nil {
		return false, err
	}
	return row.ForwardingEnabled != 0, nil
}

func (iphlpapi) EnableForwarding(luid uint64) error {
	row := windows.MibIpInterfaceRow{Family: windows.AF_INET, InterfaceLuid: luid}
	if err := windows.GetIpInterfaceEntry(&row); err != nil {
		return err
	}
	row.ForwardingEnabled = 1
	row.SitePrefixLength = 0 // SetIpInterfaceEntry fails with a value from Get
	if r, _, _ := procSetIf.Call(uintptr(unsafe.Pointer(&row))); r != 0 {
		return fmt.Errorf("SetIpInterfaceEntry: error %d", r)
	}
	return nil
}
