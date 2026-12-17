//go:build windows

package hyperv

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/webcodingcat/hlab/internal/platform"
)

// resetCalls are the Hyper-V calls of one reset of vm name.
type resetCalls struct {
	// request fails with a *platform.Error of Kind InvalidState unless the
	// VM is Running ([int]$vm.State -eq 2), else sends
	// Msvm_ComputerSystem.RequestStateChange(RequestedState=11) and returns
	// its return value and, for 4096, the job (CIM path or instance ID).
	request func(ctx context.Context) (rv int64, job string, err error)
	// job reads the job's JobState, ErrorCode and ErrorDescription.
	job func(ctx context.Context, job string) (state int, code int64, desc string, err error)
	// boot returns when the VM last started: now minus (Get-VM).Uptime.
	boot func(ctx context.Context) (time.Time, error)
}

// resetLimits bound a reset: Retry for repeating a request answered
// 32775, Job for polling a 4096 job, Interval between two tries or polls.
type resetLimits struct{ Retry, Job, Interval time.Duration }

// defaultResetLimits is what Power(PowerReset) uses.
var defaultResetLimits = resetLimits{Retry: 10 * time.Second, Job: 30 * time.Second, Interval: 100 * time.Millisecond}

// Return values of RequestStateChange and states of its job.
const (
	rvJob          = 4096
	rvInTransition = 32775
	jobCompleted   = 7
)

// reset resets vm name through c; start is taken before the first request.
// rv 0, or a job ending in JobState 7, is success. rv 32775 (the guest's own
// reset is in progress) is asked again every Interval until Retry has
// passed. A request error is returned as it is. When the retries run out,
// the job ends in another state or Job has passed, the reset still succeeds
// if the VM booted after start; otherwise exhausted 32775 answers an
// InvalidState error and every other outcome a Failed one.
func reset(ctx context.Context, name string, start time.Time, c resetCalls, l resetLimits) error {
	fail := func(kind platform.ErrorKind, format string, args ...any) error {
		return &platform.Error{Kind: kind, Op: "Power", Err: fmt.Errorf(format, args...)}
	}
	wait := func() error {
		select {
		case <-ctx.Done():
			return &platform.Error{Kind: platform.Failed, Op: "Power", Err: ctx.Err()}
		case <-time.After(l.Interval):
			return nil
		}
	}
	// booted reports whether the VM started after the reset began; when not,
	// it answers err of the given kind.
	booted := func(kind platform.ErrorKind, format string, args ...any) error {
		t, err := c.boot(ctx)
		if err != nil {
			return err
		}
		if t.After(start) {
			return nil
		}
		return fail(kind, format, args...)
	}

	retryEnd := time.Now().Add(l.Retry)
	for {
		rv, job, err := c.request(ctx)
		if err != nil {
			return err
		}
		switch rv {
		case 0:
			return nil
		case rvJob:
			return resetJob(ctx, name, job, c, l, wait, booted)
		case rvInTransition:
			if !time.Now().Before(retryEnd) {
				return booted(platform.InvalidState, "reset of vm %s returned %d and the vm did not boot", name, rv)
			}
			if err := wait(); err != nil {
				return err
			}
		default:
			return fail(platform.Failed, "reset of vm %s returned %d", name, rv)
		}
	}
}

// resetJob polls the job of an accepted reset until it ends or l.Job passes.
func resetJob(ctx context.Context, name, job string, c resetCalls, l resetLimits, wait func() error,
	booted func(platform.ErrorKind, string, ...any) error) error {
	jobEnd := time.Now().Add(l.Job)
	for {
		state, code, desc, err := c.job(ctx, job)
		if err != nil {
			return err
		}
		switch {
		case state == jobCompleted:
			return nil
		case state > jobCompleted:
			return booted(platform.Failed, "reset of vm %s failed: job state %d, error %d: %s", name, state, code, desc)
		case !time.Now().Before(jobEnd):
			return booted(platform.Failed, "reset of vm %s did not finish within %s", name, l.Job)
		}
		if err := wait(); err != nil {
			return err
		}
	}
}

// requestScript sends the reset and answers its return value and job.
const requestScript = `if ([int]$vm.State -ne 2) { throw [System.InvalidOperationException]::new("vm $name is not running") }
$cs = Get-CimInstance -Namespace root\virtualization\v2 -ClassName Msvm_ComputerSystem -Filter ("Name='" + $vm.Id + "'")
$res = Invoke-CimMethod -InputObject $cs -MethodName RequestStateChange -Arguments @{ RequestedState = [uint16]11 }
$job = ''
if ($res.Job) { $job = [string]$res.Job.InstanceID }
@{ rv = [int64]$res.ReturnValue; job = $job }
`

// jobScript reads a job of the reset.
const jobScript = `$j = Get-CimInstance -Namespace root\virtualization\v2 -ClassName Msvm_ConcreteJob -Filter ("InstanceID='" + $job + "'")
if (-not $j) { throw [System.InvalidOperationException]::new("job of vm $name not found") }
@{ state = [int]$j.JobState; code = [int64]$j.ErrorCode; desc = [string]$j.ErrorDescription }
`

// bootScript answers when the VM last started, in UTC.
const bootScript = `((Get-Date).ToUniversalTime() - $vm.Uptime).ToString('o')
`

// resetCalls returns the PowerShell calls of a reset of vm name.
func (p *Platform) resetCalls(name string) resetCalls {
	return resetCalls{
		request: func(ctx context.Context) (int64, string, error) {
			data, err := p.r.run(ctx, "Power", map[string]any{"name": name}, getVM+requestScript)
			if err != nil {
				return 0, "", err
			}
			var a struct {
				RV  int64  `json:"rv"`
				Job string `json:"job"`
			}
			if err := json.Unmarshal(data, &a); err != nil {
				return 0, "", &platform.Error{Kind: platform.Failed, Op: "Power", Err: err}
			}
			return a.RV, a.Job, nil
		},
		job: func(ctx context.Context, job string) (int, int64, string, error) {
			data, err := p.r.run(ctx, "Power", map[string]any{"name": name, "job": job}, jobScript)
			if err != nil {
				return 0, 0, "", err
			}
			var a struct {
				State int    `json:"state"`
				Code  int64  `json:"code"`
				Desc  string `json:"desc"`
			}
			if err := json.Unmarshal(data, &a); err != nil {
				return 0, 0, "", &platform.Error{Kind: platform.Failed, Op: "Power", Err: err}
			}
			return a.State, a.Code, a.Desc, nil
		},
		boot: func(ctx context.Context) (time.Time, error) {
			data, err := p.r.run(ctx, "Power", map[string]any{"name": name}, getVM+bootScript)
			if err != nil {
				return time.Time{}, err
			}
			var s string
			if err := json.Unmarshal(data, &s); err != nil {
				return time.Time{}, &platform.Error{Kind: platform.Failed, Op: "Power", Err: err}
			}
			t, err := time.Parse(time.RFC3339Nano, s)
			if err != nil {
				return time.Time{}, &platform.Error{Kind: platform.Failed, Op: "Power", Err: err}
			}
			return t, nil
		},
	}
}
