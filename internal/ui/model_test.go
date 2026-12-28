package ui

import (
	"errors"
	"image/color"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/mbrown3321/treetop/internal/gh"
	"github.com/mbrown3321/treetop/internal/proc"
	"github.com/mbrown3321/treetop/internal/testrepo"
)

// squashedPR marks squashed as merged on GitHub, as a squash merge would:
// git can't see it as merged, only the PR says so.
var squashedPR = map[string]gh.PR{"squashed": {Number: 7, State: "MERGED"}}

// fixture is a repository with branches in the states the actions care about.
// Rows sort as: main (current), feature (worktree), then by commit age:
// unmerged, squashed, merged.
type fixture struct {
	dir     string // parent of all worktrees
	main    string // main worktree, on main
	feature string // linked worktree for feature, with one uncommitted file
}

func TestMain(m *testing.M) { testrepo.Main(m) }

func newFixture(t *testing.T) fixture {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir()) // git reports real paths (macOS: /var → /private/var)
	if err != nil {
		t.Fatal(err)
	}
	f := fixture{dir: dir}
	f.main = filepath.Join(f.dir, "repo")
	f.feature = filepath.Join(f.dir, "repo-feature")
	git := func(args ...string) { t.Helper(); testrepo.Git(t, f.main, args...) }

	testrepo.Git(t, f.dir, "init", "-q", "-b", "main", f.main)
	testrepo.Commit(t, f.main, "first", 10*time.Hour)
	git("branch", "merged") // reachable from main
	testrepo.Commit(t, f.main, "second", 5*time.Hour)
	for _, b := range []struct {
		name string
		age  time.Duration
	}{{"squashed", 4 * time.Hour}, {"unmerged", 3 * time.Hour}, {"feature", time.Hour}} {
		git("switch", "-q", "-c", b.name, "main")
		testrepo.Commit(t, f.main, b.name+" work", b.age)
	}
	git("switch", "-q", "main")
	git("worktree", "add", "-q", f.feature, "feature")
	if err := os.WriteFile(filepath.Join(f.feature, "wip.txt"), []byte("wip"), 0o644); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f fixture) branches(t *testing.T) string {
	t.Helper()
	return testrepo.Git(t, f.main, "branch", "--format=%(refname:short)")
}

func (f fixture) hasBranch(t *testing.T, name string) bool {
	t.Helper()
	return slices.Contains(strings.Split(f.branches(t), "\n"), name)
}

// harness drives a Model the way the Bubble Tea runtime would, but
// synchronously: every command runs immediately and its message is fed back.
type harness struct {
	t     *testing.T
	m     Model
	quit  bool
	other []tea.Msg // messages for the runtime itself, e.g. terminal queries
}

// start runs a model on dir as the program would, with prs standing in for gh.
func start(t *testing.T, dir string, prs map[string]gh.PR) *harness {
	t.Helper()
	return startWith(t, dir, func(string) (map[string]gh.PR, error) { return maps.Clone(prs), nil })
}

// startWith runs a model with the given PR lister; nil means gh is missing.
func startWith(t *testing.T, dir string, listPRs func(string) (map[string]gh.PR, error)) *harness {
	t.Helper()
	m := newModel(dir, listPRs)
	// A blinking cursor would hand back a timer command; keep it static.
	for _, in := range []*textinput.Model{&m.filter, &m.input} {
		st := in.Styles()
		st.Cursor.Blink = false
		in.SetStyles(st)
	}
	h := &harness{t: t, m: m}
	h.send(tea.WindowSizeMsg{Width: 140, Height: 30})
	h.run(m.Init())
	if h.m.err != nil {
		t.Fatal(h.m.err)
	}
	return h
}

func (h *harness) send(msg tea.Msg) {
	h.t.Helper()
	next, cmd := h.m.Update(msg)
	h.m = next.(Model)
	h.run(cmd)
}

func (h *harness) run(cmd tea.Cmd) {
	h.t.Helper()
	if cmd == nil {
		return
	}
	switch msg := cmd().(type) {
	case tea.BatchMsg:
		for _, c := range msg {
			h.run(c)
		}
	case tea.QuitMsg:
		h.quit = true
	case loadedMsg, doneMsg, prMsg:
		h.send(msg)
	default:
		h.other = append(h.other, msg)
	}
}

var named = map[string]rune{
	"enter": tea.KeyEnter, "esc": tea.KeyEscape, "up": tea.KeyUp, "down": tea.KeyDown,
}

// key is a key press: a name from `named`, or one rune.
func key(k string) tea.KeyPressMsg {
	if code, ok := named[k]; ok {
		return tea.KeyPressMsg{Code: code}
	}
	r := []rune(k)[0]
	return tea.KeyPressMsg{Code: r, Text: string(r)}
}

// press sends each key as its own message: a name from `named`, or one rune.
func (h *harness) press(keys ...string) {
	h.t.Helper()
	for _, k := range keys {
		h.send(key(k))
	}
}

// typeText types s one key at a time, as Bubble Tea v2 delivers it.
func (h *harness) typeText(s string) {
	h.t.Helper()
	for _, r := range s {
		h.send(key(string(r)))
	}
}

func (h *harness) names() []string {
	var res []string
	for _, r := range h.m.rows {
		res = append(res, r.Name)
	}
	return res
}

func (h *harness) selected() string {
	r, _ := h.m.selected()
	return r.Name
}

// selectRow moves the cursor to the named branch.
func (h *harness) selectRow(name string) {
	h.t.Helper()
	h.press("g")
	for h.selected() != name {
		before := h.m.cursor
		h.press("j")
		if h.m.cursor == before {
			h.t.Fatalf("no row %q in %v", name, h.names())
		}
	}
}

func (h *harness) wantStatus(substr string, isErr bool) {
	h.t.Helper()
	if !strings.Contains(h.m.status, substr) || h.m.isErr != isErr {
		h.t.Errorf("status = %q (err=%v), want %q (err=%v)", h.m.status, h.m.isErr, substr, isErr)
	}
}

// screen is the screen's text without colors.
func (h *harness) screen() string { return ansi.Strip(h.m.screen()) }

func (h *harness) wantView(substrs ...string) {
	h.t.Helper()
	v := h.screen()
	for _, s := range substrs {
		if !strings.Contains(v, s) {
			h.t.Errorf("view is missing %q:\n%s", s, v)
		}
	}
}

func TestNavigation(t *testing.T) {
	t.Parallel()
	h := start(t, newFixture(t).main, nil)
	want := []string{"main", "feature", "unmerged", "squashed", "merged"}
	if got := h.names(); !slices.Equal(got, want) {
		t.Fatalf("rows = %v, want %v", got, want)
	}
	steps := []struct {
		key, want string
	}{
		{"j", "feature"}, {"down", "unmerged"}, {"k", "feature"}, {"up", "main"},
		{"k", "main"}, // stays at the top
		{"G", "merged"}, {"j", "merged"}, {"g", "main"},
	}
	for _, s := range steps {
		h.press(s.key)
		if got := h.selected(); got != s.want {
			t.Errorf("after %q: selected %q, want %q", s.key, got, s.want)
		}
	}
}

func TestFilter(t *testing.T) {
	t.Parallel()
	h := start(t, newFixture(t).main, nil)
	h.press("/")
	h.typeText("MERGED") // case-insensitive
	if got, want := h.names(), []string{"unmerged", "merged"}; !slices.Equal(got, want) {
		t.Errorf("filtered rows = %v, want %v", got, want)
	}
	h.wantView("/ MERGED")
	h.press("enter") // keep the filter, back to the list
	if h.m.mode != modeList || h.m.filter.Value() != "MERGED" {
		t.Errorf("after enter: mode %v, filter %q", h.m.mode, h.m.filter.Value())
	}
	h.wantView("filter: MERGED")
	h.press("esc") // first esc clears the filter instead of quitting
	if h.quit || len(h.m.rows) != 5 {
		t.Errorf("after esc: quit=%v rows=%v", h.quit, h.names())
	}
	h.press("/")
	h.typeText("nothing-matches")
	h.wantView("no branches match the filter")
	h.press("esc")
	if h.m.mode != modeList || len(h.m.rows) != 5 {
		t.Errorf("esc in filter: mode %v rows %v", h.m.mode, h.names())
	}
	h.press("esc")
	if !h.quit {
		t.Error("esc with no filter should quit")
	}
}

func TestHelp(t *testing.T) {
	t.Parallel()
	h := start(t, newFixture(t).main, nil)
	h.press("?")
	h.wantView("treetop keys", "press any key to close")
	h.press("x")
	if h.m.mode != modeList || h.quit {
		t.Errorf("any key should close help: mode %v quit %v", h.m.mode, h.quit)
	}
}

func TestConfirmationsCancelWithoutChanges(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	h := start(t, f.main, squashedPR)
	before := f.branches(t)
	cases := []struct {
		row, key, title string
	}{
		{"feature", "d", "Remove worktree"},
		{"merged", "D", "Delete branch merged?"},
		{"main", "p", "Delete 2 merged branch(es)?"},
	}
	for _, c := range cases {
		for _, cancel := range []string{"n", "q", "esc"} { // q must not quit from a confirmation
			h.selectRow(c.row)
			h.press(c.key)
			if h.m.mode != modeConfirm {
				t.Fatalf("%s on %s: no confirmation (status %q)", c.key, c.row, h.m.status)
			}
			h.wantView(c.title, "y yes")
			h.press(cancel)
			if h.m.mode != modeList || h.m.confirm != nil || h.quit {
				t.Errorf("%s on %s, then %q: mode %v quit %v", c.key, c.row, cancel, h.m.mode, h.quit)
			}
		}
	}
	if got := f.branches(t); got != before {
		t.Errorf("branches changed after cancelling:\n%s\nwant\n%s", got, before)
	}
	if _, err := os.Stat(f.feature); err != nil {
		t.Errorf("feature worktree gone after cancelling: %v", err)
	}
}

func TestDeleteUnmergedBranchAsksTwice(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	h := start(t, f.main, nil)
	h.selectRow("unmerged")
	h.press("D")
	h.wantView("Delete branch unmerged?", "git branch -d unmerged")
	h.press("y") // git refuses -d: treetop asks again
	if h.m.mode != modeConfirm || !f.hasBranch(t, "unmerged") {
		t.Fatalf("after first yes: mode %v, branch kept=%v", h.m.mode, f.hasBranch(t, "unmerged"))
	}
	h.wantView("Force-delete unmerged branch unmerged?", "will be lost", "git branch -D unmerged")
	h.wantStatus("not fully merged", true)
	h.press("n")
	if h.m.mode != modeList || !f.hasBranch(t, "unmerged") {
		t.Fatal("cancelling the force-delete changed something")
	}
	h.press("D", "y") // ask again, and this time say yes twice
	h.press("y")
	if f.hasBranch(t, "unmerged") {
		t.Fatal("unmerged still exists after the second yes")
	}
	h.wantStatus("deleted unmerged", false)
	for _, n := range h.names() {
		if n == "unmerged" {
			t.Error("deleted branch still listed")
		}
	}
}

func TestDeleteMergedBranchAsksOnce(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	h := start(t, f.main, nil)
	h.selectRow("merged")
	h.press("D", "y")
	if f.hasBranch(t, "merged") || h.m.mode != modeList {
		t.Errorf("merged branch: exists=%v mode=%v", f.hasBranch(t, "merged"), h.m.mode)
	}
}

func TestRemoveDirtyWorktree(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	h := start(t, f.main, nil)
	h.selectRow("feature")
	h.press("d")
	h.wantView("Remove worktree AND discard changes?", "1 uncommitted change(s) will be lost", "Branch feature is kept")
	h.press("y")
	if _, err := os.Stat(f.feature); !os.IsNotExist(err) {
		t.Errorf("worktree still on disk: %v", err)
	}
	if !f.hasBranch(t, "feature") {
		t.Error("branch feature was deleted with its worktree")
	}
	h.wantStatus("removed worktree", false)
	h.selectRow("feature")
	if r, _ := h.m.selected(); r.WT != nil {
		t.Error("feature still shows a worktree after reload")
	}
}

func TestRemoveCleanWorktree(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	path := filepath.Join(f.dir, "repo-merged")
	testrepo.Git(t, f.main, "worktree", "add", "-q", path, "merged")
	h := start(t, f.main, nil)
	h.selectRow("merged")
	h.press("d")
	h.wantView("Remove worktree?", "Branch merged is kept")
	if v := h.screen(); strings.Contains(v, "discard") || strings.Contains(v, "will be lost") {
		t.Errorf("a clean worktree's confirmation talks about losing changes:\n%s", v)
	}
	h.press("y")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("worktree still on disk: %v", err)
	}
}

func TestWithoutGH(t *testing.T) {
	t.Parallel()
	h := startWith(t, newFixture(t).main, nil)
	if h.m.prBusy {
		t.Error("waiting for PRs although gh is missing")
	}
	h.wantView("gh not found: no PR status")
	h.press("r")
	if h.m.prBusy || h.m.prs != nil {
		t.Errorf("after r: prBusy=%v prs=%v", h.m.prBusy, h.m.prs)
	}
	h.wantView("gh not found: no PR status")
}

func TestRefusals(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	// Refusals leave the model in the list, so one harness per starting
	// directory serves every case.
	fromMain, fromFeature := start(t, f.main, nil), start(t, f.feature, nil)
	cases := []struct {
		name     string
		h        *harness
		row, key string
		status   string
	}{
		{"main worktree", fromMain, "main", "d", "refusing to remove the main worktree"},
		{"current worktree", fromFeature, "feature", "d", "can't remove the worktree treetop is running in"},
		{"checked-out branch", fromMain, "feature", "D", "checked out in a worktree"},
		{"no worktree to remove", fromMain, "merged", "d", "has no worktree"},
	}
	for _, c := range cases {
		c.h.selectRow(c.row)
		c.h.press(c.key)
		if c.h.m.mode != modeList {
			t.Errorf("%s: mode = %v, want the list (no confirmation)", c.name, c.h.m.mode)
		}
		if !strings.Contains(c.h.m.status, c.status) || !c.h.m.isErr {
			t.Errorf("%s: status = %q, want %q", c.name, c.h.m.status, c.status)
		}
	}
	if !f.hasBranch(t, "feature") || !f.hasBranch(t, "main") {
		t.Error("a refused action changed the repository")
	}
}

func TestRefuseDefaultBranch(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	// main is checked out nowhere, so only the default-branch rule stops D.
	testrepo.Git(t, f.main, "switch", "-q", "merged")
	h := start(t, f.main, nil)
	h.selectRow("main")
	h.press("D")
	h.wantStatus("refusing to delete the default branch", true)
	if h.m.mode != modeList || !f.hasBranch(t, "main") {
		t.Error("D on the default branch was not refused")
	}
}

func TestPRStatusAndRefresh(t *testing.T) {
	t.Parallel()
	h := start(t, newFixture(t).main, map[string]gh.PR{
		"feature": {Number: 3, State: "OPEN", Checks: gh.ChecksPass},
	})
	h.wantView("#3 open ✓", "● gh")
	h.m.listPRs = func(string) (map[string]gh.PR, error) {
		return map[string]gh.PR{"feature": {Number: 3, State: "MERGED"}}, nil
	}
	h.press("r")
	h.wantView("#3 merged")
	h.wantStatus("refreshed", false)
}

func TestNewWorktree(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	h := start(t, f.main, nil)

	// An existing branch without a worktree is suggested; enter accepts it.
	h.selectRow("merged")
	h.press("n")
	if h.m.mode != modeNew || h.m.input.Placeholder != "merged" {
		t.Fatalf("mode %v, placeholder %q", h.m.mode, h.m.input.Placeholder)
	}
	h.wantView("→ ", string(filepath.Separator)+"repo-merged")
	h.press("enter")
	path := filepath.Join(f.dir, "repo-merged")
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("worktree not created: %v", err)
	}
	if r, _ := h.m.selected(); r.Name != "merged" || r.WT == nil {
		t.Errorf("cursor on %q (worktree %v), want merged with a worktree", r.Name, r.WT)
	}
	h.wantStatus("checked out merged", false)

	// Typing replaces the suggestion and creates a new branch from the default branch.
	h.selectRow("unmerged")
	h.press("n")
	h.typeText("feat/new")
	h.press("enter")
	path = filepath.Join(f.dir, "repo-feat-new")
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("worktree not created: %v", err)
	}
	if got := testrepo.Git(t, path, "rev-parse", "HEAD"); got != testrepo.Git(t, f.main, "rev-parse", "main") {
		t.Error("new branch does not start at main")
	}
	if r, _ := h.m.selected(); r.Name != "feat/new" || r.WT == nil {
		t.Errorf("cursor on %q, want feat/new", r.Name)
	}
	h.wantStatus("created branch feat/new", false)

	// No suggestion (the row already has a worktree) and nothing typed: nothing happens.
	h.selectRow("main")
	h.press("n")
	if h.m.input.Placeholder == "main" {
		t.Error("a branch that is checked out was suggested")
	}
	before := f.branches(t)
	h.press("enter")
	if h.m.mode != modeList || f.branches(t) != before {
		t.Error("enter on an empty prompt created something")
	}

	// A branch that already has a worktree is refused.
	h.press("n")
	h.typeText("feature")
	h.press("enter")
	h.wantStatus("already checked out", true)

	// esc cancels without creating anything.
	h.press("n")
	h.typeText("never")
	h.press("esc")
	if f.hasBranch(t, "never") || h.m.mode != modeList {
		t.Error("esc in the new-worktree prompt created a branch")
	}
}

func TestWorktreePathsInMessagesAreShort(t *testing.T) {
	f := newFixture(t)
	t.Setenv("HOME", f.dir)
	t.Setenv("USERPROFILE", f.dir) // Windows
	h := start(t, f.main, nil)
	path := "~" + string(filepath.Separator) + "repo-feat-new"

	h.press("n")
	h.typeText("feat/new")
	h.press("enter")
	h.wantStatus("created branch feat/new at "+path, false)

	h.press("n")
	h.typeText("feat/new")
	h.press("enter")
	h.wantStatus("already checked out at "+path, true)

	h.selectRow("feat/new")
	h.press("d")
	h.wantView("Remove worktree?", path)
	h.press("y")
	h.wantStatus("removed worktree "+path, false)

	// A worktree whose folder is gone.
	h.press("n")
	h.typeText("feat/new")
	h.press("enter")
	if err := os.RemoveAll(filepath.Join(f.dir, "repo-feat-new")); err != nil {
		t.Fatal(err)
	}
	h.press("r")
	h.selectRow("feat/new")
	h.press("d")
	h.wantView(path + " no longer exists.")
}

func TestPrune(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	h := start(t, f.main, squashedPR)
	h.press("p")
	h.wantView("Delete 2 merged branch(es)?", "merged", "squashed", "(PR merged, -D)")
	h.press("y")
	for _, b := range []string{"merged", "squashed"} {
		if f.hasBranch(t, b) {
			t.Errorf("%s not pruned", b)
		}
	}
	for _, b := range []string{"main", "feature", "unmerged"} {
		if !f.hasBranch(t, b) {
			t.Errorf("%s was pruned", b)
		}
	}
	h.wantStatus("deleted 2 branch(es)", false)

	h.press("p")
	if h.m.mode != modeList {
		t.Error("nothing left to prune, but a confirmation opened")
	}
	h.wantStatus("no merged branches to prune", false)
}

func TestAltScreen(t *testing.T) {
	t.Parallel()
	h := start(t, newFixture(t).main, nil)
	v := h.m.View()
	if !v.AltScreen {
		t.Error("the UI should draw on the alternate screen")
	}
	// The screen goes through safe: even a style that emits a hyperlink can't
	// send one.
	st := *h.m.st
	st.title = st.title.Hyperlink("https://x.example/")
	h.m.st = &st
	if strings.Contains(ansi.Strip(h.m.screen()), "treetop") && strings.Contains(h.m.View().Content, "\x1b]8;") {
		t.Error("the screen doesn't go through safe")
	}
}

func TestPaste(t *testing.T) {
	t.Parallel()
	h := start(t, newFixture(t).main, nil)
	h.send(tea.PasteMsg{Content: "D"}) // the list ignores pastes: no delete question
	if h.m.mode != modeList {
		t.Fatalf("a paste in the list changed mode to %v", h.m.mode)
	}
	h.press("/")
	h.send(tea.PasteMsg{Content: "unmerg"})
	if got := h.names(); !slices.Equal(got, []string{"unmerged"}) {
		t.Errorf("after pasting into the filter: rows %v", got)
	}
	h.press("esc", "n")
	h.send(tea.PasteMsg{Content: "feat/pasted"})
	if got := h.m.newBranchName(); got != "feat/pasted" {
		t.Errorf("after pasting into the new-worktree prompt: %q", got)
	}
}

func TestBackgroundColor(t *testing.T) {
	t.Parallel()
	h := start(t, newFixture(t).main, nil)
	query := reflect.TypeOf(tea.RequestBackgroundColor())
	if !slices.ContainsFunc(h.other, func(m tea.Msg) bool { return reflect.TypeOf(m) == query }) {
		t.Errorf("start-up never asked the terminal for its background color: %v", h.other)
	}
	h.send(tea.BackgroundColorMsg{Color: color.Black})
	if want := newStyles(true).green.GetForeground(); h.m.st.green.GetForeground() != want {
		t.Fatal("dark background: green has the light-background color")
	}
	h.send(tea.BackgroundColorMsg{Color: color.White})
	if want := newStyles(false).green.GetForeground(); h.m.st.green.GetForeground() != want {
		t.Error("light background: green kept its dark-background color")
	}
	if h.m.filter.Styles().Cursor.Blink {
		t.Error("restyling turned cursor blink back on")
	}
	if h.m.spin.Style.GetForeground() != h.m.st.cyan.GetForeground() {
		t.Error("spinner kept its dark-background color")
	}
}

func TestEnter(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	h := start(t, f.main, nil)
	h.selectRow("merged")
	h.press("enter")
	if h.quit || h.m.Chosen != "" {
		t.Error("enter on a branch without a worktree should not quit")
	}
	h.wantStatus("no worktree for merged", true)

	h.selectRow("feature")
	h.press("enter")
	if !h.quit || h.m.Chosen != f.feature {
		t.Errorf("quit=%v chosen=%q, want %q", h.quit, h.m.Chosen, f.feature)
	}
}

// withOrigin gives the fixture's main branch an upstream in a bare origin that
// is one commit ahead, so main is one behind once fetched.
func withOrigin(t *testing.T, f fixture) {
	t.Helper()
	git := func(args ...string) { t.Helper(); testrepo.Git(t, f.main, args...) }
	git("init", "-q", "--bare", filepath.Join(f.dir, "origin.git"))
	git("remote", "add", "origin", filepath.Join(f.dir, "origin.git"))
	git("push", "-q", "-u", "origin", "main")
	git("switch", "-q", "--detach")
	testrepo.Commit(t, f.main, "upstream work", time.Minute)
	git("push", "-q", "origin", "HEAD:main")
	git("switch", "-q", "main")
	git("update-ref", "refs/remotes/origin/main", "main") // the push moved it; only a fetch should
}

func TestFetch(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	withOrigin(t, f)
	h := start(t, f.main, nil)
	if b := h.m.rows[0].Branch; b.Name != "main" || b.Behind != 0 {
		t.Fatalf("before fetch: %s behind %d", b.Name, b.Behind)
	}

	// Step by hand to see the spinner before the fetch completes.
	next, cmd := h.m.Update(key("f"))
	h.m = next.(Model)
	if h.m.busy != "fetching" {
		t.Errorf("busy = %q, want fetching", h.m.busy)
	}
	h.wantView("fetching")
	h.run(cmd)

	h.wantStatus("fetched all remotes", false)
	if h.m.busy != "" {
		t.Errorf("still busy: %q", h.m.busy)
	}
	if b := h.m.rows[0].Branch; b.Behind != 1 {
		t.Errorf("after fetch: main behind %d, want 1", b.Behind)
	}
	h.wantView("↓1")
}

func TestFetchError(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	testrepo.Git(t, f.main, "remote", "add", "bad", "../nope.git")
	h := start(t, f.main, nil)
	lines := len(strings.Split(h.screen(), "\n"))

	h.press("f")
	h.wantStatus("does not appear to be a git repository", true)
	if !strings.Contains(h.m.status, "\n") {
		t.Fatalf("want a multi-line git error to check the layout, got %q", h.m.status)
	}
	v := h.screen()
	if got := len(strings.Split(v, "\n")); got != lines {
		t.Errorf("view has %d lines after the error, want %d:\n%s", got, lines, v)
	}
	h.wantView("does not appear to be a git repository")
}

func TestOpenPRWithoutPR(t *testing.T) {
	t.Parallel()
	dir := newFixture(t).main
	prs := func(string) (map[string]gh.PR, error) { return maps.Clone(squashedPR), nil }
	failing := func(string) (map[string]gh.PR, error) { return nil, errors.New("not a GitHub repo") }

	for _, tc := range []struct {
		name    string
		listPRs func(string) (map[string]gh.PR, error)
		loading bool
		want    string
	}{
		{"gh missing", nil, false, "gh not found"},
		{"gh failed", failing, false, "pull requests unavailable: not a GitHub repo"},
		{"still loading", prs, true, "still loading pull requests"},
		{"no PR", prs, false, "no pull request for unmerged"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h := startWith(t, dir, tc.listPRs)
			h.m.prBusy = tc.loading
			h.selectRow("unmerged")
			h.press("o")
			h.wantStatus(tc.want, true)
		})
	}
}

func TestEditorDone(t *testing.T) {
	t.Parallel()
	notFound := proc.Editor("treetop-no-such-editor", t.TempDir()).Run() // exits 127
	for _, tc := range []struct {
		name, editor string
		err          error
		want         string
	}{
		{"not found", "treetop-no-such-editor", notFound, "editor not found: treetop-no-such-editor"},
		{"failed", "false", errors.New("exit status 1"), "editor false: exit status 1"},
	} {
		msg := editorDone(tc.editor)(tc.err).(doneMsg)
		if msg.err == nil || !strings.Contains(msg.err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want %q", tc.name, msg.err, tc.want)
		}
	}
	if msg := editorDone("vi")(nil).(doneMsg); msg.err != nil || msg.ok != "back from vi" || !msg.refresh {
		t.Errorf("clean exit: %+v", msg)
	}
}

func TestDarkBackground(t *testing.T) {
	for in, want := range map[string]bool{
		"": true, "15;0": true, "7;8": true, "0;15": false, "0;7": false, "0;default;15": false, "junk": true,
	} {
		if got := darkBackground(in); got != want {
			t.Errorf("darkBackground(%q) = %v, want %v", in, got, want)
		}
	}
}

// Text from commits, branch names and paths can carry terminal escape
// sequences. They must be shown, written out, rather than sent: only the
// styles' own colors may reach the terminal, columns stay aligned, and actions
// still use the exact branch name.
func TestHostileTextIsShownNotSent(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	evil := "evil\u009b2J"                            // C1 CSI: git allows it in ref names
	path := filepath.Join(f.dir, "wt-\u009b8mhidden") // conceal, in a form Windows allows in a folder name
	testrepo.Git(t, f.main, "branch", evil, "merged")
	testrepo.Git(t, f.main, "worktree", "add", "-q", path, "unmerged")
	testrepo.Git(t, f.main, "commit", "-q", "--allow-empty", "-m", "see \x1b]8;;https://x.example/\x07docs \x1b]52;c;ZXZpbA==\x07")
	h := start(t, f.main, nil)
	h.send(doneMsg{err: errors.New("fatal: remote said \x1b[8mhidden")})

	content := h.m.View().Content
	if rest := regexp.MustCompile("\x1b\\[[0-9;:]*m").ReplaceAllString(content, ""); strings.ContainsAny(rest, "\x1b\u009b") {
		t.Errorf("an escape sequence other than the styles' colors reaches the terminal:\n%q", rest)
	}
	plain := ansi.Strip(content)
	for _, want := range []string{
		`evil\u009b2J`,                           // the name, written out
		`wt-\u009b8mhidden`,                      // the path
		`see \x1b]8;;https://x.example/\x07docs`, // the subject
		`remote said \x1b[8mhidden`,              // the status line
	} {
		if !strings.Contains(plain, want) {
			t.Errorf("screen doesn't show %s:\n%s", want, plain)
		}
	}

	for _, l := range strings.Split(plain, "\n") {
		if strings.HasPrefix(l, "commit") && !strings.Contains(l, `see \x1b]8;;`) {
			t.Errorf("detail pane doesn't write out the subject: %q", l)
		}
	}

	// Every table row is as wide as the header.
	lines := strings.Split(plain, "\n")
	for _, l := range lines[3 : 3+len(h.m.rows)] {
		if got, want := ansi.StringWidth(l), ansi.StringWidth(lines[2]); got != want {
			t.Errorf("row is %d columns, header %d: %q", got, want, l)
		}
	}

	h.selectRow("unmerged")
	h.wantView(`wt-\u009b8mhidden`, "path     "+Display(tilde(path)))

	h.selectRow(evil)
	h.press("D")
	h.wantView(`Delete branch evil\u009b2J?`)
	h.press("y")
	if f.hasBranch(t, evil) {
		t.Errorf("D did not delete %q: %s", evil, h.m.status)
	}
}

func TestDisplay(t *testing.T) {
	for in, want := range map[string]string{
		"feat/x":              "feat/x",
		"évite ☕ 修正":          "évite ☕ 修正",
		"a\x1b[8mb":           `a\x1b[8mb`,
		"c1\u009b2J":          `c1\u009b2J`,
		"bell\x07 del\x7f\tx": `bell\x07 del\x7f\x09x`,
		"a\x9b8mb":            `a\x9b8mb`, // C1 CSI as a raw byte, not UTF-8
		"cp1252 \x9eluté":     `cp1252 \x9eluté`,
		"ma\u200bin":          `ma\u200bin`,    // zero-width space
		"\u202egnp.exe":       `\u202egnp.exe`, // bidi override
		"line\u2028sep":       `line\u2028sep`,
	} {
		if got := Display(in); got != want {
			t.Errorf("Display(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSafe(t *testing.T) {
	red := lipgloss.NewStyle().Foreground(lipgloss.Color("#ff0000")).Render("red")
	for in, want := range map[string]string{
		red + "\nnext": red + "\nnext", // the styles' colors and newlines stay
		"a\x1b]8;;https://x/\x1b\\b\x1b]8;;\x1b\\": "ab",       // hyperlink
		"x\x1b]52;c;ZXZpbA==\x07y":                 "xy",       // clipboard write
		"\x1b[2J\x1b[Hz\x1b[?1049l":                "z",        // clear, home, leave alt screen
		"k\x1b[>4;2mk":                             "kk",       // modifyOtherKeys, not a color
		"t\x07a\bb\rc\u009b31md":                   "tabc31md", // C0 and C1 controls
	} {
		if got := safe(in); got != want {
			t.Errorf("safe(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDisplayMessage(t *testing.T) {
	got := displayMessage("fatal: dubious\r\n\tgit config \x1b[8mx\n")
	if want := "fatal: dubious\n    git config \\x1b[8mx\n"; got != want {
		t.Errorf("displayMessage = %q, want %q", got, want)
	}
}

// A fatal load error keeps its lines, so git's hints stay readable.
func TestFatalErrorKeepsLines(t *testing.T) {
	var m tea.Model = New(t.TempDir())
	m, _ = m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	next, _ := m.Update(loadedMsg{err: errors.New("detected dubious ownership\n\tgit config --global --add safe.directory /x")})
	if got := ansi.Strip(next.(Model).View().Content); !strings.Contains(got, "ownership\n    git config") {
		t.Errorf("fatal error lost its lines:\n%s", got)
	}
}
