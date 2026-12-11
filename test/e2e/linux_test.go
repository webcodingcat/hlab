//go:build e2e && linux

package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// applianceVM is the name of the profile's appliance VM.
const applianceVM = vmPrefix + "-appliance"

// profileLinks are the links of the dev profile: its bridge and the host link.
var profileLinks = []string{devService, devService + "0"}

// testLNX01: with the dev cloud running, the unit's control group holds a
// QEMU process of the appliance with KVM acceleration, and hcloud lists the
// catalog's server types through api.hetzner.internal.
func testLNX01(t *testing.T) {
	if err := waitCloudState("running", 2*time.Minute); err != nil {
		t.Fatal(err)
	}

	pids, err := unitPIDs()
	if err != nil {
		t.Fatal(err)
	}
	procs, err := qemuProcesses(pids)
	if err != nil {
		t.Fatal(err)
	}
	var appliance []string
	for _, args := range procs {
		if slices.ContainsFunc(args, func(a string) bool { return strings.Contains(a, applianceVM) }) {
			appliance = args
			break
		}
	}
	if appliance == nil {
		t.Fatalf("no qemu-system-x86_64 process of %s in the control group of %s (QEMU processes there: %q)", applianceVM, linuxUnit, procs)
	}
	if !kvmAccel(appliance) {
		t.Errorf("the QEMU process of %s does not use KVM acceleration: %q", applianceVM, appliance)
	}

	e := sharedEnv(t)
	want, err := shippedServerTypes()
	if err != nil {
		t.Fatal(err)
	}
	r, err := e.hcloudRun(context.Background(), 2*time.Minute, "server-type", "list", "-o", "json")
	if err != nil || r.ExitCode != 0 {
		t.Fatalf("hcloud server-type list through %s: %v\n%s", apiEndpoint, err, r)
	}
	got, err := typeNames(r.Stdout)
	if err != nil {
		t.Fatalf("hcloud server-type list through %s: %v\n%s", apiEndpoint, err, r.Stdout)
	}
	for _, name := range want {
		if !got[name] {
			t.Errorf("hcloud server-type list does not list the catalog's server type %q", name)
		}
	}
}

// testLNX01Stop: in the shared stop, once the unit is inactive no QEMU
// process of the profile runs and the profile's bridge and host link are
// gone.
func testLNX01Stop(t *testing.T) {
	c := sharedLinuxCycle(t)
	if !c.reachedInactive {
		t.Fatalf("the shared stop did not reach an inactive unit: %v", c.err)
	}
	for _, m := range c.stopped {
		t.Error(m)
	}
}

// profileLeftovers lists the QEMU processes and links of the profile that
// still exist.
func profileLeftovers() []string {
	var msgs []string
	procs, err := qemuProcesses(nil)
	if err != nil {
		msgs = append(msgs, err.Error())
	}
	for _, args := range procs {
		if slices.ContainsFunc(args, func(a string) bool { return strings.Contains(a, vmPrefix) }) {
			msgs = append(msgs, fmt.Sprintf("a QEMU process of the profile still runs after the stop: %q", args))
		}
	}
	ifs, err := net.Interfaces()
	if err != nil {
		return append(msgs, fmt.Sprintf("listing the links: %v", err))
	}
	for _, i := range ifs {
		if slices.Contains(profileLinks, i.Name) {
			msgs = append(msgs, fmt.Sprintf("link %s still exists after the stop", i.Name))
		}
	}
	return msgs
}

// unitPIDs returns the processes in the dev unit's control group and its
// sub-groups.
func unitPIDs() ([]int, error) {
	r, err := command(context.Background(), time.Minute, nil, "", "systemctl", "show", "-p", "ControlGroup", "--value", linuxUnit)
	cg := strings.TrimSpace(r.Stdout)
	if err != nil || r.ExitCode != 0 || cg == "" {
		return nil, fmt.Errorf("systemctl show -p ControlGroup %s gave no control group (%v): %s", linuxUnit, err, r)
	}
	var pids []int
	err = filepath.WalkDir(filepath.Join("/sys/fs/cgroup", cg), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || d.Name() != "cgroup.procs" {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		for _, f := range strings.Fields(string(data)) {
			if pid, err := strconv.Atoi(f); err == nil {
				pids = append(pids, pid)
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("reading the control group %s: %w", cg, err)
	}
	return pids, nil
}

// qemuProcesses returns the arguments of the qemu-system-x86_64 processes
// among pids, or among all processes when pids is nil.
func qemuProcesses(pids []int) ([][]string, error) {
	if pids == nil {
		entries, err := os.ReadDir("/proc")
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if pid, err := strconv.Atoi(e.Name()); err == nil {
				pids = append(pids, pid)
			}
		}
	}
	var procs [][]string
	for _, pid := range pids {
		data, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
		if err != nil {
			continue // the process ended
		}
		args := strings.Split(strings.TrimRight(string(data), "\x00"), "\x00")
		if len(args) > 0 && filepath.Base(args[0]) == "qemu-system-x86_64" {
			procs = append(procs, args)
		}
	}
	return procs, nil
}

// kvmAccel reports whether QEMU arguments select KVM acceleration.
func kvmAccel(args []string) bool {
	for i, a := range args {
		if a == "-enable-kvm" {
			return true
		}
		if i+1 >= len(args) {
			continue
		}
		next := args[i+1]
		switch a {
		case "-accel":
			if next == "kvm" || strings.HasPrefix(next, "kvm,") {
				return true
			}
		case "-machine", "-M":
			for _, opt := range strings.Split(next, ",") {
				if opt == "accel=kvm" || strings.HasPrefix(opt, "accel=kvm:") {
					return true
				}
			}
		}
	}
	return false
}

// shippedServerTypes returns the names in the catalog this working copy
// ships, which the dev service serves.
func shippedServerTypes() ([]string, error) {
	data, err := os.ReadFile(filepath.Join(harness.root, "catalog", "server-types.json"))
	if err != nil {
		return nil, err
	}
	var body struct {
		ServerTypes []struct {
			Name string `json:"name"`
		} `json:"server_types"`
	}
	if err := json.Unmarshal(data, &body); err != nil {
		return nil, fmt.Errorf("catalog/server-types.json: %w", err)
	}
	var names []string
	for _, st := range body.ServerTypes {
		names = append(names, st.Name)
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("catalog/server-types.json lists no server types")
	}
	return names, nil
}
