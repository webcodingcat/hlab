//go:build windows

package hyperv

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/webcodingcat/hlab/internal/platform"
)

// Answers of Msvm_ComputerSystem.RequestStateChange and states of its job.
const (
	fakeRVJob          = 4096  // accepted, a job follows
	fakeRVInTransition = 32775 // invalid state: the guest's own reset is in progress
	fakeJobRunning     = 4
	fakeJobCompleted   = 7
	fakeJobException   = 10
)

// testReset: a reset succeeds when Hyper-V accepts it and its job
// completes, also when it first meets the guest's own reset, and also when
// Hyper-V does not confirm it but the VM booted after the reset began; a VM
// that is not running and a reset that neither confirms nor boots fail.
func testReset(t *testing.T) {
	notRunning := &platform.Error{Kind: platform.InvalidState, Op: "Power", Err: errors.New("vm is not running")}
	cases := []struct {
		name    string
		answers []int64 // return values of the requests in turn; the last repeats
		reqErr  error   // returned by every request instead
		jobs    []int   // job states of the polls in turn; the last repeats
		booted  bool    // the VM booted after the reset began
		wantErr bool
		kind    platform.ErrorKind
	}{
		{name: "job_completes", answers: []int64{fakeRVJob}, jobs: []int{fakeJobRunning, fakeJobRunning, fakeJobCompleted}},
		{name: "guest_reset_then_job", answers: []int64{fakeRVInTransition, fakeRVInTransition, fakeRVJob}, jobs: []int{fakeJobCompleted}},
		{name: "retries_run_out_booted", answers: []int64{fakeRVInTransition}, booted: true},
		{name: "job_fails_booted", answers: []int64{fakeRVJob}, jobs: []int{fakeJobRunning, fakeJobException}, booted: true},
		{name: "job_outlasts_limit_booted", answers: []int64{fakeRVJob}, jobs: []int{fakeJobRunning}, booted: true},
		{name: "not_running", reqErr: notRunning, wantErr: true, kind: platform.InvalidState},
		{name: "guest_reset_persists", answers: []int64{fakeRVInTransition}, wantErr: true, kind: platform.InvalidState},
		{name: "job_fails_not_booted", answers: []int64{fakeRVJob}, jobs: []int{fakeJobException}, wantErr: true, kind: platform.Failed},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			start := time.Now()
			bootTime := start.Add(-time.Hour)
			if c.booted {
				bootTime = start.Add(time.Millisecond)
			}
			requests, polls := 0, 0
			calls := resetCalls{
				request: func(context.Context) (int64, string, error) {
					requests++
					if c.reqErr != nil {
						return 0, "", c.reqErr
					}
					rv := c.answers[min(requests, len(c.answers))-1]
					if rv == fakeRVJob {
						return rv, "job-1", nil
					}
					return rv, "", nil
				},
				job: func(_ context.Context, job string) (int, int64, string, error) {
					if job != "job-1" {
						t.Errorf("job read for %q, want job-1", job)
					}
					polls++
					state := c.jobs[min(polls, len(c.jobs))-1]
					if state == fakeJobException {
						return state, 32768, "failed to reset", nil
					}
					return state, 0, "", nil
				},
				boot: func(context.Context) (time.Time, error) { return bootTime, nil },
			}
			limits := resetLimits{Retry: 30 * time.Millisecond, Job: 30 * time.Millisecond, Interval: time.Millisecond}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()

			err := reset(ctx, "vm-1", start, calls, limits)
			if ctx.Err() != nil {
				t.Fatalf("reset did not return within 5s")
			}
			if !c.wantErr {
				if err != nil {
					t.Fatalf("reset = %v after %d requests and %d job polls; want success", err, requests, polls)
				}
				return
			}
			var pe *platform.Error
			if !errors.As(err, &pe) || pe.Kind != c.kind {
				t.Fatalf("reset = %v; want a platform error of kind %v", err, c.kind)
			}
			if c.reqErr != nil && !errors.Is(err, c.reqErr) {
				t.Errorf("reset = %v; want the request's error passed on", err)
			}
		})
	}
}
