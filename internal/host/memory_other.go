//go:build !windows

package host

// CommitAvailGB is unknown on dev/preview hosts.
func CommitAvailGB() (float64, bool) { return 0, false }
