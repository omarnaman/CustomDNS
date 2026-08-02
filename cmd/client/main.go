package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/onaman/custom_dns/internal/client/config"
	"github.com/onaman/custom_dns/internal/client/daemon"
	"github.com/onaman/custom_dns/internal/client/ipc"
	"github.com/onaman/custom_dns/internal/client/sync"
	"github.com/onaman/custom_dns/internal/client/tray"
	"github.com/onaman/custom_dns/internal/client/winsvc"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(2)
	}

	cmd := os.Args[1]
	switch cmd {
	case "serve":
		if err := runServe(os.Args[2:]); err != nil {
			fatal(err)
		}
	case "sync":
		if err := runRemote(ipc.CmdSync); err != nil {
			fatal(err)
		}
	case "status":
		if err := runStatus(); err != nil {
			fatal(err)
		}
	case "start":
		if err := startService(); err != nil {
			fatal(err)
		}
		fmt.Println("service start requested")
	case "stop":
		// Prefer asking the running daemon to stop; fall back to OS service stop.
		if err := runRemote(ipc.CmdStop); err != nil {
			if err2 := stopService(); err2 != nil {
				fatal(fmt.Errorf("stop via ipc: %v; via service: %v", err, err2))
			}
		}
		fmt.Println("service stop requested")
	case "tray":
		if runtime.GOOS != "windows" {
			fatal(fmt.Errorf("tray is only supported on Windows"))
		}
		tray.Run()
	case "help", "-h", "--help":
		printUsage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", cmd)
		printUsage()
		os.Exit(2)
	}
}

func runServe(args []string) error {
	cfgPath := "configs/client.yaml"
	socketPath := ipc.DefaultSocketPath()
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-config":
			i++
			if i >= len(args) {
				return fmt.Errorf("-config requires a path")
			}
			cfgPath = args[i]
		case "-socket":
			i++
			if i >= len(args) {
				return fmt.Errorf("-socket requires a path")
			}
			socketPath = args[i]
		default:
			return fmt.Errorf("unknown flag: %s", args[i])
		}
	}

	cfg, err := config.Load(cfgPath)
	if err != nil {
		return err
	}

	syncer := sync.New(cfg.ServerURL, cfg.HostsFile, cfg.PollInterval())
	d := daemon.New(syncer, socketPath)

	run := func(ctx context.Context) error {
		// On Windows interactive runs, optionally show the tray while serving.
		if runtime.GOOS == "windows" && os.Getenv("CUSTOM_DNS_TRAY") == "1" {
			go tray.Run()
		}
		return d.Run(ctx)
	}

	// When launched by the Windows Service Control Manager, speak the SCM protocol
	// so the service is marked Running / Stopped correctly.
	if winsvc.IsService() {
		return winsvc.Run(run)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return run(ctx)
}

func runRemote(command string) error {
	resp, err := ipc.Call(ipc.DefaultSocketPath(), command)
	if err != nil {
		return err
	}
	if !resp.OK {
		return fmt.Errorf("%s", resp.Error)
	}
	if len(resp.Payload) > 0 && command == ipc.CmdSync {
		printStatusPayload(resp.Payload)
	}
	if command == ipc.CmdSync {
		fmt.Println("sync completed")
	}
	return nil
}

func runStatus() error {
	resp, err := ipc.Call(ipc.DefaultSocketPath(), ipc.CmdStatus)
	if err != nil {
		return err
	}
	if !resp.OK {
		return fmt.Errorf("%s", resp.Error)
	}
	printStatusPayload(resp.Payload)
	return nil
}

func startService() error {
	if runtime.GOOS == "windows" {
		return winsvc.Start()
	}
	return tray.StartService()
}

func stopService() error {
	if runtime.GOOS == "windows" {
		return winsvc.Stop()
	}
	return tray.StopService()
}

func printStatusPayload(payload json.RawMessage) {
	var st sync.Status
	if err := json.Unmarshal(payload, &st); err != nil {
		fmt.Println(string(payload))
		return
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintf(w, "server:\t%s\n", st.ServerURL)
	fmt.Fprintf(w, "hosts_file:\t%s\n", st.HostsFile)
	fmt.Fprintf(w, "version:\t%d\n", st.Version)
	synced := "-"
	if !st.SyncedAt.IsZero() {
		synced = st.SyncedAt.Local().Format(time.RFC3339)
	}
	fmt.Fprintf(w, "synced_at:\t%s\n", synced)
	fmt.Fprintf(w, "connected:\t%v\n", st.Connected)
	if st.LastError != "" {
		fmt.Fprintf(w, "last_error:\t%s\n", st.LastError)
	}
	_ = w.Flush()
}

func printUsage() {
	fmt.Fprintf(os.Stderr, `custom-dns client

Usage:
  custom-dns serve [-config path] [-socket path]   Run background sync daemon
  custom-dns sync                                 Trigger a manual sync
  custom-dns status                               Show latest sync version/time
  custom-dns start                                Start the OS background service
  custom-dns stop                                 Stop the daemon / OS service
  custom-dns tray                                 Run Windows system tray (Windows only)

`)
}

func fatal(err error) {
	fmt.Fprintf(os.Stderr, "error: %v\n", err)
	os.Exit(1)
}
