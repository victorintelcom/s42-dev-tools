package tui

import (
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
)

type (
	statusMsg struct{ container, cluster bool }
	tickMsg   time.Time
	pickMsg   struct {
		items []list.Item
		err   error
	}
	payloadMsg struct {
		text string
		err  error
	}
	outputMsg struct {
		text string
		err  error
	}
)

func checkStatus(b StatusChecker) tea.Cmd {
	return func() tea.Msg {
		container, cluster := b.Status()
		return statusMsg{container, cluster}
	}
}

func tickStatus() tea.Cmd {
	return tea.Tick(5*time.Second, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func loadPick(b Picker, kind string) tea.Cmd {
	return func() tea.Msg {
		rows, err := b.PickItems(kind)
		if err != nil {
			return pickMsg{err: err}
		}
		items := make([]list.Item, 0, len(rows))
		for _, r := range rows {
			items = append(items, pickItem{id: r.ID, desc: r.Desc})
		}
		return pickMsg{items: items}
	}
}

// loadPayload builds the payload that would be published so it can be reviewed and edited.
func loadPayload(b Publisher, kind, id, status string) tea.Cmd {
	return func() tea.Msg {
		text, err := b.Payload(kind, id, status)
		return payloadMsg{text: text, err: err}
	}
}

func publishPayload(b Publisher, kind, payload string) tea.Cmd {
	return func() tea.Msg {
		var out strings.Builder
		out.WriteString("$ publish " + kind + "\n")
		err := b.Publish(kind, payload, &out)
		out.WriteString("\n")
		return outputMsg{text: out.String(), err: err}
	}
}

func runCrypto(b Crypto, action, input string, file bool) tea.Cmd {
	return func() tea.Msg {
		var out strings.Builder
		var err error
		if file {
			err = b.CryptFile(action, input, &out)
		} else {
			err = b.CryptValue(action, input, &out)
		}
		return outputMsg{text: out.String(), err: err}
	}
}

func saveCryptoKeys(b Crypto, tomcat, config string) tea.Cmd {
	return func() tea.Msg {
		err := b.SaveCryptoKeys(tomcat, config)
		if err != nil {
			return outputMsg{err: err}
		}
		return outputMsg{text: "Keys saved in the local Docker database.\n"}
	}
}

func viewCryptoKeys(b Crypto) tea.Cmd {
	return func() tea.Msg {
		var out strings.Builder
		err := b.ViewCryptoKeys(&out)
		return outputMsg{text: out.String(), err: err}
	}
}

func testCredentials(b CredentialTester, env string) tea.Cmd {
	return func() tea.Msg {
		var out strings.Builder
		err := b.TestCredentials(env, &out)
		return outputMsg{text: out.String(), err: err}
	}
}

// runSteps runs each command line in order, capturing the output so it never corrupts the TUI screen.
func runSteps(b CommandRunner, steps [][]string) tea.Cmd {
	return func() tea.Msg {
		var out strings.Builder
		for _, step := range steps {
			out.WriteString("$ s42-dev-tools " + strings.Join(step, " ") + "\n")
			err := b.Run(step, &out)
			out.WriteString("\n")
			if err != nil {
				return outputMsg{text: out.String(), err: err}
			}
		}
		return outputMsg{text: out.String()}
	}
}
