//go:build e2e && linux

package e2e

import "testing"

// TestE2E is the one end-to-end group on Linux; every subtest is named with
// its requirement ID only, so `-run 'TestE2E/LNX-01'` selects it and still
// gets the shared setup of TestMain.
func TestE2E(t *testing.T) {
	// LLIFE-01 and LNX-01 stop and start the cloud, so they run alone, in
	// this order: LNX-01/stop shares its stop and start with LNX-01.
	t.Run("LLIFE-01", testLLIFE01Linux)
	t.Run("LNX-01/stop", testLNX01Stop)
	t.Run("LNX-01", testLNX01)
}
