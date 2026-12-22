//go:build unix

package proc

import (
	"os/exec"
	"testing"
)

// Opening /dev/tty only proves anything when the tests run from a terminal;
// in CI there is none.
func TestDetachDropsTerminal(t *testing.T) {
	cmd := exec.Command("sh", "-c", `if (: </dev/tty) 2>/dev/null; then echo tty; else echo no-tty; fi`)
	NoPrompt(cmd)
	if out, err := cmd.Output(); err != nil || string(out) != "no-tty\n" {
		t.Errorf("child sees %q (%v), want no terminal", out, err)
	}
}
