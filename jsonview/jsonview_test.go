package jsonview

import (
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/exp/teatest"
)

const content = `{
  "name": "example",
  "version": "1.0.0",
  "description": "A sample JSON object",
  "longDescription": "Long description, Long description,Long description,Long description,Long description,",
  "properties": {
    "active": true,
    "count": 42
  }
}
`

func TestMain(m *testing.M) {
	if os.Getenv("DEBUGLOG") != "" {
		f, err := tea.LogToFile("debug.log", "jsonview")
		if err != nil {
			fmt.Println("Couldn't open a file for logging:", err)
			os.Exit(1)
		}
		defer func() { _ = f.Close() }()
	} else {
		log.SetOutput(io.Discard)
		log.SetFlags(0)
	}

	m.Run()
}

func initModel() model {
	component := New(80, 20)
	err := component.SetJsonString(content)
	if err != nil {
		panic(err)
	}

	return model{component: component}
}

type model struct {
	component Model
}

func (m model) Init() tea.Cmd {
	return nil
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	m.component, cmd = m.component.Update(msg)
	return m, cmd
}

func (m model) View() string {
	return m.component.View()
}

func TestOnlyPagingKeysScroll(t *testing.T) {
	component := New(80, 5)
	if err := component.SetJsonString(content); err != nil {
		t.Fatal(err)
	}
	top := component.View()

	typed := []tea.KeyMsg{{Type: tea.KeySpace, Runes: []rune(" ")}, {Type: tea.KeyDown}, {Type: tea.KeyCtrlU}, {Type: tea.KeyCtrlD}}
	for _, r := range "fbudjk" {
		typed = append(typed, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	for _, msg := range typed {
		scrolled, _ := component.Update(msg)
		if scrolled.View() != top {
			t.Errorf("key %q scrolled the output", msg.String())
		}
	}

	scrolled, _ := component.Update(tea.KeyMsg{Type: tea.KeyPgDown})
	if scrolled.View() == top {
		t.Error("PgDown did not scroll the output")
	}
}

func TestNewOutputStartsAtTheTop(t *testing.T) {
	component := New(80, 5)
	if err := component.SetJsonString(content); err != nil {
		t.Fatal(err)
	}
	top := component.View()
	component, _ = component.Update(tea.KeyMsg{Type: tea.KeyPgDown})
	if err := component.SetJsonString(content); err != nil {
		t.Fatal(err)
	}
	if component.View() != top {
		t.Error("the new output does not start at the top")
	}
}

func TestUI(t *testing.T) {
	m := initModel()
	tm := teatest.NewTestModel(
		t, m,
		teatest.WithInitialTermSize(300, 100),
	)
	t.Cleanup(func() {
		if err := tm.Quit(); err != nil {
			t.Fatal(err)
		}
	})
	if err := tm.Quit(); err != nil {
		t.Fatal(err)
	}
	// TODO: Check output if it helps
}

func TestScrollReachesTheEndOfWrappedLines(t *testing.T) {
	long := strings.Repeat("word ", 60)
	wheelDown := tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown}
	for _, size := range []tea.WindowSizeMsg{{Width: 50, Height: 20}, {Width: 30, Height: 12}} {
		m := New(80, 10)
		m, _ = m.Update(tea.WindowSizeMsg{Width: 200, Height: 50})
		if err := m.SetJsonData([]interface{}{long, "日本語" + long, "last"}); err != nil {
			t.Fatal(err)
		}
		m, _ = m.Update(size)
		if height := lipgloss.Height(m.View()); height > size.Height {
			t.Errorf("%dx%d: the view has %d lines", size.Width, size.Height, height)
		}
		for range 50 {
			m, _ = m.Update(wheelDown)
		}
		if !strings.Contains(m.View(), `"last"`) {
			t.Errorf("%dx%d: the end is not visible after scrolling:\n%s", size.Width, size.Height, m.View())
		}
	}
}

func scrolledModel(t *testing.T, size tea.WindowSizeMsg, wheelSteps int, data interface{}) Model {
	t.Helper()
	m := New(80, 10)
	m, _ = m.Update(size)
	if err := m.SetJsonData(data); err != nil {
		t.Fatal(err)
	}
	for range wheelSteps {
		m, _ = m.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown})
	}
	return m
}

func numberedItems(format string) []interface{} {
	var items []interface{}
	for i := range 30 {
		items = append(items, fmt.Sprintf(format, i))
	}
	return append(items, "last")
}

func TestScrollReachesTheEndOfHyphenatedLines(t *testing.T) {
	items := numberedItems("https://files.example.com/reports/monthly/summary-%02d-final.json")
	for width := 20; width < 80; width++ {
		m := scrolledModel(t, tea.WindowSizeMsg{Width: width, Height: 12}, 200, items)
		if !strings.Contains(m.View(), `"last"`) {
			t.Errorf("width %d: the end is not visible after scrolling", width)
		}
	}
}

func TestResizeKeepsTheItemAtTheTop(t *testing.T) {
	items := numberedItems("item%02d " + strings.Repeat("word ", 30))
	for _, item := range []string{"item00", "item10", "item20"} {
		for _, width := range []int{25, 100} {
			m := scrolledModel(t, tea.WindowSizeMsg{Width: 40, Height: 20}, 0, items)
			for !strings.Contains(strings.Split(m.View(), "\n")[2], item) {
				m.viewport.LineDown(1)
			}
			m, _ = m.Update(tea.WindowSizeMsg{Width: width, Height: 20})
			if top := strings.Split(m.View(), "\n")[2]; !strings.Contains(top, item) {
				t.Errorf("width %d: the top row is %q, want %s", width, top, item)
			}
		}
	}
}

func TestDraggingTheWindowEdgeKeepsThePlace(t *testing.T) {
	m := scrolledModel(t, tea.WindowSizeMsg{Width: 60, Height: 20}, 20, []interface{}{strings.Repeat("word ", 2000)})
	before := m.viewport.YOffset
	for range 3 {
		for width := 60; width <= 100; width++ {
			m, _ = m.Update(tea.WindowSizeMsg{Width: width, Height: 20})
		}
		for width := 100; width >= 60; width-- {
			m, _ = m.Update(tea.WindowSizeMsg{Width: width, Height: 20})
		}
	}
	if m.viewport.YOffset != before {
		t.Errorf("offset = %d, want %d", m.viewport.YOffset, before)
	}
	if err := m.SetJsonData([]interface{}{"new"}); err != nil {
		t.Fatal(err)
	}
	m, _ = m.Update(tea.WindowSizeMsg{Width: 70, Height: 20})
	if m.viewport.YOffset != 0 {
		t.Errorf("new output: offset = %d, want 0", m.viewport.YOffset)
	}
}

func TestResizeAtTheEnd(t *testing.T) {
	items := numberedItems("item%02d " + strings.Repeat("word ", 30))
	for _, size := range []tea.WindowSizeMsg{{Width: 100, Height: 20}, {Width: 100, Height: 3}, {Width: 100, Height: 1}} {
		m := scrolledModel(t, tea.WindowSizeMsg{Width: 40, Height: 20}, 200, items)
		m, _ = m.Update(size)
		_ = m.View()
		if m.viewport.PastBottom() {
			t.Errorf("%dx%d: the pane shows space after the end", size.Width, size.Height)
		}
	}
}

func TestResizeKeepsThePlaceInALongLine(t *testing.T) {
	var words []string
	for i := range 2000 {
		words = append(words, fmt.Sprintf("w%04d", i))
	}
	m := scrolledModel(t, tea.WindowSizeMsg{Width: 60, Height: 20}, 20, []interface{}{strings.Join(words, " ")})
	before := m.viewport.YOffset
	m, _ = m.Update(tea.WindowSizeMsg{Width: 60, Height: 21})
	if m.viewport.YOffset != before {
		t.Errorf("taller window: offset = %d, want %d", m.viewport.YOffset, before)
	}
	firstWord := func() (word int) {
		row := strings.Split(m.View(), "\n")[2]
		_, _ = fmt.Sscanf(row[strings.Index(row, "w"):], "w%d", &word)
		return word
	}
	word := firstWord()
	m, _ = m.Update(tea.WindowSizeMsg{Width: 90, Height: 21})
	if got := firstWord(); got < word-30 || got > word+30 {
		t.Errorf("wider window: the first word is %d, want about %d", got, word)
	}
}

func TestResizeFromEveryHeight(t *testing.T) {
	items := numberedItems("item%02d " + strings.Repeat("word ", 30))
	for from := 1; from <= 12; from++ {
		for to := 1; to <= 12; to++ {
			m := scrolledModel(t, tea.WindowSizeMsg{Width: 40, Height: from}, 200, items)
			m, _ = m.Update(tea.WindowSizeMsg{Width: 100, Height: to})
			_ = m.View()
			if m.viewport.PastBottom() {
				t.Errorf("height %d to %d: the pane shows space after the end", from, to)
			}
		}
	}
}

func TestResizeKeepsAnItemThatIsPartlyVisible(t *testing.T) {
	items := numberedItems("item%02d " + strings.Repeat("word ", 12))
	m := scrolledModel(t, tea.WindowSizeMsg{Width: 50, Height: 20}, 0, items)
	for !strings.Contains(strings.Split(m.View(), "\n")[2], "item05") {
		m.viewport.LineDown(1)
	}
	m.viewport.LineDown(1) // the second row of item05
	m, _ = m.Update(tea.WindowSizeMsg{Width: 120, Height: 20})
	if top := strings.Split(m.View(), "\n")[2]; !strings.Contains(top, "item05") {
		t.Errorf("the top row is %q, want item05", top)
	}
}
