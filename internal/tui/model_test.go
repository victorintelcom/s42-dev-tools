package tui

import (
	"errors"
	"io"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

type fakeBackend struct {
	runs        [][]string
	published   []string
	runErr      error
	cryptAction string
	cryptInput  string
	cryptFile   bool
}

func (f *fakeBackend) SaveCryptoKeys(tomcat, config string) error {
	f.cryptInput, f.cryptAction = tomcat, config
	return f.runErr
}

func (f *fakeBackend) ViewCryptoKeys(out io.Writer) error {
	f.runs = append(f.runs, []string{"view-keys"})
	_, _ = io.WriteString(out, "TOMCAT_ENCRYPTION: first-secret-key\nHORASPHERE_CONFIG_KEY: second-secretkey\n")
	return f.runErr
}

func (f *fakeBackend) TestCredentials(env string, out io.Writer) error {
	f.runs = append(f.runs, []string{env})
	_, _ = io.WriteString(out, "Credentials checked\n")
	return f.runErr
}

func (f *fakeBackend) Status() (bool, bool) { return true, true }
func (f *fakeBackend) PickItems(kind string) ([]Item, error) {
	return []Item{{ID: kind + "-1", Desc: "first"}, {ID: kind + "-2", Desc: "second"}}, nil
}
func (f *fakeBackend) Payload(kind, id, status string) (string, error) {
	return `{"id":"` + id + `","status":"` + status + `"}`, nil
}
func (f *fakeBackend) Publish(kind, payload string, out io.Writer) error {
	f.published = append(f.published, kind+" "+payload)
	return nil
}
func (f *fakeBackend) Run(args []string, out io.Writer) error {
	f.runs = append(f.runs, args)
	io.WriteString(out, "ok\n")
	return f.runErr
}

func (f *fakeBackend) CryptValue(action, value string, out io.Writer) error {
	f.cryptAction, f.cryptInput, f.cryptFile = action, value, false
	_, _ = io.WriteString(out, "Avant : "+value+"\nAprès : result\n")
	return f.runErr
}

func (f *fakeBackend) CryptFile(action, path string, out io.Writer) error {
	f.cryptAction, f.cryptInput, f.cryptFile = action, path, true
	_, _ = io.WriteString(out, "saved workbook\n")
	return f.runErr
}

func press(t *testing.T, m model, k tea.KeyMsg) (model, tea.Cmd) {
	t.Helper()
	next, cmd := m.Update(k)
	return next.(model), cmd
}

// deliver executes the command and feeds its message back into the model.
func deliver(t *testing.T, m model, cmd tea.Cmd) model {
	t.Helper()
	if cmd == nil {
		t.Fatal("expected a command")
	}
	next, _ := m.Update(cmd())
	return next.(model)
}

func runes(s string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)} }

func selectItem(m model, title string) model {
	for _, tab := range []tool{toolPulsar, toolCrypto, toolCredentials} {
		for i, it := range itemsForTool(tab) {
			if it.title == title {
				m.tool, m.cursor = tab, i
			}
		}
	}
	return m
}

func TestDestructiveActionsNeedConfirmation(t *testing.T) {
	b := &fakeBackend{}
	m := selectItem(newModel(b), "Stop broker")

	m, cmd := press(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.screen != screenConfirm || cmd != nil || len(b.runs) != 0 {
		t.Fatalf("screen=%v runs=%v: nothing may run before confirming", m.screen, b.runs)
	}
	m, _ = press(t, m, runes("n"))
	if m.screen != screenMenu {
		t.Fatalf("cancel must return to the menu, got %v", m.screen)
	}

	m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	m, cmd = press(t, m, runes("y"))
	m = deliver(t, m, cmd)
	if len(b.runs) != 1 || b.runs[0][0] != "down" || m.loading || m.outErr {
		t.Fatalf("runs=%v loading=%v err=%v", b.runs, m.loading, m.outErr)
	}
}

func TestPublishFlowReviewsPayloadBeforeSending(t *testing.T) {
	b := &fakeBackend{}
	m := selectItem(newModel(b), "Vehicle")

	m, cmd := press(t, m, tea.KeyMsg{Type: tea.KeyEnter}) // load ids
	m = deliver(t, m, cmd)
	if m.screen != screenPick {
		t.Fatalf("expected the picker, got %v", m.screen)
	}
	m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyEnter}) // choose vehicle-1
	if m.screen != screenStatus {
		t.Fatalf("expected the status override screen, got %v", m.screen)
	}
	m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyTab}) // suggest "Active"
	m, cmd = press(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	m = deliver(t, m, cmd)
	if m.screen != screenPayload || !strings.Contains(m.editor.Value(), `"status":"Active"`) {
		t.Fatalf("screen=%v payload=%q", m.screen, m.editor.Value())
	}

	m.editor.SetValue("{broken")
	if _, cmd = press(t, m, tea.KeyMsg{Type: tea.KeyCtrlS}); cmd != nil || len(b.published) != 0 {
		t.Fatal("invalid JSON must not be sent")
	}
	m.editor.SetValue(m.original)
	m, cmd = press(t, m, tea.KeyMsg{Type: tea.KeyCtrlS})
	m = deliver(t, m, cmd)
	if len(b.published) != 1 || !strings.HasPrefix(b.published[0], "vehicle ") || m.outErr {
		t.Fatalf("published=%v", b.published)
	}
}

func TestFailedCommandIsShownInTheResult(t *testing.T) {
	b := &fakeBackend{runErr: errors.New("boom")}
	m := selectItem(newModel(b), "Status")
	m, cmd := press(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	m = deliver(t, m, cmd)
	if !m.outErr || !strings.Contains(m.view.View(), "boom") {
		t.Fatalf("outErr=%v view=%q", m.outErr, m.view.View())
	}
}

func TestViewFillsTheTerminalAndShowsContextHints(t *testing.T) {
	m := newModel(&fakeBackend{})
	next, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	out := next.(model).View()
	if lines := strings.Count(out, "\n") + 1; lines != 30 {
		t.Fatalf("view has %d lines, want 30", lines)
	}
	for _, want := range []string{"s42-dev-tools", "BROKER", "PUBLISH", "Home", "navigate", "quit"} {
		if !strings.Contains(out, want) {
			t.Errorf("home view is missing %q", want)
		}
	}
}

func TestResultTableFilterAndSort(t *testing.T) {
	text := "\ndrivers (3)\n  DRIVER ID   COMPANY NAME   STATUS\n  ───────────────────────────────\n" +
		"  b1          Acme Inc.      Inactive\n  a2          Zed Ltd        active\n  c3          Beta Corp      Active\n\n"
	d := parseDoc(text)
	if got := d.columns(); len(got) != 3 || got[1] != "company_name" {
		t.Fatalf("columns = %v", got)
	}
	out := d.render("status:active", "", false)
	if !strings.Contains(out, "drivers (2/3)") || strings.Contains(out, "Acme") {
		t.Errorf("filter: %q", out)
	}
	out = d.render("", "company_name", true)
	if strings.Index(out, "Zed") > strings.Index(out, "Beta") || strings.Index(out, "Beta") > strings.Index(out, "Acme") {
		t.Errorf("sort desc: %q", out)
	}
}

func TestResetRestoresPayloadAndCursorToTop(t *testing.T) {
	m := newModel(&fakeBackend{})
	m.screen = screenPayload
	m.original = "{\n  \"a\": 1,\n  \"b\": 2\n}"
	m.setEditorText("x")
	m.setEditorText(m.original)
	m.editor.CursorDown()
	next, _ := m.payloadKey(tea.KeyMsg{Type: tea.KeyCtrlR})
	m = next.(model)
	if m.editor.Value() != m.original || m.editor.Line() != 0 || !strings.Contains(m.View(), `"a": 1`) {
		t.Fatalf("line=%d view=%q", m.editor.Line(), m.View())
	}
}
