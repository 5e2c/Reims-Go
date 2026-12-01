package app

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/Nwflower/reims-go/internal/driver/reims"
	"github.com/Nwflower/reims-go/internal/host"
	"github.com/Nwflower/reims-go/internal/i18n"
	"github.com/Nwflower/reims-go/internal/plugin"
	"github.com/Nwflower/reims-go/internal/plugin/builtin"
	"github.com/Nwflower/reims-go/internal/qmp"
	"github.com/Nwflower/reims-go/internal/vmstart"
	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// enrichVMListStates overlays state="suspended" onto stopped VMs that have a
// complete suspend snapshot (suspend.vmstate + suspend.json) in their folder.
func enrichVMListStates(vms []reims.VMListItem) {
	for i := range vms {
		if vms[i].State == "stopped" && reims.HasSuspendState(vms[i].Dir) {
			vms[i].State = "suspended"
		}
	}
}

func (a *App) populateSuspendDetail(d *reims.VMDetail) {
	if d == nil || d.Directory == "" {
		return
	}
	if d.State == "stopped" && reims.HasSuspendState(d.Directory) {
		d.State = "suspended"
		if info, err := reims.ReadSuspendInfo(d.Directory); err == nil {
			d.SuspendInfo = info
		}
	}
}

func (a *App) isVMSuspended(d reims.VMDetail) bool {
	return d.State == "suspended" || (d.State == "stopped" && reims.HasSuspendState(d.Directory))
}

// SuspendVM pauses a running Intel VM, saves its RAM, CPU, device, and vGPU
// state to suspend.vmstate, and cleanly exits QEMU so the host can close
// Reims-Go or reboot Windows and later resume instantaneously.
func (a *App) SuspendVM(name string) error {
	loc := a.locale()
	prep, err := a.prep(name)
	if err != nil {
		return err
	}
	if !prep.Runtime.Manifest.HasCapability("vm-suspend") {
		return i18n.NewCodedError(loc, "E_SUSPEND_UNSUPPORTED_RUNTIME", "err.suspend.unsupported_runtime", nil, nil)
	}

	a.mu.Lock()
	if tr := a.transitions[name]; tr != "" {
		a.mu.Unlock()
		return i18n.NewCodedError(loc, "E_SUSPEND_BUSY", "err.suspend.busy", i18n.Vars{"name": name}, nil)
	}
	a.mu.Unlock()

	ctx := a.baseCtx()
	c := prep.Client
	d, err := c.Show(ctx, name)
	if err != nil {
		return err
	}
	if !a.isVMRunning(ctx, c, name, d) {
		return i18n.NewCodedError(loc, "E_SUSPEND_NOT_RUNNING", "err.suspend.not_running", i18n.Vars{"name": name}, nil)
	}
	if d.Directory == "" {
		return fmt.Errorf("VM %s has no directory", name)
	}
	if memGB, ok := reims.ParseSizeGB(d.Memory); ok {
		dirRep := host.Inspect(d.Directory)
		needGB := memGB + 1.0
		if dirRep.FreeDiskGB > 0 && dirRep.FreeDiskGB < needGB {
			return i18n.NewCodedError(loc, "E_SUSPEND_DISK_SPACE", "err.suspend.disk_space", i18n.Vars{
				"need":  fmt.Sprintf("%.1f", needGB),
				"avail": fmt.Sprintf("%.1f", dirRep.FreeDiskGB),
			}, nil)
		}
	}

	oldPID := a.cachedVMPID(name)
	a.cancelRebootWatcher(name)
	stopVMMonitor(name)

	a.mu.Lock()
	mgr := a.pluginMgr
	gt := a.guestTools
	a.transitions[name] = "suspending"
	a.mu.Unlock()
	if mgr != nil {
		mgr.Registry().Hooks().DispatchObserve(plugin.EventVMBeforeStop, plugin.VMEventPayload{
			VMName:   name,
			VMDir:    d.Directory,
			DriverID: builtin.IDDriverReimsMacOS,
		})
	}
	a.emitStateChanged()

	tmpPath := reims.SuspendStatePath(d.Directory) + ".tmp"
	_ = os.Remove(tmpPath)

	a.emitLog(name, fmt.Sprintf("Suspending %s to disk (%s)...", name, reims.SuspendStateFileName))
	lastPct := -1
	err = qmp.SuspendToFile(ctx, d.Directory, tmpPath, func(p qmp.MigrateProgress) {
		if p.Total > 0 {
			pct := int(p.Transferred * 100 / p.Total)
			if pct >= lastPct+25 || p.Status == "completed" {
				lastPct = pct
				a.emitLog(name, fmt.Sprintf("Suspend progress: %s (%d%%)", p.Status, pct))
			}
		}
	})
	if err != nil {
		_ = os.Remove(tmpPath)
		a.clearTransition(name)
		a.emitLog(name, "Suspend error: "+err.Error())
		a.wakePoll()
		a.emitStateChanged()
		return err
	}

	a.waitForVMProcessExit(ctx, oldPID, vmExitWaitTimeout)

	st, statErr := os.Stat(tmpPath)
	if statErr != nil || st.Size() <= 0 {
		_ = os.Remove(tmpPath)
		a.clearTransition(name)
		a.wakePoll()
		a.emitStateChanged()
		if statErr != nil {
			return fmt.Errorf("suspend snapshot missing after save: %w", statErr)
		}
		return fmt.Errorf("suspend snapshot is empty after save")
	}

	finalPath := reims.SuspendStatePath(d.Directory)
	_ = os.Remove(finalPath)
	if err := os.Rename(tmpPath, finalPath); err != nil {
		_ = os.Remove(tmpPath)
		a.clearTransition(name)
		a.wakePoll()
		a.emitStateChanged()
		return fmt.Errorf("finalize suspend snapshot: %w", err)
	}

	info := reims.BuildSuspendInfo(d, prep.Runtime, st.Size())
	if err := reims.WriteSuspendInfo(d.Directory, info); err != nil {
		_ = reims.RemoveSuspendState(d.Directory)
		a.clearTransition(name)
		a.wakePoll()
		a.emitStateChanged()
		return fmt.Errorf("write suspend metadata: %w", err)
	}

	if gt != nil {
		gt.UnregisterVM(name)
	}
	if mgr != nil {
		mgr.Registry().Hooks().DispatchObserve(plugin.EventVMAfterStop, plugin.VMEventPayload{
			VMName:   name,
			VMDir:    d.Directory,
			DriverID: builtin.IDDriverReimsMacOS,
		})
	}
	a.clearTransition(name)
	a.emitLog(name, fmt.Sprintf("Suspended %s (%.2f GiB saved)", name, float64(st.Size())/float64(1<<30)))
	a.wakePoll()
	a.emitStateChanged()
	return nil
}

// ResumeVM launches a fresh QEMU process in `-incoming defer` mode (via
// `reims-ctl set --extra-args`), restores the VM's RAM, CPU, devices, and vGPU
// state from suspend.vmstate, and resumes guest execution. On any restore
// failure, suspend.vmstate and suspend.json are preserved so the user can retry.
func (a *App) ResumeVM(name string) error {
	loc := a.locale()
	prep, err := a.prep(name)
	if err != nil {
		return err
	}
	if !prep.Runtime.Manifest.HasCapability("vm-suspend") {
		return i18n.NewCodedError(loc, "E_SUSPEND_UNSUPPORTED_RUNTIME", "err.suspend.unsupported_runtime", nil, nil)
	}

	a.mu.Lock()
	root := a.cfg.DataRoot
	if tr := a.transitions[name]; tr != "" {
		a.mu.Unlock()
		return i18n.NewCodedError(loc, "E_SUSPEND_BUSY", "err.suspend.busy", i18n.Vars{"name": name}, nil)
	}
	mgr := a.pluginMgr
	a.mu.Unlock()

	ctx := a.baseCtx()
	c := prep.Client
	d, err := c.Show(ctx, name)
	if err != nil {
		return err
	}
	if a.isVMRunning(ctx, c, name, d) {
		return fmt.Errorf("%s", i18n.T(loc, "vm.already_running", name))
	}
	if !reims.HasSuspendState(d.Directory) {
		return i18n.NewCodedError(loc, "E_SUSPEND_NOT_FOUND", "err.suspend.not_found", i18n.Vars{"name": name}, nil)
	}
	meta, err := reims.ReadSuspendInfo(d.Directory)
	if err != nil {
		return fmt.Errorf("read suspend metadata: %w", err)
	}
	if diffs := reims.ValidateSuspendCompatibility(*meta, d, prep.Runtime); len(diffs) > 0 {
		return i18n.NewCodedError(loc, "E_SUSPEND_INCOMPATIBLE", "err.suspend.incompatible", i18n.Vars{
			"diffs": strings.Join(diffs, ", "),
		}, nil)
	}

	rep := host.Inspect(root)
	if err := prep.CheckWHPX(rep); err != nil {
		a.emitLog(name, "Resume refused: "+err.Error())
		return err
	}
	if err := prep.CheckMemory(d.Memory, rep); err != nil {
		a.emitLog(name, "Resume refused: "+err.Error())
		return err
	}

	a.cancelRebootWatcher(name)

	if prep.Runtime.Manifest.HasCapability("win32-unicode-input") {
		if env := a.inputBridgeEnv(name, d.Directory); len(env) > 0 {
			c.Env = append(c.Env, env...)
		}
	}
	if prep.Runtime.Manifest.HasCapability("display-fixed-mode") &&
		host.ShouldUseFixedGuestMode(d.Borderless, d.Resolution, rep.PrimaryDisplay) {
		c.Env = append(c.Env, "REIMS_VGPU_WINDOW_FIXED_MODE=1")
	}

	origExtraArgs := reims.StripIncomingDeferArgs(d.ExtraArgs)
	incomingArgs := reims.MergeIncomingDeferArgs(origExtraArgs)
	if err := c.Set(ctx, reims.SetOpts{Name: name, ExtraArgs: &incomingArgs}, io.Discard, io.Discard); err != nil {
		return fmt.Errorf("prepare incoming extra-args: %w", err)
	}
	restoredExtra := false
	restoreExtra := func() {
		if restoredExtra {
			return
		}
		restoredExtra = true
		if rerr := c.Set(context.Background(), reims.SetOpts{Name: name, ExtraArgs: &origExtraArgs}, io.Discard, io.Discard); rerr != nil {
			a.emitLog(name, "Warning: could not restore extra-args after incoming launch: "+rerr.Error())
		}
	}
	defer restoreExtra()

	a.mu.Lock()
	a.transitions[name] = "resuming"
	a.mu.Unlock()
	a.emitStateChanged()

	startAt := time.Now()
	w := vmstart.LineWriter(func(line string) { a.emitLog(name, line) })
	a.emitLog(name, fmt.Sprintf("Resuming %s from %s...", name, reims.SuspendStateFileName))
	if err := c.Start(ctx, name, w, w); err != nil {
		restoreExtra()
		a.clearTransition(name)
		a.emitLog(name, "Resume launch error: "+err.Error())
		a.wakePoll()
		a.emitStateChanged()
		return err
	}
	restoreExtra()

	if err := qmp.ResumeFromFile(ctx, d.Directory, reims.SuspendStatePath(d.Directory), nil); err != nil {
		a.emitLog(name, "Resume snapshot error (suspend state preserved for retry): "+err.Error())
		// Clean up the paused incoming QEMU process without touching suspend.vmstate.
		if qerr := qmp.QuitVM(context.Background(), d.Directory); qerr != nil {
			_ = c.StopForce(context.Background(), name, io.Discard, io.Discard)
		}
		a.clearTransition(name)
		a.wakePoll()
		a.emitStateChanged()
		return err
	}

	if rerr := reims.RemoveSuspendState(d.Directory); rerr != nil {
		a.emitLog(name, "Warning: could not remove consumed suspend files: "+rerr.Error())
	}

	if mgr != nil {
		mgr.Registry().Hooks().DispatchObserve(plugin.EventVMAfterStart, plugin.VMEventPayload{
			VMName:   name,
			VMDir:    d.Directory,
			DriverID: builtin.IDDriverReimsMacOS,
		})
	}
	a.startVMMonitor(name, d, startAt)
	a.clearTransition(name)
	a.emitLog(name, fmt.Sprintf("Resumed %s in %.1fs", name, time.Since(startAt).Seconds()))
	a.wakePoll()
	a.emitStateChanged()
	return nil
}

// DiscardSuspend deletes a suspended VM's saved RAM/device snapshot so the VM
// returns to the ordinary stopped state (equivalent to powering off).
func (a *App) DiscardSuspend(name string) error {
	loc := a.locale()
	c, err := a.client()
	if err != nil {
		return err
	}
	a.mu.Lock()
	if tr := a.transitions[name]; tr != "" {
		a.mu.Unlock()
		return i18n.NewCodedError(loc, "E_SUSPEND_BUSY", "err.suspend.busy", i18n.Vars{"name": name}, nil)
	}
	a.mu.Unlock()

	ctx := a.baseCtx()
	d, err := c.Show(ctx, name)
	if err != nil {
		return err
	}
	if a.isVMRunning(ctx, c, name, d) {
		return i18n.NewCodedError(loc, "E_SUSPEND_DISCARD_RUNNING", "err.suspend.discard_running", i18n.Vars{"name": name}, nil)
	}
	if err := reims.RemoveSuspendState(d.Directory); err != nil {
		return err
	}
	a.emitLog(name, "Discarded suspend state for "+name)
	a.wakePoll()
	a.emitStateChanged()
	return nil
}

func (a *App) clearTransition(name string) {
	a.mu.Lock()
	delete(a.transitions, name)
	a.mu.Unlock()
}

func (a *App) emitStateChanged() {
	if a.ctx != nil {
		wailsRuntime.EventsEmit(a.ctx, "reims:state-changed", true)
	}
}
