package tui

import (
	"encoding/json"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

func (m model) run(steps [][]string, title string) (tea.Model, tea.Cmd) {
	m.screen = screenOutput
	m.loading = true
	m.busy = title
	m.outErr = false
	m.view.SetContent("")
	return m, runSteps(m.backend, steps)
}

func (m model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if msg.String() == "ctrl+c" {
		return m, tea.Quit
	}
	switch m.screen {
	case screenMenu:
		return m.menuKey(msg)
	case screenPick:
		return m.pickKey(msg)
	case screenStatus:
		return m.statusKey(msg)
	case screenPayload:
		return m.payloadKey(msg)
	case screenConfirm:
		return m.confirmKey(msg)
	case screenCrypto:
		return m.cryptoKey(msg)
	case screenCryptoKeys:
		return m.cryptoKeysKey(msg)
	case screenCredentialEnvironment:
		return m.credentialEnvironmentKey(msg)
	default:
		return m.outputKey(msg)
	}
}

func (m model) menuKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, keyQuit):
		return m, tea.Quit
	case key.Matches(msg, keyToolTab):
		if msg.String() == "shift+tab" {
			m.tool = (m.tool + 2) % 3
		} else {
			m.tool = (m.tool + 1) % 3
		}
		m.cursor = 0
		m.homeErr = ""
	case key.Matches(msg, keyUp):
		m.cursor = max(m.cursor-1, 0)
	case key.Matches(msg, keyDown):
		m.cursor = min(m.cursor+1, len(itemsForTool(m.tool))-1)
	case key.Matches(msg, keyEnter):
		m.homeErr = ""
		m.current = itemsForTool(m.tool)[m.cursor]
		switch {
		case m.current.testCredentials:
			m.credentialEnv = 0
			m.screen = screenCredentialEnvironment
			return m, nil
		case m.current.cryptKeys:
			m.screen = screenCryptoKeys
			m.keyStep, m.tomcatKey = 0, ""
			m.cryptInput.SetValue("")
			m.cryptInput.EchoMode = textinput.EchoPassword
			m.cryptInput.Placeholder = "Enter the key"
			return m, m.cryptInput.Focus()
		case m.current.cryptAction != "":
			m.screen = screenCrypto
			m.cryptInput.SetValue("")
			if m.current.cryptFile {
				m.cryptInput.EchoMode = textinput.EchoNormal
				m.cryptInput.Placeholder = "Leave empty to use the default file in Downloads"
			} else {
				m.cryptInput.EchoMode = textinput.EchoPassword
				m.cryptInput.Placeholder = "Enter the value"
			}
			return m, m.cryptInput.Focus()
		case m.current.pick != "":
			m.loading = true
			m.screen = screenOutput
			m.busy = "Loading " + m.current.pick + " ids"
			m.view.SetContent("")
			return m, loadPick(m.backend, m.current.pick)
		case m.current.confirm != "":
			return m.askConfirm(m.current.steps, screenMenu), nil
		default:
			return m.run(m.current.steps, m.current.title)
		}
	}
	return m, nil
}

func (m model) credentialEnvironmentKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, keyBack):
		m.screen = screenMenu
	case key.Matches(msg, keyUp):
		m.credentialEnv = max(0, m.credentialEnv-1)
	case key.Matches(msg, keyDown):
		m.credentialEnv = min(len(credentialEnvironments)-1, m.credentialEnv+1)
	case key.Matches(msg, keyEnter):
		env := credentialEnvironments[m.credentialEnv]
		m.current.confirm = "Perform real logins for " + env + "? Ensure the active Encryption keys match this environment. Incorrect keys may lock accounts."
		return m.askConfirm(nil, screenCredentialEnvironment), nil
	}
	return m, nil
}

func (m model) cryptoKeysKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, keyBack):
		m.cryptInput.SetValue("")
		m.cryptInput.Blur()
		m.tomcatKey = ""
		m.screen = screenMenu
		return m, nil
	case key.Matches(msg, keyEnter):
		value := m.cryptInput.Value()
		if value == "" {
			return m, nil
		}
		m.cryptInput.SetValue("")
		if m.keyStep == 0 {
			m.tomcatKey = value
			m.keyStep = 1
			return m, nil
		}
		tomcat := m.tomcatKey
		m.tomcatKey = ""
		m.cryptInput.Blur()
		m.screen = screenOutput
		m.loading, m.outErr = true, false
		m.busy = "Saving keys"
		m.view.SetContent("")
		return m, saveCryptoKeys(m.backend, tomcat, value)
	}
	var cmd tea.Cmd
	m.cryptInput, cmd = m.cryptInput.Update(msg)
	return m, cmd
}

func (m model) cryptoKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, keyBack):
		m.cryptInput.SetValue("")
		m.cryptInput.Blur()
		m.screen = screenMenu
		return m, nil
	case key.Matches(msg, keyEnter):
		value := m.cryptInput.Value()
		if m.current.cryptFile {
			value = strings.TrimSpace(value)
		}
		m.cryptInput.SetValue("")
		m.cryptInput.Blur()
		m.screen = screenOutput
		m.loading = true
		m.busy = m.current.title
		m.outErr = false
		m.view.SetContent("")
		return m, runCrypto(m.backend, m.current.cryptAction, value, m.current.cryptFile)
	}
	var cmd tea.Cmd
	m.cryptInput, cmd = m.cryptInput.Update(msg)
	return m, cmd
}

func (m model) askConfirm(steps [][]string, from screen) model {
	m.pending, m.confirmFrom, m.screen = steps, from, screenConfirm
	return m
}

func (m model) pickKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.picker.SettingFilter() {
		var cmd tea.Cmd
		m.picker, cmd = m.picker.Update(msg)
		return m, cmd
	}
	switch {
	case key.Matches(msg, keyBack):
		if m.picker.FilterState() == list.FilterApplied {
			break // let the list clear its filter first
		}
		m.screen = screenMenu
		return m, nil
	case key.Matches(msg, keyEnter):
		sel, ok := m.picker.SelectedItem().(pickItem)
		if !ok {
			return m, nil
		}
		m.pickedID = sel.id
		switch {
		case m.current.publish:
			m.suggestion = 0
			m.input.SetValue("")
			m.input.Focus()
			m.screen = screenStatus
			return m, textinput.Blink
		case m.current.confirm != "":
			return m.askConfirm([][]string{{m.current.cmd, m.current.flag, m.pickedID}}, screenPick), nil
		}
		return m.run([][]string{{m.current.cmd, m.current.flag, m.pickedID}}, m.current.title)
	}
	var cmd tea.Cmd
	m.picker, cmd = m.picker.Update(msg)
	return m, cmd
}

func (m model) statusKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, keyBack):
		m.screen = screenPick
		return m, nil
	case key.Matches(msg, keyTab):
		m.suggestion = (m.suggestion + 1) % len(statusSuggestions)
		m.input.SetValue(statusSuggestions[m.suggestion])
		m.input.CursorEnd()
		return m, nil
	case key.Matches(msg, keyEnter):
		m.pubKind = m.current.pick
		m.pubStatus = strings.TrimSpace(m.input.Value())
		m.screen = screenOutput
		m.loading = true
		m.busy = "Building payload"
		m.view.SetContent("")
		return m, loadPayload(m.backend, m.pubKind, m.pickedID, m.pubStatus)
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

func (m model) payloadKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, keyBack):
		m.screen = screenStatus
		return m, nil
	case key.Matches(msg, keyReset):
		m.setEditorText(m.original)
		return m, m.editor.Focus()
	case key.Matches(msg, keySend):
		text := m.editor.Value()
		if !json.Valid([]byte(text)) {
			return m, nil
		}
		m.screen = screenOutput
		m.loading = true
		m.busy = "Publishing " + m.pubKind
		m.view.SetContent("")
		return m, publishPayload(m.backend, m.pubKind, text)
	}
	var cmd tea.Cmd
	m.editor, cmd = m.editor.Update(msg)
	return m, cmd
}

func (m model) confirmKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, keyYes):
		if m.current.testCredentials {
			env := credentialEnvironments[m.credentialEnv]
			m.screen, m.loading, m.outErr = screenOutput, true, false
			m.busy = "Testing " + env + " credentials"
			m.view.SetContent("")
			return m, testCredentials(m.backend, env)
		}
		if m.current.viewKeys {
			m.screen = screenOutput
			m.loading, m.outErr = true, false
			m.busy = "Loading active keys"
			m.view.SetContent("")
			return m, viewCryptoKeys(m.backend)
		}
		return m.run(m.pending, m.current.title)
	case key.Matches(msg, keyNo):
		m.screen = m.confirmFrom
		return m, nil
	}
	return m, nil
}

func (m model) outputKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.loading {
		return m, nil
	}
	tables := m.result.hasTables()
	if m.filterOn {
		switch {
		case key.Matches(msg, keyEnter):
			m.filterOn = false
			m.filter.Blur()
		case key.Matches(msg, keyBack):
			m.filterOn = false
			m.filter.Blur()
			m.filter.SetValue("")
			m.refreshResult()
		default:
			var cmd tea.Cmd
			m.filter, cmd = m.filter.Update(msg)
			m.refreshResult()
			return m, cmd
		}
		return m, nil
	}
	switch {
	case tables && key.Matches(msg, keyFilter):
		m.filterOn = true
		return m, m.filter.Focus()
	case tables && key.Matches(msg, keySort):
		m.cycleSort()
		m.refreshResult()
		return m, nil
	case tables && key.Matches(msg, keyOrder):
		m.sortDesc = !m.sortDesc
		m.refreshResult()
		return m, nil
	case tables && m.filter.Value() != "" && key.Matches(msg, keyBack):
		m.filter.SetValue("")
		m.refreshResult()
		return m, nil
	case key.Matches(msg, keyDone):
		if m.current.viewKeys {
			m.result = doc{}
			m.view.SetContent("")
		}
		m.screen = screenMenu
		return m, nil
	}
	var cmd tea.Cmd
	m.view, cmd = m.view.Update(msg)
	return m, cmd
}
