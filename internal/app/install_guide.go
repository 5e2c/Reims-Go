package app

import (
	"context"
	"fmt"

	"github.com/Nwflower/reims-go/internal/driver/reims"
	"github.com/Nwflower/reims-go/internal/i18n"
	"github.com/Nwflower/reims-go/internal/installguide"
	"github.com/Nwflower/reims-go/internal/vmstart"
	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

type activeGuide struct {
	pid    int
	unfold chan struct{}
	cancel context.CancelFunc
}

func (a *App) guidePreferences() (i18n.Locale, installguide.Theme) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cfg.Locale, a.themeMode
}

func (a *App) bindGuideEvents(ctx context.Context) {
	wailsRuntime.EventsOn(ctx, "reims:theme", func(data ...any) {
		if len(data) != 1 {
			return
		}
		raw, _ := data[0].(string)
		theme := installguide.Theme(raw)
		if theme == installguide.ThemeLight || theme == installguide.ThemeDark {
			a.mu.Lock()
			a.themeMode = theme
			a.mu.Unlock()
		}
	})
}

func (a *App) cancelStoppedGuides(running map[int]bool) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	changed := false
	for name, guide := range a.activeGuides {
		if !running[guide.pid] {
			guide.cancel()
			delete(a.activeGuides, name)
			changed = true
		}
	}
	return changed
}

func (a *App) unfoldInstallGuide(name string, pid int) {
	a.mu.Lock()
	entry := a.activeGuides[name]
	a.mu.Unlock()
	if entry == nil || entry.pid != pid {
		return
	}
	select {
	case entry.unfold <- struct{}{}:
	default:
	}
}

// A queued recovery picker ("want") applies at the next boot. The guide
// describes the running boot, including one already running when the app opens.
func installGuideKind(d reims.VMDetail) (installguide.Kind, bool) {
	if d.HasInstaller {
		if reims.IsOfflineInstallerPath(d.InstallerPath) {
			return installguide.Offline, true
		}
		return installguide.Online, true
	}
	return installguide.BuiltIn, vmstart.ReadRecoveryMarker(d.Directory) == "on"
}

func (a *App) startInstallGuide(ctx context.Context, g installguide.Guide, d reims.VMDetail) {
	ctx, cancel := context.WithCancel(ctx)
	entry := &activeGuide{pid: int(g.PID), unfold: make(chan struct{}, 1), cancel: cancel}
	a.mu.Lock()
	if prev := a.activeGuides[g.Name]; prev != nil {
		prev.cancel()
	}
	a.activeGuides[g.Name] = entry
	a.mu.Unlock()

	g.Unfold = entry.unfold
	go func() {
		defer cancel()
		a.runInstallGuide(ctx, g, d)
		a.mu.Lock()
		removed := a.activeGuides[g.Name] == entry
		if removed {
			delete(a.activeGuides, g.Name)
		}
		a.mu.Unlock()
		if removed && a.ctx != nil {
			wailsRuntime.EventsEmit(a.ctx, "reims:state-changed", true)
		}
	}()
}

func (a *App) runInstallGuide(ctx context.Context, g installguide.Guide, d reims.VMDetail) {
	name, pid := g.Name, int(g.PID)
	g.CurrentPreferences = a.guidePreferences
	if d.Graphics == "vmware-svga" {
		g.ReleaseKeys = "Ctrl+Alt+G"
	} else if d.Capture {
		g.ReleaseKeys = "Ctrl+Alt+Win"
	}
	// The panel may have been open across a shutdown. Re-list instead of
	// using the poll cache before acting on a VM addressed by name.
	checkBoot := func() error {
		vms, err := a.listVMsInternal(ctx)
		if err != nil {
			return err
		}
		for _, vm := range vms {
			if vm.Name == name && vm.State == "running" && vm.PID != nil && *vm.PID == pid {
				return ctx.Err()
			}
		}
		if loc, _ := a.guidePreferences(); loc == i18n.ZhCN {
			return fmt.Errorf("虚拟机 %s 的运行状态已改变", name)
		}
		return fmt.Errorf("the running instance of %s has changed", name)
	}
	g.TypeText = func(text string) error {
		if err := checkBoot(); err != nil {
			return err
		}
		_, err := a.TypeText(name, text)
		return err
	}
	g.FinishRecovery = func() error {
		if err := checkBoot(); err != nil {
			return err
		}
		return a.FinishInstall(name)
	}
	g.AttachImage = func(path string) error {
		if err := checkBoot(); err != nil {
			return err
		}
		_, err := a.AttachInstaller(name, path)
		return err
	}
	g.LogError = func(err error) { a.emitLog(name, "Installation guide: "+err.Error()) }
	g.AttachTools = func() error {
		if err := checkBoot(); err != nil {
			return err
		}
		return a.AttachGuestTools(name)
	}
	g.Restart = func() error {
		if err := checkBoot(); err != nil {
			return err
		}
		stopped, err := a.restartVM(name)
		if stopped && err != nil {
			// The guest window has closed, so report start failures via the tray.
			title := "Could not restart VM: " + name
			if loc, _ := a.guidePreferences(); loc == i18n.ZhCN {
				title = "未能重启虚拟机：" + name
			}
			a.emitLog(name, title+": "+err.Error())
			a.mu.Lock()
			tm := a.trayMgr
			a.mu.Unlock()
			if tm != nil {
				tm.Notify(title, err.Error(), true)
			}
		}
		return err
	}
	if err := installguide.Run(ctx, g); err != nil {
		g.LogError(err)
	}
}
