package qmp

import "context"

// Screendump asks QEMU to write the current frame of console 0 to path as a
// binary PPM and returns "ppm". PPM rather than PNG on purpose: QEMU encodes
// the dump on its main loop, and on a 2880×1620 reims-vgpu console PNG took
// ~820 ms there against ~35 ms for PPM (measured 2026-11-28, QEMU 11.1), so
// PNG would stall the guest each time the page refreshes its thumbnail.
func (c *Conn) Screendump(path string) (string, error) {
	if err := c.Execute("screendump", map[string]any{"filename": path, "format": "ppm"}); err != nil {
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
