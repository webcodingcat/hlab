//go:build linux

package linux

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

const startParamsName = "start-params"

func writeStartParams(configDir string, params []string) error {
	path := filepath.Join(configDir, startParamsName)
	if len(params) == 0 {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := os.WriteFile(path, []byte(strings.Join(params, "\n")+"\n"), 0o660); err != nil {
		return err
	}
	return os.Chmod(path, 0o660)
}

// TakeStartParams reads and deletes <configDir>/start-params, which
// ServiceControl.Start wrote. A missing file means no parameters.
func TakeStartParams(configDir string) ([]string, error) {
	path := filepath.Join(configDir, startParamsName)
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := os.Remove(path); err != nil {
		return nil, err
	}
	var params []string
	for _, l := range strings.Split(string(b), "\n") {
		if l != "" {
			params = append(params, l)
		}
	}
	return params, nil
}
