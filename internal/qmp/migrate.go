package qmp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

const (
	// DefaultMultifdChannels is the parallel I/O channel count used for
	// mapped-ram file snapshots on Windows.
	DefaultMultifdChannels = 4

	migratePollInterval = 200 * time.Millisecond
	migrateCmdTimeout   = 2 * time.Minute
	migrateTotalTimeout = 15 * time.Minute
)

// MigrateProgress carries the latest snapshot save/load progress from QMP
// `query-migrate`.
type MigrateProgress struct {
	Status      string `json:"status"`
	Transferred int64  `json:"transferred"`
	Remaining   int64  `json:"remaining"`
	Total       int64  `json:"total"`
	TotalTimeMs int64  `json:"total_time_ms"`
}

type migrateInfo struct {
	Status      string `json:"status"`
	ErrorDesc   string `json:"error-desc"`
	TotalTimeMs int64  `json:"total-time"`
	RAM         *struct {
		Transferred int64 `json:"transferred"`
		Remaining   int64 `json:"remaining"`
		Total       int64 `json:"total"`
	} `json:"ram"`
}

type vmStatusReply struct {
	Running bool   `json:"running"`
	Status  string `json:"status"`
}

// SuspendToFile pauses a running Intel VM via QMP, writes a mapped-ram +
// multifd file snapshot to vmstatePath, waits for completion, and shuts down
// QEMU cleanly via `quit`.
//
// If migration fails before reaching completion while the VM is merely paused
// (not postmigrate), SuspendToFile attempts to resume the guest with `cont` so
// the running VM is not left frozen.
func SuspendToFile(ctx context.Context, vmDir, vmstatePath string, onProgress func(MigrateProgress), seal func([]string) error) error {
	c, err := Dial(ctx, "unix", SocketPath(vmDir))
	if err != nil {
		return err
	}
	defer c.Close()
	paths, err := c.AttachedFiles(vmDir)
	if err != nil {
		return err
	}
	return suspendToFileConn(ctx, c, vmstatePath, onProgress, func(*Conn) error { return seal(paths) })
}

func suspendToFileConn(ctx context.Context, c *Conn, vmstatePath string, onProgress func(MigrateProgress), seal func(*Conn) error) error {
	if err := c.ExecuteWithTimeout("stop", nil, 30*time.Second); err != nil {
		return fmt.Errorf("pause VM before suspend: %w", err)
	}
	st, err := queryVMStatus(c)
	if err != nil {
		tryResumePaused(c)
		return fmt.Errorf("verify paused state: %w", err)
	}
	if st.Running {
		return fmt.Errorf("VM remained running after stop (status=%s)", st.Status)
	}

	if err := configureMappedRAM(c); err != nil {
		tryResumePaused(c)
		return err
	}

	args := map[string]any{
		"channels": fileChannels(vmstatePath),
	}
	if err := c.ExecuteWithTimeout("migrate", args, migrateCmdTimeout); err != nil {
		tryResumePaused(c)
		return fmt.Errorf("start snapshot save: %w", err)
	}

	if err := waitMigrateDone(ctx, c, onProgress); err != nil {
		tryResumePaused(c)
		return fmt.Errorf("save snapshot: %w", err)
	}
	if seal != nil {
		if err := seal(c); err != nil {
			// The source still owns the session. Leave it paused and retain
			// the completed file if publishing the save failed.
			return fmt.Errorf("seal snapshot before exiting QEMU: %w", err)
		}
	}

	// Migration completed (RUN_STATE_POSTMIGRATE): never send `cont` here;
	// exit QEMU cleanly so the disk and WHPX partition close.
	if err := c.ExecuteWithTimeout("quit", nil, 15*time.Second); err != nil {
		// QEMU may close the QMP socket immediately upon receiving `quit`.
		if !isConnClosedErr(err) {
			return fmt.Errorf("quit QEMU after suspend: %w", err)
		}
	}
	return nil
}

// ResumeFromFile connects to a QEMU process started with `-incoming defer`,
// loads the mapped-ram + multifd file snapshot from vmstatePath, waits for
// completion, and resumes execution with `cont`.
//
// On any error, vmstatePath is left untouched so the caller can retry.
func ResumeFromFile(ctx context.Context, vmDir, vmstatePath string, onProgress func(MigrateProgress), checkMedia func(*Conn) error) error {
	c, err := dialMigrateConnWithRetry(ctx, "unix", SocketPath(vmDir), 10*time.Second)
	if err != nil {
		return err
	}
	defer c.Close()
	if checkMedia != nil {
		if err := checkMedia(c); err != nil {
			return err
		}
	}
	return resumeFromFileConn(ctx, c, vmstatePath, onProgress)
}

func resumeFromFileConn(ctx context.Context, c *Conn, vmstatePath string, onProgress func(MigrateProgress)) error {
	if err := configureMappedRAM(c); err != nil {
		return err
	}
	args := map[string]any{
		"channels":      fileChannels(vmstatePath),
		"exit-on-error": false,
	}
	if err := c.ExecuteWithTimeout("migrate-incoming", args, migrateCmdTimeout); err != nil {
		return fmt.Errorf("start snapshot restore: %w", err)
	}
	if err := waitMigrateDone(ctx, c, onProgress); err != nil {
		return fmt.Errorf("restore snapshot: %w", err)
	}
	if err := c.ExecuteWithTimeout("cont", nil, 30*time.Second); err != nil {
		return fmt.Errorf("resume VM execution after restore: %w", err)
	}
	return nil
}

// QuitVM sends QMP `quit` to the VM's QMP socket (best-effort cleanup for a
// failed incoming-resume QEMU process).
func QuitVM(ctx context.Context, vmDir string) error {
	c, err := Dial(ctx, "unix", SocketPath(vmDir))
	if err != nil {
		return err
	}
	defer c.Close()
	if err := c.ExecuteWithTimeout("quit", nil, 10*time.Second); err != nil && !isConnClosedErr(err) {
		return err
	}
	return nil
}

func configureMappedRAM(c *Conn) error {
	caps := map[string]any{
		"capabilities": []map[string]any{
			{"capability": "mapped-ram", "state": true},
			{"capability": "multifd", "state": true},
		},
	}
	if err := c.ExecuteWithTimeout("migrate-set-capabilities", caps, 15*time.Second); err != nil {
		return fmt.Errorf("enable mapped-ram/multifd capabilities: %w", err)
	}
	params := map[string]any{
		"multifd-channels": DefaultMultifdChannels,
	}
	if err := c.ExecuteWithTimeout("migrate-set-parameters", params, 15*time.Second); err != nil {
		return fmt.Errorf("set multifd-channels: %w", err)
	}
	return nil
}

func fileChannels(vmstatePath string) []map[string]any {
	return []map[string]any{
		{
			"channel-type": "main",
			"addr": map[string]any{
				"transport": "file",
				"filename":  filepath.Clean(vmstatePath),
				"offset":    0,
			},
		},
	}
}

func queryVMStatus(c *Conn) (vmStatusReply, error) {
	raw, err := c.QueryWithTimeout("query-status", nil, 15*time.Second)
	if err != nil {
		return vmStatusReply{}, err
	}
	var st vmStatusReply
	if err := json.Unmarshal(raw, &st); err != nil {
		return vmStatusReply{}, fmt.Errorf("parse query-status: %w", err)
	}
	return st, nil
}

func tryResumePaused(c *Conn) {
	st, err := queryVMStatus(c)
	if err != nil || st.Running {
		return
	}
	// Only resume when QEMU is still in ordinary paused state (never postmigrate).
	if st.Status == "paused" {
		_ = c.ExecuteWithTimeout("cont", nil, 10*time.Second)
	}
}

func waitMigrateDone(ctx context.Context, c *Conn, onProgress func(MigrateProgress)) error {
	deadline := time.Now().Add(migrateTotalTimeout)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if time.Now().After(deadline) {
			return errors.New("timed out waiting for migration to finish")
		}
		raw, err := c.QueryWithTimeout("query-migrate", nil, migrateCmdTimeout)
		if err != nil {
			return err
		}
		var info migrateInfo
		if err := json.Unmarshal(raw, &info); err != nil {
			return fmt.Errorf("parse query-migrate: %w", err)
		}
		prog := MigrateProgress{
			Status:      info.Status,
			TotalTimeMs: info.TotalTimeMs,
		}
		if info.RAM != nil {
			prog.Transferred = info.RAM.Transferred
			prog.Remaining = info.RAM.Remaining
			prog.Total = info.RAM.Total
		}
		if onProgress != nil {
			onProgress(prog)
		}
		switch info.Status {
		case "completed":
			return nil
		case "failed", "cancelled":
			desc := strings.TrimSpace(info.ErrorDesc)
			if desc != "" {
				return fmt.Errorf("migration %s: %s", info.Status, desc)
			}
			return fmt.Errorf("migration %s", info.Status)
		}
		sleep(ctx, migratePollInterval)
	}
}

func dialMigrateConnWithRetry(ctx context.Context, network, addr string, timeout time.Duration) (*Conn, error) {
	deadline := time.Now().Add(timeout)
	var lastErr error
	for {
		c, err := Dial(ctx, network, addr)
		if err == nil {
			return c, nil
		}
		lastErr = err
		if ctx.Err() != nil || time.Now().After(deadline) {
			return nil, lastErr
		}
		sleep(ctx, 100*time.Millisecond)
	}
}

func isConnClosedErr(err error) bool {
	if err == nil {
		return false
	}
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "connection closed") || strings.Contains(s, "eof") || strings.Contains(s, "wsarecv") || strings.Contains(s, "broken pipe")
}
