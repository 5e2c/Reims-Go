//go:build !windows

package host

import "time"

func ProcessCPUTime(pid uint32) (time.Duration, bool) {
	return 0, false
}
