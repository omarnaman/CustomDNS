//go:build windows

package winsvc

import (
	"os/exec"
)

func runSC(args ...string) (string, error) {
	cmd := exec.Command("sc.exe", args...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}
