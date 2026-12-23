package tui

import (
	"regexp"
	"strings"

	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

type screen int

type tool int

const (
	toolPulsar tool = iota
	toolCrypto
	toolCredentials
)

const (
	screenMenu screen = iota
	screenPick
	screenStatus
	screenPayload
	screenConfirm
	screenOutput
	screenCrypto
	screenCryptoKeys
	screenCredentialEnvironment
)

// header (title, breadcrumb, rule) and footer (rule, key hints) rows around the content area
const chromeRows = 6

var statusSuggestions = []string{"", "Active", "Inactive"}

type model struct {
	backend       Backend
	width, height int
	screen        screen
	tool          tool
	cursor        int
	container     bool
	cluster       bool

	current       menuItem
	picker        list.Model
	pickedID      string
	input         textinput.Model
	cryptInput    textinput.Model
	keyStep       int
	tomcatKey     string
	credentialEnv int
	suggestion    int
	editor        textarea.Model
	original      string
	pubKind       string
	pubStatus     string
	pending       [][]string // steps waiting for confirmation
	confirmFrom   screen     // screen to return to when the confirmation is cancelled

	loading  bool
	busy     string
	spin     spinner.Model
	frame    int // animation frame, advanced by spinner ticks
	doneAt   int // frame at which the last command finished
	view     viewport.Model
	result   doc
	errText  string
	filter   textinput.Model // filters the rows of the result tables
	filterOn bool            // the filter input has focus
	sortCol  string
	sortDesc bool
	outErr   bool
	homeErr  string
	helpView help.Model
}

var credentialEnvironments = []string{"LOCALHOST", "STG_CAN", "INT", "CAN_PROD"}

func newModel(b Backend) model {
	ti := textinput.New()
	ti.Placeholder = "keep the database status"
	ti.Prompt = "status › "
	ti.PromptStyle = sMuted
	ti.CharLimit = 40
	sp := spinner.New(spinner.WithSpinner(spinner.Moon))
	sp.Style = sSelected
	ta := textarea.New()
	ta.ShowLineNumbers = true
	ta.CharLimit = 0
	ta.MaxHeight = 0
	ta.Prompt = "  "
	ta.FocusedStyle.Base = lipgloss.NewStyle()
	ta.FocusedStyle.Text = sText
	ta.FocusedStyle.CursorLine = lipgloss.NewStyle().Background(cFaint)
	ta.FocusedStyle.CursorLineNumber = sSelected
	ta.FocusedStyle.LineNumber = sFaint
	ta.BlurredStyle = ta.FocusedStyle
	h := help.New()
	h.Styles.ShortKey = sSelected
	h.Styles.ShortDesc = sMuted
	h.Styles.ShortSeparator = sFaint
	fi := textinput.New()
	fi.Prompt = "/ "
	fi.PromptStyle = sSelected
	fi.Placeholder = "text or column:text (e.g. status:active)"
	ci := textinput.New()
	ci.Prompt = "› "
	ci.PromptStyle = sSelected
	ci.CharLimit = 0
	ci.EchoCharacter = '*'
	return model{backend: b, input: ti, cryptInput: ci, filter: fi, editor: ta, spin: sp, view: viewport.New(80, 20), helpView: h}
}

func (m model) Init() tea.Cmd {
	return tea.Batch(checkStatus(m.backend), tickStatus(), m.spin.Tick)
}

func (m model) w() int {
	if m.width > 0 {
		return m.width
	}
	return 80
}

func (m model) contentHeight() int {
	h := m.height
	if h <= 0 {
		h = 24
	}
	return max(h-chromeRows, 8)
}

func (m *model) resize() {
	h, w := m.contentHeight(), m.w()
	m.editor.SetWidth(m.editorWidth())
	m.editor.SetHeight(max(h-4, 3))
	m.view.Width = max(w-4, 20)
	m.view.Height = max(h-4, 3)
	m.helpView.Width = w
	m.cryptInput.Width = max(w-12, 10)
	if m.picker.Items() != nil {
		m.picker.SetSize(w, h)
	}
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.resize()
		if m.screen == screenOutput && !m.loading && ((m.current.cryptAction != "" && !m.current.cryptFile) || m.current.testCredentials) {
			m.refreshResult()
		}
		return m, nil
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.frame++
		m.spin, cmd = m.spin.Update(msg)
		return m, cmd
	case statusMsg:
		m.container, m.cluster = msg.container, msg.cluster
		return m, nil
	case tickMsg:
		return m, tea.Batch(checkStatus(m.backend), tickStatus())
	case pickMsg:
		return m.onPick(msg)
	case payloadMsg:
		m.loading = false
		if msg.err != nil {
			return m.failHome(msg.err), nil
		}
		m.original = msg.text
		m.setEditorText(msg.text)
		m.screen = screenPayload
		return m, m.editor.Focus()
	case outputMsg:
		return m.onOutput(msg)
	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

// setEditorText replaces the editor content and parks the cursor at the very top,
// so the textarea viewport and the preview panel both start from the first line.
func (m *model) setEditorText(text string) {
	m.editor.SetValue(text)
	for i := m.editor.LineCount(); i > 0; i-- {
		m.editor.CursorUp()
	}
	m.editor.CursorStart()
	m.resize()
}

func (m model) failHome(err error) model {
	m.homeErr = err.Error()
	m.screen = screenMenu
	return m
}

func (m model) onPick(msg pickMsg) (tea.Model, tea.Cmd) {
	m.loading = false
	if msg.err != nil {
		return m.failHome(msg.err), nil
	}
	d := list.NewDefaultDelegate()
	d.Styles.NormalTitle = d.Styles.NormalTitle.Foreground(cText)
	d.Styles.NormalDesc = d.Styles.NormalDesc.Foreground(cMuted)
	d.Styles.SelectedTitle = d.Styles.SelectedTitle.Foreground(cPrimary).BorderForeground(cPrimary)
	d.Styles.SelectedDesc = d.Styles.SelectedDesc.Foreground(cMuted).BorderForeground(cPrimary)
	m.picker = list.New(msg.items, d, 0, 0)
	m.picker.SetShowTitle(false)
	m.picker.SetShowHelp(false)
	m.picker.SetStatusBarItemName("id", "ids")
	m.picker.FilterInput.PromptStyle = sSelected
	m.picker.FilterInput.Cursor.Style = sSelected
	m.resize()
	m.screen = screenPick
	return m, nil
}

func (m model) onOutput(msg outputMsg) (tea.Model, tea.Cmd) {
	m.loading = false
	m.outErr = msg.err != nil
	m.doneAt = m.frame
	m.result = parseDoc(msg.text)
	m.errText = ""
	if msg.err != nil {
		m.errText = sErr.Render("error: "+msg.err.Error()) + "\n"
	}
	m.filter.SetValue("")
	m.filter.Blur()
	m.filterOn, m.sortCol, m.sortDesc = false, "", false
	m.refreshResult()
	return m, checkStatus(m.backend)
}

// refreshResult re-renders the result with the current filter and sort.
func (m *model) refreshResult() {
	text := styleOutput(m.result.render(m.filter.Value(), m.sortCol, m.sortDesc)) + m.errText
	if (m.current.cryptAction != "" && !m.current.cryptFile) || m.current.testCredentials {
		text = ansi.Hardwrap(text, m.view.Width, true)
	}
	m.view.SetContent(text)
	m.view.GotoTop()
}

// cycleSort moves to the next sortable column, then back to the original order.
func (m *model) cycleSort() {
	cols := m.result.columns()
	next := 0
	for i, c := range cols {
		if c == m.sortCol {
			next = i + 1
		}
	}
	m.sortCol = ""
	if next < len(cols) {
		m.sortCol = cols[next]
	}
}

var statusCell = regexp.MustCompile(`(?i)\b((?:in)?active)\s*$`)

// styleStatus colours a status value and prefixes it with a matching dot.
func styleStatus(v string) string {
	if strings.EqualFold(v, "active") {
		return sOK.Render("● " + v)
	}
	return sErr.Render("○ " + v)
}

// styleOutput dims the "$ command" echo lines so the command results stand out.
func styleOutput(text string) string {
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		if strings.HasPrefix(l, "$ ") {
			lines[i] = sMuted.Render(l)
		} else if loc := statusCell.FindStringSubmatchIndex(l); loc != nil && strings.HasPrefix(l, "  ") {
			lines[i] = l[:loc[2]] + styleStatus(l[loc[2]:loc[3]])
		}
	}
	return strings.Join(lines, "\n")
}
