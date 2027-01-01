package app

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

func TestKeyTree(t *testing.T) {
	tests := []struct{ name, json, want string }{
		{"nested keys and an optional key", `{
			"version": 3.9,
			"results": [{"level": "Info", "message": "a"}, {"level": "Debug", "message": "b"}],
			"details": [{"color": "red", "size": "big"}, {"color": "blue"}]
		}`, `
├ details  [2]
│ ├ color  string
│ └ size?  string
├ results  [2]
│ ├ level    string
│ └ message  string
└ version  number`},
		{"object", `{"config": {"open": true}, "empty": {}}`, `
├ config
│ └ open  boolean
└ empty   object`},
		{"arrays of values", `[{"tags": ["a", "b"]}, {"tags": []}]`, `
[2]
└ tags  [0..2] string`},
		{"nested arrays", `{"grid": [[1, 2], [3, 4]], "items": [[{"id": 1}]]}`, `
├ grid   [2] [2] number
└ items  [1] [1]
  └ id  number`},
		{"mixed types", `[{"a": 1, "b": [1, null], "c": {"d": 1}}, {"a": null, "b": null, "c": null}]`, `
[2]
├ a  number | null
├ b  [2] (number | null) | null
└ c  object | null
  └ d  number`},
		{"keys that need quotes", `{"first name": "x", "名前": "y", "id": 1}`, `
├ "first name"  string
├ "名前"        string
└ id            number`},
		{"object or array of objects", `[{"a": {"x": 1}}, {"a": [{"x": "s"}]}]`, `
[2]
└ a  [1] | object
  ├ x   number
  └ []
    └ x  string`},
		{"long key", `{"id": 1, "a_key_that_is_longer_than_all_others": 2}`, `
├ a_key_that_is_longer_than_all_others  number
└ id                        number`},
		{"single value", `"x"`, `
string`},
		{"empty array", `[]`, `
[0]`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, want := treeText(keyTree([]interface{}{parseJson(t, tt.json)})), strings.TrimPrefix(tt.want, "\n"); got != want {
				t.Errorf("got:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

func TestCtrlTSwitchesTheOutputOnly(t *testing.T) {
	m := initializeModel()
	m.SetJsonData(parseJson(t, shop))
	resized, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	m = resized.(model).UpdateJsonOutputViewByQuery(".users")
	asJson := m.View()
	if strings.Contains(asJson, "KEY TREE") {
		t.Error("the JSON has the label of the tree")
	}
	pressCtrlT := func() {
		updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlT})
		m = updated.(model)
	}

	pressCtrlT()
	view := m.View()
	for _, want := range []string{"KEY TREE  array, 3 items", "├ age   number", "└ tags  [0..3] string"} {
		if !strings.Contains(view, want) {
			t.Errorf("the tree of .users does not show %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "Aiko") {
		t.Error("the tree shows a value")
	}
	if got := len(m.jsonOutputView.GetJsonData().([]interface{})); got != 3 || m.queryEval != ".users" {
		t.Errorf("Ctrl+S would show %d items of %s, want 3 items of .users", got, m.queryEval)
	}

	m = m.UpdateJsonOutputViewByQuery(".users[]")
	if view := m.View(); !strings.Contains(view, "3 results") || !strings.Contains(view, "├ age   number") {
		t.Errorf("the tree does not follow the query:\n%s", view)
	}

	m = m.UpdateJsonOutputViewByQuery(".users")
	pressCtrlT()
	if m.View() != asJson {
		t.Error("the second Ctrl+T does not bring the JSON back")
	}
}

func TestCtrlTKeepsTheErrorOfAQuery(t *testing.T) {
	m := initializeModel()
	m.SetJsonData(parseJson(t, shop))
	resized, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	m = resized.(model).showOutput("", errors.New("the query failed"), 0)
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlT})
	if view := updated.View(); !strings.Contains(view, "KEY TREE  the query failed") || !strings.Contains(view, "├ ") {
		t.Errorf("want the error above the tree:\n%s", view)
	}
}

func TestPgDnReachesEveryKeyNextToALongOne(t *testing.T) {
	data := map[string]interface{}{strings.Repeat("long", 20): 1.0}
	for i := range 40 {
		data[fmt.Sprintf("k%02d", i)] = 1.0
	}
	m := initializeModel()
	m.SetJsonData(data)
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlT})
	for _, width := range []int{200, 80} {
		updated, _ = updated.Update(tea.WindowSizeMsg{Width: width, Height: 20})
		for range 5 {
			updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyPgUp})
		}
		seen := updated.View()
		for range 5 {
			updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyPgDown})
			seen += updated.View()
		}
		for key := range data {
			if len(key) < 5 && !strings.Contains(seen, " "+key+" ") {
				t.Errorf("width %d: PgDn never shows %s", width, key)
			}
		}
	}
}

func keyTreeModel(t *testing.T, json string) model {
	t.Helper()
	m := initializeModel()
	m.SetJsonData(parseJson(t, json))
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 20})
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyCtrlT})
	return updated.(model)
}

func runAll(m model, cmd tea.Cmd) model {
	for cmd != nil {
		var updated tea.Model
		updated, cmd = m.Update(cmd())
		m = updated.(model)
	}
	return m
}

func manyKeys(keys ...string) string {
	data := map[string]interface{}{}
	for i := range 40 {
		keys = append(keys, fmt.Sprintf("z%02d", i))
	}
	for _, key := range keys {
		data[key] = 1.0
	}
	return literal(data)
}

func positionOf(t *testing.T, m model, text string) (x, y int) {
	t.Helper()
	for y, row := range strings.Split(ansi.Strip(m.View()), "\n") {
		if before, _, found := strings.Cut(row, text); found {
			return lipgloss.Width(before), y
		}
	}
	t.Fatalf("the view does not show %q:\n%s", text, m.View())
	return 0, 0
}

func leftClick(x, y int) tea.MouseMsg {
	return tea.MouseMsg{X: x, Y: y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft}
}

func TestClickOnAKeyTreeLineOpensItsPath(t *testing.T) {
	const team = `{
		"first name": "x",
		"grid": [[{"id": 1}], [{"id": 2}]],
		"users": [{"name": "Aiko", "tags": [{"label": "ops"}]}, {"name": "Ben"}]
	}`
	const services = `{"services": {
		"db": {"port": 1, "volumes": [{"port": "x"}]},
		"web": {"port": 2, "volumes": [{"port": "y"}]}
	}}`
	const objectOrArray = `[{"a": {"x": 1}}, {"a": [{"x": "s"}]}]`
	tests := []struct{ name, json, input, line, wantQuery, wantOutput string }{
		{"key of array items", team, "", "├ name", ".users[].name", `["Aiko", "Ben"]`},
		{"array", team, "", "├ grid", ".grid", `[[{"id": 1}], [{"id": 2}]]`},
		{"nested arrays", team, "", "└ id", ".grid[][].id", `[1, 2]`},
		{"array that is not always there", team, "", "└ label", ".users[].tags[]?.label", `"ops"`},
		{"key that needs quotes", team, "", `├ "first name"`, `."first name"`, `"x"`},
		{"root array", `[{"a": 1}, {"a": 2}]`, "", "└ a", ".[].a", `[1, 2]`},
		{"items next to object keys", objectOrArray, "", "└ []", ".[].a[]", `[1, {"x": "s"}]`},
		{"key of items next to object keys", objectOrArray, "", "└ x", ".[].a[].x", `[null, "s"]`},
		{"after a path", team, ".users", "├ name", ".users[].name", `["Aiko", "Ben"]`},
		{"after multiple results", team, ".users[]", "└ label", ".users[].tags[]?.label", `"ops"`},
		{"after a pipe", team, ".users | reverse", "├ name", ".users | reverse | .[].name", `["Ben", "Aiko"]`},
		{"after a comma", team, ".users[0], .users[1]", "├ name", ".users[0], .users[1] | .name", `["Aiko", "Ben"]`},
		{"after a comment", team, ".users # all", "├ name", ".users[].name", `["Aiko", "Ben"]`},
		{"after a function", team, "def f: 1; .", "├ grid", "def f: 1; . | .grid", `[[{"id": 1}], [{"id": 2}]]`},
		{"after the values of an object", services, ".services[] # all", "├ port", ".services[] | .port", `[1, 2]`},
		{"after a value search with a character that the input removes", `{"users": [{"name": "a\ufffdb", "age": 3}, {"name": "c", "age": 4}]}`, "/a", "├ age", `.users[] | select(.name == "a\ufffdb") | .age`, `3`},
		{"after a value search", team, "/ben", "└ name", `.users[] | select(.name == "Ben") | .name`, `"Ben"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := keyTreeModel(t, tt.json)
			m.jsonKeyView.SetQuery(tt.input)
			m = runAll(m, m.jsonKeyView.RefreshSuggestions())
			check := func(when string) {
				t.Helper()
				if got := m.jsonKeyView.CurrentQuery(); got != tt.wantQuery {
					t.Errorf("%s: query = %s, want %s", when, got, tt.wantQuery)
				}
				if got, want := m.jsonOutputView.GetJsonData(), parseJson(t, tt.wantOutput); !reflect.DeepEqual(got, want) {
					t.Errorf("%s: output = %v, want %v", when, got, want)
				}
			}

			updated, cmd := m.Update(leftClick(positionOf(t, m, tt.line)))
			m = updated.(model)
			check("after the click")
			m = runAll(m, cmd)
			check("after the new suggestions")
			if got := m.jsonKeyView.SelectedValue(); got != tt.wantQuery {
				t.Errorf("first suggestion = %s, want %s", got, tt.wantQuery)
			}
		})
	}
}

func TestClickFindsTheLineInAScrolledOrWrappedTree(t *testing.T) {
	long := strings.Repeat("long", 30) + "_end"
	top := keyTreeModel(t, manyKeys(long, "next"))
	scrolled, _ := top.Update(tea.KeyMsg{Type: tea.KeyPgDown})
	tests := []struct {
		name            string
		m               model
		line, wantQuery string
	}{
		{"last row of a wrapped line", top, "_end", "." + long},
		{"line after a wrapped line", top, "├ next", ".next"},
		{"scrolled", scrolled.(model), "├ z20", ".z20"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			x, y := positionOf(t, tt.m, tt.line)
			rightOfTheText := lipgloss.Width(tt.m.View()) - 2
			for _, x := range []int{x, rightOfTheText} {
				updated, _ := tt.m.Update(leftClick(x, y))
				if got := updated.(model).jsonKeyView.CurrentQuery(); got != tt.wantQuery {
					t.Errorf("x = %d: query = %s, want %s", x, got, tt.wantQuery)
				}
			}
		})
	}
}

func TestOtherMouseEventsKeepTheQuery(t *testing.T) {
	tree := keyTreeModel(t, `[{"a": 1}, {"a": 2}]`)
	asJson, _ := tree.Update(tea.KeyMsg{Type: tea.KeyCtrlT})
	scrolled, _ := keyTreeModel(t, manyKeys()).Update(tea.KeyMsg{Type: tea.KeyPgDown})
	x, y := positionOf(t, tree, "└ a")
	_, title := positionOf(t, tree, "array, 2 items")
	_, rootType := positionOf(t, tree, "[2]")
	leftBorder := lipgloss.Width(tree.jsonKeyView.View())
	rightBorder := lipgloss.Width(tree.View()) - 1
	bottomBorder := lipgloss.Height(tree.jsonOutputView.View()) - 1
	tests := []struct {
		name string
		m    tea.Model
		msg  tea.MouseMsg
	}{
		{"JSON view", asJson, leftClick(x, y)},
		{"title", scrolled, leftClick(x, title)},
		{"root type", tree, leftClick(x, rootType)},
		{"empty area", tree, leftClick(x, y+1)},
		{"top border", scrolled, leftClick(x, 0)},
		{"bottom border", scrolled, leftClick(x, bottomBorder)},
		{"left border", tree, leftClick(leftBorder, y)},
		{"right border", tree, leftClick(rightBorder, y)},
		{"left pane", tree, leftClick(leftBorder-1, y)},
		{"right button", tree, tea.MouseMsg{X: x, Y: y, Action: tea.MouseActionPress, Button: tea.MouseButtonRight}},
		{"release", tree, tea.MouseMsg{X: x, Y: y, Action: tea.MouseActionRelease, Button: tea.MouseButtonLeft}},
		{"drag", tree, tea.MouseMsg{X: x, Y: y, Action: tea.MouseActionMotion, Button: tea.MouseButtonLeft}},
		{"wheel", tree, tea.MouseMsg{X: x, Y: y, Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			updated, _ := tt.m.Update(tt.msg)
			if got := updated.(model).jsonKeyView.CurrentQuery(); got != "" {
				t.Errorf("query = %s, want it empty", got)
			}
			if updated.View() != tt.m.View() {
				t.Errorf("the view changed:\n%s", updated.View())
			}
		})
	}
}

func TestWheelScrollsTheKeyTree(t *testing.T) {
	m := keyTreeModel(t, manyKeys())
	x, y := positionOf(t, m, "├ z05")
	updated, _ := m.Update(tea.MouseMsg{X: x, Y: y, Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown})
	if view := updated.View(); strings.Contains(view, "├ z00") || !strings.Contains(view, "├ z05") {
		t.Errorf("the wheel does not scroll the tree:\n%s", view)
	}
}
