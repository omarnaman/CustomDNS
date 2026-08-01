//go:build windows

package ipc

import (
	"net"
	"time"

	"github.com/Microsoft/go-winio"
)

const pipeName = `\\.\pipe\custom-dns`

// DefaultSocketPath returns the named pipe path used for IPC on Windows.
func DefaultSocketPath() string {
	return pipeName
}

// Listen opens a Windows named pipe listener.
func Listen(path string) (net.Listener, error) {
	if path == "" {
		path = pipeName
	}
	return winio.ListenPipe(path, &winio.PipeConfig{
		SecurityDescriptor: "D:P(A;;GA;;;WD)",
		MessageMode:        false,
		InputBufferSize:    4096,
		OutputBufferSize:   4096,
	})
}

// Dial connects to the daemon named pipe.
func Dial(path string) (net.Conn, error) {
	if path == "" {
		path = pipeName
	}
	timeout := 3 * time.Second
	return winio.DialPipe(path, &timeout)
}
