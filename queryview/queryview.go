package queryview

import (
	"context"
	"errors"
	"log"
	"strings"
	"sync/atomic"
	"time"

	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

type Model struct {
	queryInput    textinput.Model
	list          list.Model
	engine        Engine
	cancelLatest  *atomic.Pointer[context.CancelFunc] // ends the latest search
	inputVersion  int
	listVersion   int
	comment       string
	styleForInput lipgloss.Style
	styleForList  lipgloss.Style
}

var mainColor = lipgloss.Color("63")

type (
	SelectionChangedMsg string
	queryRequestMsg     string
	queryResponseMsg    struct {
		inputVersion int
		suggestions  []Suggestion
	}
)

const (
	debounceDuration = 100 * time.Millisecond
	keyPressLimit    = 200 * time.Millisecond
)

// Suggestion is a list row. Hint is shown after Query and is not part of it.
type Suggestion struct {
	Query string
	Hint  string
}

// Engine finds the suggestions for a query. Query runs on a goroutine. It returns the error of the
// context if it stopped before it was complete.
type Engine interface {
	Query(context.Context, string) ([]Suggestion, error)
}

func (m *Model) SetEngine(engine Engine) {
	m.engine = engine
	m.replaceLatestSearch(nil)
	m.inputVersion++ // the list is from the old engine
}

func (m Model) replaceLatestSearch(cancel *context.CancelFunc) {
	if cancelPrevious := m.cancelLatest.Swap(cancel); cancelPrevious != nil {
		(*cancelPrevious)()
	}
}

func requestDebouncedQuery(query string) tea.Cmd {
	return tea.Tick(debounceDuration, func(_ time.Time) tea.Msg {
		return queryRequestMsg(query)
	})
}

func (m Model) performQuery(query string) tea.Cmd {
	engine, version := m.engine, m.inputVersion
	if engine == nil {
		log.Printf("queryview: performQuery is called but engin is not set")
		return nil
	}
	log.Printf("queryview: performQuery with %s", query)
	// Commands can start in any order, so replace the previous search here
	ctx, cancel := context.WithCancel(context.Background())
	m.replaceLatestSearch(&cancel)
	return func() tea.Msg {
		defer cancel()
		suggestions, err := engine.Query(ctx, query)
		if errors.Is(err, context.Canceled) {
			return nil
		}
		return queryResponseMsg{inputVersion: version, suggestions: suggestions}
	}
}

func New() Model {
	ti := textinput.New()
	ti.Focus()
	ti.PromptStyle = ti.PromptStyle.Foreground(mainColor)
	ti.Prompt = "jq: "

	l := newList(20, 30)

	return Model{
		queryInput:   ti,
		list:         l,
		cancelLatest: &atomic.Pointer[context.CancelFunc]{},
		styleForInput: lipgloss.NewStyle().
			Padding(0, 0).
			Border(lipgloss.NormalBorder()),
		styleForList: lipgloss.NewStyle().
			Padding(0, 0).
			Border(lipgloss.NormalBorder()),
	}
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(textinput.Blink, m.performQuery("."))
}

func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	// Save original to detect changes
	originalQueryInputValue := m.queryInput.Value()

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		log.Printf("queryview: WindowSize: %#v", msg)
		// FIXME: Somehow margin is needed to avoid hidden top
		margin := 3
		m.styleForInput = m.styleForInput.Width(msg.Width - margin)
		x, _ := m.styleForInput.GetFrameSize()
		cursorWidth := 1
		// textinput does not scroll sideways if Width is 0 or less.
		m.queryInput.Width = max(m.styleForInput.GetWidth()-lipgloss.Width(m.queryInput.Prompt)-cursorWidth, 1)

		height := msg.Height - lipgloss.Height(m.queryInputView()) - margin
		m.styleForList = m.styleForList.Width(m.styleForInput.GetWidth()).Height(height)
		m.list.SetWidth(m.styleForList.GetWidth() - x)
		m.list.SetHeight(m.styleForList.GetHeight())
		return m, nil

	case tea.KeyMsg:
		log.Printf("queryview: KeyMsg: %#v", msg)
		switch msg.Type {
		case tea.KeyCtrlC:
			return m, tea.Quit
		case tea.KeyCtrlP, tea.KeyUp:
			m.list.CursorUp()
			return m, m.selectionChanged()
		case tea.KeyCtrlN, tea.KeyDown:
			m.list.CursorDown()
			return m, m.selectionChanged()

		case tea.KeyTab:
			log.Printf("Tab: %#v", msg)
			ctx, cancel := context.WithTimeout(context.Background(), keyPressLimit)
			defer cancel()
			if !m.updateStaleList(ctx) {
				return m, m.RefreshSuggestions()
			}
			selectedItem, ok := m.list.SelectedItem().(item)
			if !ok {
				return m, nil
			}
			m.SetQuery(selectedItem.Query)
			log.Printf("queryview: KeyTab")
			return m, m.RefreshSuggestions()
		}
	case queryRequestMsg:
		if m.queryInput.Value() == string(msg) {
			return m, m.RefreshSuggestions()
		}

	case queryResponseMsg:
		if msg.inputVersion != m.inputVersion {
			return m, nil
		}
		m.listVersion = msg.inputVersion
		m.SetItems(msg.suggestions)
		return m, m.selectionChanged()
	}
	var cmd tea.Cmd
	m.queryInput, cmd = m.queryInput.Update(msg)
	if originalQueryInputValue != m.queryInput.Value() {
		log.Printf("old value: %s vs new value: %s", originalQueryInputValue, m.queryInput.Value())
		m.inputVersion++
		return m, tea.Batch(cmd, requestDebouncedQuery(m.queryInput.Value()))
	}
	return m, cmd
}

func (m Model) queryInputView() string {
	comment := m.comment
	if lipgloss.Width(comment) > m.queryInput.Width {
		comment = ansi.Truncate(comment, m.queryInput.Width, "") + ".."
	}
	return m.styleForInput.Render(m.queryInput.View() + "\n" + hintStyle.Render(comment))
}

func (m Model) listView() string {
	return m.styleForList.Render(m.list.View())
}

func (m Model) View() string {
	return lipgloss.JoinVertical(lipgloss.Left, m.queryInputView(), m.listView())
}

// SetQuery replaces the input. It does not update the list.
func (m *Model) SetQuery(query string) {
	m.queryInput.SetValue(query)
	m.queryInput.CursorEnd()
	m.inputVersion++
}

// RefreshSuggestions updates the list for the current input without a delay.
func (m Model) RefreshSuggestions() tea.Cmd {
	return m.performQuery(m.queryInput.Value())
}

// updateStaleList reports whether the list is for the current input. It is not if ctx ends too early.
func (m *Model) updateStaleList(ctx context.Context) bool {
	if m.engine == nil || m.listVersion == m.inputVersion {
		return true
	}
	m.replaceLatestSearch(nil)
	suggestions, err := m.engine.Query(ctx, m.queryInput.Value())
	if err != nil {
		return false
	}
	m.SetItems(suggestions)
	m.listVersion = m.inputVersion
	return true
}

// AcceptRow replaces the input with the highlighted row and suffix. It reports whether it did.
// It keeps the input if the cursor is not at its end, if the row still needs an argument, or if
// keepsTyped says so. moved tells keepsTyped whether the user moved the highlight.
func (m *Model) AcceptRow(suffix string, keepsTyped func(ctx context.Context, typed string, moved bool) bool) bool {
	typed := m.queryInput.Value()
	if m.engine == nil || m.queryInput.Position() != len([]rune(typed)) {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), keyPressLimit)
	defer cancel()
	moved := m.listVersion == m.inputVersion && m.list.Index() > 0
	if keepsTyped(ctx, typed, moved) {
		return false
	}
	isCurrent := m.updateStaleList(ctx)
	row := m.SelectedValue()
	if !isCurrent || row == "" || strings.HasSuffix(row, "(") {
		return false
	}
	m.SetQuery(row + suffix)
	return true
}

func (m *Model) SetItems(items []Suggestion) {
	log.Println("Set items")
	listItems := make([]list.Item, 0, len(items))
	for _, listitem := range items {
		log.Printf("listitem: %v", listitem)
		listItems = append(listItems, item(listitem))
	}
	m.list.SetItems(listItems)
	m.list.ResetSelected()
}

func (m *Model) GetItems() []string {
	items := m.list.Items()
	listItems := make([]string, 0, len(items))
	for _, listitem := range items {
		listitem := listitem.(item)
		listItems = append(listItems, listitem.Query)
	}
	return listItems
}

func (m Model) SelectedValue() string {
	selectedValue, ok := m.list.SelectedItem().(item)
	if ok {
		return selectedValue.Query
	}
	return ""
}

func (m Model) selectionChanged() tea.Cmd {
	log.Printf("Changed to new value: %v", m.SelectedValue())
	if m.list.SelectedItem() == nil {
		return nil
	}
	return func() tea.Msg {
		return SelectionChangedMsg(m.SelectedValue())
	}
}

func (m Model) CurrentQuery() string {
	return m.queryInput.Value()
}

func (m *Model) SetComment(comment string) {
	m.comment = comment
}
