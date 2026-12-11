//go:build e2e && linux

package e2e

import "testing"

// TestE2E is the one end-to-end group on Linux; every subtest is named with
// its requirement ID only, so `-run 'TestE2E/LNX-01'` selects it and still
// gets the shared setup of TestMain.
func TestE2E(t *testing.T) {
	// The server and snapshot SRV-12 shares go when all parallel rows end,
	// if a filter left out one of the rows using them.
	t.Cleanup(func() { releaseSharedSnapshot(t) })
	// The same for the servers and networks of the network fixture.
	t.Cleanup(func() { releaseNetFixture(t) })
	// The same for the image servers SRV-24 shares.
	t.Cleanup(func() { releaseImageFixtures(t) })

	// LLIFE-04, LLIFE-01 and LNX-01 stop and start the cloud, so they run
	// alone, in this order: LLIFE-04 prepares its server and volume and
	// then runs the shared stop and start, which LLIFE-01 and LNX-01/stop
	// read too; LNX-01/stop shares it with LNX-01.
	t.Run("LLIFE-04", logged(testLLIFE04))
	t.Run("LLIFE-01", testLLIFE01Linux)
	t.Run("LNX-01/stop", testLNX01Stop)
	t.Run("LNX-01", testLNX01)

	t.Run("SRV-01", parallel(testSRV01))
	t.Run("SRV-03", parallel(testSRV03))
	t.Run("SRV-16", parallel(testSRV16))
	t.Run("SRV-19", parallel(testSRV19))
	t.Run("SRV-02", parallel(testSRV02))
	t.Run("SRV-07", parallel(testSRV07))
	t.Run("SRV-08", parallel(testSRV08))
	t.Run("SRV-08/own_snapshot", parallel(testSRV08OwnSnapshot))
	t.Run("SRV-09", parallel(testSRV09))
	t.Run("SRV-10", parallel(testSRV10))
	t.Run("SRV-21", parallel(testSRV21))
	t.Run("SRV-11", parallel(testSRV11))
	t.Run("SRV-12", parallel(testSRV12))
	t.Run("SRV-15", parallel(testSRV15))
	// SRV-24 shares one server per system image; imageRow runs it with
	// parallel and records that the filter selected it.
	t.Run("SRV-24", imageRow(testSRV24))
	t.Run("VOL-02", parallel(testVOL02))
	t.Run("VOL-03", parallel(testVOL03))
	t.Run("VOL-04", parallel(testVOL04))
}
