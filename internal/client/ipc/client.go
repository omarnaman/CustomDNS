package ipc

import (
	"encoding/json"
	"fmt"
)

// Call sends a command and returns the decoded response.
func Call(path, command string) (Response, error) {
	conn, err := Dial(path)
	if err != nil {
		return Response{}, fmt.Errorf("connect to daemon: %w (is the service running?)", err)
	}
	defer conn.Close()

	enc := json.NewEncoder(conn)
	dec := json.NewDecoder(conn)
	if err := enc.Encode(Request{Command: command}); err != nil {
		return Response{}, err
	}
	var resp Response
	if err := dec.Decode(&resp); err != nil {
		return Response{}, err
	}
	return resp, nil
}
