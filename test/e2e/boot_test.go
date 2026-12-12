//go:build e2e

package e2e

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// boot is a guest's boot_id and uptime in seconds.
type boot struct {
	id     string
	uptime float64
}

// readBoot reads the guest's boot_id and uptime.
func readBoot(e *env, s *server) (boot, error) {
	r, err := e.ssh(s, 30*time.Second, "", "cat /proc/sys/kernel/random/boot_id; cut -d' ' -f1 /proc/uptime")
	fields := strings.Fields(r.Stdout)
	if err != nil || r.ExitCode != 0 || len(fields) != 2 {
		return boot{}, fmt.Errorf("boot_id and uptime of %s: %v\n%s", s.Name, err, r)
	}
	up, err := strconv.ParseFloat(fields[1], 64)
	if err != nil {
		return boot{}, fmt.Errorf("uptime of %s: %w", s.Name, err)
	}
	return boot{id: fields[0], uptime: up}, nil
}
