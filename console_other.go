//go:build !windows

package main

// attachConsole is only needed for Windows GUI-subsystem builds.
func attachConsole() {}
