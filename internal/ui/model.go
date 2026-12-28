// Package ui implements the treetop Bubble Tea program.
package ui

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/mbrown3321/treetop/internal/gh"
	"github.com/mbrown3321/treetop/internal/git"
	"github.com/mbrown3321/treetop/internal/proc"
)

type mode int

const (
	modeList mode = iota
	modeFilter
	modeNew
	modeConfirm
	modeHelp
)

type confirm struct {
	title string
	lines func(st *styles) []string // styled when drawn, so colors follow the terminal
	yes   func() tea.Cmd
}

// plain is confirmation text with no styling.
func plain(lines ...string) func(*styles) []string {
	return func(*styles) []string { return lines }
}

// Model is the root Bubble Tea model.
type Model struct {
	dir     string
	repo    *git.Repo
	err     error
	prs     map[string]gh.PR
	prErr   error
	prBusy  bool
	listPRs func(dir string) (map[string]gh.PR, error) // nil when gh is unavailable
	busy    string                                     // label of a running git operation

	rows   []git.Row // rows after filtering
	cursor int
	offset int
	width  int
	height int

	mode    mode
	filter  textinput.Model
	input   textinput.Model
	confirm *confirm
	spin    spinner.Model
	st      *styles
	status  string
	isErr   bool
	focus   string // branch to select after the next load

	// Chosen is the worktree path picked with enter; empty if none.
	Chosen string
}

// New builds a model for the repository containing dir, with PR status from
// the gh CLI when it is installed.
func New(dir string) Model {
	var list func(string) (map[string]gh.PR, error)
	if gh.Available() {
		list = gh.List
	}
	return newModel(dir, list)
}

// newModel builds a model that gets PRs from listPRs; nil means no PR status.
func newModel(dir string, listPRs func(string) (map[string]gh.PR, error)) Model {
	f := textinput.New()
	f.Prompt = "/ "
	f.Placeholder = "filter branches"
	in := textinput.New()
	in.Prompt = "branch › "
	in.Placeholder = "feat/my-idea"
	sp := spinner.New(spinner.WithSpinner(spinner.MiniDot))
	m := Model{dir: dir, filter: f, input: in, spin: sp, listPRs: listPRs, prBusy: listPRs != nil}
	// Corrected once the terminal answers the background query; some don't.
	m.setStyles(darkBackground(os.Getenv("COLORFGBG")))
	return m
}

// darkBackground guesses the background from $COLORFGBG ("fg;bg" or
// "fg;default;bg", ANSI color numbers), as Lip Gloss v1 did. White (7) and
// bright white (15) are light; anything else, or no value, counts as dark.
func darkBackground(colorfgbg string) bool {
	f := strings.Split(colorfgbg, ";")
	bg := f[len(f)-1]
	return bg != "7" && bg != "15"
}

// setStyles picks colors for a dark or light terminal background.
func (m *Model) setStyles(dark bool) {
	m.st = newStyles(dark)
	m.spin.Style = m.st.cyan
	for _, in := range []*textinput.Model{&m.filter, &m.input} {
		s := textinput.DefaultStyles(dark)
		s.Cursor.Blink = in.Styles().Cursor.Blink // a setting, not a color
		in.SetStyles(s)
	}
}

// updateInput hands msg to the text input of the current mode, if any.
func (m Model) updateInput(msg tea.Msg) (Model, tea.Cmd) {
	var cmd tea.Cmd
	switch m.mode {
	case modeFilter:
		m.filter, cmd = m.filter.Update(msg)
		m.applyFilter()
	case modeNew:
		m.input, cmd = m.input.Update(msg)
	}
	return m, cmd
}

type loadedMsg struct {
	repo *git.Repo
	err  error
}
type prMsg struct {
	prs map[string]gh.PR
	err error
}
type doneMsg struct {
	ok      string
	err     error
	refresh bool
	after   *confirm // follow-up question, e.g. force after a refusal
	focus   string   // branch to select once reloaded
}

func (m Model) load() tea.Cmd {
	return func() tea.Msg {
		r, err := git.Load(m.dir)
		return loadedMsg{r, err}
	}
}

func (m Model) loadPRs() tea.Cmd {
	if m.listPRs == nil {
		return nil
	}
	list, dir := m.listPRs, m.dir
	return func() tea.Msg {
		prs, err := list(dir)
		return prMsg{prs, err}
	}
}

// Init starts loading git state and PR status in parallel.
func (m Model) Init() tea.Cmd {
	return tea.Batch(m.load(), m.loadPRs(), m.spin.Tick, tea.RequestBackgroundColor)
}

func (m *Model) applyFilter() {
	if m.repo == nil {
		m.rows = nil
		return
	}
	q := strings.ToLower(strings.TrimSpace(m.filter.Value()))
	m.rows = nil
	for _, r := range m.repo.Rows {
		if q == "" || strings.Contains(strings.ToLower(r.Name), q) {
			m.rows = append(m.rows, r)
		}
	}
	if m.cursor >= len(m.rows) {
		m.cursor = len(m.rows) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
}

func (m Model) selected() (git.Row, bool) {
	if m.cursor < 0 || m.cursor >= len(m.rows) {
		return git.Row{}, false
	}
	return m.rows[m.cursor], true
}

func (m *Model) setStatus(s string, isErr bool) { m.status, m.isErr = s, isErr }

// Update handles messages and key presses.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return m, cmd
	case loadedMsg:
		m.busy = ""
		m.repo, m.err = msg.repo, msg.err
		// Keep the cursor on the same branch across refreshes.
		name := m.focus
		m.focus = ""
		if r, ok := m.selected(); ok && name == "" {
			name = r.Name
		}
		m.applyFilter()
		for i, r := range m.rows {
			if r.Name == name {
				m.cursor = i
			}
		}
		return m, nil
	case prMsg:
		m.prBusy = false
		m.prs, m.prErr = msg.prs, msg.err
		return m, nil
	case doneMsg:
		m.busy = ""
		if msg.err != nil {
			m.setStatus(msg.err.Error(), true)
		} else if msg.ok != "" {
			m.setStatus(msg.ok, false)
		}
		if msg.focus != "" && msg.err == nil {
			m.focus = msg.focus
		}
		if msg.after != nil {
			m.confirm, m.mode = msg.after, modeConfirm
		}
		if msg.refresh {
			return m, m.load()
		}
		return m, nil
	case tea.BackgroundColorMsg:
		m.setStyles(msg.IsDark())
		return m, nil
	case tea.KeyPressMsg:
		return m.handleKey(msg)
	}
	// Pastes, cursor blinks and the like belong to the focused text input.
	return m.updateInput(msg)
}

func (m Model) handleKey(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if k.String() == "ctrl+c" {
		return m, tea.Quit
	}
	switch m.mode {
	case modeHelp:
		m.mode = modeList
		return m, nil
	case modeConfirm:
		c := m.confirm
		m.mode, m.confirm = modeList, nil
		if k.String() == "y" || k.String() == "Y" {
			return m, c.yes()
		}
		m.setStatus("", false)
		return m, nil
	case modeFilter:
		switch k.String() {
		case "esc":
			m.filter.SetValue("")
			m.filter.Blur()
			m.mode = modeList
			m.applyFilter()
			return m, nil
		case "enter", "up", "down":
			m.filter.Blur()
			m.mode = modeList
			if k.String() == "enter" {
				return m, nil
			}
			return m.handleKey(k)
		}
		return m.updateInput(k)
	case modeNew:
		switch k.String() {
		case "esc":
			m.mode = modeList
			m.input.Blur()
			return m, nil
		case "enter":
			m.mode = modeList
			m.input.Blur()
			return m.createWorktree(m.newBranchName())
		}
		return m.updateInput(k)
	}

	// modeList
	switch k.String() {
	case "q", "esc":
		if k.String() == "esc" && m.filter.Value() != "" {
			m.filter.SetValue("")
			m.applyFilter()
			return m, nil
		}
		return m, tea.Quit
	case "j", "down":
		if m.cursor < len(m.rows)-1 {
			m.cursor++
		}
	case "k", "up":
		if m.cursor > 0 {
			m.cursor--
		}
	case "g", "home":
		m.cursor = 0
	case "G", "end":
		m.cursor = max(0, len(m.rows)-1)
	case "?":
		m.mode = modeHelp
	case "/":
		m.mode = modeFilter
		return m, m.filter.Focus()
	case "r":
		m.setStatus("refreshed", false)
		m.prBusy = m.listPRs != nil
		return m, tea.Batch(m.load(), m.loadPRs())
	case "f":
		if m.repo == nil {
			return m, nil
		}
		m.busy = "fetching"
		root := m.repo.Root
		m.prBusy = m.listPRs != nil
		return m, tea.Batch(func() tea.Msg {
			err := git.Fetch(root)
			return doneMsg{ok: "fetched all remotes", err: err, refresh: true}
		}, m.loadPRs())
	case "enter":
		r, ok := m.selected()
		if !ok {
			return m, nil
		}
		if r.WT == nil {
			m.setStatus("no worktree for "+r.Name+" — press n to create one", true)
			return m, nil
		}
		m.Chosen = r.WT.Path
		return m, tea.Quit
	case "e":
		return m.openEditor()
	case "n":
		// Suggest the selected branch when it has no worktree yet; enter on an
		// empty input accepts the suggestion, typing replaces it.
		m.input.SetValue("")
		m.input.Placeholder = "new or existing branch"
		if r, ok := m.selected(); ok && r.WT == nil && r.Branch != nil && r.Branch.Name != "" {
			m.input.Placeholder = r.Name
		}
		m.mode = modeNew
		return m, m.input.Focus()
	case "d":
		return m.askRemoveWorktree()
	case "D":
		return m.askDeleteBranch()
	case "p":
		return m.askPrune()
	case "o":
		return m.openPR()
	}
	return m, nil
}

func (m Model) openEditor() (tea.Model, tea.Cmd) {
	r, ok := m.selected()
	if !ok || r.WT == nil || r.WT.Prunable {
		m.setStatus("no worktree to open — press n to create one", true)
		return m, nil
	}
	editor := strings.TrimSpace(os.Getenv("VISUAL"))
	if editor == "" {
		editor = strings.TrimSpace(os.Getenv("EDITOR"))
	}
	if editor == "" {
		editor = "vi"
	}
	return m, tea.ExecProcess(proc.Editor(editor, r.WT.Path), editorDone(editor))
}

// editorDone reports how the editor exited once treetop has the screen back.
func editorDone(editor string) tea.ExecCallback {
	return func(err error) tea.Msg {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 127 { // the shell found no such command
			err = fmt.Errorf("editor not found: %s (set $VISUAL or $EDITOR)", editor)
		} else if err != nil {
			err = fmt.Errorf("editor %s: %w", editor, err)
		}
		return doneMsg{ok: "back from " + editor, err: err, refresh: true}
	}
}

func (m Model) createWorktree(branch string) (tea.Model, tea.Cmd) {
	if branch == "" || m.repo == nil {
		return m, nil
	}
	repo := m.repo
	path := repo.NewWorktreePath(branch)
	exists := false
	for _, r := range repo.Rows {
		if r.Branch != nil && r.Branch.Name == branch {
			if r.WT != nil {
				m.setStatus(branch+" is already checked out at "+tilde(r.WT.Path), true)
				return m, nil
			}
			exists = true
		}
	}
	m.busy = "creating worktree"
	return m, func() tea.Msg {
		err := git.AddWorktree(repo.Root, path, branch, !exists, repo.Default)
		verb := "checked out " + branch
		if !exists {
			verb = "created branch " + branch
		}
		return doneMsg{ok: fmt.Sprintf("%s at %s", verb, tilde(path)), err: err, refresh: true, focus: branch}
	}
}

func (m Model) askRemoveWorktree() (tea.Model, tea.Cmd) {
	r, ok := m.selected()
	switch {
	case !ok || r.WT == nil:
		m.setStatus("selected branch has no worktree", true)
		return m, nil
	case r.WT.Main:
		m.setStatus("refusing to remove the main worktree", true)
		return m, nil
	case r.Current:
		m.setStatus("can't remove the worktree treetop is running in", true)
		return m, nil
	}
	root, path, name := m.repo.Root, r.WT.Path, r.Name
	if r.WT.Prunable {
		m.confirm = &confirm{
			title: "Prune stale worktree?",
			lines: plain(Display(tilde(path))+" no longer exists.", "Run `git worktree prune` to forget it?"),
			yes: func() tea.Cmd {
				return func() tea.Msg {
					return doneMsg{ok: "pruned stale worktrees", err: git.PruneWorktrees(root), refresh: true}
				}
			},
		}
		m.mode = modeConfirm
		return m, nil
	}
	force := r.WT.Dirty > 0
	title, dirty := "Remove worktree?", r.WT.Dirty
	if force {
		title = "Remove worktree AND discard changes?"
	}
	lines := func(st *styles) []string {
		l := []string{Display(tilde(path)), "Branch " + Display(name) + " is kept."}
		if force {
			l = append(l, st.red.Render(fmt.Sprintf("%d uncommitted change(s) will be lost.", dirty)))
		}
		return l
	}
	if r.WT.Locked {
		m.setStatus("worktree is locked — unlock it with git worktree unlock first", true)
		return m, nil
	}
	m.confirm = &confirm{title: title, lines: lines, yes: func() tea.Cmd {
		return func() tea.Msg {
			err := git.RemoveWorktree(root, path, force)
			return doneMsg{ok: "removed worktree " + tilde(path), err: err, refresh: true}
		}
	}}
	m.mode = modeConfirm
	return m, nil
}

func (m Model) askDeleteBranch() (tea.Model, tea.Cmd) {
	r, ok := m.selected()
	switch {
	case !ok || r.Branch == nil || r.Branch.Name == "":
		m.setStatus("nothing to delete", true)
		return m, nil
	case r.WT != nil:
		m.setStatus(r.Name+" is checked out in a worktree — remove it first (d)", true)
		return m, nil
	case r.Default:
		m.setStatus("refusing to delete the default branch", true)
		return m, nil
	}
	root, name := m.repo.Root, r.Name
	m.confirm = &confirm{
		title: "Delete branch " + name + "?",
		lines: plain("git branch -d " + Display(name)),
		yes:   func() tea.Cmd { return deleteBranchCmd(root, name) },
	}
	m.mode = modeConfirm
	return m, nil
}

func deleteBranchCmd(root, name string) tea.Cmd {
	return func() tea.Msg {
		err := git.DeleteBranch(root, name, false)
		if err != nil && strings.Contains(err.Error(), "not fully merged") {
			return doneMsg{
				err: fmt.Errorf("%s is not fully merged", name),
				after: &confirm{
					title: "Force-delete unmerged branch " + name + "?",
					lines: func(st *styles) []string {
						return []string{st.red.Render("Commits only on this branch will be lost."), "git branch -D " + Display(name)}
					},
					yes: func() tea.Cmd {
						return func() tea.Msg {
							return doneMsg{ok: "deleted " + name, err: git.DeleteBranch(root, name, true), refresh: true}
						}
					},
				},
			}
		}
		return doneMsg{ok: "deleted " + name, err: err, refresh: true}
	}
}

func (m Model) askPrune() (tea.Model, tea.Cmd) {
	if m.repo == nil {
		return m, nil
	}
	type cand struct {
		name  string
		force bool // merged via PR (squash/rebase), so git can't see it as merged
	}
	var cands []cand
	for _, r := range m.repo.Rows {
		if r.Branch == nil || r.WT != nil || r.Default || r.Branch.Name == "" {
			continue
		}
		if r.Branch.Merged {
			cands = append(cands, cand{r.Name, false})
		} else if pr, ok := m.prs[r.Name]; ok && pr.State == "MERGED" {
			cands = append(cands, cand{r.Name, true})
		}
	}
	if len(cands) == 0 {
		m.setStatus("no merged branches to prune", false)
		return m, nil
	}
	def := m.repo.Default
	lines := func(st *styles) []string {
		l := []string{"Branches without a worktree, merged into " + Display(def) + " or via a merged PR:", ""}
		for i, c := range cands {
			if i == 12 {
				l = append(l, st.dim.Render(fmt.Sprintf("  … and %d more", len(cands)-i)))
				break
			}
			note := ""
			if c.force {
				note = st.dim.Render("  (PR merged, -D)")
			}
			l = append(l, "  "+Display(c.name)+note)
		}
		return l
	}
	root := m.repo.Root
	m.confirm = &confirm{
		title: fmt.Sprintf("Delete %d merged branch(es)?", len(cands)),
		lines: lines,
		yes: func() tea.Cmd {
			return func() tea.Msg {
				var failed []string
				for _, c := range cands {
					if err := git.DeleteBranch(root, c.name, c.force); err != nil {
						failed = append(failed, c.name)
					}
				}
				if len(failed) > 0 {
					return doneMsg{err: fmt.Errorf("could not delete: %s", strings.Join(failed, ", ")), refresh: true}
				}
				return doneMsg{ok: fmt.Sprintf("deleted %d branch(es)", len(cands)), refresh: true}
			}
		},
	}
	m.mode = modeConfirm
	return m, nil
}

func (m Model) openPR() (tea.Model, tea.Cmd) {
	r, ok := m.selected()
	if !ok {
		return m, nil
	}
	pr, has := m.prs[r.Name]
	if !has {
		msg := "no pull request for " + r.Name
		if _, why := m.prsMissing(); why != "" {
			msg = why
		}
		m.setStatus(msg, true)
		return m, nil
	}
	dir := m.repo.Root
	return m, func() tea.Msg {
		return doneMsg{ok: fmt.Sprintf("opened #%d in browser", pr.Number), err: gh.OpenInBrowser(dir, pr.Number)}
	}
}

// prsMissing says why there is no PR status, briefly for the header and in
// full for the status line; both are empty once PRs have loaded.
func (m Model) prsMissing() (short, long string) {
	switch {
	case m.listPRs == nil:
		return "gh not found: no PR status", "gh not found: install the GitHub CLI to open pull requests"
	case m.prBusy:
		return "loading PRs", "still loading pull requests"
	case m.prErr != nil:
		return "PRs unavailable", "pull requests unavailable: " + m.prErr.Error()
	}
	return "", ""
}

// newBranchName is what the new-worktree prompt would create: the typed
// text, or the suggested branch when nothing was typed.
func (m Model) newBranchName() string {
	if v := strings.TrimSpace(m.input.Value()); v != "" {
		return v
	}
	if m.input.Placeholder != "new or existing branch" {
		return m.input.Placeholder
	}
	return ""
}
