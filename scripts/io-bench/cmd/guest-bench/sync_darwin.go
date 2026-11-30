//go:build darwin

package main

import (
	"os"

	"golang.org/x/sys/unix"
)

const fullFsyncSupported = true

func syncFull(f *os.File) error {
	_, err := unix.FcntlInt(f.Fd(), unix.F_FULLFSYNC, 0)
	return err
}
