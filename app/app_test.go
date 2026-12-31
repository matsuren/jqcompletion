package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/exp/teatest"
)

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

func TestAppUISampleData(t *testing.T) {
	m := initializeModel()
	jsonData, _, err := LoadJsonFile("../data/sample.json")
	if err != nil {
		fmt.Print(err)
		os.Exit(0)
	}
	m.SetJsonData(jsonData)
	tm := teatest.NewTestModel(
		t, m,
		teatest.WithInitialTermSize(100, 40),
	)
	time.Sleep(time.Millisecond * 100) // Wait for model initialization
	tm.Type("rel")
	time.Sleep(time.Millisecond * 400) // Wait for debounceDuration
	tm.Send(tea.KeyMsg{
		Type: tea.KeyTab,
	})
	time.Sleep(time.Millisecond * 100)

	// Quit app and check output
	if err := tm.Quit(); err != nil {
		t.Fatal(err)
	}
	finalModel := tm.FinalModel(t, teatest.WithFinalTimeout(time.Second)).(model)

	// Check json output view
	want := `[
  "Info",
  "Debug"
]`
	got := jsonDataToStrings(finalModel.jsonOutputView.GetJsonData())
	if got != want {
		t.Errorf("Got %v, want %v", got, want)
	}

	// Check json key view
	want = ".results[].level"
	got = finalModel.jsonKeyView.CurrentQuery()
	if got != want {
		t.Errorf("Got %v, want %v", got, want)
	}
	numberOfItems := len(finalModel.jsonKeyView.GetItems())
	if numberOfItems != 1 {
		t.Errorf("Got: %v. Number of items in jsonKeyView is wrong.", numberOfItems)
	}
	got = finalModel.jsonKeyView.GetItems()[0]
	if got != want {
		t.Errorf("Got %v, want %v", got, want)
	}
}

func TestAppUISampleDataTypeEnter(t *testing.T) {
	m := initializeModel()
	jsonData, _, err := LoadJsonFile("../data/sample.json")
	if err != nil {
		fmt.Print(err)
		os.Exit(0)
	}
	m.SetJsonData(jsonData)
	tm := teatest.NewTestModel(
		t, m,
		teatest.WithInitialTermSize(100, 40),
	)
	time.Sleep(time.Millisecond * 100) // Wait for model initialization
	tm.Type(".results[0]|keys")
	time.Sleep(time.Millisecond * 400)
	tm.Send(tea.KeyMsg{
		Type: tea.KeyEnter,
	})

	// Quit app and check output
	if err := tm.Quit(); err != nil {
		t.Fatal(err)
	}
	finalModel := tm.FinalModel(t, teatest.WithFinalTimeout(time.Second)).(model)

	// Check json output view
	want := `[
  "level",
  "message"
]`
	got := jsonDataToStrings(finalModel.jsonOutputView.GetJsonData())
	if got != want {
		t.Errorf("Got %v, want %v", got, want)
	}
}

func TestCtrlSKeepsPrintedQueryValid(t *testing.T) {
	const input = `{"users": [{"name": "Miles", "pets": ["cat", "dog"]}, {"name": "Bob", "pets": ["owl"]}]}`
	tests := []struct {
		name      string
		saved     []string
		last      string
		wantQuery string
		wantJson  string
	}{
		{"multiple results", []string{".users[]"}, ".[].name", "[.users[]]|.[].name", `["Miles","Bob"]`},
		{"single array result", []string{".users"}, ".[].name", ".users|.[].name", `["Miles","Bob"]`},
		{"single object result", []string{".users[0]"}, ".name", ".users[0]|.name", `"Miles"`},
		{"saved twice", []string{".users[]", ".[].pets"}, ".[0]", "[.users[]]|[.[].pets]|.[0]", `["cat","dog"]`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("EDITOR", "true")
			var original interface{}
			if err := json.Unmarshal([]byte(input), &original); err != nil {
				t.Fatal(err)
			}
			m := initializeModel()
			m.SetJsonData(original)
			tm := teatest.NewTestModel(t, m, teatest.WithInitialTermSize(100, 40))
			time.Sleep(time.Millisecond * 100) // Wait for model initialization

			enterQuery := func(query string) {
				tm.Send(tea.KeyMsg{Type: tea.KeyCtrlU})
				tm.Type(query)
				time.Sleep(time.Millisecond * 300) // Wait for debounceDuration
				tm.Send(tea.KeyMsg{Type: tea.KeyEnter})
			}
			for _, query := range tt.saved {
				enterQuery(query)
				tm.Send(tea.KeyMsg{Type: tea.KeyCtrlS})
				time.Sleep(time.Millisecond * 300) // Wait for the editor to exit and the file to load
			}
			enterQuery(tt.last)
			if err := tm.Quit(); err != nil {
				t.Fatal(err)
			}
			final := tm.FinalModel(t, teatest.WithFinalTimeout(time.Second)).(model)

			printed := final.queryHist + final.queryEval
			if printed != tt.wantQuery {
				t.Errorf("printed query: got %s, want %s", printed, tt.wantQuery)
			}
			var want interface{}
			if err := json.Unmarshal([]byte(tt.wantJson), &want); err != nil {
				t.Fatal(err)
			}
			if got := final.jsonOutputView.GetJsonData(); !reflect.DeepEqual(got, want) {
				t.Errorf("displayed: got %v, want %v", got, want)
			}
			if got, err := QueryJsonData(printed, original); err != nil || !reflect.DeepEqual(got, want) {
				t.Errorf("printed query on the original data: got %v (err %v), want %v", got, err, want)
			}
		})
	}
}

func TestCtrlSRefusesQueryWithErrors(t *testing.T) {
	m := initializeModel()
	m.SetJsonData([]interface{}{
		map[string]interface{}{"items": []interface{}{1.0}},
		map[string]interface{}{"x": 1.0},
	})
	resized, _ := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	m = resized.(model).UpdateJsonOutputViewByQuery(".[].items[]")

	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	if cmd != nil {
		t.Error("the editor opens for a query that jq cannot run")
	}
	if got := updated.(model).queryHist; got != "" {
		t.Errorf("history: got %s, want it empty", got)
	}
	if want := "Not saved: add ? to skip errors"; !strings.Contains(updated.View(), want) {
		t.Errorf("the view does not show %q", want)
	}
}

func TestMouseWorksAfterCtrlS(t *testing.T) {
	const enableMouse = "\x1b[?1002h"
	t.Setenv("EDITOR", "true")
	m := initializeModel()
	m.SetJsonData([]interface{}{1.0, 2.0})
	tm := teatest.NewTestModel(t, m, teatest.WithInitialTermSize(100, 40))
	time.Sleep(100 * time.Millisecond)
	tm.Send(tea.KeyMsg{Type: tea.KeyCtrlS})
	time.Sleep(300 * time.Millisecond)
	if err := tm.Quit(); err != nil {
		t.Fatal(err)
	}
	output, err := io.ReadAll(tm.FinalOutput(t, teatest.WithFinalTimeout(time.Second)))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(output), enableMouse) {
		t.Error("the app does not enable the mouse again after the editor closes")
	}
}
