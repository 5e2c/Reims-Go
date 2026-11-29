// Package selfupdate swaps a downloaded Reims-Go executable in for the one
// that is running, without a separate updater process.
//
// Windows won't overwrite a running .exe but will rename it, so Swap moves the
// running file aside to "<exe>.old" and puts the new one at the original
// path; the running process keeps its mapped image. The caller then launches
// the new file with WaitPIDFlag, which waits for this process to exit before
// the window takes the single-instance lock, and quits. The next start
// removes the ".old" file (Cleanup).
package selfupdate

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"time"
)

// ErrDevBuild is returned by Supported for `wails dev` builds, whose
// executable is the developer's build output, not an installed copy.
var ErrDevBuild = errors.New("in-app update is disabled in development builds")

// Supported reports whether this build can update itself.
func Supported() error {
	if devBuild {
		return ErrDevBuild
	}
	if runtime.GOOS != "windows" {
		return fmt.Errorf("in-app update is only supported on Windows")
	}
	return nil
}

// Executable returns the running executable's real path.
func Executable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	return exe, nil
}

// Writable reports whether files can be created next to the executable; an
// install under Program Files without elevation can't.
func Writable(dir string) error {
	f, err := os.CreateTemp(dir, ".reims-go-update-*")
	if err != nil {
		return err
	}
	name := f.Name()
	f.Close()
	return os.Remove(name)
}

// Swap installs newExe at exe. The running file becomes "<exe>.old" (or a
// timestamped name when an earlier one is still locked). On any failure the
// original executable is left in place.
func Swap(exe, newExe string) error {
	staged := exe + ".new"
	if err := copyFile(newExe, staged); err != nil {
		os.Remove(staged)
		return fmt.Errorf("stage new executable: %w", err)
	}
	old := exe + ".old"
	if err := os.Remove(old); err != nil && !errors.Is(err, os.ErrNotExist) {
		old = exe + ".old-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	}
	if err := os.Rename(exe, old); err != nil {
		os.Remove(staged)
		return fmt.Errorf("move running executable aside: %w", err)
	}
	if err := os.Rename(staged, exe); err != nil {
		if rerr := os.Rename(old, exe); rerr != nil {
			return fmt.Errorf("install new executable: %w (restoring the old one also failed: %v; it is at %s)", err, rerr, old)
		}
		os.Remove(staged)
		return fmt.Errorf("install new executable: %w", err)
	}
	return nil
}

// Cleanup removes what Swap leaves behind next to exe. Files still locked by
// an exiting process are left for the next start.
func Cleanup(exe string) {
	_ = os.Remove(exe + ".new")
	_ = os.Remove(exe + ".old")
	if extra, err := filepath.Glob(exe + ".old-*"); err == nil {
		for _, p := range extra {
			_ = os.Remove(p)
		}
	}
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Sync(); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
