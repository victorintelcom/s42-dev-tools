package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestCredentialTestRequiresEnvironmentAndConfirmation(t *testing.T) {
	b := &fakeBackend{}
	m := selectItem(newModel(b), "Test credentials")
	m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.screen != screenCredentialEnvironment {
		t.Fatal("must select a database")
	}
	for range 3 {
		m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyDown})
	}
	m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.screen != screenConfirm || len(b.runs) != 0 || !strings.Contains(m.View(), "CAN_PROD") || !strings.Contains(m.current.confirm, "active Encryption keys") {
		t.Fatal("live login must require environment-specific confirmation")
	}
	m, cmd := press(t, m, runes("y"))
	m = deliver(t, m, cmd)
	if len(b.runs) != 1 || strings.Join(b.runs[0], ",") != "CAN_PROD" || m.outErr {
		t.Fatal("unexpected credential test invocation")
	}
}

func TestCredentialTestCancellationDoesNotStartTest(t *testing.T) {
	b := &fakeBackend{}
	m := selectItem(newModel(b), "Test credentials")
	m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	m, _ = press(t, m, runes("n"))
	if m.screen != screenCredentialEnvironment || len(b.runs) != 0 {
		t.Fatal("cancellation must not start logins")
	}
}

func TestCredentialResultWrapsURLsOnResize(t *testing.T) {
	m := selectItem(newModel(&fakeBackend{}), "Test credentials")
	m.current = itemsForTool(m.tool)[m.cursor]
	m.screen = screenOutput
	m.width, m.height = 80, 20
	m.resize()
	url := "https://example.test/" + strings.Repeat("a", 100)
	m.result = parseDoc("  URL: " + url)
	m.refreshResult()
	next, _ := m.Update(tea.WindowSizeMsg{Width: 40, Height: 20})
	m = next.(model)
	if !strings.Contains(strings.ReplaceAll(m.view.View(), "\n", ""), url) {
		t.Fatal("long URLs must remain visible after resizing")
	}
}
