//go:build e2e && windows

package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// initTools finds the binaries and tools of the Windows host and refuses
// elevated rights.
func initTools() error {
	harness.hlab = filepath.Join(harness.root, "bin", "hlab.exe")
	harness.ssh = systemTool("ssh.exe")
	harness.sshKeygen = systemTool("ssh-keygen.exe")
	elevated, err := isElevated()
	if err != nil {
		return err
	}
	if elevated {
		return errors.New("the end-to-end tests must run without elevated rights; start the terminal normally")
	}
	return nil
}

// systemTool prefers the Windows OpenSSH tools over others on PATH.
func systemTool(name string) string {
	p := filepath.Join(os.Getenv("SystemRoot"), "System32", "OpenSSH", name)
	if _, err := os.Stat(p); err == nil {
		return p
	}
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	return name
}

// serviceInfo is a Windows service as Win32_Service reports it (not localized).
type serviceInfo struct {
	Name     string
	State    string // "Running", "Stopped", ...
	PathName string
}

func services(names ...string) (map[string]serviceInfo, error) {
	var filters []string
	for _, n := range names {
		filters = append(filters, fmt.Sprintf("Name='%s'", n))
	}
	script := fmt.Sprintf(`ConvertTo-Json -Compress -InputObject @(Get-CimInstance -ClassName Win32_Service -Filter "%s" | ForEach-Object { [pscustomobject]@{ Name = $_.Name; State = [string]$_.State; PathName = [string]$_.PathName } })`,
		strings.Join(filters, " OR "))
	var list []serviceInfo
	if err := powershellJSON(context.Background(), script, &list); err != nil {
		return nil, err
	}
	m := map[string]serviceInfo{}
	for _, s := range list {
		m[strings.ToLower(s.Name)] = s
	}
	return m, nil
}

func guardProfiles() error {
	svcs, err := services(releaseService, devService)
	if err != nil {
		return err
	}
	if rel, ok := svcs[releaseService]; ok && rel.State != "Stopped" {
		return fmt.Errorf("the release cloud (service %q) is %s; stop it before running the end-to-end tests", releaseService, rel.State)
	}
	dev, ok := svcs[devService]
	if !ok {
		return fmt.Errorf("service %q is not installed; run scripts\\dev-setup.ps1 once in an administrator terminal", devService)
	}
	want := filepath.Join(harness.root, "bin", "hlabd.exe")
	got := serviceExe(dev.PathName)
	if !strings.EqualFold(filepath.Clean(got), filepath.Clean(want)) {
		return fmt.Errorf("service %q runs %q, not %q of this working copy; run scripts\\dev-setup.ps1 from this working copy", devService, got, want)
	}
	return nil
}

// serviceExe extracts the program from a service command line.
func serviceExe(pathName string) string {
	p := strings.TrimSpace(pathName)
	if strings.HasPrefix(p, `"`) {
		if i := strings.Index(p[1:], `"`); i >= 0 {
			return p[1 : i+1]
		}
	}
	if i := strings.Index(strings.ToLower(p), ".exe"); i >= 0 {
		return p[:i+4]
	}
	return p
}

func isElevated() (bool, error) {
	var admin bool
	err := powershellJSON(context.Background(),
		`ConvertTo-Json -InputObject ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)`,
		&admin)
	return admin, err
}

// powershellJSON runs a Windows PowerShell script and decodes its JSON output.
// Scripts must print JSON only; localized text is never parsed.
func powershellJSON(ctx context.Context, script string, out any) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command",
		"$ErrorActionPreference = 'Stop'; $ProgressPreference = 'SilentlyContinue'; "+script)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("powershell: %w\n%s", err, stderr.String())
	}
	data := bytes.TrimSpace(stdout.Bytes())
	if len(data) == 0 {
		data = []byte("null")
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("powershell output is not the expected JSON: %w\n%s", err, data)
	}
	return nil
}

// vmName is the Hyper-V name of a server in the dev profile.
func vmName(id int64) string {
	return fmt.Sprintf("%s-server-%d", vmPrefix, id)
}

// vhd is a disk of a VM as Get-VHD reports it.
type vhd struct {
	Path    string
	VhdType string
}

func vmDisks(name string) ([]vhd, error) {
	var disks []vhd
	script := fmt.Sprintf(`ConvertTo-Json -Compress -InputObject @(Get-VMHardDiskDrive -VMName '%s' | ForEach-Object { $v = Get-VHD -Path $_.Path; [pscustomobject]@{ Path = [string]$v.Path; VhdType = [string]$v.VhdType } })`, name)
	err := powershellJSON(context.Background(), script, &disks)
	return disks, err
}

func vmExists(name string) (bool, error) {
	var n int
	err := powershellJSON(context.Background(),
		fmt.Sprintf(`ConvertTo-Json -InputObject @(Get-VM -Name '%s' -ErrorAction SilentlyContinue).Count`, name), &n)
	return n > 0, err
}

var dataFolderRe = regexp.MustCompile(`(?m)^\s*data_folder\s*=\s*['"]([^'"]+)['"]`)

// dataFolder is storage.data_folder of the dev settings, or its default.
func dataFolder() string {
	pd := os.Getenv("ProgramData")
	if b, err := os.ReadFile(filepath.Join(pd, "hlab-dev", "settings.toml")); err == nil {
		if m := dataFolderRe.FindSubmatch(b); m != nil {
			return string(m[1])
		}
	}
	return filepath.Join(pd, "hlab-dev", "data")
}

// within reports whether path lies inside dir (case-insensitive, Windows).
func within(path, dir string) bool {
	p := strings.ToLower(filepath.Clean(path))
	d := strings.ToLower(filepath.Clean(dir)) + string(filepath.Separator)
	return strings.HasPrefix(p, d)
}

// bootDevice is the first boot device of a VM.
type bootDevice struct {
	DVD  bool
	Slot int // LUN or DVD slot
	Path string
}

// firstBootDevice reads the first entry of the VM's firmware boot order.
func firstBootDevice(vm string) (bootDevice, error) {
	var fw struct {
		Kind string
		Slot int
		Path string
	}
	script := fmt.Sprintf(`$d = (Get-VMFirmware -VMName '%s').BootOrder[0].Device; ConvertTo-Json -Compress -InputObject ([pscustomobject]@{ Kind = [string]$d.GetType().Name; Slot = [int]$d.ControllerLocation; Path = [string]$d.Path })`, vm)
	if err := powershellJSON(context.Background(), script, &fw); err != nil {
		return bootDevice{}, err
	}
	return bootDevice{DVD: strings.Contains(fw.Kind, "DvdDrive"), Slot: fw.Slot, Path: fw.Path}, nil
}

// platformTeardown removes what the Windows tests left outside the run's
// temporary folder.
func platformTeardown() error { return removeWSLDir() }

// askpassScript is the name and content of the script that prints the
// password from the environment of the one ssh process.
func askpassScript() (string, string) {
	ps := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	return "askpass.cmd", "@echo off\r\n\"" + ps + "\" -NoProfile -NonInteractive -Command \"[Console]::Out.WriteLine($env:HLAB_E2E_PASSWORD)\"\r\n"
}
