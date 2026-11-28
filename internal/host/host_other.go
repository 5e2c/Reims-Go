//go:build !windows

package host

import (
	"fmt"
	"runtime"
)

// Inspect returns basic host facts on non-Windows dev machines (e.g., macOS).
func Inspect(dataRoot string) Report {
	return Report{
		OS:          runtime.GOOS,
		Arch:        runtime.GOARCH,
		LogicalCPUs: runtime.NumCPU(),
		DataRoot:    dataRoot,
		WHPX:        WHPXUnsupported,
	}
}

func PinProcessToPCores(pid uint32, mask uint64) error {
	return fmt.Errorf("P-core affinity pinning is only supported on Windows (current OS: %s)", runtime.GOOS)
}

func EnableWHPXElevated() error {
	return fmt.Errorf("WHPX elevation is only supported on Windows (current OS: %s)", runtime.GOOS)
}
