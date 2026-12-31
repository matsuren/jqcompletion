package queryview

import (
	"fmt"
	"io"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

type item Suggestion

func (i item) FilterValue() string { return "" }

var hintStyle = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Dark: "#9B9B9B", Light: "#5C5C5C"})

type itemDelegate struct{}

func (d itemDelegate) Height() int                             { return 1 }
func (d itemDelegate) Spacing() int                            { return 0 }
func (d itemDelegate) Update(_ tea.Msg, _ *list.Model) tea.Cmd { return nil }
func (d itemDelegate) Render(w io.Writer, m list.Model, index int, listItem list.Item) {
	i, ok := listItem.(item)
	if !ok {
		return
	}
	style := lipgloss.NewStyle().PaddingLeft(3)
	frameX, _ := style.GetFrameSize()
	str := i.Query
	hint := ""
	if i.Hint != "" {
		hint = "  " + i.Hint
	}
	room := m.Width() - frameX - lipgloss.Width(hint)
	if width := lipgloss.Width(str); width > room {
		prefix := "…"
		hidden := width - max(room-lipgloss.Width(prefix), 0)
		str = ansi.TruncateLeft(str, hidden, prefix)
	}
	if index == m.Index() {
		prefix := "> "
		str = prefix + str
		newPaddingLeft := style.GetPaddingLeft() - len(prefix)
		if newPaddingLeft < 0 {
			panic("Negative padding. Check len(prefix)")
		}
		style = style.PaddingLeft(newPaddingLeft).Foreground(mainColor)
	}
	_, _ = fmt.Fprint(w, style.Render(str)+hintStyle.Render(hint))
}

func newList(width, height int) list.Model {
	items := []list.Item{}
	l := list.New(items, itemDelegate{}, width, height)
	l.SetShowStatusBar(false)
	l.SetFilteringEnabled(false)
	l.SetShowHelp(false)
	l.SetShowTitle(false)
	l.Styles.PaginationStyle = list.DefaultStyles().PaginationStyle.PaddingLeft(2)
	return l
}
