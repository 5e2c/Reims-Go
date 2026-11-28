package reims

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// NeedsDiskConversion reports whether srcPath is a disk format (VMDK or RAW)
// that should be converted to qcow2 via qemu-img before handing off to reims-ctl.
func NeedsDiskConversion(srcPath string) bool {
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(srcPath)))
	return ext == ".vmdk" || ext == ".raw"
}

// BuildConvertToQCOW2Args constructs `qemu-img convert -O qcow2` arguments.
func BuildConvertToQCOW2Args(srcPath, dstPath string) []string {
	return []string{"convert", "-O", "qcow2", srcPath, dstPath}
}

// BuildCoWOverlayArgs constructs `qemu-img create -f qcow2 -b <backing> -F qcow2 <overlay>`
// arguments for instant copy-on-write VM derivation.
func BuildCoWOverlayArgs(backingPath, overlayPath string) []string {
	return []string{"create", "-f", "qcow2", "-b", backingPath, "-F", "qcow2", overlayPath}
}

// ConvertDiskToQCOW2 converts a VMDK or RAW disk image to qcow2 using the
// portable runtime's qemu-img binary.
func ConvertDiskToQCOW2(ctx context.Context, qemuImgPath string, env []string, srcPath, dstPath string, stdout, stderr io.Writer) error {
	if _, err := os.Stat(qemuImgPath); err != nil {
		return fmt.Errorf("qemu-img not found in runtime (%s): %w", qemuImgPath, err)
	}
	if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, qemuImgPath, BuildConvertToQCOW2Args(srcPath, dstPath)...)
	configureCmd(cmd)
	cmd.Env = env
	if stdout != nil {
		cmd.Stdout = stdout
	}
	if stderr != nil {
		cmd.Stderr = stderr
	}
	if err := cmd.Run(); err != nil {
		_ = os.Remove(dstPath)
		return fmt.Errorf("qemu-img convert %s: %w", filepath.Base(srcPath), err)
	}
	return nil
}

// CreateCoWOverlay creates an instant qcow2 copy-on-write overlay backed by
// backingPath without modifying the backing disk image.
func CreateCoWOverlay(ctx context.Context, qemuImgPath string, env []string, backingPath, overlayPath string, stdout, stderr io.Writer) error {
	if _, err := os.Stat(qemuImgPath); err != nil {
		return fmt.Errorf("qemu-img not found in runtime (%s): %w", qemuImgPath, err)
	}
	if _, err := os.Stat(backingPath); err != nil {
		return fmt.Errorf("backing disk not found (%s): %w", backingPath, err)
	}
	if err := os.MkdirAll(filepath.Dir(overlayPath), 0o755); err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, qemuImgPath, BuildCoWOverlayArgs(backingPath, overlayPath)...)
	configureCmd(cmd)
	cmd.Env = env
	if stdout != nil {
		cmd.Stdout = stdout
	}
	if stderr != nil {
		cmd.Stderr = stderr
	}
	if err := cmd.Run(); err != nil {
		_ = os.Remove(overlayPath)
		return fmt.Errorf("qemu-img create CoW overlay: %w", err)
	}
	return nil
}
