package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/matsuren/jqcompletion/jsonview"
	"github.com/matsuren/jqcompletion/queryview"
)

type model struct {
	jsonKeyView    queryview.Model
	jsonOutputView jsonview.Model
	engine         *completionEngine
	rawJsonData    interface{}
	queryEval      string
	queryHist      string
	isSlurp        bool
}

func (m model) Init() tea.Cmd {
	return tea.Batch(m.jsonOutputView.Init(), m.jsonKeyView.Init())
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	// Update window size
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		log.Printf("Size msg in main: %#v", msg)
		msgForChild := tea.WindowSizeMsg{Width: msg.Width / 2, Height: msg.Height}
		m.jsonKeyView, _ = m.jsonKeyView.Update(msgForChild)
		m.jsonOutputView, _ = m.jsonOutputView.Update(msgForChild)
		return m, nil
	case queryview.SelectionChangedMsg:
		log.Printf("Receive selection changed msg %v", msg)
		selectedValue := string(msg)
		m = m.UpdateJsonOutputViewByQuery(selectedValue)
		return m, nil
	case tea.KeyMsg:
		log.Printf("app: KeyMsg: %#v", msg)
		switch msg.Type {
		case tea.KeyEnter:
			query := m.jsonKeyView.CurrentQuery()
			if strings.HasPrefix(query, valueSearchPrefix) {
				// The input is not a jq query, so use the highlighted row
				var cmd tea.Cmd
				m.jsonKeyView, cmd = m.jsonKeyView.Update(tea.KeyMsg{Type: tea.KeyTab})
				return m, cmd
			}
			m = m.UpdateJsonOutputViewByQuery(query)
			return m, nil
		case tea.KeyRunes:
			if string(msg.Runes) == "|" && !msg.Paste && m.jsonKeyView.AcceptRow(" | ", m.engine.PipeKeepsTyped) {
				return m, m.jsonKeyView.RefreshSuggestions()
			}
		case tea.KeyCtrlS:
			// Reload based on current query
			if m.queryEval != "." {
				query, err := historyQuery(m.queryEval, m.rawJsonData)
				if err != nil {
					m.jsonKeyView.SetComment("Not saved: add ? to skip errors")
					return m, nil
				}
				m.queryHist += query + "|"
			}
			return m, readOnlyFileExecTeaCmd(m.jsonOutputView.GetJsonData())
		}
	case editorFinishedMsg:
		if msg.err != nil {
			panic(msg.err)
		}
		defer func() { _ = os.Remove(msg.tempJsonPath) }()
		jsonData, _, err := LoadJsonFile(msg.tempJsonPath)
		if err != nil {
			panic(err)
		}
		m.SetJsonData(jsonData)
		return m, m.Init()
	}

	var cmd tea.Cmd
	var cmds []tea.Cmd
	m.jsonKeyView, cmd = m.jsonKeyView.Update(msg)
	cmds = append(cmds, cmd)
	m.jsonOutputView, cmd = m.jsonOutputView.Update(msg)
	cmds = append(cmds, cmd)

	return m, tea.Batch(cmds...)
}

func readOnlyFileExecTeaCmd(jsonData interface{}) tea.Cmd {
	// Save jsonFile and view in editor
	jsonPath, err := getTempJsonPath()
	if err != nil {
		panic(err)
	}
	err = SaveJsonToFile(jsonPath, jsonData)
	if err != nil {
		panic(err)
	}
	cmd := editorFileExecCmd(jsonPath, true)

	// Open editor
	openEditor := tea.ExecProcess(cmd, func(err error) tea.Msg {
		return editorFinishedMsg{tempJsonPath: jsonPath, err: err}
	})
	// Bubble Tea turns the mouse off for the editor and does not turn it on again
	return tea.Sequence(openEditor, tea.EnableMouseCellMotion)
}

func (m model) UpdateJsonOutputViewByQuery(query string) model {
	ctx, cancel := context.WithTimeout(context.Background(), outputLimit)
	defer cancel()
	return m.showOutput(RobustQueryJsonData(ctx, query, m.rawJsonData))
}

func (m model) showOutput(evaluated string, jsonData interface{}, count int) model {
	if count == 0 {
		m.jsonOutputView.SetTitle(fmt.Sprint(jsonData))
		return m
	}
	m.queryEval = evaluated
	err := m.jsonOutputView.SetJsonData(jsonData)
	if err != nil {
		panic(err)
	}
	m.jsonOutputView.SetTitle(outputTitle(jsonData, count))
	m.jsonKeyView.SetComment(m.queryHist + m.queryEval)
	return m
}

func (m model) View() string {
	return lipgloss.JoinHorizontal(lipgloss.Top, m.jsonKeyView.View(), m.jsonOutputView.View())
}

func initializeModel() model {
	qv := queryview.New()
	jv := jsonview.New(80, 10)
	return model{
		jsonKeyView:    qv,
		jsonOutputView: jv,
	}
}

func (m *model) SetJsonData(jsonData interface{}) {
	// Set rawJsonData
	m.rawJsonData = jsonData

	// Query view
	m.engine = newCompletionEngine(m.rawJsonData)
	m.jsonKeyView.SetEngine(m.engine)

	// Output view
	err := m.jsonOutputView.SetJsonData(m.rawJsonData)
	if err != nil {
		panic(err)
	}
	m.jsonOutputView.SetTitle(outputTitle(m.rawJsonData, 1))
}
