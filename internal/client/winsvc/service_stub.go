//go:build !windows

package winsvc

import (
	"context"
	"fmt"
)

// Name matches the Windows service name (unused on non-Windows).
const Name = "CustomDNS"

// IsService is always false outside Windows.
func IsService() bool { return false }

// Run is unsupported outside Windows.
func Run(func(ctx context.Context) error) error {
	return fmt.Errorf("windows services are not supported on this platform")
}

// Start is unsupported outside Windows.
func Start() error {
	return fmt.Errorf("windows services are not supported on this platform")
}

// Stop is unsupported outside Windows.
func Stop() error {
	return fmt.Errorf("windows services are not supported on this platform")
}
