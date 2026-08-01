package ipc

import "encoding/json"

// Command names understood by the daemon control socket.
const (
	CmdSync   = "sync"
	CmdStatus = "status"
	CmdStop   = "stop"
	CmdPing   = "ping"
)

// Request is sent from CLI/tray to the daemon.
type Request struct {
	Command string `json:"command"`
}

// Response is returned by the daemon.
type Response struct {
	OK      bool            `json:"ok"`
	Error   string          `json:"error,omitempty"`
	Payload json.RawMessage `json:"payload,omitempty"`
}
