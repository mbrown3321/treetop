package proc

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestNoPrompt(t *testing.T) {
	cmd := exec.Command("sh", "-c", `echo "$GIT_TERMINAL_PROMPT $GH_PROMPT_DISABLED $EXTRA"`)
	NoPrompt(cmd, "EXTRA=x")
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != "0 1 x\n" {
		t.Errorf("child sees %q, want prompts off", out)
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
	wt := t.TempDir()
	if err := os.WriteFile(filepath.Join(wt, "in-worktree"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ folder, quote string }{
		{"My Editor", "'"}, {"My Editor", `"`}, {"editor", ""},
	} {
		bin := filepath.Join(t.TempDir(), c.folder)
		if err := os.Mkdir(bin, 0o755); err != nil {
			t.Fatal(err)
		}
		ed := filepath.Join(bin, "ed")
		if err := os.WriteFile(ed, []byte("#!/bin/sh\necho \"$*\"\nls\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		value := c.quote + ed + c.quote + " -w"
		out, err := Editor(value, wt).Output()
		if err != nil {
			t.Errorf("%s: %v", value, err)
		} else if want := "-w .\nin-worktree\n"; string(out) != want {
			t.Errorf("%s: editor got %q, want %q", value, out, want)
		}
	}
}

func TestGitShell(t *testing.T) {
	root := t.TempDir()
	execPath := filepath.Join(root, "mingw64", "libexec", "git-core")
	if got := gitShell(execPath); got != "sh" {
		t.Errorf("without sh.exe: %q, want sh", got)
	}
	for _, dir := range []string{"usr/bin", "bin"} { // bin wins once both exist
		want := filepath.Join(root, dir, "sh.exe")
		if err := os.MkdirAll(filepath.Dir(want), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(want, nil, 0o755); err != nil {
			t.Fatal(err)
		}
		if got := gitShell(execPath); got != want {
			t.Errorf("gitShell = %q, want %q", got, want)
		}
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
