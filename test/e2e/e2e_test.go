//go:build e2e

package e2e

import (
	"sync"
	"testing"
	"time"
)

// TestE2E is the one end-to-end group; every subtest is named with its
// requirement ID only, so `-run 'TestE2E/SRV-01'` selects it and still gets
// the shared setup of TestMain and the lazily created project and server.
func TestE2E(t *testing.T) {
	// The server and snapshot SRV-12 shares go when all parallel rows end,
	// if a filter left out one of the rows using them.
	t.Cleanup(func() { releaseSharedSnapshot(t) })
	// The same for the servers and networks NET-02, NET-03, NET-04, HOST-01
	// and FIP-02 share.
	t.Cleanup(func() { releaseNetFixture(t) })
	// The same for the load balancer LB-02 to LB-05 and CERT-04 share.
	t.Cleanup(func() { releaseLBFixture(t) })
	// The same for the storage box SBOX-03, SBOX-04, SBOX-11, SBOX-12 and
	// SBOX-13 share.
	t.Cleanup(func() { releaseStorageBoxFixture(t) })
	// The same for the image servers and networks SRV-23 and SRV-24 share.
	t.Cleanup(func() { releaseImageFixtures(t) })
	// The e2e tray the UI rows share ends with the group.
	t.Cleanup(func() { releaseTray(t) })

	// LIFE-01 stops and starts the cloud, so it runs alone before the
	// parallel rows.
	row(t, "LIFE-01", testLIFE01)
	linuxSerialRows(t)

	// LIFE-02, LIFE-03, LIFE-04 and LIFE-07 share one fixture and one stop
	// and start per stop behaviour, so they also run alone; their fixture
	// goes and settings.toml is restored before the parallel rows. SBOX-07
	// adds a storage box to the fixture before the save cycle, so it runs
	// first.
	row(t, "SBOX-07", logged(testSBOX07))
	row(t, "LIFE-02", testLIFE02)
	// SBOX-03/compact writes and deletes a box's data before the shutdown
	// cycle, which it runs, so it comes before LIFE-03.
	row(t, "SBOX-03/compact", logged(testSBOX03Compact))
	row(t, "LIFE-03", testLIFE03)
	row(t, "LIFE-04", testLIFE04)
	row(t, "LIFE-04/netplan_private", testLIFE04NetplanPrivate)
	row(t, "LIFE-07", testLIFE07)
	releaseLifeFixture(t)

	// The FAULT rows share one server with a mounted volume and one stop
	// and start of the cloud, run lazily by the first restart row, so they
	// run alone after the LIFE rows; their fixture goes before the UI rows.
	// The network, latency and storage box rows add servers B and C, a
	// network and a box to that server; the shared restart also sets up
	// the faults FAULT-07/restart and FAULT-08/restart check.
	row(t, "FAULT-10", logged(testFAULT10))
	row(t, "FAULT-09", logged(testFAULT09))
	row(t, "FAULT-06", logged(testFAULT06))
	row(t, "FAULT-05", logged(testFAULT05))
	row(t, "FAULT-07/cut", logged(testFAULT07Cut))
	row(t, "FAULT-07/loss", logged(testFAULT07Loss))
	row(t, "FAULT-08/locations", logged(testFAULT08Locations))
	row(t, "FAULT-08/server", logged(testFAULT08Server))
	row(t, "FAULT-11", logged(testFAULT11))
	row(t, "FAULT-06/restart", logged(testFAULT06Restart))
	row(t, "FAULT-09/restart", logged(testFAULT09Restart))
	row(t, "FAULT-10/restart", logged(testFAULT10Restart))
	row(t, "FAULT-07/restart", logged(testFAULT07Restart))
	row(t, "FAULT-08/restart", logged(testFAULT08Restart))
	// UI-16 creates every kind through the tray on the fixture's resources
	// and ends them all, before the fixture goes; it starts the shared tray.
	row(t, "UI-16", testUI16)
	releaseFaultFixture(t)
	releaseFaultNetFixture(t)

	// The UI rows drive the one tray window, and UI-01 stops and starts the
	// cloud, so they run alone after the LIFE rows.
	row(t, "UI-01", testUI01)
	row(t, "UI-03", testUI03)
	row(t, "UI-04", testUI04)
	row(t, "UI-05", testUI05)
	row(t, "UI-11", testUI11)
	row(t, "UI-02", testUI02)
	row(t, "UI-06", testUI06)
	row(t, "UI-10", testUI10)
	row(t, "UI-14", testUI14)
	row(t, "UI-17", testUI17)
	row(t, "UI-12", testUI12)
	row(t, "UI-13", testUI13)
	// UI-15 and UI-19 open a second tray window; they run last of the UI
	// rows, so the rows before them find only the main window.
	row(t, "UI-15", testUI15)
	row(t, "UI-19", testUI19)
	// The Linux tray rows (a no-op on Windows) come after the UI rows.
	linuxUIRows(t)

	linuxParallelRows(t)
	row(t, "PROJ-05", parallel(testPROJ05))
	row(t, "API-01", parallel(testAPI01))
	row(t, "SRV-01", parallel(testSRV01))
	row(t, "SRV-03", parallel(testSRV03))
	row(t, "SRV-05", parallel(testSRV05))
	row(t, "SRV-16", parallel(testSRV16))
	row(t, "SRV-19", parallel(testSRV19))
	row(t, "SRV-02", parallel(testSRV02))
	row(t, "SRV-07", parallel(testSRV07))
	row(t, "SRV-08", parallel(testSRV08))
	row(t, "SRV-08/own_snapshot", snapshotGate.row(testSRV08OwnSnapshot))
	row(t, "SRV-09", parallel(testSRV09))
	row(t, "SRV-10", parallel(testSRV10))
	row(t, "SRV-21", parallel(testSRV21))
	row(t, "SRV-11", parallel(testSRV11))
	row(t, "SRV-12", snapshotGate.row(testSRV12))
	row(t, "SRV-15", parallel(testSRV15))
	// SRV-23 and SRV-24 share one server per system image; imageRow runs
	// them with parallel and records that the filter selected them.
	row(t, "SRV-23", imageRow(testSRV23))
	row(t, "SRV-24", imageRow(testSRV24))
	// The CON-01 rows share one VNC session and run one after the other
	// inside it: CON-01/screen, CON-01/keyboard, CON-01/mouse.
	row(t, "CON-01", parallel(testCON01))
	row(t, "VOL-02", parallel(testVOL02))
	row(t, "VOL-03", parallel(testVOL03))
	row(t, "VOL-04", parallel(testVOL04))
	row(t, "NET-02", netGate.row(testNET02))
	row(t, "NET-03", netGate.row(testNET03))
	row(t, "NET-04", netGate.row(testNET04))
	row(t, "HOST-01", netGate.row(testHOST01))
	row(t, "PIP-02", parallel(testPIP02))
	row(t, "FIP-02", netGate.row(testFIP02))
	row(t, "FW-02", parallel(testFW02))
	row(t, "FW-03", parallel(testFW03))
	row(t, "DNS-02", parallel(testDNS02))
	row(t, "DNS-03", parallel(testDNS03))
	row(t, "RDNS-02", parallel(testRDNS02))
	row(t, "META-01", parallel(testMETA01))
	row(t, "HOST-03", parallel(testHOST03))
	row(t, "CAT-03", parallel(testCAT03))
	row(t, "LB-02", lbGate.row(testLB02))
	row(t, "LB-03", lbGate.row(testLB03))
	row(t, "LB-04", lbGate.row(testLB04))
	row(t, "LB-05", lbGate.row(testLB05))
	row(t, "CERT-04", lbGate.row(testCERT04))
	row(t, "MCP-05", parallel(testMCP05))
	row(t, "SBOX-03", parallel(testSBOX03))
	row(t, "SBOX-04", parallel(testSBOX04))
	row(t, "SBOX-11", parallel(testSBOX11))
	row(t, "SBOX-13", parallel(testSBOX13))
	row(t, "SBOX-12", parallel(testSBOX12))
	row(t, "SBOX-06", parallel(testSBOX06))
	row(t, "SBOX-14", parallel(testSBOX14))
	row(t, "SBOX-12/smb", parallel(testSBOX12SMB))
	row(t, "SBOX-04/smb", parallel(testSBOX04SMB))
	row(t, "SBOX-22", parallel(testSBOX22))
	row(t, "SBOX-15", parallel(testSBOX15))
	row(t, "SBOX-12/webdav", parallel(testSBOX12WebDAV))
	row(t, "SBOX-04/webdav", parallel(testSBOX04WebDAV))
	row(t, "SBOX-16", parallel(testSBOX16))
	row(t, "SBOX-12/ftp", parallel(testSBOX12FTP))
	row(t, "SBOX-04/ftp", parallel(testSBOX04FTP))
	row(t, "SBOX-05", parallel(testSBOX05))
	row(t, "SBOX-19", parallel(testSBOX19))
	row(t, "SBOX-18", parallel(testSBOX18))
	row(t, "INST-01", parallel(testINST01))

	// The client matrix: one subtest per client and resource type, each
	// registered by its group file through registerRow.
	for _, req := range []string{"CLI-01", "CLI-02", "CLI-03", "CLI-04", "CLI-05", "CLI-06", "CLI-07"} {
		row(t, req, func(t *testing.T) {
			t.Parallel()
			testClients(t, req)
		})
	}
}

// row runs a row as a subtest; on Linux every row not ported yet skips.
func row(t *testing.T, name string, f func(*testing.T)) {
	if why, skip := rowSkipped(name); skip {
		f = func(t *testing.T) { t.Skip(why) }
	}
	t.Run(name, f)
}

// parallel runs a row in parallel with the others and logs its start, end
// and elapsed time.
func parallel(f func(t *testing.T)) func(t *testing.T) {
	return func(t *testing.T) {
		t.Parallel()
		logged(f)(t)
	}
}

// A fixture shared by several rows takes its server slots when its first row
// runs and gives them back when its last row ends. Rows that wait for slots
// hold go test's parallel positions, so a row of the fixture that has not
// started would never get one. The gate of a fixture makes each of its rows
// wait, before it takes any slot, until all its selected rows have started;
// go test's -parallel (Taskfile.yml) is larger than the sum of the gated
// groups, so they can all start.
var (
	lbGate       = &startGate{} // LB-02 to LB-05, CERT-04 (Windows) or LDNS-04 (Linux)
	netGate      = &startGate{} // NET-02, NET-03, NET-04, FIP-02, HOST-01 (Windows)
	snapshotGate = &startGate{} // SRV-12, SRV-08/own_snapshot
)

type startGate struct {
	mu       sync.Mutex
	selected map[string]bool
	started  map[string]bool
}

// row registers the row as selected (this runs in the test's body, before
// the parallel rows start) and runs it in parallel after the wait.
func (g *startGate) row(f func(t *testing.T)) func(t *testing.T) {
	return func(t *testing.T) {
		g.mu.Lock()
		if g.selected == nil {
			g.selected, g.started = map[string]bool{}, map[string]bool{}
		}
		g.selected[t.Name()] = true
		g.mu.Unlock()
		parallel(func(t *testing.T) {
			g.start(t)
			f(t)
		})(t)
	}
}

func (g *startGate) start(t *testing.T) {
	t.Helper()
	g.mu.Lock()
	g.started[t.Name()] = true
	g.mu.Unlock()
	if err := waitFor(60*time.Minute, 5*time.Second, func() (bool, error) {
		g.mu.Lock()
		defer g.mu.Unlock()
		for s := range g.selected {
			if !g.started[s] {
				return false, nil
			}
		}
		return true, nil
	}); err != nil {
		t.Fatalf("the other rows of the shared fixture did not start: %v", err)
	}
}
