//go:build !darwin

package main

import "os"

const fullFsyncSupported = false

func syncFull(f *os.File) error {
	return f.Sync()
}
