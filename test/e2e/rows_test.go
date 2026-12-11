//go:build e2e

package e2e

import (
	"testing"
	"time"
)

// parallel runs a row in parallel with the others and logs its start, end
// and elapsed time.
func parallel(f func(t *testing.T)) func(t *testing.T) {
	return func(t *testing.T) {
		t.Parallel()
		logged(f)(t)
	}
}

// logged logs the start, the end and the elapsed time of a row.
func logged(f func(t *testing.T)) func(t *testing.T) {
	return func(t *testing.T) {
		start := time.Now()
		t.Logf("%s start %s", t.Name(), start.Format(time.RFC3339))
		t.Cleanup(func() {
			end := time.Now()
			t.Logf("%s end %s after %s", t.Name(), end.Format(time.RFC3339), end.Sub(start).Round(time.Second))
		})
		f(t)
	}
}
