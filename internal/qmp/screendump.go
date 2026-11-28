package qmp

import (
	"context"
	"strings"
)

// Screendump asks QEMU to write the current frame of console 0 to path and
// returns the format it wrote ("png" or "ppm"). PNG needs a libpng-enabled
// QEMU (format argument since QEMU 7.1); older or slimmer builds reject it,
// so the call falls back to the always-available PPM.
func (c *Conn) Screendump(path string) (string, error) {
	err := c.Execute("screendump", map[string]any{"filename": path, "format": "png"})
	if err == nil {
		return "png", nil
	}
	msg := strings.ToLower(err.Error())
	if !strings.Contains(msg, "format") && !strings.Contains(msg, "png") && !strings.Contains(msg, "parameter") {
		return "", err
	}
	if err := c.Execute("screendump", map[string]any{"filename": path}); err != nil {
		return "", err
	}
	return "ppm", nil
}

// ScreendumpVM connects to a running VM's QMP socket and writes one frame.
func ScreendumpVM(ctx context.Context, vmDir, path string) (string, error) {
	q, err := Dial(ctx, "unix", SocketPath(vmDir))
	if err != nil {
		return "", err
	}
	defer q.Close()
	return q.Screendump(path)
}
