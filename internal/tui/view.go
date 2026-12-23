package tui

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"s42-dev-tools/internal/jsonfmt"
)

const sidebarWidth = 30

func (m model) View() string {
	body := lipgloss.NewStyle().Height(m.contentHeight()).MaxHeight(m.contentHeight()).Render(m.body())
	return strings.Join([]string{m.header(), body, m.footer()}, "\n")
}

func (m model) header() string {
	left := sTitle.Render(logoFrames[m.frame/4%len(logoFrames)] + " s42-dev-tools")
	if m.tool == toolPulsar {
		right := m.liveChip("🐳 Pulsar container", m.container) + "   " + m.liveChip("📡 Broker", m.cluster)
		gap := max(m.w()-lipgloss.Width(left)-lipgloss.Width(right), 1)
		left += strings.Repeat(" ", gap) + right
	}
	tabs := []string{"Pulsar", "Encryption", "Credentials"}
	for i := range tabs {
		if tool(i) == m.tool {
			tabs[i] = sSelected.Render("[ " + tabs[i] + " ]")
		} else {
			tabs[i] = sMuted.Render("  " + tabs[i] + "  ")
		}
	}
	return left + "\n" + strings.Join(tabs, "  ") + "\n" + sMuted.Render(m.breadcrumb()) + "\n" + rule(m.w())
}

var logoFrames = []string{"◆", "◈", "◇", "◈"}

// liveChip pulses its dot while the service is up.
func (m model) liveChip(label string, on bool) string {
	if on && m.frame/5%2 == 1 {
		return chip("◉", cOK, label)
	}
	return statusChip(label, on)
}

func (m model) breadcrumb() string {
	if m.screen == screenMenu {
		return "Home"
	}
	step := map[screen]string{
		screenPick: "Select", screenStatus: "Status override", screenPayload: "Review payload", screenConfirm: "Confirm",
		screenCrypto: "Input", screenCryptoKeys: "Keys",
		screenCredentialEnvironment: "Database",
	}[m.screen]
	if m.screen == screenOutput {
		step = "Result"
		if m.loading {
			step = "Running"
		}
	}
	return "Home › " + m.current.group + " › " + m.current.title + " › " + step
}

func (m model) footer() string {
	return rule(m.w()) + "\n" + m.helpView.ShortHelpView(m.hints())
}

func (m model) body() string {
	switch m.screen {
	case screenPick:
		return m.picker.View()
	case screenStatus:
		return m.statusView()
	case screenPayload:
		return m.payloadView()
	case screenConfirm:
		return m.confirmView()
	case screenOutput:
		return m.outputView()
	case screenCrypto:
		return m.cryptoView()
	case screenCryptoKeys:
		label := "tomcat.encryption"
		if m.keyStep == 1 {
			label = "configurationKey.configKey"
		}
		return sPanelHi.Width(max(m.w()-2, 20)).Render(sHeading.Render("Configure keys") + "\n\n" +
			sMuted.Render(label) + "\n" + m.cryptInput.View() + "\n\n" +
			sMuted.Render("Keys are stored unencrypted in the Docker volume."))
	case screenCredentialEnvironment:
		var lines []string
		lines = append(lines, sHeading.Render("Choose a database"), "")
		for i, env := range credentialEnvironments {
			if i == m.credentialEnv {
				lines = append(lines, sSelected.Render("▍ "+env))
			} else {
				lines = append(lines, sText.Render("  "+env))
			}
		}
		return sPanelHi.Width(max(m.w()-2, 20)).Render(strings.Join(lines, "\n"))
	}
	return m.homeView()
}

func (m model) homeView() string {
	sidebar := lipgloss.NewStyle().Width(sidebarWidth).Render(m.sidebar())
	if m.w() < sidebarWidth+40 {
		return sidebar
	}
	detail := sPanel.Width(m.w() - sidebarWidth - 4).Render(m.detail())
	return lipgloss.JoinHorizontal(lipgloss.Top, sidebar, "  ", detail)
}

func (m model) sidebar() string {
	var lines []string
	selected := 0
	group := ""
	for i, it := range itemsForTool(m.tool) {
		if it.group != group {
			if group != "" {
				lines = append(lines, "")
			}
			group = it.group
			lines = append(lines, sGroup.Render(groupIcons[group]+" "+strings.ToUpper(group)))
		}
		if i == m.cursor {
			selected = len(lines)
			lines = append(lines, sSelected.Render("▍ "+it.icon+" "+it.title))
		} else {
			lines = append(lines, sText.Render("  "+it.icon+" "+it.title))
		}
	}
	start := max(0, selected-m.contentHeight()+1)
	return strings.Join(lines[start:min(start+m.contentHeight(), len(lines))], "\n")
}

func (m model) detail() string {
	it := itemsForTool(m.tool)[m.cursor]
	var b strings.Builder
	b.WriteString(sHeading.Render(it.icon+" "+it.group+" · "+it.title) + "\n" + sMuted.Render(it.desc) + "\n")
	if len(it.does) > 0 {
		b.WriteString("\n" + sGroup.Render("WHAT IT DOES") + "\n")
		for _, d := range it.does {
			b.WriteString(sText.Render("  • "+d) + "\n")
		}
	}
	if len(it.needs) > 0 {
		b.WriteString("\n" + sGroup.Render("REQUIRES") + "\n")
		for _, n := range it.needs {
			b.WriteString("  " + m.requirement(n) + "\n")
		}
	}
	if len(it.steps) > 0 {
		cmds := make([]string, len(it.steps))
		for i, s := range it.steps {
			cmds[i] = strings.Join(s, " ")
		}
		b.WriteString("\n" + sGroup.Render("RUNS") + "\n  " + sCode.Render(strings.Join(cmds, " → ")) + "\n")
	}
	if m.homeErr != "" {
		b.WriteString("\n" + sErr.Render("✗ "+m.homeErr) + "\n")
	}
	return b.String()
}

func (m model) requirement(n requirement) string {
	switch n {
	case needBroker:
		if m.cluster {
			return chip("✓", cOK, "Broker ready")
		}
		return chip("✗", cErr, "Broker ready (run Start broker)")
	default:
		return chip("·", cMuted, "Local database (read-only)")
	}
}

func (m model) statusView() string {
	body := sHeading.Render("Status override") + "\n" +
		sMuted.Render(fmt.Sprintf("Publishing %s %s", m.current.pick, m.pickedID)) + "\n\n" +
		m.input.View() + "\n\n" +
		sMuted.Render("Leave empty to keep the database status. Press tab to cycle Active / Inactive.")
	return sPanelHi.Width(m.w() - 2).Render(body)
}

func (m model) cryptoView() string {
	explanation := "The input is hidden while typing. The result will display both values."
	if m.current.cryptFile {
		defaultName := "cleartoencripted.xlsx"
		if m.current.cryptAction == "decrypt" {
			defaultName = "encriptedtoclear.xlsx"
		}
		explanation = "Enter an input path or leave it empty for ~/Downloads/" + defaultName + ".\nThe output file is saved in Downloads and will contain sensitive data."
	}
	body := sHeading.Render(m.current.title) + "\n\n" + m.cryptInput.View() + "\n\n" +
		sMuted.Render(explanation) + "\n" +
		sMuted.Render("Configure keys in the Encryption menu, responses.txt, or environment variables.")
	return sPanelHi.Width(max(m.w()-2, 20)).Render(body)
}

func (m model) payloadView() string {
	text := m.editor.Value()
	valid := json.Valid([]byte(text))
	chips := []string{chip("✓", cOK, "valid JSON")}
	if !valid {
		chips = []string{chip("✗", cErr, "invalid JSON, cannot send")}
	}
	if text != m.original {
		chips = append(chips, chip("●", cWarn, "modified"))
	}
	if !m.cluster {
		chips = append(chips, chip("!", cWarn, "broker offline, sending will fail"))
	}
	lines := strings.Count(text, "\n") + 1
	unit := "lines"
	if lines == 1 {
		unit = "line"
	}
	chips = append(chips, sMuted.Render(fmt.Sprintf("%d %s", lines, unit)))
	border := sPanelHi
	if !valid {
		border = sPanel.BorderForeground(cErr)
	}
	title := sHeading.Render("📨 Message preview") + sMuted.Render(fmt.Sprintf("  %s %s", m.current.pick, m.pickedID))
	editor := border.Render(m.editor.View())
	if m.splitPayload() {
		editor = lipgloss.JoinHorizontal(lipgloss.Top, editor, " ", m.previewPanel(text))
	}
	return title + "\n" + strings.Join(chips, "   ") + "\n" + editor
}

// minSplitWidth is the narrowest terminal that fits the editor and the highlighted preview side by side.
const minSplitWidth = 100

func (m model) splitPayload() bool { return m.w() >= minSplitWidth }

// editorWidth is the inner width of the editor; it shares the row with the preview when wide enough.
func (m model) editorWidth() int {
	if m.splitPayload() {
		return (m.w()-1)/2 - 4
	}
	return max(m.w()-4, 20)
}

// previewPanel renders a read-only, colourised copy of the editor text that follows the cursor line.
func (m model) previewPanel(text string) string {
	width, height := m.w()-1-(m.editorWidth()+4)-4, m.editor.Height()
	lines := strings.Split(text, "\n")
	start := min(max(m.editor.Line()-height/2, 0), max(len(lines)-height, 0))
	end := min(start+height, len(lines))
	rows := make([]string, 0, height)
	for _, l := range lines[start:end] {
		rows = append(rows, jsonfmt.Colorize(ansi.Truncate(l, width, "…")))
	}
	body := lipgloss.NewStyle().Width(width).Height(height).Render(strings.Join(rows, "\n"))
	return sPanel.Render(body)
}

func (m model) confirmView() string {
	body := sHeading.Render(m.current.title) + "\n\n" + sText.Render(m.current.confirm) + "\n\n" +
		sSelected.Render("y") + sMuted.Render(" confirm   ") + sSelected.Render("n") + sMuted.Render(" cancel")
	return sPanel.BorderForeground(cWarn).Width(min(m.w()-2, 70)).Render(body)
}

func (m model) outputView() string {
	var banner string
	switch {
	case m.loading:
		banner = m.spin.View() + " " + sText.Render(m.busy) + sMuted.Render("…")
	case m.outErr:
		banner = sErr.Render("💥 Failed")
	default:
		banner = sOK.Render(celebrate(m.frame-m.doneAt) + " Completed")
	}
	if !m.loading {
		pct := sMuted.Render(fmt.Sprintf("%3.0f%%", m.view.ScrollPercent()*100))
		banner += strings.Repeat(" ", max(m.w()-lipgloss.Width(banner)-lipgloss.Width(pct)-1, 1)) + pct
	}
	if !m.loading && m.result.hasTables() {
		banner += "\n" + m.filterBar()
	}
	return banner + "\n" + sPanel.Render(m.view.View())
}

var groupIcons = map[string]string{"Broker": "📡", "Database": "💾", "Publish": "🚀", "Crypto": "🔐", "Credentials": "🔎"}

var sparkles = []string{"✨", "🎉", "✨", "🎊"}

// celebrate shows a few sparkle frames after completion, then settles on a check mark.
func celebrate(age int) string {
	if age >= 0 && age < 16 {
		return sparkles[age/4%len(sparkles)]
	}
	return "✅"
}

// filterBar shows the filter input and the active sort above the result.
func (m model) filterBar() string {
	sortText := "original order"
	if m.sortCol != "" {
		sortText = m.sortCol + " ▲"
		if m.sortDesc {
			sortText = m.sortCol + " ▼"
		}
	}
	sortInfo := sMuted.Render("sort: " + sortText)
	if m.filterOn || m.filter.Value() != "" {
		return m.filter.View() + "   " + sortInfo
	}
	return sMuted.Render("/ filter") + "   " + sortInfo
}
