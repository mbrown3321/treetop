// Package git gathers branch and worktree state by shelling out to git.
package git

import (
	"bytes"
	"fmt"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mbrown3321/treetop/internal/proc"
)

// Worktree is one entry of `git worktree list`.
type Worktree struct {
	Path     string
	Head     string
	Branch   string // short name, empty when detached
	Detached bool
	Bare     bool
	Locked   bool
	Prunable bool // directory is gone; `git worktree prune` would drop it
	Main     bool
	Dirty    int // number of changed paths; -1 when unknown
}

// Branch is a local branch and its relation to its upstream.
type Branch struct {
	Name     string
	Upstream string
	Ahead    int
	Behind   int
	Gone     bool // upstream configured but deleted on the remote
	Merged   bool // reachable from the default branch
	Time     time.Time
	Subject  string
	Hash     string
	Author   string
}

// Row is what the dashboard shows: a branch, a worktree, or both.
type Row struct {
	Name    string // branch name, or "(detached <hash>)"
	Branch  *Branch
	WT      *Worktree
	Current bool // the worktree treetop was started in
	Default bool // the repository's default branch
}

// HasWorktree reports whether the row is checked out somewhere.
func (r Row) HasWorktree() bool { return r.WT != nil }

// Repo is a snapshot of a repository's branches and worktrees.
type Repo struct {
	Root     string // top level of the worktree treetop was started in
	MainPath string // path of the main worktree
	Default  string // default branch name
	Rows     []Row
}

// Run executes git in dir and returns trimmed stdout. Errors include stderr.
func Run(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	// treetop reacts to some of git's messages (e.g. "not fully merged"), so
	// keep them in English whatever the user's locale.
	proc.NoPrompt(cmd, "LC_ALL=C")
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %s", args[0], proc.Message(errb.Bytes(), err))
	}
	return strings.TrimRight(out.String(), "\n"), nil
}

// Load reads the full state of the repository containing dir.
func Load(dir string) (*Repo, error) {
	root, err := Run(dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, fmt.Errorf("not inside a git repository (%v)", err)
	}
	root = filepath.FromSlash(root) // git prints C:/dir on Windows
	wts, err := worktrees(root)
	if err != nil {
		return nil, err
	}
	branches, err := listBranches(root)
	if err != nil {
		return nil, err
	}
	repo := &Repo{Root: root, Default: defaultBranch(root, branches)}
	for _, w := range wts {
		if w.Main {
			repo.MainPath = w.Path
		}
	}
	if repo.Default != "" {
		if out, err := Run(root, "branch", "--format=%(refname:short)", "--merged", repo.Default); err == nil {
			for _, n := range lines(out) {
				if b, ok := branches[n]; ok {
					b.Merged = true
				}
			}
		}
	}

	// Count uncommitted changes in every worktree in parallel.
	var wg sync.WaitGroup
	for _, w := range wts {
		w.Dirty = -1
		if w.Bare || w.Prunable {
			continue
		}
		wg.Add(1)
		go func(w *Worktree) {
			defer wg.Done()
			if out, err := Run(w.Path, "status", "--porcelain"); err == nil {
				w.Dirty = len(lines(out))
			}
		}(w)
	}
	wg.Wait()

	seen := map[string]bool{}
	for _, w := range wts {
		if w.Bare {
			continue
		}
		r := Row{WT: w, Current: samePath(w.Path, root)}
		if w.Branch != "" {
			r.Name = w.Branch
			r.Branch = branches[w.Branch]
			seen[w.Branch] = true
		} else {
			r.Name = "(detached " + short(w.Head) + ")"
			if !w.Prunable {
				r.Branch = commitInfo(w.Path, "HEAD")
			}
		}
		repo.Rows = append(repo.Rows, r)
	}
	for name, b := range branches {
		if !seen[name] {
			repo.Rows = append(repo.Rows, Row{Name: name, Branch: b})
		}
	}
	for i := range repo.Rows {
		repo.Rows[i].Default = repo.Rows[i].Name == repo.Default
	}
	sort.SliceStable(repo.Rows, func(i, j int) bool {
		a, b := repo.Rows[i], repo.Rows[j]
		if a.Current != b.Current {
			return a.Current
		}
		if a.HasWorktree() != b.HasWorktree() {
			return a.HasWorktree()
		}
		ta, tb := rowTime(a), rowTime(b)
		if !ta.Equal(tb) {
			return ta.After(tb)
		}
		return a.Name < b.Name
	})
	return repo, nil
}

func rowTime(r Row) time.Time {
	if r.Branch != nil {
		return r.Branch.Time
	}
	return time.Time{}
}

func worktrees(root string) ([]*Worktree, error) {
	out, err := Run(root, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}
	var res []*Worktree
	var cur *Worktree
	for _, l := range strings.Split(out, "\n") {
		key, val, _ := strings.Cut(l, " ")
		switch key {
		case "worktree":
			cur = &Worktree{Path: filepath.FromSlash(val), Main: len(res) == 0}
			res = append(res, cur)
		case "HEAD":
			cur.Head = val
		case "branch":
			cur.Branch = strings.TrimPrefix(val, "refs/heads/")
		case "detached":
			cur.Detached = true
		case "bare":
			cur.Bare = true
		case "locked":
			cur.Locked = true
		case "prunable":
			cur.Prunable = true
		}
	}
	return res, nil
}

const sep = "\x1f"

func listBranches(root string) (map[string]*Branch, error) {
	format := strings.Join([]string{
		"%(refname:short)", "%(upstream:short)", "%(upstream:track,nobracket)",
		"%(committerdate:unix)", "%(objectname:short)", "%(authorname)", "%(contents:subject)",
	}, sep)
	out, err := Run(root, "for-each-ref", "--format="+format, "refs/heads")
	if err != nil {
		return nil, err
	}
	res := map[string]*Branch{}
	for _, l := range lines(out) {
		f := strings.Split(l, sep)
		if len(f) < 7 {
			continue
		}
		b := &Branch{Name: f[0], Upstream: f[1], Hash: f[4], Author: f[5], Subject: f[6]}
		b.Ahead, b.Behind, b.Gone = parseTrack(f[2])
		if ts, err := strconv.ParseInt(f[3], 10, 64); err == nil {
			b.Time = time.Unix(ts, 0)
		}
		res[b.Name] = b
	}
	return res, nil
}

// parseTrack parses "%(upstream:track,nobracket)", e.g. "ahead 3, behind 1" or "gone".
func parseTrack(s string) (ahead, behind int, gone bool) {
	if s == "gone" {
		return 0, 0, true
	}
	for _, part := range strings.Split(s, ",") {
		k, v, ok := strings.Cut(strings.TrimSpace(part), " ")
		if !ok {
			continue
		}
		n, _ := strconv.Atoi(v)
		switch k {
		case "ahead":
			ahead = n
		case "behind":
			behind = n
		}
	}
	return
}

func commitInfo(dir, rev string) *Branch {
	out, err := Run(dir, "log", "-1", "--format=%ct"+sep+"%h"+sep+"%an"+sep+"%s", rev)
	if err != nil {
		return nil
	}
	f := strings.SplitN(out, sep, 4)
	if len(f) < 4 {
		return nil
	}
	b := &Branch{Hash: f[1], Author: f[2], Subject: f[3]}
	if ts, err := strconv.ParseInt(f[0], 10, 64); err == nil {
		b.Time = time.Unix(ts, 0)
	}
	return b
}

// defaultBranch guesses the default branch: origin/HEAD, then main, then master.
func defaultBranch(root string, branches map[string]*Branch) string {
	if out, err := Run(root, "symbolic-ref", "--quiet", "--short", "refs/remotes/origin/HEAD"); err == nil {
		name := strings.TrimPrefix(out, "origin/")
		if _, ok := branches[name]; ok {
			return name
		}
	}
	for _, n := range []string{"main", "master", "trunk", "develop"} {
		if _, ok := branches[n]; ok {
			return n
		}
	}
	return ""
}

// NewWorktreePath returns the conventional location for a new worktree:
// a sibling of the main worktree named <repo>-<branch>.
func (r *Repo) NewWorktreePath(branch string) string {
	base := r.MainPath
	if base == "" {
		base = r.Root
	}
	clean := strings.NewReplacer("/", "-", "\\", "-", " ", "-").Replace(branch)
	return filepath.Join(filepath.Dir(base), filepath.Base(base)+"-"+clean)
}

// AddWorktree checks out branch at path, creating the branch from base when it does not exist.
func AddWorktree(root, path, branch string, create bool, base string) error {
	args := []string{"worktree", "add"}
	if create {
		args = append(args, "-b", branch, path)
		if base != "" {
			args = append(args, base)
		}
	} else {
		args = append(args, path, branch)
	}
	_, err := Run(root, args...)
	return err
}

// RemoveWorktree removes a linked worktree. force discards uncommitted changes.
func RemoveWorktree(root, path string, force bool) error {
	args := []string{"worktree", "remove"}
	if force {
		args = append(args, "--force")
	}
	_, err := Run(root, append(args, path)...)
	return err
}

// PruneWorktrees drops administrative entries for worktrees whose directory is gone.
func PruneWorktrees(root string) error {
	_, err := Run(root, "worktree", "prune")
	return err
}

// DeleteBranch deletes a local branch; force uses -D to delete unmerged work.
func DeleteBranch(root, name string, force bool) error {
	flag := "-d"
	if force {
		flag = "-D"
	}
	_, err := Run(root, "branch", flag, name)
	return err
}

// Fetch updates remote-tracking branches from all remotes.
func Fetch(root string) error {
	_, err := Run(root, "fetch", "--all", "--prune", "--quiet")
	return err
}

func lines(s string) []string {
	var res []string
	for _, l := range strings.Split(s, "\n") {
		if strings.TrimSpace(l) != "" {
			res = append(res, l)
		}
	}
	return res
}

func short(h string) string {
	if len(h) > 7 {
		return h[:7]
	}
	return h
}

func samePath(a, b string) bool {
	ea, err1 := filepath.EvalSymlinks(a)
	eb, err2 := filepath.EvalSymlinks(b)
	if err1 == nil && err2 == nil {
		return ea == eb
	}
	return filepath.Clean(a) == filepath.Clean(b)
}
