//go:build windows

package host

import "unsafe"

// ForegroundPID returns the process that owns the foreground window, or 0
// when there is none (locked screen, desktop focused).
func ForegroundPID() uint32 {
	hwnd, _, _ := procGetForegroundWindow.Call()
	if hwnd == 0 {
		return 0
	}
	var pid uint32
	_, _, _ = procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	return pid
}
