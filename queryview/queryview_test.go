package queryview

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/exp/teatest"
)

var fakeData = []string{"AAA", "BBB", "CCC", "DDD"}

func TestMain(m *testing.M) {
	if os.Getenv("DEBUGLOG") != "" {
		f, err := tea.LogToFile("debug.log", "queryview")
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

func initModel() model {
	component := New()
	suggestions := make([]Suggestion, 0, len(fakeData))
	for _, query := range fakeData {
		suggestions = append(suggestions, Suggestion{Query: query})
	}
	component.SetItems(suggestions)
	return model{component: component}
}

func TestUISelectByCtrlNCtrlP(t *testing.T) {
	m := initModel()
	tm := teatest.NewTestModel(
		t, m,
		teatest.WithInitialTermSize(70, 30),
	)
	t.Cleanup(func() {
		if err := tm.Quit(); err != nil {
			t.Fatal(err)
		}
	})
	if m.component.SelectedValue() != fakeData[0] {
		t.Errorf("Initial selected value is different %s vs %s",
			m.component.SelectedValue(), fakeData[0])
	}
	tm.Send(tea.KeyMsg{
		Type: tea.KeyCtrlN,
	})
	tm.Send(tea.KeyMsg{
		Type: tea.KeyCtrlN,
	})
	tm.Send(tea.KeyMsg{
		Type: tea.KeyCtrlP,
	})
	if err := tm.Quit(); err != nil {
		t.Fatal(err)
	}
	if tm.FinalModel(t, teatest.WithFinalTimeout(time.Second)).(model).component.SelectedValue() != fakeData[1] {
		t.Errorf("Final selected value is different %s vs %s",
			m.component.SelectedValue(), fakeData[1])
	}
}

func TestUITabCompletion(t *testing.T) {
	m := initModel()
	tm := teatest.NewTestModel(
		t, m,
		teatest.WithInitialTermSize(70, 30),
	)
	t.Cleanup(func() {
		if err := tm.Quit(); err != nil {
			t.Fatal(err)
		}
	})
	if m.component.SelectedValue() != fakeData[0] {
		t.Errorf("Initial selected value is different %s vs %s",
			m.component.SelectedValue(), fakeData[0])
	}
	tm.Send(tea.KeyMsg{
		Type: tea.KeyCtrlN,
	})
	tm.Send(tea.KeyMsg{
		Type: tea.KeyTab,
	})
	if err := tm.Quit(); err != nil {
		t.Fatal(err)
	}
	finalModel := tm.FinalModel(t, teatest.WithFinalTimeout(time.Second)).(model)
	if finalModel.component.queryInput.Value() != fakeData[1] {
		t.Errorf("actual: %s vs expected: %s",
			finalModel.component.queryInput.Value(), fakeData[1])
	}
}

func TestLongRowKeepsWholeCharacters(t *testing.T) {
	for width := 24; width < 30; width++ {
		component := New()
		component.SetItems([]Suggestion{{Query: ".設定.地域.名前.住所.番号", Hint: "[3]"}})
		component, _ = component.Update(tea.WindowSizeMsg{Width: width, Height: 20})
		view := component.View()
		if !utf8.ValidString(view) || strings.ContainsRune(view, utf8.RuneError) {
			t.Errorf("width %d: the row has a broken character", width)
		}
		if !strings.Contains(view, "番号  [3]") {
			t.Errorf("width %d: the row lost its end or its hint", width)
		}
	}
}

type MockEngine struct{}

func (e MockEngine) Query(_ context.Context, query string) ([]Suggestion, error) {
	list := make([]Suggestion, 0, len(query))
	list = append(list, Suggestion{Query: "default 1", Hint: "[1]"})
	for i := 0; i < len(query); i++ {
		list = append(list, Suggestion{Query: query[:i+1]})
	}
	return list, nil
}

func initModelWithMockEngine() model {
	component := New()
	engine := MockEngine{}
	component.SetEngine(engine)
	return model{component: component}
}

func TestUIDebounceQuery(t *testing.T) {
	m := initModelWithMockEngine()
	tm := teatest.NewTestModel(
		t, m,
		teatest.WithInitialTermSize(70, 30),
	)
	t.Cleanup(func() {
		if err := tm.Quit(); err != nil {
			t.Fatal(err)
		}
	})
	tm.Type("This is test query")
	tm.Send(tea.KeyMsg{
		Type: tea.KeyEnter,
	})
	time.Sleep(time.Millisecond * 500) // Need to wait more than debounceDuration

	if err := tm.Quit(); err != nil {
		t.Fatal(err)
	}
	finalModel := tm.FinalModel(t, teatest.WithFinalTimeout(time.Second)).(model)
	items := finalModel.component.GetItems()
	if len(items) < 10 {
		t.Errorf("list is not updated: %#v", items)
	}
}

func TestLongQueryStaysOnOneLine(t *testing.T) {
	for _, width := range []int{8, 9, 30, 50, 51} {
		component := New()
		component, _ = component.Update(tea.WindowSizeMsg{Width: width, Height: 20})
		empty := lipgloss.Height(component.View())
		for length := 1; length <= 2*width; length++ {
			typed := []rune("x名")[length%2]
			component, _ = component.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{typed}})
			if got := lipgloss.Height(component.View()); got != empty {
				t.Errorf("width %d: %d characters make the view %d lines high, want %d", width, length, got, empty)
				break
			}
		}
	}
}

func TestNarrowWindowDoesNotCrash(t *testing.T) {
	for width := 0; width < 8; width++ {
		component := New()
		component, _ = component.Update(tea.WindowSizeMsg{Width: width, Height: 20})
		component, _ = component.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(".users")})
		if component.View() == "" {
			t.Errorf("width %d: the view is empty", width)
		}
	}
}
