package main

import (
	"context"
	"fmt"
	"os"

	"github.com/Nwflower/reims-go/internal/config"
	"github.com/Nwflower/reims-go/internal/host"
	"github.com/Nwflower/reims-go/internal/vmstart"
)

// startVM runs the same checks and preparation as the GUI's StartVM
// (internal/vmstart), then pins QEMU to P-cores once it runs. Guest Tools and
// the Win10 cold-reboot watcher are left out: both need the GUI process to
// keep running after the VM starts.
func startVM(ctx context.Context, cfg *config.Config, prep *vmstart.Prep, name string) error {
	rep := host.Inspect(cfg.DataRoot)
	d, err := prep.Client.Show(ctx, name)
	if err != nil {
		return err
	}
	if d.State == "running" {
		// Preparation rewrites extra-args and the OpenCore image; never under a live VM.
		return fmt.Errorf("%s is already running", name)
	}
	if err := prep.CheckMemory(d.Memory, rep); err != nil {
		return err
	}
	prep.Prepare(ctx, name, rep, &d)
	if err := prep.Client.StartWithCompat(ctx, name, os.Stdout, os.Stderr, func(msg string) {
		fmt.Fprintln(os.Stderr, msg)
	}); err != nil {
		return err
	}
	if !cfg.AutoPinPCores || !rep.HasHybridCores || rep.PCoreMask == 0 {
		return nil
	}
	vms, err := prep.Client.List(ctx)
	if err != nil {
		return nil
	}
	for _, vm := range vms {
		if vm.Name == name && vm.State == "running" && vm.PID != nil && *vm.PID > 0 {
			fmt.Fprintln(os.Stderr, vmstart.PinQEMU(cfg.Locale, rep, *vm.PID, d.CPUs))
		}
	}
	return nil
}
