package driver

import (
	"context"
	"io"
)

// DiskSnapshot is a driver-neutral restore point description.
type DiskSnapshot struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	CreatedAt    int64  `json:"created_at"`
	VMStateBytes int64  `json:"vm_state_bytes"`
}

// DiskResizeResult describes a virtual-disk expansion and the guest follow-up command.
type DiskResizeResult struct {
	Path            string `json:"path"`
	OldVirtualBytes uint64 `json:"old_virtual_bytes"`
	NewVirtualBytes uint64 `json:"new_virtual_bytes"`
	GuestExpandCmd  string `json:"guest_expand_cmd"`
}

// DiskCompactResult describes host space reclaimed by rewriting a disk.
type DiskCompactResult struct {
	Path           string `json:"path"`
	BeforeBytes    uint64 `json:"before_bytes"`
	AfterBytes     uint64 `json:"after_bytes"`
	ReclaimedBytes uint64 `json:"reclaimed_bytes"`
}

// SnapshotDriver exposes driver-owned restore points.
type SnapshotDriver interface {
	ListSnapshots(context.Context, string) ([]DiskSnapshot, error)
	RunSnapshot(context.Context, string, string, string, io.Writer, io.Writer) error
}

// CloneDriver creates a copy-on-write VM from a stopped source VM.
type CloneDriver interface {
	CloneCoW(context.Context, string, string, io.Writer, io.Writer) error
}

// DiskDriver exposes online-safe orchestration around driver-owned disk images.
type DiskDriver interface {
	ResizeDisk(context.Context, string, string, io.Writer, io.Writer) (DiskResizeResult, error)
	CompactDisk(context.Context, string, io.Writer, io.Writer) (DiskCompactResult, error)
}
