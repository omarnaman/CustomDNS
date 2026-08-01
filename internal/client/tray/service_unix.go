//go:build !windows

package tray

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
)

func startUnixService() error {
	switch runtime.GOOS {
	case "linux":
		return run("systemctl", "--user", "start", "custom-dns.service")
	case "darwin":
		return run("launchctl", "load", launchAgentPlist())
	default:
		return fmt.Errorf("start is not supported on %s; run: custom-dns serve", runtime.GOOS)
	}
}

func stopUnixService() error {
	switch runtime.GOOS {
	case "linux":
		return run("systemctl", "--user", "stop", "custom-dns.service")
	case "darwin":
		return run("launchctl", "unload", launchAgentPlist())
	default:
		return fmt.Errorf("stop is not supported on %s; use: custom-dns stop via a running daemon", runtime.GOOS)
	}
}

func launchAgentPlist() string {
	home, _ := os.UserHomeDir()
	return home + "/Library/LaunchAgents/com.customdns.client.plist"
}

func run(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %v: %w", name, args, err)
	}
	return nil
}
