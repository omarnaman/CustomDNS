package daemon

import (
	"context"
	"encoding/json"
	"log"
	"net"
	"sync"

	"github.com/onaman/custom_dns/internal/client/ipc"
	clientsync "github.com/onaman/custom_dns/internal/client/sync"
)

// Daemon runs the sync service and serves local IPC control commands.
type Daemon struct {
	syncer     *clientsync.Service
	socketPath string

	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// New creates a Daemon.
func New(syncer *clientsync.Service, socketPath string) *Daemon {
	return &Daemon{syncer: syncer, socketPath: socketPath}
}

// Run starts sync + IPC until the context is cancelled or a stop command arrives.
func (d *Daemon) Run(ctx context.Context) error {
	ctx, d.cancel = context.WithCancel(ctx)
	defer d.cancel()

	ln, err := ipc.Listen(d.socketPath)
	if err != nil {
		return err
	}
	defer ln.Close()
	log.Printf("control socket listening on %s", d.socketPath)

	d.wg.Add(1)
	go func() {
		defer d.wg.Done()
		d.syncer.Run(ctx)
	}()

	d.wg.Add(1)
	go func() {
		defer d.wg.Done()
		d.serveIPC(ctx, ln)
	}()

	<-ctx.Done()
	_ = ln.Close()
	d.wg.Wait()
	return nil
}

func (d *Daemon) serveIPC(ctx context.Context, ln net.Listener) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			select {
			case <-ctx.Done():
				return
			default:
				log.Printf("ipc accept: %v", err)
				return
			}
		}
		go d.handleConn(conn)
	}
}

func (d *Daemon) handleConn(conn net.Conn) {
	defer conn.Close()
	dec := json.NewDecoder(conn)
	enc := json.NewEncoder(conn)

	var req ipc.Request
	if err := dec.Decode(&req); err != nil {
		_ = enc.Encode(ipc.Response{OK: false, Error: err.Error()})
		return
	}

	switch req.Command {
	case ipc.CmdPing:
		_ = enc.Encode(ipc.Response{OK: true})
	case ipc.CmdStatus:
		payload, _ := json.Marshal(d.syncer.Status())
		_ = enc.Encode(ipc.Response{OK: true, Payload: payload})
	case ipc.CmdSync:
		if err := d.syncer.SyncNow(context.Background(), true); err != nil {
			_ = enc.Encode(ipc.Response{OK: false, Error: err.Error()})
			return
		}
		payload, _ := json.Marshal(d.syncer.Status())
		_ = enc.Encode(ipc.Response{OK: true, Payload: payload})
	case ipc.CmdStop:
		_ = enc.Encode(ipc.Response{OK: true})
		d.cancel()
	default:
		_ = enc.Encode(ipc.Response{OK: false, Error: "unknown command: " + req.Command})
	}
}
