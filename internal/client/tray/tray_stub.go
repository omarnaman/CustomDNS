//go:build !windows

package tray

import "fmt"

// Run is only available on Windows.
func Run() {
	fmt.Println("tray UI is only available on Windows")
}

// StartService attempts to start the background service via systemd/launchd-style helpers.
func StartService() error {
	return startUnixService()
}

// StopService attempts to stop the background service.
func StopService() error {
	return stopUnixService()
}
