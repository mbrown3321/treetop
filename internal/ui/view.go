package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"

	"github.com/mbrown3321/treetop/internal/gh"
	"github.com/mbrown3321/treetop/internal/git"
	"github.com/mbrown3321/treetop/internal/proc"
)

const detailHeight = 4

// View renders the whole screen.
func (m Model) View() string {
	if m.width == 0 {
		return ""
	}
	if m.err != nil {
		return errStyle.Render("treetop: ") + m.err.Error() + "\n\n" + dimStyle.Render("press q to quit") + "\n"
	}
	if m.repo == nil {
		return m.spin.View() + " reading repository…\n"
	}

	header := m.viewHeader()
	footer := m.viewFooter()
	rule := dimStyle.Render(strings.Repeat("─", m.width))

	var body string
	switch m.mode {
	case modeHelp:
		body = m.place(helpView())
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
	left := titleStyle.Render("treetop") + " " + boldStyle.Render(name)
	if m.repo.Default != "" {
		left += dimStyle.Render("  default ") + m.repo.Default
	}
	nwt := 0
	for _, r := range m.repo.Rows {
		if r.WT != nil {
			nwt++
		}
	}
	left += dimStyle.Render(fmt.Sprintf("  %d branches · %d worktrees", len(m.repo.Rows), nwt))

	var right string
	switch {
	case m.busy != "":
		right = m.spin.View() + " " + m.busy
	default:
		switch short, _ := m.prsMissing(); {
		case m.prBusy:
			right = m.spin.View() + dimStyle.Render(" "+short)
		case short != "":
			right = dimStyle.Render(short)
		default:
			right = greenStyle.Render("●") + dimStyle.Render(" gh")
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
		c.branch = max(c.branch, runewidth.StringWidth(r.Name)+2)
		c.wt = max(c.wt, runewidth.StringWidth(m.wtLabel(r)))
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
	s = runewidth.Truncate(s, w, "…")
	return runewidth.FillRight(s, w)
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
	b.WriteString(headStyle.Render(hdr))

	if len(m.rows) == 0 {
		b.WriteString("\n" + dimStyle.Render("  no branches match the filter"))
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
		bg = bg.Background(selBg)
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
		nameStyle = nameStyle.Foreground(accent).Bold(true)
	case r.WT != nil:
		nameStyle = nameStyle.Bold(true)
	case r.Branch == nil || r.Branch.Name == "":
		nameStyle = dimStyle
	}
	if sel {
		nameStyle = nameStyle.Bold(true)
	}

	out := keyStyle.Inherit(bg).Render(marker) + st(nameStyle, name, c.branch)
	if c.wt > 0 {
		out += st(cyanStyle, m.wtLabel(r), c.wt)
	}

	// ahead / behind upstream
	track, trackStyle := "", dimStyle
	if b := r.Branch; b != nil && b.Name != "" {
		switch {
		case b.Gone:
			track, trackStyle = "gone", redStyle
		case b.Upstream == "":
			track = "local"
		case b.Ahead == 0 && b.Behind == 0:
			track, trackStyle = "=", greenStyle
		default:
			var parts []string
			if b.Ahead > 0 {
				parts = append(parts, fmt.Sprintf("↑%d", b.Ahead))
			}
			if b.Behind > 0 {
				parts = append(parts, fmt.Sprintf("↓%d", b.Behind))
			}
			track, trackStyle = strings.Join(parts, " "), yellowStyle
			if b.Behind == 0 {
				trackStyle = greenStyle
			}
		}
	}
	out += st(trackStyle, track, c.track)

	// working tree state
	state, stateStyle := "—", dimStyle
	if w := r.WT; w != nil {
		switch {
		case w.Prunable:
			state, stateStyle = "missing", redStyle
		case w.Dirty < 0:
			state = "?"
		case w.Dirty == 0:
			state, stateStyle = "clean", greenStyle
		default:
			state, stateStyle = fmt.Sprintf("●%d mod", w.Dirty), orangeStyle
		}
	}
	out += st(stateStyle, state, c.state)

	age, subject := "", ""
	if b := r.Branch; b != nil {
		age, subject = relTime(b.Time), b.Subject
	}
	out += st(dimStyle, age, c.age)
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
		return dimStyle.Inherit(bg).Render(cell("—", w))
	}
	num := fmt.Sprintf("#%d ", pr.Number)
	var label string
	var s lipgloss.Style
	switch {
	case pr.State == "MERGED":
		label, s = "merged", purpleStyle
	case pr.State == "CLOSED":
		label, s = "closed", redStyle
	case pr.Draft:
		label, s = "draft", dimStyle
	default:
		label, s = "open", greenStyle
	}
	check := ""
	if pr.State == "OPEN" {
		switch pr.Checks {
		case gh.ChecksPass:
			check = greenStyle.Inherit(bg).Render(" ✓")
		case gh.ChecksFail:
			check = redStyle.Inherit(bg).Render(" ✗")
		case gh.ChecksPending:
			check = yellowStyle.Inherit(bg).Render(" •")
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
		label := func(s string) string { return dimStyle.Render(fmt.Sprintf("%-9s", s)) }
		if r.WT != nil {
			extra := ""
			if r.WT.Main {
				extra += dimStyle.Render("  (main worktree)")
			}
			if r.WT.Locked {
				extra += yellowStyle.Render("  locked")
			}
			lines = append(lines, label("path")+cyanStyle.Render(tilde(r.WT.Path))+extra)
		} else {
			lines = append(lines, label("path")+dimStyle.Render("not checked out — n creates a worktree"))
		}
		if b := r.Branch; b != nil {
			up := b.Upstream
			if up == "" {
				up = "no upstream"
			}
			if b.Gone {
				up += redStyle.Render(" (deleted on remote)")
			}
			merged := ""
			if b.Merged && !r.Default && m.repo.Default != "" {
				merged = purpleStyle.Render("  merged into " + m.repo.Default)
			}
			lines = append(lines, label("upstream")+up+merged)
			lines = append(lines, label("commit")+yellowStyle.Render(b.Hash)+" "+b.Subject+dimStyle.Render(" — "+b.Author+", "+relTime(b.Time)+" ago"))
		}
		if pr, has := m.prs[r.Name]; has && r.Branch != nil && r.Branch.Name != "" {
			lines = append(lines, label("pr")+fmt.Sprintf("#%d %s ", pr.Number, pr.Title)+dimStyle.Render(pr.URL))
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
			path = dimStyle.Render("  → " + tilde(m.repo.NewWorktreePath(v)))
		}
		return m.input.View() + path
	case modeConfirm:
		return keyStyle.Render("y") + dimStyle.Render(" confirm · any other key cancels")
	}
	if m.status != "" {
		// git errors span several lines; keep the status to one so the
		// layout holds.
		s := runewidth.Truncate(proc.OneLine(m.status), max(m.width-2, 1), "…")
		if m.isErr {
			return errStyle.Render("✗ ") + s
		}
		return greenStyle.Render("✓ ") + s
	}
	keys := []string{"↑↓", "move", "/", "filter", "enter", "cd", "e", "edit", "n", "new", "d", "rm wt", "D", "del branch", "p", "prune", "o", "PR", "f", "fetch", "?", "help", "q", "quit"}
	var parts []string
	for i := 0; i < len(keys); i += 2 {
		parts = append(parts, keyStyle.Render(keys[i])+" "+dimStyle.Render(keys[i+1]))
	}
	if f := m.filter.Value(); f != "" {
		parts = append([]string{cyanStyle.Render("filter: " + f)}, parts...)
	}
	return lipgloss.NewStyle().MaxWidth(m.width).Render(strings.Join(parts, dimStyle.Render(" · ")))
}

func (m Model) confirmView() string {
	if m.confirm == nil {
		return ""
	}
	body := boldStyle.Render(m.confirm.title) + "\n\n" + strings.Join(m.confirm.lines, "\n") +
		"\n\n" + keyStyle.Render("y") + " yes   " + keyStyle.Render("n") + " no"
	return modalStyle.Render(body)
}

func helpView() string {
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
	b.WriteString(boldStyle.Render("treetop keys") + "\n\n")
	for _, r := range rows {
		b.WriteString(keyStyle.Render(fmt.Sprintf("%-9s", r[0])) + " " + r[1] + "\n")
	}
	b.WriteString("\n" + dimStyle.Render("STATE  clean · ●N mod (uncommitted) · missing (dir gone)") + "\n")
	b.WriteString(dimStyle.Render("↑↓     ahead/behind upstream · = in sync · local · gone") + "\n")
	b.WriteString(dimStyle.Render("PR     ✓ checks pass · ✗ failing · • pending") + "\n\n")
	b.WriteString(dimStyle.Render("press any key to close"))
	return modalStyle.Render(b.String())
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
