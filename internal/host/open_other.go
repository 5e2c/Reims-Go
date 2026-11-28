//go:build !windows

package host

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
)

// OpenFolder shows dir in the platform file manager (dev/preview hosts only).
func OpenFolder(dir string) error {
	info, err := os.Stat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("not a directory: %s", dir)
	}
	opener := "xdg-open"
	if runtime.GOOS == "darwin" {
		opener = "open"
	}
	return exec.Command(opener, dir).Start()
}
