//go:build linux

package qemu

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/vishvananda/netlink"
	"github.com/webcodingcat/hlab/internal/platform"
)

// cpuMark is the CPU time of a process at the last MetricsAll.
type cpuMark struct {
	pid  int
	cpu  time.Duration
	when time.Time
}

// MetricsAll reads the counters of the running VMs; a VM that is off gets a
// zero sample and a VM without a folder is left out. Network counters are
// from the guest's side: received is what the TAP sent.
func (p *Platform) MetricsAll(ctx context.Context, vms []string) (map[string]platform.Sample, error) {
	out := map[string]platform.Sample{}
	for _, name := range vms {
		d, err := ReadVMDef(p.vmDir(name))
		if err != nil {
			continue
		}
		s := platform.Sample{Time: time.Now()}
		if r := p.running(name); r != nil {
			s = p.sample(ctx, name, r, d)
		}
		out[name] = s
	}
	return out, nil
}

func (p *Platform) sample(ctx context.Context, name string, r *vmRun, d VMDef) platform.Sample {
	s := platform.Sample{Time: time.Now()}
	var bs []map[string]any
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := r.conn.Execute(cctx, "query-blockstats", nil, &bs); err == nil {
		for _, b := range bs {
			qdev, _ := b["qdev"].(string)
			st, _ := b["stats"].(map[string]any)
			if !isDisk(d, qdev) || st == nil {
				continue
			}
			s.DiskReadBytes += num(st["rd_bytes"])
			s.DiskWriteBytes += num(st["wr_bytes"])
			s.DiskReadOps += num(st["rd_operations"])
			s.DiskWriteOps += num(st["wr_operations"])
		}
	}
	for _, n := range d.NICs {
		l, err := netlink.LinkByName(n.TAP)
		if err != nil || l.Attrs().Statistics == nil {
			continue
		}
		st := l.Attrs().Statistics
		s.NetRxBytes += st.TxBytes
		s.NetTxBytes += st.RxBytes
		s.NetRxPackets += st.TxPackets
		s.NetTxPackets += st.RxPackets
	}
	if cpu, err := procCPU(r.cmd.Process.Pid); err == nil {
		p.mu.Lock()
		if p.cpu == nil {
			p.cpu = map[string]cpuMark{}
		}
		m := p.cpu[name]
		if m.pid == r.cmd.Process.Pid && s.Time.After(m.when) {
			s.CPUPercent = float64(cpu-m.cpu) / float64(s.Time.Sub(m.when)) * 100
		}
		p.cpu[name] = cpuMark{pid: r.cmd.Process.Pid, cpu: cpu, when: s.Time}
		p.mu.Unlock()
	}
	return s
}

// isDisk reports whether the qdev path of a block device is one of d's disks.
func isDisk(d VMDef, qdev string) bool {
	for _, k := range d.Disks {
		if strings.HasSuffix(qdev, "/dev-"+k.ID) || qdev == "dev-"+k.ID {
			return true
		}
	}
	return false
}

func num(v any) uint64 {
	f, _ := v.(float64)
	return uint64(f)
}

// procCPU is the user and system CPU time of a process from /proc/<pid>/stat.
func procCPU(pid int) (time.Duration, error) {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return 0, err
	}
	s := string(b)
	i := strings.LastIndexByte(s, ')')
	f := strings.Fields(s[i+1:])
	if i < 0 || len(f) < 13 { // utime, stime are fields 14 and 15 of the whole line
		return 0, fmt.Errorf("unexpected /proc/%d/stat", pid)
	}
	ut, err1 := strconv.ParseUint(f[11], 10, 64)
	st, err2 := strconv.ParseUint(f[12], 10, 64)
	if err1 != nil || err2 != nil {
		return 0, fmt.Errorf("unexpected /proc/%d/stat", pid)
	}
	return time.Duration(ut+st) * 10 * time.Millisecond, nil // 100 ticks per second
}

// HostResources reads memory from /proc/meminfo, the CPU count and the free
// space of the data folder.
func (p *Platform) HostResources(ctx context.Context) (platform.Resources, error) {
	acc, _ := p.accel()
	r := platform.Resources{LogicalCPUs: runtime.NumCPU(), Accelerated: acc == "kvm"}
	b, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return r, perr(platform.Failed, "HostResources", err)
	}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		kb, _ := strconv.ParseInt(f[1], 10, 64)
		switch f[0] {
		case "MemTotal:":
			r.MemoryMB = kb / 1024
		case "MemAvailable:":
			r.FreeMemoryMB = kb / 1024
		}
	}
	var st syscall.Statfs_t
	if err := syscall.Statfs(p.opts.DataDir, &st); err != nil {
		return r, perr(platform.Failed, "HostResources", err)
	}
	r.FreeDiskBytes = int64(st.Bavail) * int64(st.Bsize)
	return r, nil
}
