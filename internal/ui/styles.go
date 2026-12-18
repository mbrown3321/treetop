package ui

import (
	"image/color"

	"charm.land/lipgloss/v2"
)

// styles holds every style the UI draws with. Colors depend on whether the
// terminal background is dark, which Bubble Tea reports after start-up, so
// the model rebuilds them when it learns the answer.
type styles struct {
	selBg color.Color

	title, dim, head, key, err, bold   lipgloss.Style
	green, yellow, orange, red, purple lipgloss.Style
	cyan, modal                        lipgloss.Style
}

func newStyles(dark bool) *styles {
	pick := lipgloss.LightDark(dark)
	c := func(light, dark string) color.Color { return pick(lipgloss.Color(light), lipgloss.Color(dark)) }
	fg := func(col color.Color) lipgloss.Style { return lipgloss.NewStyle().Foreground(col) }

	accent := c("#7C3AED", "#C4A7FF")
	subtle := c("#9CA3AF", "#6B7280")
	red := c("#B91C1C", "#F87171")
	return &styles{
		selBg: c("#EDE9FE", "#2E2645"),

		title: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#1A1A1A")).Background(accent).Padding(0, 1),
		dim:   fg(subtle),
		head:  fg(subtle).Bold(true),
		key:   fg(accent).Bold(true),
		err:   fg(red).Bold(true),
		bold:  lipgloss.NewStyle().Bold(true),

		green:  fg(c("#15803D", "#4ADE80")),
		yellow: fg(c("#B45309", "#FACC15")),
		orange: fg(c("#C2410C", "#FB923C")),
		red:    fg(red),
		purple: fg(c("#7E22CE", "#C084FC")),
		cyan:   fg(c("#0E7490", "#67E8F9")),
		modal:  lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(accent).Padding(1, 2),
	}
}
