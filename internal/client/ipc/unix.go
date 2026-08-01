//go:build !windows

package ipc

import (
	"net"
	"os"
	"path/filepath"
)

// DefaultSocketPath returns the Unix domain socket path used for IPC.
func DefaultSocketPath() string {
	if dir := os.Getenv("XDG_RUNTIME_DIR"); dir != "" {
		return filepath.Join(dir, "custom-dns.sock")
	}
	return filepath.Join(os.TempDir(), "custom-dns.sock")
}

// Listen opens a Unix domain socket listener.
func Listen(path string) (net.Listener, error) {
	_ = os.Remove(path)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil && !os.IsExist(err) {
		return nil, err
	}
	return net.Listen("unix", path)
}

// Dial connects to the daemon control socket.
func Dial(path string) (net.Conn, error) {
	return net.Dial("unix", path)
}
