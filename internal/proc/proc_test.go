package proc

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Opening /dev/tty only proves anything when the tests run from a terminal;
// in CI there is none.
func TestNoPrompt(t *testing.T) {
	cmd := exec.Command("sh", "-c", `echo "$GIT_TERMINAL_PROMPT $GH_PROMPT_DISABLED $EXTRA"; if (: </dev/tty) 2>/dev/null; then echo tty; else echo no-tty; fi`)
	NoPrompt(cmd, "EXTRA=x")
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != "0 1 x\nno-tty\n" {
		t.Errorf("child sees %q, want prompts off and no terminal", out)
	}
}

func TestMessage(t *testing.T) {
	err := errors.New("exit status 1")
	if got := Message([]byte("  fatal: nope\n"), err); got != "fatal: nope" {
		t.Errorf("with stderr: %q", got)
	}
	if got := Message(nil, err); got != "exit status 1" {
		t.Errorf("without stderr: %q", got)
	}
}

func TestEditor(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	bin := filepath.Join(dir, "My Editor")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\necho \"$*\"\npwd\n"
	if err := os.WriteFile(filepath.Join(bin, "ed"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	wt, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	out, err := Editor("'"+filepath.Join(bin, "ed")+"' -w", wt).Output()
	if err != nil {
		t.Fatal(err)
	}
	if want := "-w .\n" + wt + "\n"; string(out) != want {
		t.Errorf("editor got %q, want %q", out, want)
	}
}

func TestOneLine(t *testing.T) {
	in := "fatal: '../nope.git' does not appear\nfatal: Could not read\n\n  error: could not fetch bad  \n"
	if got, want := OneLine(in), "fatal: '../nope.git' does not appear fatal: Could not read error: could not fetch bad"; got != want {
		t.Errorf("OneLine = %q, want %q", got, want)
	}
	if got := OneLine("removed /tmp/My  Repo"); got != "removed /tmp/My  Repo" {
		t.Errorf("spacing within a line changed: %q", got)
	}
}
