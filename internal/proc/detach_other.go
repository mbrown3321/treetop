//go:build !unix

package proc

import "os/exec"

// detach is a no-op where processes have no controlling terminal to drop.
func detach(*exec.Cmd) {}
