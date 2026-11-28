//go:build !windows

package runtime

import "os/exec"

func configureCmd(cmd *exec.Cmd) {}
