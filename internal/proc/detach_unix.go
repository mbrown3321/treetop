//go:build unix

package proc

import (
	"os/exec"
	"syscall"
)

// detach runs cmd in a new session with no controlling terminal, so tools git
// starts (ssh, credential helpers) cannot open /dev/tty to ask questions.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}
