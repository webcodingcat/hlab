//go:build linux

package qemu

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/vishvananda/netlink"

	"github.com/webcodingcat/hlab/internal/platform"
)

// clockTicks is USER_HZ, the unit of utime and stime in /proc/<pid>/stat.
const clockTicks = 100

// cpuReading is the CPU time of a process at one MetricsAll call.
type cpuReading struct {
	pid   int
	ticks uint64
	at    time.Time
}

// MetricsAll reads the counters of the running VMs; a VM that does not run
// gets a zero sample, a VM without vm.json is left out.
func (p *Platform) MetricsAll(ctx context.Context, vms []string) (map[string]platform.Sample, error) {
	const op = "MetricsAll"
	out := make(map[string]platform.Sample, len(vms))
	for _, name := range vms {
		p.mu.Lock()
		d, err := p.load(op, name)
		p.mu.Unlock()
		if err != nil {
			var pe *platform.Error
			if errors.As(err, &pe) && pe.Kind == platform.NotFound {
				continue
			}
			return nil, err
		}
		s := platform.Sample{Time: time.Now()}
		pr := p.proc(name)
		if pr == nil {
			p.cpuLast.Delete(name)
			out[name] = s
			continue
		}
		p.cpu(name, pr, &s)
		if q := pr.qmp.Load(); q != nil {
			if err := diskStats(ctx, q, d, &s); err != nil {
				select {
				case <-pr.done:
					out[name] = platform.Sample{Time: s.Time}
				default:
					if pr.stopping.Load() {
						out[name] = platform.Sample{Time: s.Time}
					} else {
						// Leave the VM out: zero counters would look like a spike later.
						slog.Warn("metrics: block counters of a running VM unreadable", "vm", name, "err", err)
					}
				}
				continue
			}
		}
		for _, t := range pr.tapNames() {
			l, err := netlink.LinkByName(t)
			if err != nil {
				continue // the tap is gone with the process
			}
			if st := l.Attrs().Statistics; st != nil {
				// the tap's transmit is what the guest receives
				s.NetRxBytes += st.TxBytes
				s.NetTxBytes += st.RxBytes
				s.NetRxPackets += st.TxPackets
				s.NetTxPackets += st.RxPackets
			}
		}
		out[name] = s
	}
	return out, nil
}

// cpu sets s.CPUPercent from the process time since the last call.
func (p *Platform) cpu(name string, pr *proc, s *platform.Sample) {
	pid := pr.cmd.Process.Pid
	ticks, err := procTicks(pid)
	if err != nil {
		p.cpuLast.Delete(name)
		return
	}
	cur := cpuReading{pid: pid, ticks: ticks, at: s.Time}
	if v, ok := p.cpuLast.Load(name); ok {
		prev := v.(cpuReading)
		if dt := cur.at.Sub(prev.at).Seconds(); prev.pid == pid && dt > 0 && ticks >= prev.ticks {
			s.CPUPercent = float64(ticks-prev.ticks) / clockTicks / dt * 100
		}
	}
	p.cpuLast.Store(name, cur)
}

// procTicks is utime+stime of the process in clock ticks.
func procTicks(pid int) (uint64, error) {
	b, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "stat"))
	if err != nil {
		return 0, err
	}
	// The command name in parentheses may hold spaces: count from the last ")".
	i := bytes.LastIndexByte(b, ')')
	if i < 0 {
		return 0, fmt.Errorf("unexpected /proc/%d/stat", pid)
	}
	f := strings.Fields(string(b[i+1:])) // f[0] is field 3 (state)
	if len(f) < 13 {
		return 0, fmt.Errorf("unexpected /proc/%d/stat", pid)
	}
	u, err1 := strconv.ParseUint(f[11], 10, 64) // field 14
	st, err2 := strconv.ParseUint(f[12], 10, 64)
	if err1 != nil || err2 != nil {
		return 0, fmt.Errorf("unexpected /proc/%d/stat", pid)
	}
	return u + st, nil
}

// diskStats adds the block counters of the server's disks to s.
func diskStats(ctx context.Context, q *QMP, d *VMDef, s *platform.Sample) error {
	var devs []struct {
		NodeName string `json:"node-name"`
		Stats    struct {
			RdBytes uint64 `json:"rd_bytes"`
			WrBytes uint64 `json:"wr_bytes"`
			RdOps   uint64 `json:"rd_operations"`
			WrOps   uint64 `json:"wr_operations"`
		} `json:"stats"`
	}
	qctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := q.Execute(qctx, "query-blockstats", nil, &devs); err != nil {
		return err
	}
	mine := map[string]bool{}
	for _, dk := range d.Disks {
		mine[fmt.Sprintf("disk%d", dk.LUN)] = true
	}
	for _, dv := range devs {
		if mine[dv.NodeName] {
			s.DiskReadBytes += dv.Stats.RdBytes
			s.DiskWriteBytes += dv.Stats.WrBytes
			s.DiskReadOps += dv.Stats.RdOps
			s.DiskWriteOps += dv.Stats.WrOps
		}
	}
	return nil
}
