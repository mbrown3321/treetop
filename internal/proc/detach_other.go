//go:build !unix

package proc

import (
	"os"
	"os/exec"
)

// detach stops ssh from asking questions on the console, which Windows
// programs can't be cut off from without a new window popping up. Forcing
// askpass leaves the user's own ssh command alone (it needs OpenSSH 8.4+, which
// Git for Windows has): their own askpass program can still ask in a window,
// and without one "false" declines, so ssh fails with an error.
func detach(cmd *exec.Cmd) {
	cmd.Env = append(cmd.Env, "SSH_ASKPASS_REQUIRE=force")
	if os.Getenv("SSH_ASKPASS") == "" {
		cmd.Env = append(cmd.Env, "SSH_ASKPASS=false")
	}
}
