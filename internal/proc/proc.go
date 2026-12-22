// Package proc holds what every subprocess treetop starts has in common.
package proc

import (
	"os"
	"os/exec"
	"path/filepath"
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
// values with arguments or quoted paths ("code -w", "'/My Apps/ed'") work.
// The shell would eat the backslashes of an unquoted C:\ed.exe, so on Windows
// they become slashes.
func Editor(editor, dir string) *exec.Cmd {
	editor = filepath.ToSlash(editor)
	cmd := exec.Command(shell(), "-c", editor+` "$@"`, editor, ".")
	cmd.Dir = dir
	return cmd
}

// shell is the POSIX shell to run $EDITOR with. Windows has none of its own,
// but Git for Windows brings one, with vi, that usually isn't on PATH.
func shell() string {
	if runtime.GOOS == "windows" {
		if out, err := exec.Command("git", "--exec-path").Output(); err == nil {
			return gitShell(strings.TrimSpace(string(out)))
		}
	}
	return "sh"
}

// gitShell finds sh.exe in the Git for Windows installation whose
// `git --exec-path` is execPath (<root>/mingw64/libexec/git-core), or returns
// "sh" to look on PATH. bin/sh.exe comes first because it puts vi on PATH;
// minimal installations only have the other. (`git var GIT_SHELL_PATH` needs a
// recent git and may name the second one.)
func gitShell(execPath string) string {
	root := filepath.Join(execPath, "..", "..", "..")
	for _, dir := range []string{"bin", "usr/bin"} {
		sh := filepath.Join(root, dir, "sh.exe")
		if _, err := os.Stat(sh); err == nil {
			return sh
		}
	}
	return "sh"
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
