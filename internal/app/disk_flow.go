package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/Nwflower/reims-go/internal/driver"
	"github.com/Nwflower/reims-go/internal/macos/reims"
	rt "github.com/Nwflower/reims-go/internal/runtime"
	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// ResizeVMDisk expands a stopped VM's virtual disk through its owning driver.
func (a *App) ResizeVMDisk(name, newSize string) (driver.DiskResizeResult, error) {
	return a.ResizeVMDiskWithDriver("", name, newSize)
}

func (a *App) ResizeVMDiskWithDriver(driverID, name, newSize string) (driver.DiskResizeResult, error) {
	a.mu.Lock()
	svc := a.lifecycleSvc
	a.mu.Unlock()
	if svc == nil {
		return a.resizeVMDiskLegacy(name, newSize)
	}
	ref := driver.VMRef{DriverID: driverID, Name: name}
	taskCtx, cancel := context.WithCancel(a.baseCtx())
	defer cancel()
	_, w, finishTask := a.ctlTaskWriterWithCancel("vm-disk-resize", ref.Key(), cancel)
	a.emitVMLogForDriver(driverID, name, fmt.Sprintf("Resizing disk for %s (%s)...", name, strings.TrimSpace(newSize)))
	res, err := svc.ResizeDisk(taskCtx, ref, newSize, w, w)
	if err != nil {
		finishTask(err)
		a.emitVMLogForDriver(driverID, name, "Disk resize error: "+err.Error())
		return driver.DiskResizeResult{}, err
	}
	finishTask(nil)
	a.emitVMLogForDriver(driverID, name, fmt.Sprintf("Expanded disk for %s: %.0f GB -> %.0f GB", name, float64(res.OldVirtualBytes)/float64(1<<30), float64(res.NewVirtualBytes)/float64(1<<30)))
	a.wakePoll()
	a.emitLifecycleStateChanged()
	return res, nil
}

func (a *App) resizeVMDiskLegacy(name, newSize string) (driver.DiskResizeResult, error) {
	a.mu.Lock()
	cfgCopy := *a.cfg
	a.mu.Unlock()
	active, err := rt.ResolveActive(&cfgCopy)
	if err != nil {
		return driver.DiskResizeResult{}, err
	}
	c := reims.NewClient(&cfgCopy, *active)
	ctx := a.baseCtx()
	d, err := a.GetVMDetail(name)
	if err != nil {
		return driver.DiskResizeResult{}, err
	}
	if a.isVMRunning(ctx, c, name, d) {
		return driver.DiskResizeResult{}, fmt.Errorf("stop %s before resizing its disk", name)
	}
	diskPath := resolveVMDiskPath(d)
	if diskPath == "" {
		return driver.DiskResizeResult{}, fmt.Errorf("VM %s has no disk path", name)
	}
	taskCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	_, w, finishTask := a.ctlTaskWriterWithCancel("vm-disk-resize", name, cancel)
	a.emitVMLog(name, fmt.Sprintf("Resizing disk for %s (%s)...", name, strings.TrimSpace(newSize)))
	env := rt.BuildChildEnv(&cfgCopy, *active)
	res, err := reims.ResizeDisk(taskCtx, active.QemuImgPath(), env, diskPath, newSize, w, w)
	if err != nil {
		finishTask(err)
		a.emitVMLog(name, "Disk resize error: "+err.Error())
		return driver.DiskResizeResult{}, err
	}
	finishTask(nil)
	a.emitVMLog(name, fmt.Sprintf("Expanded disk for %s: %.0f GB -> %.0f GB (run diskutil inside macOS to expand APFS)", name, float64(res.OldVirtualBytes)/float64(1<<30), float64(res.NewVirtualBytes)/float64(1<<30)))
	if a.ctx != nil {
		wailsRuntime.EventsEmit(a.ctx, "reims:state-changed", true)
	}
	return driver.DiskResizeResult{Path: res.Path, OldVirtualBytes: res.OldVirtualBytes, NewVirtualBytes: res.NewVirtualBytes, GuestExpandCmd: res.GuestExpandCmd}, nil
}

// CompactVMDisk reclaims unused host space through the owning driver.
func (a *App) CompactVMDisk(name string) (driver.DiskCompactResult, error) {
	return a.CompactVMDiskWithDriver("", name)
}

func (a *App) CompactVMDiskWithDriver(driverID, name string) (driver.DiskCompactResult, error) {
	a.mu.Lock()
	svc := a.lifecycleSvc
	a.mu.Unlock()
	if svc == nil {
		return a.compactVMDiskLegacy(name)
	}
	ref := driver.VMRef{DriverID: driverID, Name: name}
	taskCtx, cancel := context.WithCancel(a.baseCtx())
	defer cancel()
	_, w, finishTask := a.ctlTaskWriterWithCancel("vm-disk-compact", ref.Key(), cancel)
	a.emitVMLogForDriver(driverID, name, fmt.Sprintf("Compacting disk for %s to reclaim unused space...", name))
	res, err := svc.CompactDisk(taskCtx, ref, w, w)
	if err != nil {
		finishTask(err)
		a.emitVMLogForDriver(driverID, name, "Disk compact error: "+err.Error())
		return driver.DiskCompactResult{}, err
	}
	finishTask(nil)
	a.emitVMLogForDriver(driverID, name, fmt.Sprintf("Compacted disk for %s: %.2f GB -> %.2f GB (reclaimed %.2f GB)", name, float64(res.BeforeBytes)/float64(1<<30), float64(res.AfterBytes)/float64(1<<30), float64(res.ReclaimedBytes)/float64(1<<30)))
	a.wakePoll()
	a.emitLifecycleStateChanged()
	return res, nil
}

func (a *App) compactVMDiskLegacy(name string) (driver.DiskCompactResult, error) {
	a.mu.Lock()
	cfgCopy := *a.cfg
	a.mu.Unlock()
	active, err := rt.ResolveActive(&cfgCopy)
	if err != nil {
		return driver.DiskCompactResult{}, err
	}
	c := reims.NewClient(&cfgCopy, *active)
	ctx := a.baseCtx()
	d, err := a.GetVMDetail(name)
	if err != nil {
		return driver.DiskCompactResult{}, err
	}
	if a.isVMRunning(ctx, c, name, d) {
		return driver.DiskCompactResult{}, fmt.Errorf("stop %s before reclaiming disk space", name)
	}
	diskPath := resolveVMDiskPath(d)
	if diskPath == "" {
		return driver.DiskCompactResult{}, fmt.Errorf("VM %s has no disk path", name)
	}
	taskCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	_, w, finishTask := a.ctlTaskWriterWithCancel("vm-disk-compact", name, cancel)
	a.emitVMLog(name, fmt.Sprintf("Compacting qcow2 disk for %s to reclaim unused space...", name))
	env := rt.BuildChildEnv(&cfgCopy, *active)
	res, err := reims.CompactDisk(taskCtx, active.QemuImgPath(), env, diskPath, w, w)
	if err != nil {
		finishTask(err)
		a.emitVMLog(name, "Disk compact error: "+err.Error())
		return driver.DiskCompactResult{}, err
	}
	finishTask(nil)
	a.emitVMLog(name, fmt.Sprintf("Compacted disk for %s: %.2f GB -> %.2f GB (reclaimed %.2f GB)", name, float64(res.BeforeBytes)/float64(1<<30), float64(res.AfterBytes)/float64(1<<30), float64(res.ReclaimedBytes)/float64(1<<30)))
	if a.ctx != nil {
		wailsRuntime.EventsEmit(a.ctx, "reims:state-changed", true)
	}
	return driver.DiskCompactResult{Path: res.Path, BeforeBytes: res.BeforeBytes, AfterBytes: res.AfterBytes, ReclaimedBytes: res.ReclaimedBytes}, nil
}
