package main

// Finishing an offline install (roadmap M2.3): take the installer out and turn
// the network back on, which an offline install keeps off so its installer
// downloads no update (`reims-ctl create --help`, upstream 3731afd).

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/Nwflower/reims-go/internal/driver/reims"
	"github.com/Nwflower/reims-go/internal/host"
	"github.com/Nwflower/reims-go/internal/i18n"
	"github.com/Nwflower/reims-go/internal/installer"
	rt "github.com/Nwflower/reims-go/internal/runtime"
	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// recoveryPickerMarkerFile tracks OpenCore ShowPicker state managed by
// reims-go's recovery-mode toggle inside the VM directory:
//   - "want":    EnterRecovery ran while VM was running; apply --boot-selection=true before next start.
//   - "on":      --boot-selection=true is active on opencore.qcow2.
//   - "restore": FinishInstall ran while VM was running; apply --boot-selection=false before next start.
//   - "":        Normal direct boot (file absent).
const recoveryPickerMarkerFile = ".reims-go-recovery-picker"

func recoveryPickerMarker(vmDir string) string {
	if vmDir == "" {
		return ""
	}
	return filepath.Join(vmDir, recoveryPickerMarkerFile)
}

func readRecoveryPickerMarker(vmDir string) string {
	p := recoveryPickerMarker(vmDir)
	if p == "" {
		return ""
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func writeRecoveryPickerMarker(vmDir, state string) {
	p := recoveryPickerMarker(vmDir)
	if p == "" {
		return
	}
	if state == "" {
		_ = os.Remove(p)
		return
	}
	_ = os.WriteFile(p, []byte(state), 0o644)
}

func isRecoveryModeActive(d reims.VMDetail) bool {
	if d.HasInstaller {
		return true
	}
	m := readRecoveryPickerMarker(d.Directory)
	return m == "on" || m == "want"
}

func (a *App) activeRuntimeHasPatch(substr string) bool {
	a.mu.Lock()
	cfgCopy := *a.cfg
	a.mu.Unlock()
	active, err := rt.ResolveActive(&cfgCopy)
	if err != nil || active == nil {
		return false
	}
	needle := strings.ToLower(substr)
	for _, p := range active.Manifest.Patches {
		if strings.Contains(strings.ToLower(p.Name), needle) {
			return true
		}
	}
	return false
}

// applyProbedWHPXCompat pre-applies `-machine kernel-irqchip=off` on Windows 11
// builds where WHvPartitionPropertyCodeNestedVirtualization is probed as
// unsupported (e.g. hr=0x80370302) AND the active runtime lacks
// qemu-whpx-nested-virt-nonfatal.patch, avoiding a noisy first-start crash & retry.
func (a *App) applyProbedWHPXCompat(c *reims.Client, name string, rep host.Report, cur *reims.VMDetail) {
	if rep.NeedsColdRebootWorkaround || !rep.WHPXCaps.KernelIrqchipAvailable || rep.WHPXCaps.NestedVirtProperty {
		return
	}
	if a.activeRuntimeHasPatch("nested-virt-nonfatal") {
		return
	}
	if reims.HasKernelIrqchipArg(cur.ExtraArgs) {
		return
	}
	merged := reims.MergeKernelIrqchipOffArgs(cur.ExtraArgs)
	if err := c.Set(context.Background(), reims.SetOpts{Name: name, ExtraArgs: &merged}, io.Discard, io.Discard); err != nil {
		return
	}
	cur.ExtraArgs = merged
	a.mu.Lock()
	loc := a.cfg.Locale
	a.mu.Unlock()
	code := rep.WHPXCaps.NestedVirtProbeError
	if code == "" {
		code = "unsupported"
	}
	if loc == i18n.ZhCN {
		a.emitLog(name, fmt.Sprintf("[兼容] 当前 Windows 不支持嵌套虚拟化属性（%s），已自动启用 kernel-irqchip=off", code))
	} else {
		a.emitLog(name, fmt.Sprintf("[compat] Host rejects nested-virtualization property (%s); enabled kernel-irqchip=off automatically", code))
	}
}

// syncOfflineHelper prepares and attaches the REIMSHELP HFS+ helper disk when a
// VM boots with an offline installer attached, or strips it once ejected.
func (a *App) syncOfflineHelper(c *reims.Client, name string, cur *reims.VMDetail) {
	ctx := context.Background()
	if cur.HasInstaller && reims.IsOfflineInstallerPath(cur.InstallerPath) {
		a.mu.Lock()
		cacheDir := a.cfg.XDGCacheDir()
		a.mu.Unlock()
		a.emitLog(name, "Preparing offline install helper disk (REIMSHELP)...")
		helperPath, err := installer.EnsureOfflineHelperImage(cacheDir, cur.InstallerPath)
		if err != nil {
			a.emitLog(name, "Warning: offline install helper disk skipped: "+err.Error())
			return
		}
		merged := reims.MergeOfflineHelperArgs(cur.ExtraArgs, helperPath)
		if merged != cur.ExtraArgs {
			if err := c.Set(ctx, reims.SetOpts{Name: name, ExtraArgs: &merged}, io.Discard, io.Discard); err != nil {
				a.emitLog(name, "Warning: could not attach REIMSHELP disk: "+err.Error())
				return
			}
			cur.ExtraArgs = merged
		}
		return
	}
	stripped := reims.StripOfflineHelperArgs(cur.ExtraArgs)
	if stripped != cur.ExtraArgs {
		if err := c.Set(ctx, reims.SetOpts{Name: name, ExtraArgs: &stripped}, io.Discard, io.Discard); err == nil {
			cur.ExtraArgs = stripped
		}
	}
}

// syncRecoveryBootPicker reconciles OpenCore's ShowPicker flag when a VM was
// switched into or out of recovery mode while running (update-opencore requires
// a stopped VM: upstream 3731afd opencore.rs:400-402).
func (a *App) syncRecoveryBootPicker(c *reims.Client, name string, cur *reims.VMDetail) {
	marker := readRecoveryPickerMarker(cur.Directory)
	if marker == "" {
		return
	}
	ctx := context.Background()
	w := &logWriter{emit: func(line string) { a.emitLog(name, line) }}
	switch marker {
	case "want":
		a.emitLog(name, "Enabling OpenCore boot picker for recovery mode...")
		if err := c.UpdateOpenCore(ctx, name, true, w, w); err != nil {
			a.emitLog(name, "Warning: could not enable OpenCore boot picker: "+err.Error())
			return
		}
		writeRecoveryPickerMarker(cur.Directory, "on")
		a.replaySavedGuestLang(ctx, name, cur.Directory)
	case "restore":
		a.emitLog(name, "Restoring OpenCore direct boot after exiting recovery mode...")
		if err := c.UpdateOpenCore(ctx, name, false, w, w); err != nil {
			a.emitLog(name, "Warning: could not disable OpenCore boot picker: "+err.Error())
			return
		}
		writeRecoveryPickerMarker(cur.Directory, "")
		a.replaySavedGuestLang(ctx, name, cur.Directory)
	}
}

func (a *App) pickCachedRecoveryInstaller() (string, error) {
	ic, err := a.installerClient()
	if err != nil {
		return "", err
	}
	items, err := ic.ListCached()
	if err != nil {
		return "", err
	}
	// ListCached sorts ascending by name; walk in reverse so newer versions win.
	// Prefer complete offline installers, then online installers, then other .img/.dmg.
	for _, wantKind := range []string{"offline", "online", "other"} {
		for i := len(items) - 1; i >= 0; i-- {
			it := items[i]
			if it.Partial || it.Kind != wantKind {
				continue
			}
			lower := strings.ToLower(it.Name)
			if wantKind == "other" && !strings.HasSuffix(lower, ".img") && !strings.HasSuffix(lower, ".dmg") {
				continue
			}
			return it.Path, nil
		}
	}
	return "", nil
}

func (a *App) isVMRunning(ctx context.Context, c *reims.Client, name string, d reims.VMDetail) bool {
	if d.State == "running" {
		return true
	}
	if list, err := c.List(ctx); err == nil {
		for _, vm := range list {
			if vm.Name == name && vm.State == "running" {
				return true
			}
		}
	}
	return false
}

// EnterRecovery enables OpenCore's boot picker (--boot-selection=true) so the
// VM can boot macOS's built-in Recovery volume without needing an external
// installer image (upstream reims-util 7867384 sets HideAuxiliary=false).
// If the VM is running, the change is queued for the next start/restart.
func (a *App) EnterRecovery(name string) error {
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

	if a.isVMRunning(ctx, c, name, d) {
		marker := readRecoveryPickerMarker(d.Directory)
		if marker != "on" {
			writeRecoveryPickerMarker(d.Directory, "want")
			a.mu.Lock()
			a.pendingChanges[name] = append(a.pendingChanges[name], PendingChange{
				Field: "recovery",
				From:  "off",
				To:    "on",
			})
			a.mu.Unlock()
		}
		a.emitLog(name, "Recovery mode scheduled for "+name+": OpenCore boot picker will open on next start")
	} else {
		a.emitLog(name, "Enabling OpenCore boot picker for recovery mode...")
		if err := c.UpdateOpenCore(ctx, name, true, w, w); err != nil {
			return err
		}
		writeRecoveryPickerMarker(d.Directory, "on")
		a.replaySavedGuestLang(ctx, name, d.Directory)
		a.emitLog(name, "Recovery mode enabled for "+name+" (pick Recovery in OpenCore boot menu)")
	}
	if a.ctx != nil {
		wailsRuntime.EventsEmit(a.ctx, "reims:state-changed", true)
	}
	return nil
}

// AttachInstaller attaches an installer/recovery image to the VM for its next
// start (`reims-ctl insert NAME PATH`). When installerPath is empty, the newest
// complete cached installer in the installers directory is used. Returns the
// attached file's base name.
func (a *App) AttachInstaller(name, installerPath string) (string, error) {
	c, err := a.client()
	if err != nil {
		return "", err
	}
	d, err := a.GetVMDetail(name)
	if err != nil {
		return "", err
	}
	path := strings.TrimSpace(installerPath)
	if path == "" {
		path, err = a.pickCachedRecoveryInstaller()
		if err != nil {
			return "", err
		}
		if path == "" {
			return "", errors.New("no cached installer image found")
		}
	}
	w := &logWriter{emit: func(line string) { a.emitLog(name, line) }}
	ctx := context.Background()

	base := filepath.Base(path)
	a.emitLog(name, "Attaching installer image to "+name+": "+base)
	if err := c.Insert(ctx, name, path, w, w); err != nil {
		return "", err
	}
	if a.isVMRunning(ctx, c, name, d) {
		a.mu.Lock()
		a.pendingChanges[name] = append(a.pendingChanges[name], PendingChange{
			Field: "installer",
			From:  "ejected",
			To:    "attached",
		})
		a.mu.Unlock()
	}
	if a.ctx != nil {
		wailsRuntime.EventsEmit(a.ctx, "reims:state-changed", true)
	}
	return base, nil
}

// DownloadAndAttachOnlineRecovery downloads Apple's ~1 GB online recovery image
// (`reims-util online-installer`) in a background task and attaches it to the
// VM via `reims-ctl insert` as soon as it finishes.
func (a *App) DownloadAndAttachOnlineRecovery(name, version string) (string, error) {
	ic, err := a.installerClient()
	if err != nil {
		return "", err
	}
	if _, err := a.GetVMDetail(name); err != nil {
		return "", err
	}
	for _, t := range tasks.list() {
		if t.Kind == "recovery-download" && t.Status == TaskRunning && t.Subject == name {
			return t.ID, nil
		}
	}
	v := strings.TrimSpace(version)
	if v == "" {
		v = "latest"
	}
	a.ensureTaskEmitter()
	base := a.ctx
	if base == nil {
		base = context.Background()
	}
	ctx, cancel := context.WithCancel(base)
	id := tasks.start("recovery-download", name, "", cancel)
	a.emitLog(name, "Downloading Apple online recovery image (~1 GB) for "+name+"...")
	go func() {
		defer cancel()
		res, err := ic.DownloadOnline(ctx, v, func(u installer.Update) {
			switch u.Kind {
			case installer.KindStep, installer.KindNote:
				a.emitLog(name, u.Message)
			}
			tasks.update(id, u)
		})
		if err != nil {
			if ctx.Err() != nil {
				a.emitLog(name, "Online recovery download paused; starting again continues where it stopped")
				tasks.finish(id, "", context.Canceled)
			} else {
				a.emitLog(name, "Online recovery download error: "+err.Error())
				tasks.finish(id, "", err)
			}
			return
		}
		tasks.update(id, installer.Update{
			Kind:    installer.KindStep,
			Step:    "attaching online recovery image",
			Message: "attaching online recovery image",
			Percent: -1,
		})
		attached, err := a.AttachInstaller(name, res.Image)
		if err != nil {
			a.emitLog(name, "Failed to attach online recovery image: "+err.Error())
			tasks.finish(id, "", err)
			return
		}
		a.emitLog(name, "Online recovery image attached: "+attached)
		tasks.finish(id, attached, nil)
	}()
	return id, nil
}

// FinishInstall exits recovery mode: ejects any attached installer, removes
// REIMSHELP, enables the network if off, and restores OpenCore direct boot
// (--boot-selection=false) if recovery mode enabled the boot picker.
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
	stripped := reims.StripOfflineHelperArgs(d.ExtraArgs)
	setOpts := reims.SetOpts{Name: name}
	needSet := false
	upgradedNVMe := false
	if !d.Network {
		on := true
		setOpts.Network = &on
		needSet = true
		a.emitLog(name, "Turning the network on for "+name+"...")
	}
	if d.HasInstaller && strings.EqualFold(d.DiskController, "ahci") {
		setOpts.DiskController = "nvme"
		needSet = true
		upgradedNVMe = true
		a.emitLog(name, "Upgrading disk controller for "+name+" from SATA/AHCI to NVMe...")
	}
	if stripped != d.ExtraArgs {
		setOpts.ExtraArgs = &stripped
		needSet = true
	}
	if needSet {
		if err := c.Set(ctx, setOpts, w, w); err != nil {
			return err
		}
	}

	running := a.isVMRunning(ctx, c, name, d)
	marker := readRecoveryPickerMarker(d.Directory)
	if running {
		var diffs []PendingChange
		if d.HasInstaller {
			diffs = append(diffs, PendingChange{Field: "installer", From: "attached", To: "ejected"})
		}
		if !d.Network {
			diffs = append(diffs, PendingChange{Field: "network", From: "off", To: "on"})
		}
		if upgradedNVMe {
			diffs = append(diffs, PendingChange{Field: "disk_controller", From: "ahci", To: "nvme"})
		}
		switch marker {
		case "want":
			writeRecoveryPickerMarker(d.Directory, "")
		case "on":
			writeRecoveryPickerMarker(d.Directory, "restore")
			diffs = append(diffs, PendingChange{Field: "recovery", From: "on", To: "off"})
		}
		if len(diffs) > 0 {
			a.mu.Lock()
			a.pendingChanges[name] = append(a.pendingChanges[name], diffs...)
			a.mu.Unlock()
		}
	} else {
		if marker == "on" || marker == "restore" {
			a.emitLog(name, "Restoring OpenCore direct boot after exiting recovery mode...")
			if err := c.UpdateOpenCore(ctx, name, false, w, w); err != nil {
				a.emitLog(name, "Warning: could not disable OpenCore boot picker: "+err.Error())
			} else {
				writeRecoveryPickerMarker(d.Directory, "")
				a.replaySavedGuestLang(ctx, name, d.Directory)
			}
		} else if marker != "" {
			writeRecoveryPickerMarker(d.Directory, "")
		}
	}
	a.emitLog(name, "Exited recovery mode")
	if a.ctx != nil {
		wailsRuntime.EventsEmit(a.ctx, "reims:state-changed", true)
	}
	return nil
}

// UpgradeDiskToNVMe switches an existing installed VM from legacy SATA/AHCI to
// NVMe via `reims-ctl set --disk-controller nvme` (applies at next start if running).
func (a *App) UpgradeDiskToNVMe(name string) error {
	c, err := a.client()
	if err != nil {
		return err
	}
	d, err := a.GetVMDetail(name)
	if err != nil {
		return err
	}
	if d.HasInstaller {
		return errors.New("exit recovery mode (eject installer) before switching disk controller")
	}
	if strings.EqualFold(d.DiskController, "nvme") {
		return nil
	}
	w := &logWriter{emit: func(line string) { a.emitLog(name, line) }}
	ctx := context.Background()
	a.emitLog(name, "Upgrading disk controller for "+name+" to NVMe...")
	if err := c.Set(ctx, reims.SetOpts{Name: name, DiskController: "nvme"}, w, w); err != nil {
		return err
	}
	if a.isVMRunning(ctx, c, name, d) {
		a.mu.Lock()
		a.pendingChanges[name] = append(a.pendingChanges[name], PendingChange{
			Field: "disk_controller",
			From:  d.DiskController,
			To:    "nvme",
		})
		a.mu.Unlock()
	}
	if a.ctx != nil {
		wailsRuntime.EventsEmit(a.ctx, "reims:state-changed", true)
	}
	return nil
}
