package tui

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestToolTabsKeepPulsarAndCryptoSeparate(t *testing.T) {
	m := newModel(&fakeBackend{})
	m.width, m.height = 100, 24
	m.resize()
	if !strings.Contains(m.sidebar(), "Start broker") || strings.Contains(m.sidebar(), "Encrypt value") {
		t.Fatal("Pulsar tab must show only Pulsar actions")
	}
	m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyTab})
	if m.tool != toolCrypto || !strings.Contains(m.sidebar(), "Encrypt value") || strings.Contains(m.sidebar(), "Start broker") {
		t.Fatal("Encryption tab must show only crypto actions")
	}
	if !strings.Contains(m.View(), "Encryption") || !strings.Contains(m.hints()[2].Help().Desc, "switch tool") {
		t.Fatal("tool tab or its key hint is missing")
	}
	m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyShiftTab})
	if m.tool != toolPulsar || !strings.Contains(m.sidebar(), "Start broker") {
		t.Fatal("shift-tab must return to the Pulsar tab")
	}
}

func TestCryptoValueFlowMasksInputAndShowsResult(t *testing.T) {
	for _, test := range []struct {
		title, action string
	}{
		{"Encrypt value", "encrypt"},
		{"Decrypt value", "decrypt"},
	} {
		t.Run(test.action, func(t *testing.T) {
			backend := &fakeBackend{}
			m := selectItem(newModel(backend), test.title)
			m.width, m.height = 100, 24
			m.resize()
			m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyEnter})
			if m.screen != screenCrypto {
				t.Fatal("expected value input screen")
			}
			m.cryptInput.SetValue("sensitive-value")
			if strings.Contains(m.View(), "sensitive-value") {
				t.Fatal("input value must be masked while typing")
			}
			m, cmd := press(t, m, tea.KeyMsg{Type: tea.KeyEnter})
			if m.cryptInput.Value() != "" {
				t.Fatal("input should be cleared on submission")
			}
			m = deliver(t, m, cmd)
			if backend.cryptAction != test.action || backend.cryptInput != "sensitive-value" || backend.cryptFile {
				t.Fatalf("unexpected backend invocation: %+v", backend)
			}
			if m.outErr || !strings.Contains(m.view.View(), "Avant : sensitive-value") || !strings.Contains(m.view.View(), "Après : result") {
				t.Fatalf("unexpected result: %q", m.view.View())
			}
			m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyEnter})
			if m.screen != screenMenu || m.tool != toolCrypto {
				t.Fatal("result must return to the encryption tab")
			}
		})
	}
}

func TestCryptoFileActionsPassPathAndShowErrors(t *testing.T) {
	for _, test := range []struct {
		title, action, path string
	}{
		{"Encrypt file", "encrypt", "~/Downloads/file with spaces.csv"},
		{"Decrypt file", "decrypt", ""},
	} {
		t.Run(test.action, func(t *testing.T) {
			backend := &fakeBackend{runErr: errors.New("missing key")}
			m := selectItem(newModel(backend), test.title)
			m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyEnter})
			m.cryptInput.SetValue(test.path)
			m, cmd := press(t, m, tea.KeyMsg{Type: tea.KeyEnter})
			m = deliver(t, m, cmd)
			if !backend.cryptFile || backend.cryptAction != test.action || backend.cryptInput != test.path {
				t.Fatalf("unexpected backend invocation: %+v", backend)
			}
			if !m.outErr || !strings.Contains(m.view.View(), "missing key") {
				t.Fatalf("expected visible error: %q", m.view.View())
			}
		})
	}
}

func TestCryptoMenuKeepsSelectedItemVisible(t *testing.T) {
	m := selectItem(newModel(&fakeBackend{}), "Decrypt file")
	m.width, m.height = 80, 14
	m.resize()
	if !strings.Contains(m.View(), "Decrypt file") {
		t.Fatal("selected action must remain visible in a short terminal")
	}
}

func TestCryptoResultsWrapWithoutTruncation(t *testing.T) {
	m := selectItem(newModel(&fakeBackend{}), "Encrypt value")
	m.current = itemsForTool(m.tool)[m.cursor]
	m.width, m.height = 45, 20
	m.resize()
	value := strings.Repeat("x", 120)
	m.result = parseDoc("Après : " + value)
	m.refreshResult()
	result := strings.ReplaceAll(m.view.View(), "\n", "")
	if !strings.Contains(result, value) {
		t.Fatal("long encrypted value must be fully visible after wrapping")
	}
}

func TestConfigureKeysMasksAndClearsInputs(t *testing.T) {
	b := &fakeBackend{}
	m := selectItem(newModel(b), "Configure keys")
	m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	m.cryptInput.SetValue("first-secret-key")
	if strings.Contains(m.View(), "first-secret-key") {
		t.Fatal("first key is visible")
	}
	m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	m.cryptInput.SetValue("second-secretkey")
	if strings.Contains(m.View(), "first-secret-key") || strings.Contains(m.View(), "second-secretkey") {
		t.Fatal("keys must not be visible")
	}
	m, cmd := press(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.tomcatKey != "" || m.cryptInput.Value() != "" {
		t.Fatal("submitted keys must be cleared from the model")
	}
	m = deliver(t, m, cmd)
	if b.cryptInput != "first-secret-key" || b.cryptAction != "second-secretkey" || m.outErr {
		t.Fatal("keys were not saved")
	}
	if strings.Contains(m.View(), "first-secret-key") || strings.Contains(m.View(), "second-secretkey") {
		t.Fatal("result must not expose keys")
	}
}

func TestConfigureKeysCancelClearsSecret(t *testing.T) {
	m := selectItem(newModel(&fakeBackend{}), "Configure keys")
	m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	m.cryptInput.SetValue("first-secret-key")
	m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	m.cryptInput.SetValue("second-secretkey")
	m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.screen != screenMenu || m.tomcatKey != "" || m.cryptInput.Value() != "" {
		t.Fatal("cancel must clear both keys")
	}
}

func TestViewActiveKeysRequiresConfirmation(t *testing.T) {
	b := &fakeBackend{}
	m := selectItem(newModel(b), "View active keys")
	m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.screen != screenConfirm || len(b.runs) != 0 || strings.Contains(m.View(), "first-secret-key") {
		t.Fatal("keys must not be loaded or shown before confirmation")
	}
	m, _ = press(t, m, runes("n"))
	if m.screen != screenMenu || len(b.runs) != 0 {
		t.Fatal("cancellation must not load keys")
	}
	m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	m, cmd := press(t, m, runes("y"))
	m = deliver(t, m, cmd)
	if !strings.Contains(m.view.View(), "first-secret-key") || !strings.Contains(m.view.View(), "second-secretkey") {
		t.Fatal("confirmed request must show active keys")
	}
	m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.screen != screenMenu || strings.Contains(m.view.View(), "first-secret-key") || len(m.result) != 0 {
		t.Fatal("leaving the result must clear the displayed keys")
	}
}
