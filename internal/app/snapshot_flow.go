package app

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Nwflower/reims-go/internal/driver/reims"
	rt "github.com/Nwflower/reims-go/internal/runtime"
	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// ListSnapshots returns all internal qcow2 restore points for a VM, newest first.
func (a *App) ListSnapshots(name string) ([]reims.DiskSnapshot, error) {
	a.mu.Lock()
	cfgCopy := *a.cfg
	a.mu.Unlock()
	active, err := rt.ResolveActive(&cfgCopy)
	if err != nil {
		return nil, err
	}
	d, err := a.GetVMDetail(name)
	if err != nil {
		return nil, err
	}
	diskPath := resolveVMDiskPath(d)
	if diskPath == "" || !strings.EqualFold(filepath.Ext(diskPath), ".qcow2") {
		return nil, nil
	}
	env := rt.BuildChildEnv(&cfgCopy, *active)
	snaps, err := reims.ListDiskSnapshots(a.baseCtx(), active.QemuImgPath(), env, diskPath)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(snaps, func(i, j int) bool {
		return snaps[i].CreatedAt > snaps[j].CreatedAt
	})
	return snaps, nil
}

// CreateSnapshot creates a named offline restore point inside a stopped VM's qcow2 disk.
func (a *App) CreateSnapshot(name, snapName string) error {
	return a.runSnapshotOp(name, "-c", snapName, "Created restore point")
}

// RestoreSnapshot rolls back a stopped VM's qcow2 disk to the named restore point.
func (a *App) RestoreSnapshot(name, snapName string) error {
	return a.runSnapshotOp(name, "-a", snapName, "Restored restore point")
}

// DeleteSnapshot removes a named restore point from a stopped VM's qcow2 disk.
func (a *App) DeleteSnapshot(name, snapName string) error {
	return a.runSnapshotOp(name, "-d", snapName, "Deleted restore point")
}

func (a *App) runSnapshotOp(name, flag, snapName, verb string) error {
	a.mu.Lock()
	cfgCopy := *a.cfg
	a.mu.Unlock()
	active, err := rt.ResolveActive(&cfgCopy)
	if err != nil {
		return err
	}
	c := reims.NewClient(&cfgCopy, *active)
	ctx := a.baseCtx()

	d, err := a.GetVMDetail(name)
	if err != nil {
		return err
	}
	if a.isVMRunning(ctx, c, name, d) {
		return fmt.Errorf("stop %s before managing restore points", name)
	}
	diskPath := resolveVMDiskPath(d)
	if diskPath == "" {
		return fmt.Errorf("VM %s has no disk path", name)
	}
	if !strings.EqualFold(filepath.Ext(diskPath), ".qcow2") {
		return fmt.Errorf("restore points are only supported on .qcow2 disks")
	}
	env := rt.BuildChildEnv(&cfgCopy, *active)
	if err := reims.RunDiskSnapshot(ctx, active.QemuImgPath(), env, flag, snapName, diskPath); err != nil {
		return err
	}
	a.emitLog(name, fmt.Sprintf("%s %q", verb, strings.TrimSpace(snapName)))
	if a.ctx != nil {
		wailsRuntime.EventsEmit(a.ctx, "reims:state-changed", true)
	}
	return nil
}
