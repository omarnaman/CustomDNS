//go:build windows

package tray

import (
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/getlantern/systray"

	"github.com/onaman/custom_dns/internal/client/ipc"
	"github.com/onaman/custom_dns/internal/client/sync"
	"github.com/onaman/custom_dns/internal/client/winsvc"
)

// Run starts the Windows system tray UI (blocking).
func Run() {
	systray.Run(onReady, onExit)
}

func onExit() {}

func onReady() {
	systray.SetTitle("Custom DNS")
	systray.SetTooltip("Custom DNS Sync")
	systray.SetIcon(defaultIcon)

	mSync := systray.AddMenuItem("Sync now", "Fetch latest DNS list and update hosts")
	mStatus := systray.AddMenuItem("Status", "Show latest sync version and timestamp")
	systray.AddSeparator()
	mStart := systray.AddMenuItem("Start service", "Start the Custom DNS Windows service")
	mStop := systray.AddMenuItem("Stop service", "Stop the Custom DNS Windows service")
	systray.AddSeparator()
	mQuit := systray.AddMenuItem("Quit tray", "Exit the tray application")

	go func() {
		for {
			select {
			case <-mSync.ClickedCh:
				resp, err := ipc.Call(ipc.DefaultSocketPath(), ipc.CmdSync)
				if err != nil {
					log.Printf("sync: %v", err)
					continue
				}
				if !resp.OK {
					log.Printf("sync failed: %s", resp.Error)
					continue
				}
				log.Printf("sync completed")
			case <-mStatus.ClickedCh:
				resp, err := ipc.Call(ipc.DefaultSocketPath(), ipc.CmdStatus)
				if err != nil {
					log.Printf("status: %v", err)
					continue
				}
				if !resp.OK {
					log.Printf("status failed: %s", resp.Error)
					continue
				}
				var st sync.Status
				if err := json.Unmarshal(resp.Payload, &st); err != nil {
					log.Printf("status decode: %v", err)
					continue
				}
				synced := "-"
				if !st.SyncedAt.IsZero() {
					synced = st.SyncedAt.Local().Format(time.RFC3339)
				}
				log.Printf("version=%d synced_at=%s connected=%v", st.Version, synced, st.Connected)
				systray.SetTooltip(fmt.Sprintf("Custom DNS — v%d @ %s", st.Version, synced))
			case <-mStart.ClickedCh:
				if err := StartService(); err != nil {
					log.Printf("start service: %v", err)
				}
			case <-mStop.ClickedCh:
				if err := StopService(); err != nil {
					log.Printf("stop service: %v", err)
				}
			case <-mQuit.ClickedCh:
				systray.Quit()
				return
			}
		}
	}()
}

// StartService starts the Windows service named CustomDNS.
func StartService() error {
	return winsvc.Start()
}

// StopService stops the Windows service named CustomDNS.
func StopService() error {
	// Try IPC first for a graceful stop.
	if _, err := ipc.Call(ipc.DefaultSocketPath(), ipc.CmdStop); err == nil {
		return nil
	}
	return winsvc.Stop()
}
