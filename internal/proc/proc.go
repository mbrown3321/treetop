// Package proc holds what every subprocess treetop starts has in common.
package proc

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// NoPrompt stops cmd from asking questions on the terminal. The UI owns the
// terminal, so a credential, SSH host-key or gh prompt would hang behind it;
// without one the command fails and its error reaches the status line. extra
// environment variables are appended.
func NoPrompt(cmd *exec.Cmd, extra ...string) {
	env := append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GH_PROMPT_DISABLED=1")
	cmd.Env = append(env, extra...)
	detach(cmd)
}

// Message is the text to show for a failed command: what it wrote to stderr,
// or err itself when that is empty.
func Message(stderr []byte, err error) string {
	if msg := strings.TrimSpace(string(stderr)); msg != "" {
		return msg
	}
	return err.Error()
}

// Editor opens editor on dir. Like git, it runs $EDITOR through the shell, so
// values with arguments or quoted paths ("code -w", "'/My Apps/ed'") work;
// Windows has no sh, so there the value is split on spaces instead.
func Editor(editor, dir string) *exec.Cmd {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		f := strings.Fields(editor)
		cmd = exec.Command(f[0], append(f[1:], ".")...)
	} else {
		cmd = exec.Command("sh", "-c", editor+` "$@"`, editor, ".")
	}
	cmd.Dir = dir
	return cmd
}

// OneLine joins a multi-line message into one line, keeping the spacing
// within each line.
func OneLine(s string) string {
	var lines []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			lines = append(lines, l)
		}
	}
	return strings.Join(lines, " ")
}
