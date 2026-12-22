// Package jsonfmt colours indented JSON for terminal display.
package jsonfmt

import (
	"regexp"

	"github.com/charmbracelet/lipgloss"
)

var (
	sKey    = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#6D28D9", Dark: "#A78BFA"})
	sString = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#15803D", Dark: "#4ADE80"})
	sNumber = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#B45309", Dark: "#FBBF24"})
	sLit    = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#B91C1C", Dark: "#F87171"})
	sPunct  = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#6B7280", Dark: "#9CA3AF"})
)

// token groups: 1 string, 2 colon (makes the string a key), 3 number, 4 true/false/null.
var token = regexp.MustCompile(`("(?:[^"\\]|\\.)*")(\s*:)?|(-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?)|\b(true|false|null)\b|[{}\[\],]`)

// Colorize highlights keys, strings, numbers, literals and punctuation. The renderer
// emits plain text when stdout is not a terminal, so piped output is unchanged.
func Colorize(text string) string {
	return token.ReplaceAllStringFunc(text, func(s string) string {
		m := token.FindStringSubmatch(s)
		switch {
		case m[1] != "" && m[2] != "":
			return sKey.Render(m[1]) + sPunct.Render(m[2])
		case m[1] != "":
			return sString.Render(m[1])
		case m[3] != "":
			return sNumber.Render(s)
		case m[4] != "":
			return sLit.Render(s)
		default:
			return sPunct.Render(s)
		}
	})
}
