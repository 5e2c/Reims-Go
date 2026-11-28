package main

// Finishing an offline install (roadmap M2.3): take the installer out and turn
// the network back on, which an offline install keeps off so its installer
// downloads no update (`reims-ctl create --help`, upstream 3731afd).

import (
	"context"

	"github.com/Nwflower/reims-go/internal/driver/reims"
	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// FinishInstall ejects the installer and enables the network. Both changes
// apply at the VM's next start (a running VM keeps its installer until then:
// `reims-ctl eject --help`), so on a running VM they are listed as pending.
func (a *App) FinishInstall(name string) error {
	c, err := a.client()
	if err != nil {
		return err
	}
	d, err := a.GetVMDetail(name)
	if err != nil {
		return err
	}
	w := &logWriter{emit: func(line string) { a.emitLog(name, line) }}
	ctx := context.Background()

	if d.HasInstaller {
		a.emitLog(name, "Ejecting installer from "+name+"...")
		if err := c.Eject(ctx, name, w, w); err != nil {
			return err
		}
	}
	if !d.Network {
		on := true
		a.emitLog(name, "Turning the network on for "+name+"...")
		if err := c.Set(ctx, reims.SetOpts{Name: name, Network: &on}, w, w); err != nil {
			return err
		}
	}

	running := d.State == "running"
	if !running {
		if list, err := c.List(ctx); err == nil {
			for _, vm := range list {
				if vm.Name == name {
					running = vm.State == "running"
				}
			}
		}
	}
	if running {
		var diffs []PendingChange
		if d.HasInstaller {
			diffs = append(diffs, PendingChange{Field: "installer", From: "attached", To: "ejected"})
		}
		if !d.Network {
			diffs = append(diffs, PendingChange{Field: "network", From: "off", To: "on"})
		}
		a.mu.Lock()
		a.pendingChanges[name] = append(a.pendingChanges[name], diffs...)
		a.mu.Unlock()
	}
	a.emitLog(name, "Install finished: installer out, network on")
	if a.ctx != nil {
		wailsRuntime.EventsEmit(a.ctx, "reims:state-changed", true)
	}
	return nil
}
