package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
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

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	main := filepath.Join(dir, "repo")
	sh := func(wd string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = wd
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com",
			"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	sh(dir, "init", "-q", "-b", "main", main)
	sh(main, "commit", "-q", "--allow-empty", "-m", "first")
	sh(main, "branch", "merged")
	sh(main, "switch", "-q", "-c", "feature")
	sh(main, "commit", "-q", "--allow-empty", "-m", "feature work")
	sh(main, "switch", "-q", "main")
	wt := filepath.Join(dir, "repo-feature")
	sh(main, "worktree", "add", "-q", wt, "feature")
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
