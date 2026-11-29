//go:build !windows

package selfupdate

import "errors"

// Launch is Windows-only; see Supported.
func Launch(string, []string) error {
	return errors.New("in-app update is only supported on Windows")
}
