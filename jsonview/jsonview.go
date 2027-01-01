package jsonview

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"sort"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// place is a position in the text that does not depend on the width of the pane.
type place struct {
	line   int
	part   float64 // of the rows of the line
	offset int     // the row of this place at the current width
}

type Model struct {
	viewport viewport.Model
	style    lipgloss.Style
	jsonData interface{}
	text     string
	rows     []int // the first row of each line of text, and the number of rows
	place    place
	title    string
	label    string
}

var mainColor = lipgloss.Color("63")

var pagingKeysOnly = viewport.KeyMap{
	PageDown: key.NewBinding(key.WithKeys("pgdown")),
	PageUp:   key.NewBinding(key.WithKeys("pgup")),
}

func New(width, height int) Model {
	v := viewport.New(width, height)
	v.KeyMap = pagingKeysOnly
	return Model{
		viewport: v,
		style: lipgloss.NewStyle().
			Width(width).
			Border(lipgloss.NormalBorder()),
	}
}

func (m *Model) SetJsonString(jsonString string) error {
	var jsonData interface{}
	err := json.Unmarshal([]byte(jsonString), &jsonData)
	if err != nil {
		return fmt.Errorf("error unmarshalling JSON in SetJsonString: %w", err)
	}
	err = m.SetJsonData(jsonData)
	if err != nil {
		return fmt.Errorf("error SetJsonData in SetJsonString: %w", err)
	}
	return nil
}

func (m *Model) SetJsonData(jsonData interface{}) error {
	log.Println("Start json.MarshalIndent")
	resultBytes, err := json.MarshalIndent(jsonData, "", "  ")
	if err != nil {
		return fmt.Errorf("json.MarshalIndent failed: %w", err)
	}
	log.Println("Start SetContent")
	m.ShowText("", string(resultBytes))
	log.Println("Done SetJsonDataInView")

	// Save jsonData for getter
	m.jsonData = jsonData
	return nil
}

// ShowText replaces the text. The label before the title tells what the text is, if it is not the JSON.
func (m *Model) ShowText(label, text string) {
	m.label = label
	m.text = text
	m.wrapText()
	m.viewport.GotoTop()
	m.place = place{}
}

// wrapText splits the lines that are wider than the viewport. The viewport wraps such lines too, but
// it does not count the extra rows, so it stops before the end.
func (m *Model) wrapText() {
	width := m.viewport.Width
	var rows []string
	m.rows = nil
	for _, line := range strings.Split(m.text, "\n") {
		m.rows = append(m.rows, len(rows))
		if len(line) <= width {
			rows = append(rows, line)
			continue
		}
		// Wrap can leave a row too wide at a hyphen
		wrapped := ansi.Hardwrap(ansi.Wrap(line, width, ""), width, true)
		rows = append(rows, strings.Split(wrapped, "\n")...)
	}
	m.rows = append(m.rows, len(rows))
	m.viewport.SetContent(strings.Join(rows, "\n"))
}

// rememberPlace finds the text at the top of the pane. If the user did not scroll after the last
// resize, it keeps the place, because a new one would add a rounding error on each resize.
func (m *Model) rememberPlace() {
	if len(m.rows) == 0 || m.viewport.YOffset == m.place.offset {
		return
	}
	top := min(m.viewport.YOffset, m.rows[len(m.rows)-1]-1)
	line := m.lineOfRow(top)
	height := m.rows[line+1] - m.rows[line]
	m.place.line, m.place.part = line, float64(top-m.rows[line])/float64(height)
}

func (m Model) lineOfRow(row int) int {
	return sort.SearchInts(m.rows, row+1) - 1
}

// LineAt returns the line of the text at x, y, which start at the top left corner of the pane.
// ok is false if there is no line, for example on the border or the title.
func (m Model) LineAt(x, y int) (line int, ok bool) {
	column := x - m.style.GetBorderLeftSize()
	paneRow := y - m.style.GetBorderTopSize() - lipgloss.Height(m.titleView())
	isInText := column >= 0 && column < m.style.GetWidth() && paneRow >= 0 && paneRow < m.viewport.Height
	line = m.lineOfRow(m.viewport.YOffset + paneRow)
	isAfterEnd := line >= len(m.rows)-1
	return line, isInText && !isAfterEnd
}

func (m *Model) restorePlace() {
	if len(m.rows) == 0 || m.text == "" {
		return
	}
	height := m.rows[m.place.line+1] - m.rows[m.place.line]
	m.viewport.SetYOffset(m.rows[m.place.line] + min(int(math.Round(m.place.part*float64(height))), height-1))
	m.place.offset = m.viewport.YOffset
}

func (m *Model) SetTitle(title string) {
	m.title = title
}

func (m Model) GetJsonData() interface{} {
	return m.jsonData
}

func (m Model) Init() tea.Cmd {
	return nil
}

func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		// FIXME: Somehow margin is needed to avoid hidden top
		margin := 3
		m.style = m.style.Width(msg.Width - margin).Height(msg.Height - margin)
		x, _ := m.style.GetFrameSize()
		oldWidth := m.viewport.Width
		m.viewport.Width = m.style.GetWidth() - x
		m.viewport.Height = max(m.style.GetHeight()-lipgloss.Height(m.titleView()), 0)
		m.rememberPlace()
		if m.viewport.Width != oldWidth {
			m.wrapText()
		}
		m.restorePlace()
		log.Printf("JsonView msg: %#v", msg)
		return m, nil

	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
	}
	var cmd tea.Cmd
	m.viewport, cmd = m.viewport.Update(msg)
	return m, cmd
}

func (m Model) titleView() string {
	title := lipgloss.NewStyle().Foreground(mainColor).Render(m.title)
	if m.label != "" {
		label := lipgloss.NewStyle().Foreground(lipgloss.Color("230")).Background(mainColor).Bold(true).Padding(0, 1)
		title = label.Render(m.label) + " " + title
	}
	return lipgloss.NewStyle().MaxWidth(m.viewport.Width).Render(title)
}

func (m Model) View() string {
	return m.style.Render(m.titleView() + "\n" + m.viewport.View())
}
