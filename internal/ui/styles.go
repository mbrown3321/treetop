package ui

import "github.com/charmbracelet/lipgloss"

var (
	accent = lipgloss.AdaptiveColor{Light: "#7C3AED", Dark: "#C4A7FF"}
	subtle = lipgloss.AdaptiveColor{Light: "#9CA3AF", Dark: "#6B7280"}
	green  = lipgloss.AdaptiveColor{Light: "#15803D", Dark: "#4ADE80"}
	yellow = lipgloss.AdaptiveColor{Light: "#B45309", Dark: "#FACC15"}
	orange = lipgloss.AdaptiveColor{Light: "#C2410C", Dark: "#FB923C"}
	red    = lipgloss.AdaptiveColor{Light: "#B91C1C", Dark: "#F87171"}
	purple = lipgloss.AdaptiveColor{Light: "#7E22CE", Dark: "#C084FC"}
	cyan   = lipgloss.AdaptiveColor{Light: "#0E7490", Dark: "#67E8F9"}
	selBg  = lipgloss.AdaptiveColor{Light: "#EDE9FE", Dark: "#2E2645"}

	titleStyle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#1A1A1A")).Background(accent).Padding(0, 1)
	dimStyle    = lipgloss.NewStyle().Foreground(subtle)
	headStyle   = lipgloss.NewStyle().Foreground(subtle).Bold(true)
	keyStyle    = lipgloss.NewStyle().Foreground(accent).Bold(true)
	greenStyle  = lipgloss.NewStyle().Foreground(green)
	yellowStyle = lipgloss.NewStyle().Foreground(yellow)
	orangeStyle = lipgloss.NewStyle().Foreground(orange)
	redStyle    = lipgloss.NewStyle().Foreground(red)
	purpleStyle = lipgloss.NewStyle().Foreground(purple)
	cyanStyle   = lipgloss.NewStyle().Foreground(cyan)
	boldStyle   = lipgloss.NewStyle().Bold(true)
	errStyle    = lipgloss.NewStyle().Foreground(red).Bold(true)

	modalStyle = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(accent).Padding(1, 2)
)
