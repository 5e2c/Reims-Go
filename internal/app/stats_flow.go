package app

import (
	"context"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Nwflower/reims-go/internal/driver"
	"github.com/Nwflower/reims-go/internal/host"
	"github.com/Nwflower/reims-go/internal/macos/reims"
)

// VMStats provides lightweight real-time resource telemetry for the VM detail header.
type VMStats struct {
	Name                 string  `json:"name"`
	Running              bool    `json:"running"`
	WindowFullscreen     bool    `json:"window_fullscreen,omitempty"`
	PID                  int     `json:"pid,omitempty"`
	CPUPercent           float64 `json:"cpu_percent"`
	MemoryRSSBytes       uint64  `json:"memory_rss_bytes"`
	MemoryPrivateBytes   uint64  `json:"memory_private_bytes"`
	DiskActualBytes      uint64  `json:"disk_actual_bytes"`
	DiskVirtualBytes     uint64  `json:"disk_virtual_bytes"`
	DiskFormat           string  `json:"disk_format,omitempty"`
	DiskBackingDepth     int     `json:"disk_backing_depth,omitempty"`
	DiskBackingBroken    bool    `json:"disk_backing_broken,omitempty"`
	DiskBackingDepthWarn bool    `json:"disk_backing_depth_warn,omitempty"`
	UptimeSeconds        int64   `json:"uptime_seconds"`
	GuestToolsConnected  bool    `json:"guest_tools_connected"`
	GuestToolsMountMode  string  `json:"guest_tools_mount_mode,omitempty"`
	GuestToolsSleepGuard bool    `json:"guest_tools_sleep_guard"`
}

func resolveVMDiskPath(d reims.VMDetail) string {
	raw := strings.TrimSpace(d.Disk)
	// `reims-ctl show` formats disk like "disk.qcow2 (nvme, 128G)" or an absolute path.
	if idx := strings.Index(raw, " ("); idx > 0 {
		raw = strings.TrimSpace(raw[:idx])
	}
	if raw != "" {
		if filepath.IsAbs(raw) {
			return raw
		}
		if d.Directory != "" {
			return filepath.Join(d.Directory, raw)
		}
	}
	if d.Directory != "" {
		return filepath.Join(d.Directory, "disk.qcow2")
	}
	return ""
}

// GetVMStats samples host-side process and disk telemetry through the owning driver.
func (a *App) GetVMStats(name string) (VMStats, error) { return a.GetVMStatsWithDriver("", name) }

func (a *App) GetVMStatsWithDriver(driverID, name string) (VMStats, error) {
	a.mu.Lock()
	svc := a.lifecycleSvc
	a.mu.Unlock()
	if svc == nil {
		return a.getVMStatsLegacy(name)
	}
	vm, err := a.resolveVMInfo(driverID, name)
	if err != nil {
		return VMStats{Name: name}, err
	}
	ref := vm.Ref()
	stats := VMStats{Name: vm.Name, Running: vm.State == "running", DiskVirtualBytes: 0}
	pid := 0
	if vm.PID != nil {
		pid = *vm.PID
	}
	if listed, ok := a.polledVMForDriver(ref.DriverID, vm.Name); ok {
		stats.Running = stats.Running || listed.State == "running"
		if listed.PID != nil {
			pid = *listed.PID
		}
	}
	stats.PID = pid
	if vm.DiskPath != "" {
		if du, err := host.InspectDiskUsage(vm.DiskPath); err == nil {
			stats.DiskActualBytes = du.ActualBytes
			stats.DiskVirtualBytes = du.VirtualBytes
			stats.DiskFormat = du.Format
			stats.DiskBackingDepth = du.BackingDepth
			stats.DiskBackingBroken = du.BackingBroken
			stats.DiskBackingDepthWarn = du.BackingDepth >= host.BackingChainWarnDepth || du.BackingBroken
		}
	}
	if stats.Running && pid > 0 {
		stats.WindowFullscreen = host.IsProcessWindowFullscreen(uint32(pid))
		if sample, err := host.SampleProcessStats(pid); err == nil {
			a.mu.Lock()
			prev := a.procSamples[ref.Key()]
			a.procSamples[ref.Key()] = sample
			a.mu.Unlock()
			stats.CPUPercent = host.ComputeCPUPercent(prev, sample, runtime.NumCPU())
			stats.MemoryRSSBytes = sample.WorkingSet
			stats.MemoryPrivateBytes = sample.PrivateBytes
			if !sample.CreatedAt.IsZero() {
				if sec := int64(time.Since(sample.CreatedAt).Seconds()); sec > 0 {
					stats.UptimeSeconds = sec
				}
			}
		}
	} else {
		a.mu.Lock()
		delete(a.procSamples, ref.Key())
		a.mu.Unlock()
	}
	if ref.DriverID == driver.BuiltinReimsMacOSDriverID {
		a.mu.Lock()
		srv := a.guestTools
		a.mu.Unlock()
		if srv != nil {
			st := srv.Status(vm.Name, 15*time.Second)
			stats.GuestToolsConnected = st.Connected
			stats.GuestToolsMountMode = st.MountMode
			stats.GuestToolsSleepGuard = st.SleepActive
		}
	}
	return stats, nil
}

// GetVMStats samples QEMU CPU/memory usage (when running), disk actual vs
// virtual capacity, and live Guest Tools 2.0 connection state.
func (a *App) getVMStatsLegacy(name string) (VMStats, error) {
	stats := VMStats{Name: name}
	c, err := a.client()
	if err != nil {
		return stats, err
	}
	ctx := context.Background()
	vms, _ := a.polledVMs(ctx)
	var pid int
	for _, vm := range vms {
		if vm.Name == name {
			stats.Running = vm.State == "running"
			if vm.PID != nil {
				pid = *vm.PID
			}
			break
		}
	}
	stats.PID = pid

	if diskPath := a.vmDiskPath(ctx, c, name); diskPath != "" {
		if du, err := host.InspectDiskUsage(diskPath); err == nil {
			stats.DiskActualBytes = du.ActualBytes
			stats.DiskVirtualBytes = du.VirtualBytes
			stats.DiskFormat = du.Format
			stats.DiskBackingDepth = du.BackingDepth
			stats.DiskBackingBroken = du.BackingBroken
			stats.DiskBackingDepthWarn = du.BackingDepth >= host.BackingChainWarnDepth || du.BackingBroken
		}
	}

	if stats.Running && pid > 0 {
		stats.WindowFullscreen = host.IsProcessWindowFullscreen(uint32(pid))
		if sample, err := host.SampleProcessStats(pid); err == nil {
			a.mu.Lock()
			prev := a.procSamples[vmKey(name)]
			a.procSamples[vmKey(name)] = sample
			a.mu.Unlock()
			stats.CPUPercent = host.ComputeCPUPercent(prev, sample, runtime.NumCPU())
			stats.MemoryRSSBytes = sample.WorkingSet
			stats.MemoryPrivateBytes = sample.PrivateBytes
			if !sample.CreatedAt.IsZero() {
				if sec := int64(time.Since(sample.CreatedAt).Seconds()); sec > 0 {
					stats.UptimeSeconds = sec
				}
			}
		}
	} else {
		a.mu.Lock()
		delete(a.procSamples, vmKey(name))
		a.mu.Unlock()
	}

	a.mu.Lock()
	srv := a.guestTools
	a.mu.Unlock()
	if srv != nil {
		st := srv.Status(name, 15*time.Second)
		stats.GuestToolsConnected = st.Connected
		stats.GuestToolsMountMode = st.MountMode
		stats.GuestToolsSleepGuard = st.SleepActive
	}
	return stats, nil
}

// ToggleBorderless switches borderless fullscreen startup via `reims-ctl set --borderless`.
func (a *App) ToggleBorderless(name string, enabled bool) error {
	v := enabled
	return a.ApplyVMSettings(reims.SetOpts{
		Name:       name,
		Borderless: &v,
	})
}
