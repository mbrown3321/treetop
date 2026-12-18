package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/mbrown3321/treetop/internal/gh"
	"github.com/mbrown3321/treetop/internal/git"
	"github.com/mbrown3321/treetop/internal/proc"
)

const detailHeight = 4

// View renders the whole screen on the alternate screen.
func (m Model) View() tea.View {
	v := tea.NewView(safe(m.screen()))
	v.AltScreen = true
	return v
}

// Display makes text from git, gh or a remote safe to draw. Anyone who can
// push can put terminal escape sequences in a commit subject, branch name or
// PR title; Display writes out visibly (\x1b, \u202e) every control
// character, invisible format character (zero-width space, bidi override),
// line separator and byte that isn't UTF-8, instead of sending it. So the text
// can't recolor, hide, link or move anything, and two names that differ only
// by such characters still look different. Data stays exact everywhere else:
// git commands take names and paths back.
func Display(s string) string {
	if utf8.ValidString(s) && !strings.ContainsFunc(s, hidden) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == utf8.RuneError && n == 1:
			fmt.Fprintf(&b, `\x%02x`, s[i])
		case !hidden(r):
			b.WriteString(s[i : i+n])
		case r < 0x80:
			fmt.Fprintf(&b, `\x%02x`, r)
		default:
			fmt.Fprintf(&b, `\u%04x`, r)
		}
		i += n
	}
	return b.String()
}

func hidden(r rune) bool {
	return unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp)
}

// displayMessage is Display for an error message: its lines stay lines and
// its tabs become spaces.
func displayMessage(s string) string {
	lines := strings.Split(strings.ReplaceAll(s, "\t", "    "), "\n")
	for i, l := range lines {
		lines[i] = Display(strings.TrimSuffix(l, "\r"))
	}
	return strings.Join(lines, "\n")
}

// safe drops every escape sequence and control character from a rendered
// screen except newlines and plain color sequences (CSI params m, the form the
// styles produce): a backstop for text that missed Display.
func safe(screen string) string {
	var b strings.Builder
	b.Grow(len(screen))
	var state byte
	for len(screen) > 0 {
		seq, width, n, next := ansi.DecodeSequence(screen, state, nil)
		switch {
		case width > 0, seq == "\n", isColor(seq):
			b.WriteString(seq)
		}
		screen, state = screen[n:], next
	}
	return b.String()
}

// isColor reports whether seq is ESC [ params m, with no private marker or
// intermediate (ESC [ > 4 ; 2 m changes how keys are reported).
func isColor(seq string) bool {
	params, ok := strings.CutPrefix(seq, "\x1b[")
	params, ok2 := strings.CutSuffix(params, "m")
	return ok && ok2 && strings.Trim(params, "0123456789;:") == ""
}

// screen is the text of the whole screen.
func (m Model) screen() string {
	if m.width == 0 {
		return ""
	}
	if m.err != nil {
		return m.st.err.Render("treetop: ") + displayMessage(m.err.Error()) + "\n\n" + m.st.dim.Render("press q to quit") + "\n"
	}
	if m.repo == nil {
		return m.spin.View() + " reading repository…\n"
	}

	header := m.viewHeader()
	footer := m.viewFooter()
	rule := m.st.dim.Render(strings.Repeat("─", m.width))

	var body string
	switch m.mode {
	case modeHelp:
		body = m.place(m.helpView())
	case modeConfirm:
		body = m.place(m.confirmView())
	default:
		body = m.viewTable() + "\n" + rule + "\n" + m.viewDetail()
	}
	return header + "\n" + rule + "\n" + body + "\n" + footer
}

func (m Model) bodyHeight() int { return max(3, m.height-4) }

func (m Model) place(s string) string {
	return lipgloss.Place(m.width, m.bodyHeight(), lipgloss.Center, lipgloss.Center, s)
}

func (m Model) viewHeader() string {
	name := filepath.Base(m.repo.MainPath)
	if name == "." || name == "" {
		name = filepath.Base(m.repo.Root)
	}
	left := m.st.title.Render("treetop") + " " + m.st.bold.Render(Display(name))
	if m.repo.Default != "" {
		left += m.st.dim.Render("  default ") + Display(m.repo.Default)
	}
	nwt := 0
	for _, r := range m.repo.Rows {
		if r.WT != nil {
			nwt++
		}
	}
	left += m.st.dim.Render(fmt.Sprintf("  %d branches · %d worktrees", len(m.repo.Rows), nwt))

	var right string
	switch {
	case m.busy != "":
		right = m.spin.View() + " " + m.busy
	default:
		switch short, _ := m.prsMissing(); {
		case m.prBusy:
			right = m.spin.View() + m.st.dim.Render(" "+short)
		case short != "":
			right = m.st.dim.Render(short)
		default:
			right = m.st.green.Render("●") + m.st.dim.Render(" gh")
		}
	}
	gap := m.width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		return left
	}
	return left + strings.Repeat(" ", gap) + right
}

// column widths
type cols struct{ branch, wt, track, state, age, subject, pr int }

func (m Model) layout() cols {
	c := cols{branch: 6, wt: 8, track: 7, state: 7, age: 4, pr: 13}
	for _, r := range m.rows {
		c.branch = max(c.branch, ansi.StringWidth(Display(r.Name))+2)
		c.wt = max(c.wt, ansi.StringWidth(Display(m.wtLabel(r))))
	}
	c.branch = min(c.branch, 30)
	c.wt = min(c.wt, 24)
	fixed := 2 + c.branch + c.wt + c.track + c.state + c.age + c.pr + 6
	c.subject = m.width - fixed
	if c.subject < 10 { // narrow terminal: drop the worktree column first
		c.subject += c.wt + 1
		c.wt = 0
	}
	c.subject = max(c.subject, 0)
	return c
}

func cell(s string, w int) string {
	if w <= 0 {
		return ""
	}
	s = ansi.Truncate(Display(s), w, "…")
	return s + strings.Repeat(" ", w-ansi.StringWidth(s))
}

func (m Model) viewTable() string {
	c := m.layout()
	h := m.bodyHeight() - detailHeight - 2 // minus column header and rule
	if h < 1 {
		h = 1
	}
	// keep cursor visible
	off := m.offset
	if m.cursor < off {
		off = m.cursor
	}
	if m.cursor >= off+h {
		off = m.cursor - h + 1
	}

	var b strings.Builder
	hdr := "  " + cell("BRANCH", c.branch) + " "
	if c.wt > 0 {
		hdr += cell("WORKTREE", c.wt) + " "
	}
	hdr += cell("↑↓", c.track) + " " + cell("STATE", c.state) + " " + cell("AGE", c.age) + " " +
		cell("LAST COMMIT", c.subject) + " " + cell("PR", c.pr)
	b.WriteString(m.st.head.Render(hdr))

	if len(m.rows) == 0 {
		b.WriteString("\n" + m.st.dim.Render("  no branches match the filter"))
		h--
	}
	for i := off; i < off+h; i++ {
		b.WriteString("\n")
		if i >= len(m.rows) {
			continue
		}
		b.WriteString(m.viewRow(m.rows[i], c, i == m.cursor))
	}
	return b.String()
}

func (m Model) viewRow(r git.Row, c cols, sel bool) string {
	bg := lipgloss.NewStyle()
	if sel {
		bg = bg.Background(m.st.selBg)
	}
	st := func(s lipgloss.Style, text string, w int) string {
		if w <= 0 {
			return ""
		}
		return s.Inherit(bg).Render(cell(text, w)) + bg.Render(" ")
	}

	marker := "  "
	if sel {
		marker = "▸ "
	}
	name := r.Name
	if r.Current {
		name += " *"
	}
	nameStyle := lipgloss.NewStyle()
	switch {
	case r.Current:
		nameStyle = m.st.key
	case r.WT != nil:
		nameStyle = nameStyle.Bold(true)
	case r.Branch == nil || r.Branch.Name == "":
		nameStyle = m.st.dim
	}
	if sel {
		nameStyle = nameStyle.Bold(true)
	}

	out := m.st.key.Inherit(bg).Render(marker) + st(nameStyle, name, c.branch)
	if c.wt > 0 {
		out += st(m.st.cyan, m.wtLabel(r), c.wt)
	}

	// ahead / behind upstream
	track, trackStyle := "", m.st.dim
	if b := r.Branch; b != nil && b.Name != "" {
		switch {
		case b.Gone:
			track, trackStyle = "gone", m.st.red
		case b.Upstream == "":
			track = "local"
		case b.Ahead == 0 && b.Behind == 0:
			track, trackStyle = "=", m.st.green
		default:
			var parts []string
			if b.Ahead > 0 {
				parts = append(parts, fmt.Sprintf("↑%d", b.Ahead))
			}
			if b.Behind > 0 {
				parts = append(parts, fmt.Sprintf("↓%d", b.Behind))
			}
			track, trackStyle = strings.Join(parts, " "), m.st.yellow
			if b.Behind == 0 {
				trackStyle = m.st.green
			}
		}
	}
	out += st(trackStyle, track, c.track)

	// working tree state
	state, stateStyle := "—", m.st.dim
	if w := r.WT; w != nil {
		switch {
		case w.Prunable:
			state, stateStyle = "missing", m.st.red
		case w.Dirty < 0:
			state = "?"
		case w.Dirty == 0:
			state, stateStyle = "clean", m.st.green
		default:
			state, stateStyle = fmt.Sprintf("●%d mod", w.Dirty), m.st.orange
		}
	}
	out += st(stateStyle, state, c.state)

	age, subject := "", ""
	if b := r.Branch; b != nil {
		age, subject = relTime(b.Time), b.Subject
	}
	out += st(m.st.dim, age, c.age)
	out += st(lipgloss.NewStyle(), subject, c.subject)

	pr := m.prs[r.Name]
	if r.Branch == nil || r.Branch.Name == "" {
		pr = gh.PR{}
	}
	out += m.prCell(pr, c.pr, bg)
	return out
}

func (m Model) prCell(pr gh.PR, w int, bg lipgloss.Style) string {
	if pr.Number == 0 {
		return m.st.dim.Inherit(bg).Render(cell("—", w))
	}
	num := fmt.Sprintf("#%d ", pr.Number)
	var label string
	var s lipgloss.Style
	switch {
	case pr.State == "MERGED":
		label, s = "merged", m.st.purple
	case pr.State == "CLOSED":
		label, s = "closed", m.st.red
	case pr.Draft:
		label, s = "draft", m.st.dim
	default:
		label, s = "open", m.st.green
	}
	check := ""
	if pr.State == "OPEN" {
		switch pr.Checks {
		case gh.ChecksPass:
			check = m.st.green.Inherit(bg).Render(" ✓")
		case gh.ChecksFail:
			check = m.st.red.Inherit(bg).Render(" ✗")
		case gh.ChecksPending:
			check = m.st.yellow.Inherit(bg).Render(" •")
		}
	}
	text := bg.Render(num) + s.Inherit(bg).Render(label) + check
	if pad := w - lipgloss.Width(text); pad > 0 {
		text += bg.Render(strings.Repeat(" ", pad))
	}
	return text
}

func (m Model) wtLabel(r git.Row) string {
	if r.WT == nil {
		return "—"
	}
	p := r.WT.Path
	if m.repo != nil && m.repo.MainPath != "" && filepath.Dir(p) == filepath.Dir(m.repo.MainPath) {
		return filepath.Base(p)
	}
	return tilde(p)
}

func tilde(p string) string {
	if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(p, home+string(filepath.Separator)) {
		return "~" + p[len(home):]
	}
	return p
}

func (m Model) viewDetail() string {
	r, ok := m.selected()
	lines := make([]string, 0, detailHeight)
	if ok {
		label := func(s string) string { return m.st.dim.Render(fmt.Sprintf("%-9s", s)) }
		if r.WT != nil {
			extra := ""
			if r.WT.Main {
				extra += m.st.dim.Render("  (main worktree)")
			}
			if r.WT.Locked {
				extra += m.st.yellow.Render("  locked")
			}
			lines = append(lines, label("path")+m.st.cyan.Render(Display(tilde(r.WT.Path)))+extra)
		} else {
			lines = append(lines, label("path")+m.st.dim.Render("not checked out — n creates a worktree"))
		}
		if b := r.Branch; b != nil {
			up := Display(b.Upstream)
			if up == "" {
				up = "no upstream"
			}
			if b.Gone {
				up += m.st.red.Render(" (deleted on remote)")
			}
			merged := ""
			if b.Merged && !r.Default && m.repo.Default != "" {
				merged = m.st.purple.Render("  merged into " + Display(m.repo.Default))
			}
			lines = append(lines, label("upstream")+up+merged)
			lines = append(lines, label("commit")+m.st.yellow.Render(b.Hash)+" "+Display(b.Subject)+m.st.dim.Render(" — "+Display(b.Author)+", "+relTime(b.Time)+" ago"))
		}
		if pr, has := m.prs[r.Name]; has && r.Branch != nil && r.Branch.Name != "" {
			lines = append(lines, label("pr")+fmt.Sprintf("#%d %s ", pr.Number, Display(pr.Title))+m.st.dim.Render(Display(pr.URL)))
		}
	}
	for len(lines) < detailHeight {
		lines = append(lines, "")
	}
	for i, l := range lines[:detailHeight] {
		lines[i] = lipgloss.NewStyle().MaxWidth(m.width).Render(l)
	}
	return strings.Join(lines[:detailHeight], "\n")
}

func (m Model) viewFooter() string {
	switch m.mode {
	case modeFilter:
		return m.filter.View()
	case modeNew:
		path := ""
		if v := m.newBranchName(); v != "" {
			path = m.st.dim.Render("  → " + Display(tilde(m.repo.NewWorktreePath(v))))
		}
		return m.input.View() + path
	case modeConfirm:
		return m.st.key.Render("y") + m.st.dim.Render(" confirm · any other key cancels")
	}
	if m.status != "" {
		// git errors span several lines; keep the status to one so the
		// layout holds.
		s := ansi.Truncate(displayMessage(proc.OneLine(m.status)), max(m.width-2, 1), "…")
		if m.isErr {
			return m.st.err.Render("✗ ") + s
		}
		return m.st.green.Render("✓ ") + s
	}
	keys := []string{"↑↓", "move", "/", "filter", "enter", "cd", "e", "edit", "n", "new", "d", "rm wt", "D", "del branch", "p", "prune", "o", "PR", "f", "fetch", "?", "help", "q", "quit"}
	var parts []string
	for i := 0; i < len(keys); i += 2 {
		parts = append(parts, m.st.key.Render(keys[i])+" "+m.st.dim.Render(keys[i+1]))
	}
	if f := m.filter.Value(); f != "" {
		parts = append([]string{m.st.cyan.Render("filter: " + f)}, parts...)
	}
	return lipgloss.NewStyle().MaxWidth(m.width).Render(strings.Join(parts, m.st.dim.Render(" · ")))
}

func (m Model) confirmView() string {
	if m.confirm == nil {
		return ""
	}
	body := m.st.bold.Render(Display(m.confirm.title)) + "\n\n" + strings.Join(m.confirm.lines(m.st), "\n") +
		"\n\n" + m.st.key.Render("y") + " yes   " + m.st.key.Render("n") + " no"
	return m.st.modal.Render(body)
}

func (m Model) helpView() string {
	rows := [][2]string{
		{"↑/k ↓/j", "move"}, {"g / G", "top / bottom"}, {"/", "filter by branch name (esc clears)"},
		{"enter", "quit and print the worktree path (for cd)"}, {"e", "open $VISUAL / $EDITOR in the worktree"},
		{"n", "new worktree (existing or new branch)"}, {"d", "remove worktree (asks first)"},
		{"D", "delete branch (asks first; -D only after a second yes)"},
		{"p", "prune branches merged into default or via a merged PR"},
		{"o", "open the branch's pull request in the browser"}, {"r", "refresh"}, {"f", "git fetch --all --prune"},
		{"q / esc", "quit"},
	}
	var b strings.Builder
	b.WriteString(m.st.bold.Render("treetop keys") + "\n\n")
	for _, r := range rows {
		b.WriteString(m.st.key.Render(fmt.Sprintf("%-9s", r[0])) + " " + r[1] + "\n")
	}
	b.WriteString("\n" + m.st.dim.Render("STATE  clean · ●N mod (uncommitted) · missing (dir gone)") + "\n")
	b.WriteString(m.st.dim.Render("↑↓     ahead/behind upstream · = in sync · local · gone") + "\n")
	b.WriteString(m.st.dim.Render("PR     ✓ checks pass · ✗ failing · • pending") + "\n\n")
	b.WriteString(m.st.dim.Render("press any key to close"))
	return m.st.modal.Render(b.String())
}

func relTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	case d < 14*24*time.Hour:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	case d < 60*24*time.Hour:
		return fmt.Sprintf("%dw", int(d.Hours()/24/7))
	case d < 365*24*time.Hour:
		return fmt.Sprintf("%dmo", int(d.Hours()/24/30))
	default:
		return fmt.Sprintf("%dy", int(d.Hours()/24/365))
	}
}
