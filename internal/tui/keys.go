package tui

import "github.com/charmbracelet/bubbles/key"

var (
	keyUp      = key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑/↓", "navigate"))
	keyDown    = key.NewBinding(key.WithKeys("down", "j"))
	keyEnter   = key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "select"))
	keyBack    = key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "back"))
	keyQuit    = key.NewBinding(key.WithKeys("q"), key.WithHelp("q", "quit"))
	keyFilter  = key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "filter"))
	keySort    = key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "sort column"))
	keyOrder   = key.NewBinding(key.WithKeys("o"), key.WithHelp("o", "reverse"))
	keySend    = key.NewBinding(key.WithKeys("ctrl+s"), key.WithHelp("ctrl+s", "send"))
	keyReset   = key.NewBinding(key.WithKeys("ctrl+r"), key.WithHelp("ctrl+r", "reset"))
	keyTab     = key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "suggest"))
	keyToolTab = key.NewBinding(key.WithKeys("tab", "shift+tab"), key.WithHelp("tab", "switch tool"))
	keyYes     = key.NewBinding(key.WithKeys("y", "enter"), key.WithHelp("y", "confirm"))
	keyNo      = key.NewBinding(key.WithKeys("n", "esc"), key.WithHelp("n", "cancel"))
	keyDone    = key.NewBinding(key.WithKeys("esc", "q", "enter"), key.WithHelp("enter", "back"))
	keyScroll  = key.NewBinding(key.WithKeys("up", "down", "pgup", "pgdown"), key.WithHelp("↑/↓", "scroll"))
)

// hints returns the key hints shown in the footer for the current state.
func (m model) hints() []key.Binding {
	with := func(b key.Binding, help string) key.Binding {
		return key.NewBinding(key.WithKeys(b.Keys()...), key.WithHelp(b.Help().Key, help))
	}
	switch m.screen {
	case screenMenu:
		return []key.Binding{keyUp, with(keyEnter, "run"), keyToolTab, keyQuit}
	case screenPick:
		if m.picker.SettingFilter() {
			return []key.Binding{with(keyEnter, "apply filter"), with(keyBack, "clear")}
		}
		return []key.Binding{keyUp, keyFilter, keyEnter, keyBack}
	case screenStatus:
		return []key.Binding{keyTab, with(keyEnter, "continue"), keyBack}
	case screenPayload:
		return []key.Binding{keySend, keyReset, keyBack}
	case screenConfirm:
		return []key.Binding{keyYes, keyNo}
	case screenCrypto:
		return []key.Binding{with(keyEnter, "run"), keyBack}
	case screenCryptoKeys:
		return []key.Binding{with(keyEnter, "continue"), keyBack}
	case screenCredentialEnvironment:
		return []key.Binding{keyUp, keyEnter, keyBack}
	default:
		if m.loading {
			return []key.Binding{key.NewBinding(key.WithHelp("ctrl+c", "quit"))}
		}
		if m.filterOn {
			return []key.Binding{with(keyEnter, "apply"), with(keyBack, "clear")}
		}
		if m.result.hasTables() {
			return []key.Binding{keyScroll, keyFilter, keySort, keyOrder, keyDone}
		}
		return []key.Binding{keyScroll, keyDone}
	}
}
