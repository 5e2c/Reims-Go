//go:build !windows

package host

func probeDisplays() []DisplayInfo {
	return nil
}
