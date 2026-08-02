//go:build windows

package winsvc

import (
	"context"
	"fmt"

	"golang.org/x/sys/windows/svc"
)

// Name is the Windows service name registered by deploy/windows/install-service.bat.
const Name = "CustomDNS"

// IsService reports whether the current process was started by the SCM.
func IsService() bool {
	ok, err := svc.IsWindowsService()
	return err == nil && ok
}

// Run registers with the Service Control Manager and runs fn until stop/shutdown.
func Run(fn func(ctx context.Context) error) error {
	return svc.Run(Name, &handler{fn: fn})
}

type handler struct {
	fn func(ctx context.Context) error
}

func (h *handler) Execute(_ []string, r <-chan svc.ChangeRequest, changes chan<- svc.Status) (bool, uint32) {
	const accepted = svc.AcceptStop | svc.AcceptShutdown

	changes <- svc.Status{State: svc.StartPending}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)
	go func() {
		done <- h.fn(ctx)
	}()

	changes <- svc.Status{State: svc.Running, Accepts: accepted}

	for {
		select {
		case err := <-done:
			if err != nil {
				return true, 1
			}
			return false, 0
		case c := <-r:
			switch c.Cmd {
			case svc.Interrogate:
				changes <- c.CurrentStatus
			case svc.Stop, svc.Shutdown:
				changes <- svc.Status{State: svc.StopPending}
				cancel()
				err := <-done
				if err != nil && ctx.Err() == nil {
					return true, 1
				}
				return false, 0
			default:
				// Ignore pause/continue and other controls.
			}
		}
	}
}

// Start asks the SCM to start the CustomDNS service.
func Start() error {
	return control("start")
}

// Stop asks the SCM to stop the CustomDNS service.
func Stop() error {
	return control("stop")
}

func control(action string) error {
	// Use sc.exe explicitly; in PowerShell "sc" is Set-Content.
	out, err := runSC(action, Name)
	if err != nil {
		return fmt.Errorf("sc.exe %s %s: %w\n%s", action, Name, err, out)
	}
	return nil
}
