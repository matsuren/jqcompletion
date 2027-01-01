package app

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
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

func TestCtrlSOnlyShowsTheOutput(t *testing.T) {
	tests := []struct {
		name      string
		typed     string
		evaluated string
		output    string
	}{
		{"query", ".users[].name", ".users[].name", `["Aiko", "Ben", "Chika"]`},
		{"value search", "/ben", `.users[] | select(.name == "Ben")`, `{"name": "Ben", "age": 24, "tags": []}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scriptDir, tempDir := t.TempDir(), t.TempDir()
			editor, received := filepath.Join(scriptDir, "editor"), filepath.Join(scriptDir, "received")
			script := fmt.Sprintf("#!/bin/sh\ncp -p \"$1\" '%s'\nchmod 600 \"$1\"\necho '{\"changed\": 1}' > \"$1\"\n", received)
			if err := os.WriteFile(editor, []byte(script), 0o700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("EDITOR", editor)
			t.Setenv("TMPDIR", tempDir)
			m := initializeModel()
			m.SetJsonData(parseJson(t, shop))
			tm := teatest.NewTestModel(t, m, teatest.WithInitialTermSize(100, 40))
			tm.Type(tt.typed)
			time.Sleep(300 * time.Millisecond) // Wait for debounceDuration

			tm.Send(tea.KeyMsg{Type: tea.KeyCtrlS})
			isClosed := func() bool {
				_, err := os.Stat(received)
				left, _ := os.ReadDir(tempDir)
				return err == nil && len(left) == 0
			}
			for deadline := time.Now().Add(3 * time.Second); !isClosed(); time.Sleep(10 * time.Millisecond) {
				if time.Now().After(deadline) {
					t.Fatal("the editor did not get the file, or the file is still there")
				}
			}
			time.Sleep(100 * time.Millisecond) // A wrong reaction to the closed editor needs time to occur
			if err := tm.Quit(); err != nil {
				t.Fatal(err)
			}
			final := finalModel(t, tm)

			want := parseJson(t, tt.output)
			content, err := os.ReadFile(received)
			if err != nil {
				t.Fatal(err)
			}
			if got := parseJson(t, string(content)); !reflect.DeepEqual(got, want) {
				t.Errorf("the editor received %v, want %v", got, want)
			}
			info, err := os.Stat(received)
			if err != nil {
				t.Fatal(err)
			}
			if info.Mode()&0o222 != 0 {
				t.Errorf("the editor received a file with mode %v, want no write permission", info.Mode())
			}
			if got := final.jsonOutputView.GetJsonData(); !reflect.DeepEqual(got, want) {
				t.Errorf("output = %v, want %v", got, want)
			}
			if got := final.jsonKeyView.CurrentQuery(); got != tt.typed {
				t.Errorf("input = %q, want %q", got, tt.typed)
			}
			if got := final.queryEval; got != tt.evaluated {
				t.Errorf("evaluated = %q, want %q", got, tt.evaluated)
			}
			if got := final.jsonKeyView.SelectedValue(); got != tt.evaluated {
				t.Errorf("highlighted row = %q, want %q", got, tt.evaluated)
			}
		})
	}
}

func TestAppContinuesAfterAnEditorFailure(t *testing.T) {
	tests := []struct {
		name    string
		tempDir string
		editor  string
		want    string
	}{
		{"editor exits with an error", t.TempDir(), "false", "Editor failed: exit status 1"},
		{"no temporary file", "/no/such/folder", "true", "Editor failed: open /no/such/folder"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			workingTempDir := t.TempDir()
			t.Setenv("EDITOR", tt.editor)
			t.Setenv("TMPDIR", tt.tempDir)
			m := initializeModel()
			m.SetJsonData(parseJson(t, shop))
			tm := teatest.NewTestModel(t, m, teatest.WithInitialTermSize(120, 40))
			time.Sleep(100 * time.Millisecond) // Wait for model initialization
			tm.Send(tea.KeyMsg{Type: tea.KeyCtrlS})
			teatest.WaitFor(t, tm.Output(), func(output []byte) bool {
				return strings.Contains(string(output), tt.want)
			}, teatest.WithDuration(3*time.Second))

			t.Setenv("EDITOR", "true")
			t.Setenv("TMPDIR", workingTempDir)
			tm.Send(tea.KeyMsg{Type: tea.KeyCtrlS})
			time.Sleep(300 * time.Millisecond) // Wait for the editor to close
			if err := tm.Quit(); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(finalModel(t, tm).View(), "Editor failed") {
				t.Error("the message stays after the editor works again")
			}
		})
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
