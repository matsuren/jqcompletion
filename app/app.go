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
	outputCount    int
	showsKeyTree   bool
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
			if m.isValueSearch() {
				return m.acceptValue()
			}
			m = m.UpdateJsonOutputViewByQuery(m.jsonKeyView.CurrentQuery())
			return m, nil
		case tea.KeyRunes:
			if string(msg.Runes) == "|" && !msg.Paste && m.jsonKeyView.AcceptRow(" | ", m.engine.PipeKeepsTyped) {
				return m, m.jsonKeyView.RefreshSuggestions()
			}
		case tea.KeyCtrlT:
			m.showsKeyTree = !m.showsKeyTree
			m.drawOutput(m.jsonOutputView.GetJsonData())
			return m, nil
		case tea.KeyCtrlS:
			isValue := false
			if m.isValueSearch() {
				m, _ = m.acceptValue()
				isValue = !m.isValueSearch()
				if isValue && m.queryEval != m.jsonKeyView.CurrentQuery() {
					m.jsonKeyView.SetComment("Not saved: the query has no result")
					return m, nil
				}
			}
			// Reload based on current query
			if m.queryEval != "." {
				query, err := historyQuery(m.queryEval, m.rawJsonData)
				if err != nil {
					m.jsonKeyView.SetComment("Not saved: add ? to skip errors")
					return m, nil
				}
				m.queryHist += query + "|"
			}
			if isValue {
				// The new data is the result of the search
				m.jsonKeyView.SetQuery("")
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
		m.queryEval = "."
		if m.isValueSearch() {
			return m, m.jsonKeyView.RefreshSuggestions()
		}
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

func (m model) isValueSearch() bool {
	return strings.HasPrefix(m.jsonKeyView.CurrentQuery(), valueSearchPrefix)
}

// acceptValue replaces a value search, which is not a jq query, with the highlighted row.
// It keeps the search if there is no row.
func (m model) acceptValue() (model, tea.Cmd) {
	var cmd tea.Cmd
	m.jsonKeyView, cmd = m.jsonKeyView.Update(tea.KeyMsg{Type: tea.KeyTab})
	if !m.isValueSearch() {
		m = m.UpdateJsonOutputViewByQuery(m.jsonKeyView.CurrentQuery())
	}
	return m, cmd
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
	m.setOutput(jsonData, count)
	m.jsonKeyView.SetComment(m.queryHist + m.queryEval)
	return m
}

func (m *model) setOutput(jsonData interface{}, count int) {
	m.outputCount = count
	m.drawOutput(jsonData)
	m.jsonOutputView.SetTitle(outputTitle(jsonData, count))
}

func (m *model) drawOutput(jsonData interface{}) {
	err := m.jsonOutputView.SetJsonData(jsonData)
	if err != nil {
		panic(err)
	}
	if m.showsKeyTree {
		values := []interface{}{jsonData}
		if m.outputCount > 1 {
			values = jsonData.([]interface{})
		}
		m.jsonOutputView.ShowText(keyTree(values))
	}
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
	m.setOutput(m.rawJsonData, 1)
}
