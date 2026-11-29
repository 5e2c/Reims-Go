//go:build !windows

package host

import (
	"errors"
	"fmt"
	"runtime"
)

// ErrElevationDeclined: the person said no at the UAC prompt.
var ErrElevationDeclined = errors.New("UAC prompt declined")

func probeProcessorScheduling() string { return "" }

func OpenPerformanceOptionsElevated() error {
	return fmt.Errorf("processor scheduling is a Windows setting (current OS: %s)", runtime.GOOS)
}
