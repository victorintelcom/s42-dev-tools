package tui

import "github.com/charmbracelet/lipgloss"

// Adaptive colours keep the UI readable on light and dark terminals.
var (
	cPrimary = lipgloss.AdaptiveColor{Light: "#6D28D9", Dark: "#A78BFA"}
	cText    = lipgloss.AdaptiveColor{Light: "#1F2937", Dark: "#E5E7EB"}
	cMuted   = lipgloss.AdaptiveColor{Light: "#6B7280", Dark: "#9CA3AF"}
	cFaint   = lipgloss.AdaptiveColor{Light: "#D1D5DB", Dark: "#3F3F46"}
	cOK      = lipgloss.AdaptiveColor{Light: "#15803D", Dark: "#4ADE80"}
	cErr     = lipgloss.AdaptiveColor{Light: "#B91C1C", Dark: "#F87171"}
	cWarn    = lipgloss.AdaptiveColor{Light: "#B45309", Dark: "#FBBF24"}
)

var (
	sTitle    = lipgloss.NewStyle().Bold(true).Foreground(cPrimary)
	sText     = lipgloss.NewStyle().Foreground(cText)
	sMuted    = lipgloss.NewStyle().Foreground(cMuted)
	sFaint    = lipgloss.NewStyle().Foreground(cFaint)
	sOK       = lipgloss.NewStyle().Foreground(cOK)
	sErr      = lipgloss.NewStyle().Foreground(cErr)
	sWarn     = lipgloss.NewStyle().Foreground(cWarn)
	sSelected = lipgloss.NewStyle().Bold(true).Foreground(cPrimary)
	sGroup    = lipgloss.NewStyle().Bold(true).Foreground(cMuted)
	sHeading  = lipgloss.NewStyle().Bold(true).Foreground(cText)
	sCode     = lipgloss.NewStyle().Foreground(cPrimary)
	sPanel    = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(cFaint).Padding(0, 1)
	sPanelHi  = sPanel.BorderForeground(cPrimary)
)

// chip renders a coloured symbol followed by a muted label, e.g. "● Broker".
func chip(symbol string, color lipgloss.TerminalColor, label string) string {
	return lipgloss.NewStyle().Foreground(color).Render(symbol) + " " + sMuted.Render(label)
}

func statusChip(label string, on bool) string {
	if on {
		return chip("●", cOK, label)
	}
	return chip("○", cErr, label)
}

func rule(width int) string {
	if width < 1 {
		return ""
	}
	out := make([]rune, width)
	for i := range out {
		out[i] = '─'
	}
	return sFaint.Render(string(out))
}
