package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/Nwflower/reims-go/internal/config"
	"github.com/Nwflower/reims-go/internal/driver/reims"
	"github.com/Nwflower/reims-go/internal/host"
	"github.com/Nwflower/reims-go/internal/i18n"
	"github.com/Nwflower/reims-go/internal/qmp"
	"github.com/Nwflower/reims-go/internal/vmstart"
)

func suspendVM(ctx context.Context, cfg *config.Config, prep *vmstart.Prep, name string) error {
	loc := cfg.Locale
	if !prep.Runtime.Manifest.HasCapability("vm-suspend") {
		return i18n.NewCodedError(loc, "E_SUSPEND_UNSUPPORTED_RUNTIME", "err.suspend.unsupported_runtime", nil, nil)
	}
	d, err := prep.Client.Show(ctx, name)
	if err != nil {
		return err
	}
	if d.State != "running" {
		return i18n.NewCodedError(loc, "E_SUSPEND_NOT_RUNNING", "err.suspend.not_running", i18n.Vars{"name": name}, nil)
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
	var oldPID int
	if vms, lerr := prep.Client.List(ctx); lerr == nil {
		for _, vm := range vms {
			if vm.Name == name && vm.PID != nil && *vm.PID > 0 {
				oldPID = *vm.PID
				break
			}
		}
	}

	tmpPath := reims.SuspendStatePath(d.Directory) + ".tmp"
	_ = os.Remove(tmpPath)
	fmt.Fprintf(os.Stderr, "Suspending %s to %s...\n", name, reims.SuspendStateFileName)
	if err := qmp.SuspendToFile(ctx, d.Directory, tmpPath, nil); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if oldPID > 0 {
		waitCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
		_ = host.WaitProcessExit(waitCtx, uint32(oldPID), "qemu-system-x86_64.exe")
		cancel()
	}
	st, err := os.Stat(tmpPath)
	if err != nil || st.Size() <= 0 {
		_ = os.Remove(tmpPath)
		if err != nil {
			return err
		}
		return fmt.Errorf("suspend snapshot is empty after save")
	}
	finalPath := reims.SuspendStatePath(d.Directory)
	_ = os.Remove(finalPath)
	if err := os.Rename(tmpPath, finalPath); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := reims.WriteSuspendInfo(d.Directory, reims.BuildSuspendInfo(d, prep.Runtime, st.Size())); err != nil {
		_ = reims.RemoveSuspendState(d.Directory)
		return err
	}
	fmt.Printf("Suspended %s (%.2f GiB saved)\n", name, float64(st.Size())/float64(1<<30))
	return nil
}

func resumeVM(ctx context.Context, cfg *config.Config, prep *vmstart.Prep, name string) error {
	loc := cfg.Locale
	if !prep.Runtime.Manifest.HasCapability("vm-suspend") {
		return i18n.NewCodedError(loc, "E_SUSPEND_UNSUPPORTED_RUNTIME", "err.suspend.unsupported_runtime", nil, nil)
	}
	rep := host.Inspect(cfg.DataRoot)
	d, err := prep.Client.Show(ctx, name)
	if err != nil {
		return err
	}
	if d.State == "running" {
		return fmt.Errorf("%s", i18n.T(loc, "vm.already_running", name))
	}
	if !reims.HasSuspendState(d.Directory) {
		return i18n.NewCodedError(loc, "E_SUSPEND_NOT_FOUND", "err.suspend.not_found", i18n.Vars{"name": name}, nil)
	}
	meta, err := reims.ReadSuspendInfo(d.Directory)
	if err != nil {
		return err
	}
	if diffs := reims.ValidateSuspendCompatibility(*meta, d, prep.Runtime); len(diffs) > 0 {
		return i18n.NewCodedError(loc, "E_SUSPEND_INCOMPATIBLE", "err.suspend.incompatible", i18n.Vars{
			"diffs": strings.Join(diffs, ", "),
		}, nil)
	}
	if err := prep.CheckWHPX(rep); err != nil {
		return err
	}
	if err := prep.CheckMemory(d.Memory, rep); err != nil {
		return err
	}

	origExtraArgs := reims.StripIncomingDeferArgs(d.ExtraArgs)
	incomingArgs := reims.MergeIncomingDeferArgs(origExtraArgs)
	if err := prep.Client.Set(ctx, reims.SetOpts{Name: name, ExtraArgs: &incomingArgs}, io.Discard, io.Discard); err != nil {
		return err
	}
	restored := false
	restoreExtra := func() {
		if restored {
			return
		}
		restored = true
		_ = prep.Client.Set(context.Background(), reims.SetOpts{Name: name, ExtraArgs: &origExtraArgs}, io.Discard, io.Discard)
	}
	defer restoreExtra()

	fmt.Fprintf(os.Stderr, "Resuming %s from %s...\n", name, reims.SuspendStateFileName)
	startAt := time.Now()
	if err := prep.Client.Start(ctx, name, os.Stdout, os.Stderr); err != nil {
		restoreExtra()
		return err
	}
	restoreExtra()

	if err := qmp.ResumeFromFile(ctx, d.Directory, reims.SuspendStatePath(d.Directory), nil); err != nil {
		if qerr := qmp.QuitVM(context.Background(), d.Directory); qerr != nil {
			_ = prep.Client.StopForce(context.Background(), name, io.Discard, io.Discard)
		}
		return err
	}
	_ = reims.RemoveSuspendState(d.Directory)

	if vms, lerr := prep.Client.List(ctx); lerr == nil {
		for _, vm := range vms {
			if vm.Name == name && vm.State == "running" && vm.PID != nil && *vm.PID > 0 {
				vmDir := vm.Dir
				if vmDir == "" {
					vmDir = d.Directory
				}
				if line, _ := vmstart.ApplyVMAffinity(cfg.Locale, rep, vmDir, cfg.AutoPinPCores, *vm.PID, d.CPUs, false); line != "" {
					fmt.Fprintln(os.Stderr, line)
				}
			}
		}
	}
	fmt.Printf("Resumed %s in %.1fs\n", name, time.Since(startAt).Seconds())
	return nil
}

func discardSuspendVM(ctx context.Context, cfg *config.Config, prep *vmstart.Prep, name string) error {
	loc := cfg.Locale
	d, err := prep.Client.Show(ctx, name)
	if err != nil {
		return err
	}
	if d.State == "running" {
		return i18n.NewCodedError(loc, "E_SUSPEND_DISCARD_RUNNING", "err.suspend.discard_running", i18n.Vars{"name": name}, nil)
	}
	if err := reims.RemoveSuspendState(d.Directory); err != nil {
		return err
	}
	fmt.Printf("Discarded suspend state for %s\n", name)
	return nil
}
