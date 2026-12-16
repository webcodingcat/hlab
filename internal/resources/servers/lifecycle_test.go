package servers_test

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/webcodingcat/hlab/internal/apitest"
	"github.com/webcodingcat/hlab/internal/platform"
	"github.com/webcodingcat/hlab/internal/platform/platformtest"
	"github.com/webcodingcat/hlab/internal/resource"
	"github.com/webcodingcat/hlab/internal/resources/servers"
	"github.com/webcodingcat/hlab/internal/store"
)

// haltTimeout is the short shutdown deadline the lifecycle tests use
// instead of the real 60 s.
const haltTimeout = 200 * time.Millisecond

func testLifecycle(t *testing.T) {
	t.Run("LIFE-02", func(t *testing.T) {
		fake := platformtest.NewFake()
		env, mod, _ := newFakeEnv(t, fake, shortHalt)
		lc := lifecycleOf(t, mod)

		ran := createdServer(t, env, "ran", nil)
		ranVM := vmName(t, fake)
		// The guest turned its VM off; the status watch has not seen it yet.
		guestOff := createdServer(t, env, "guest-off", nil)
		guestOffVM := vmName(t, fake)
		fake.SetState(guestOffVM, platform.StateOff)
		stopped := createdServer(t, env, "stopped", nil)
		stoppedVM := vmName(t, fake)
		runAction(t, env, stopped, "poweroff", nil)

		// At a host shutdown Hyper-V has already acted: Halt changes nothing.
		n := len(fake.Calls())
		if err := lc.Halt(lifeCtx(t), "save", true); err != nil {
			t.Fatalf("Halt save at host shutdown: %v", err)
		}
		if p := callsIn(fake.Calls()[n:], "Power"); len(p) != 0 {
			t.Errorf("Halt at host shutdown made power calls %+v, want none", p)
		}
		for id, want := range map[int64]string{ran: "running", guestOff: "running", stopped: "off"} {
			if got := getServer(t, env, id).Status; got != want {
				t.Errorf("server %d status after Halt at host shutdown: %q, want %q", id, got, want)
			}
		}
		wantVMState(t, fake, ranVM, platform.StateRunning)

		n = len(fake.Calls())
		if err := lc.Halt(lifeCtx(t), "save", false); err != nil {
			t.Fatalf("Halt save: %v", err)
		}
		if got := powerOps(fake.Calls()[n:], ranVM); !equalOps(got, platform.PowerSave) {
			t.Errorf("power calls on the running VM during Halt save: %v, want [%v]", got, platform.PowerSave)
		}
		wantVMState(t, fake, ranVM, platform.StateSaved)
		for _, vm := range []string{guestOffVM, stoppedVM} {
			if got := powerOps(fake.Calls()[n:], vm); len(got) != 0 {
				t.Errorf("power calls on off VM %s during Halt save: %v, want none", vm, got)
			}
		}
		for id, want := range map[int64]string{ran: "running", guestOff: "off", stopped: "off"} {
			if got := getServer(t, env, id).Status; got != want {
				t.Errorf("server %d status after Halt save: %q, want %q", id, got, want)
			}
		}

		n = len(fake.Calls())
		if err := lc.Restore(lifeCtx(t), "save"); err != nil {
			t.Fatalf("Restore save: %v", err)
		}
		wantVMState(t, fake, ranVM, platform.StateRunning)
		for _, vm := range []string{guestOffVM, stoppedVM} {
			if got := powerOps(fake.Calls()[n:], vm); len(got) != 0 {
				t.Errorf("power calls on VM %s of an off server during Restore: %v, want none", vm, got)
			}
			wantVMState(t, fake, vm, platform.StateOff)
		}
		tickWatch(t, mod)
		for id, want := range map[int64]string{ran: "running", guestOff: "off", stopped: "off"} {
			if got := getServer(t, env, id).Status; got != want {
				t.Errorf("server %d status after Restore: %q, want %q", id, got, want)
			}
		}

		// A failed save falls back to a guest shutdown, then a hard off.
		fake.HoldShutdown(ranVM)
		fake.FailNext("Power", &platform.Error{Kind: platform.Failed, Op: "Power", Err: errors.New("save refused")})
		n = len(fake.Calls())
		if err := lc.Halt(lifeCtx(t), "save", false); err != nil {
			t.Fatalf("Halt save with a failing save: %v", err)
		}
		if got := powerOps(fake.Calls()[n:], ranVM); !equalOps(got, platform.PowerSave, platform.PowerShutdown, platform.PowerStop) {
			t.Errorf("power calls after a failed save: %v, want [%v %v %v]", got, platform.PowerSave, platform.PowerShutdown, platform.PowerStop)
		}
		wantVMState(t, fake, ranVM, platform.StateOff)
		if got := getServer(t, env, ran).Status; got != "running" {
			t.Errorf("status of the server that ran after a failed save: %q, want running", got)
		}
	})

	t.Run("LIFE-03", func(t *testing.T) {
		fake := platformtest.NewFake()
		env, mod, _ := newFakeEnv(t, fake, shortHalt)
		lc := lifecycleOf(t, mod)

		willing := createdServer(t, env, "willing", nil)
		willingVM := vmName(t, fake)
		holding := createdServer(t, env, "holding", nil)
		holdingVM := vmName(t, fake)
		fake.HoldShutdown(holdingVM)
		stopped := createdServer(t, env, "stopped", nil)
		stoppedVM := vmName(t, fake)
		runAction(t, env, stopped, "poweroff", nil)

		n := len(fake.Calls())
		if err := lc.Halt(lifeCtx(t), "shutdown", false); err != nil {
			t.Fatalf("Halt shutdown: %v", err)
		}
		calls := fake.Calls()[n:]
		if got := powerOps(calls, willingVM); !equalOps(got, platform.PowerShutdown) {
			t.Errorf("power calls on the VM whose guest shuts down: %v, want [%v]", got, platform.PowerShutdown)
		}
		if got := powerOps(calls, holdingVM); !equalOps(got, platform.PowerShutdown, platform.PowerStop) {
			t.Errorf("power calls on the VM whose guest keeps running: %v, want [%v %v]", got, platform.PowerShutdown, platform.PowerStop)
		}
		if got := powerOps(calls, stoppedVM); len(got) != 0 {
			t.Errorf("power calls on the off VM: %v, want none", got)
		}
		// Every guest is asked before anything is turned off hard.
		firstStop, lastShutdown := -1, -1
		for i, c := range callsIn(calls, "Power") {
			switch c.Arg {
			case platform.PowerShutdown:
				lastShutdown = i
			case platform.PowerStop:
				if firstStop < 0 {
					firstStop = i
				}
			}
		}
		if firstStop >= 0 && firstStop < lastShutdown {
			t.Errorf("a VM was turned off hard before every guest was asked to shut down: %+v", callsIn(calls, "Power"))
		}
		for _, vm := range []string{willingVM, holdingVM, stoppedVM} {
			wantVMState(t, fake, vm, platform.StateOff)
		}
		for id, want := range map[int64]string{willing: "running", holding: "running", stopped: "off"} {
			if got := getServer(t, env, id).Status; got != want {
				t.Errorf("server %d status after Halt shutdown: %q, want %q", id, got, want)
			}
		}

		n = len(fake.Calls())
		if err := lc.Restore(lifeCtx(t), "shutdown"); err != nil {
			t.Fatalf("Restore shutdown: %v", err)
		}
		wantVMState(t, fake, willingVM, platform.StateRunning)
		wantVMState(t, fake, holdingVM, platform.StateRunning)
		wantVMState(t, fake, stoppedVM, platform.StateOff)
		if got := powerOps(fake.Calls()[n:], stoppedVM); len(got) != 0 {
			t.Errorf("power calls on the VM of the off server during Restore: %v, want none", got)
		}
		tickWatch(t, mod)
		for id, want := range map[int64]string{willing: "running", holding: "running", stopped: "off"} {
			if got := getServer(t, env, id).Status; got != want {
				t.Errorf("server %d status after Restore: %q, want %q", id, got, want)
			}
		}
	})

	t.Run("INST-05/restore-recreates-vm", func(t *testing.T) {
		p := newRecPlatform()
		p.diskFileBytes = 1 // the kept disks exist as files
		env, mod, _ := newFakeEnv(t, p, shortHalt)
		lc := lifecycleOf(t, mod)

		type kept struct {
			id     int64
			vm     string
			disk   string
			status string
		}
		var all []kept
		for _, c := range []struct{ name, status string }{
			{"run-a", "running"}, {"off-a", "off"}, {"run-b", "running"}, {"off-b", "off"},
		} {
			id := createdServer(t, env, c.name, nil)
			vm := vmName(t, p.Fake)
			if c.status == "off" {
				runAction(t, env, id, "poweroff", nil)
			}
			all = append(all, kept{id: id, vm: vm, disk: systemDisk(t, p, vm), status: c.status})
		}

		// A KeepData uninstall removed the VMs; state and disks stay.
		for _, s := range all {
			if err := p.DeleteVM(context.Background(), s.vm); err != nil {
				t.Fatalf("delete VM %s as an uninstall does: %v", s.vm, err)
			}
		}

		logs := apitest.CaptureLog(t)
		p.FailNext("CreateVM", &platform.Error{Kind: platform.Failed, Op: "CreateVM", Err: errors.New("create refused")})
		n := len(p.Calls())
		if err := lc.Restore(lifeCtx(t), "shutdown"); err != nil {
			t.Fatalf("Restore with one failing reconcile: %v", err)
		}
		calls := p.Calls()[n:]

		creates := callsIn(calls, "CreateVM")
		if len(creates) == 0 {
			t.Fatal("Restore made no CreateVM call for the servers without a VM")
		}
		failed := creates[0].VM
		if failed == "" {
			failed = vmSpec(t, creates[0]).Name
		}
		if d := callsIn(calls, "CreateDisk"); len(d) != 0 {
			t.Errorf("Restore created %d new disks, want none (the disks are kept)", len(d))
		}
		if d := callsIn(calls, "CreateChildDisk"); len(d) != 0 {
			t.Errorf("Restore created %d new child disks, want none (the disks are kept)", len(d))
		}
		if !strings.Contains(logs.String(), "create refused") {
			t.Errorf("the failed reconcile of VM %s is not in the log:\n%s", failed, logs.String())
		}

		restored := 0
		for _, s := range all {
			if s.vm == failed {
				continue
			}
			restored++
			want := platform.StateOff
			if s.status == "running" {
				want = platform.StateRunning
			}
			wantVMState(t, p.Fake, s.vm, want)
			if got := systemDisk(t, p, s.vm); got != s.disk {
				t.Errorf("system disk of the recreated VM %s: %s, want the kept %s", s.vm, got, s.disk)
			}
			if s.status == "off" {
				if got := powerOps(calls, s.vm); len(got) != 0 {
					t.Errorf("power calls on the recreated VM %s of an off server: %v, want none", s.vm, got)
				}
			}
		}
		if restored != len(all)-1 {
			t.Errorf("servers restored after the failed one: %d, want %d", restored, len(all)-1)
		}
		tickWatch(t, mod)
		for _, s := range all {
			if s.vm == failed {
				continue
			}
			if got := getServer(t, env, s.id).Status; got != s.status {
				t.Errorf("server %d status after Restore: %q, want %q", s.id, got, s.status)
			}
		}
	})

	t.Run("LLIFE_04", func(t *testing.T) {
		p := newRecPlatform()
		p.SetResources(roomy)
		clk := newTestClock(time.Date(2026, 12, 15, 3, 0, 0, 0, time.UTC))
		env, mod, d := newFakeEnv(t, p, func(d *servers.Deps) {
			shortHalt(d)
			d.Clock = clk
			d.SeedHold = seedHold
		})
		lc := lifecycleOf(t, mod)

		lost := createdServer(t, env, "lost-state", nil)
		waitStatus(t, env, lost, "running")
		lostVM := servers.VMName(d.Settings.VMPrefix, lost)
		kept := createdServer(t, env, "kept-state", nil)
		waitStatus(t, env, kept, "running")
		keptVM := servers.VMName(d.Settings.VMPrefix, kept)
		clk.Add(seedHold + time.Second)

		if err := lc.Halt(lifeCtx(t), "save", false); err != nil {
			t.Fatalf("Halt save: %v", err)
		}
		wantVMState(t, p.Fake, lostVM, platform.StateSaved)
		wantVMState(t, p.Fake, keptVM, platform.StateSaved)
		// The saved state of one VM cannot be loaded (a QEMU update).
		p.DiscardSavedState(lostVM)

		// A seed swap is due on the server whose state is lost: a boot
		// delays it by the seed hold.
		mac := attachInRecord(t, env, lost, 77, 12, "10.0.1.2")
		err := env.Store.Tx(func(tx store.Tx) error {
			return servers.Update(tx, lost, func(r *servers.Record) error {
				r.Hlab.SeedDue = true
				return nil
			})
		})
		if err != nil {
			t.Fatalf("set seed_due on server %d: %v", lost, err)
		}

		startActions := func(id int64) []map[string]any {
			var out []map[string]any
			for _, a := range listActions(t, env, fmt.Sprintf("/servers/%d/actions", id)) {
				if a["command"] == "start_server" {
					out = append(out, a)
				}
			}
			return out
		}
		lostBefore, keptBefore := len(startActions(lost)), len(startActions(kept))

		logs := apitest.CaptureLog(t)
		n := len(p.dvdSets(0))
		waiters := clk.waiting()
		if err := lc.Restore(lifeCtx(t), "save"); err != nil {
			t.Fatalf("Restore save with a discarded state: %v", err)
		}

		wantVMState(t, p.Fake, lostVM, platform.StateRunning)
		wantVMState(t, p.Fake, keptVM, platform.StateRunning)
		tickWatch(t, mod)
		for _, id := range []int64{lost, kept} {
			if got := getServer(t, env, id).Status; got != "running" {
				t.Errorf("server %d status after Restore: %q, want running", id, got)
			}
		}

		// The start from disk counts as a boot: the seed hold runs.
		for _, s := range p.dvdSets(0)[n:] {
			if s.vm == lostVM {
				t.Errorf("SetDVD on slot 0 of %s within the seed hold after the boot from disk: %+v, want none", lostVM, s)
			}
		}
		if !seedDue(t, env, lost) {
			t.Error("seed_due cleared within the seed hold after the boot from disk, want set")
		}
		waitWaiter(clk, waiters)
		clk.Add(seedHold + time.Second)
		waitSeedInserted(t, env, p, lostVM, lost, n, mac)

		acts := startActions(lost)
		if len(acts) != lostBefore+1 {
			t.Fatalf("start_server actions of server %d: %d after Restore, want %d (one new)", lost, len(acts), lostBefore+1)
		}
		var act map[string]any
		for _, a := range acts {
			if a["status"] == "error" {
				act = a
			}
		}
		if act == nil {
			t.Fatalf("start_server actions of server %d after Restore %v, want one with status error", lost, acts)
		}
		if act["finished"] == nil {
			t.Errorf("start_server action %v not finished", act)
		}
		errObj, _ := act["error"].(map[string]any)
		if errObj["code"] != "saved_state_discarded" {
			t.Errorf("start_server action error %v, want code saved_state_discarded", act["error"])
		}
		if msg, _ := errObj["message"].(string); !strings.Contains(msg, "booted from its disk") {
			t.Errorf("start_server action error message %q does not say the server booted from its disk", msg)
		}
		if got := len(startActions(kept)); got != keptBefore {
			t.Errorf("start_server actions of the resumed server %d: %d after Restore, want %d (none new)", kept, got, keptBefore)
		}

		idWord := regexp.MustCompile(fmt.Sprintf(`(^|[^0-9])%d([^0-9]|$)`, lost))
		warned := false
		for _, line := range strings.Split(logs.String(), "\n") {
			if strings.Contains(line, "level=WARN") && (idWord.MatchString(line) || strings.Contains(line, lostVM)) {
				warned = true
			}
		}
		if !warned {
			t.Errorf("no warning in the log naming server %d (%s):\n%s", lost, lostVM, logs.String())
		}
	})
}

func shortHalt(d *servers.Deps) { d.HaltTimeout = haltTimeout }

func lifecycleOf(t *testing.T, mod *servers.Module) resource.Lifecycle {
	t.Helper()
	var m any = mod
	lc, ok := m.(resource.Lifecycle)
	if !ok {
		t.Fatal("servers module does not implement resource.Lifecycle")
	}
	return lc
}

func lifeCtx(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), apitest.ActionTimeout+haltTimeout)
	t.Cleanup(cancel)
	return ctx
}

// powerOps lists the power operations of calls on vm in order.
func powerOps(calls []platformtest.Call, vm string) []platform.PowerOp {
	var ops []platform.PowerOp
	for _, c := range callsIn(calls, "Power") {
		if c.VM == vm {
			if op, ok := c.Arg.(platform.PowerOp); ok {
				ops = append(ops, op)
			}
		}
	}
	return ops
}

func equalOps(got []platform.PowerOp, want ...platform.PowerOp) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func wantVMState(t *testing.T, fake *platformtest.Fake, vm string, want platform.VMState) {
	t.Helper()
	got, err := fake.State(context.Background(), vm)
	if err != nil {
		t.Fatalf("state of VM %s: %v", vm, err)
	}
	if got != want {
		t.Errorf("state of VM %s: %v, want %v", vm, got, want)
	}
}
