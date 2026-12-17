package git

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mbrown3321/treetop/internal/testrepo"
)

func TestParseTrack(t *testing.T) {
	cases := []struct {
		in            string
		ahead, behind int
		gone          bool
	}{
		{"", 0, 0, false},
		{"ahead 3", 3, 0, false},
		{"behind 2", 0, 2, false},
		{"ahead 3, behind 1", 3, 1, false},
		{"gone", 0, 0, true},
	}
	for _, c := range cases {
		a, b, g := parseTrack(c.in)
		if a != c.ahead || b != c.behind || g != c.gone {
			t.Errorf("parseTrack(%q) = %d,%d,%v", c.in, a, b, g)
		}
	}
}

func TestMain(m *testing.M) { testrepo.Main(m) }

func TestLoad(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	main := filepath.Join(dir, "repo")
	testrepo.Git(t, dir, "init", "-q", "-b", "main", main)
	testrepo.Commit(t, main, "first", 2*time.Hour)
	testrepo.Git(t, main, "branch", "merged")
	testrepo.Git(t, main, "switch", "-q", "-c", "feature")
	testrepo.Commit(t, main, "feature work", time.Hour)
	testrepo.Git(t, main, "switch", "-q", "main")
	wt := filepath.Join(dir, "repo-feature")
	testrepo.Git(t, main, "worktree", "add", "-q", wt, "feature")
	if err := os.WriteFile(filepath.Join(wt, "x.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	repo, err := Load(main)
	if err != nil {
		t.Fatal(err)
	}
	if repo.Default != "main" {
		t.Errorf("default = %q, want main", repo.Default)
	}
	byName := map[string]Row{}
	for _, r := range repo.Rows {
		byName[r.Name] = r
	}
	if r := repo.Rows[0]; r.Name != "main" || !r.Current {
		t.Errorf("first row = %+v, want current main", r)
	}
	if r := byName["feature"]; r.WT == nil || r.WT.Dirty != 1 || r.Branch.Merged {
		t.Errorf("feature row = %+v %+v", r, r.WT)
	}
	if r := byName["merged"]; r.WT != nil || !r.Branch.Merged {
		t.Errorf("merged row = %+v", r)
	}
	if got := repo.NewWorktreePath("feat/x"); filepath.Base(got) != "repo-feat-x" {
		t.Errorf("NewWorktreePath = %q", got)
	}
}

// Not parallel: it changes the locale for the whole process.
func TestRunIgnoresLocale(t *testing.T) {
	t.Setenv("LC_ALL", "de_DE.UTF-8")
	t.Setenv("LANGUAGE", "de")
	dir := filepath.Join(t.TempDir(), "repo")
	testrepo.Git(t, filepath.Dir(dir), "init", "-q", "-b", "main", dir)
	testrepo.Commit(t, dir, "first", time.Hour)
	testrepo.Git(t, dir, "switch", "-q", "-c", "side")
	testrepo.Commit(t, dir, "side work", 0)
	testrepo.Git(t, dir, "switch", "-q", "main")
	err := DeleteBranch(dir, "side", false)
	if err == nil || !strings.Contains(err.Error(), "not fully merged") {
		t.Errorf("err = %v, want git's English \"not fully merged\"", err)
	}
}

// git.Run must go through proc.NoPrompt (tested there) with git's own
// settings on top.
func TestRunCannotPrompt(t *testing.T) {
	t.Parallel()
	probe := `!echo "prompt=$GIT_TERMINAL_PROMPT lc=$LC_ALL"; if (: </dev/tty) 2>/dev/null; then echo "tty=yes"; else echo "tty=no"; fi`
	out, err := Run(t.TempDir(), "-c", "alias.probe="+probe, "probe")
	if err != nil {
		t.Fatal(err)
	}
	if out != "prompt=0 lc=C\ntty=no" {
		t.Errorf("git sees %q, want no terminal, prompts off, C locale", out)
	}
}
