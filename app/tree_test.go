package main

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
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
			if got, want := keyTree([]interface{}{parseJson(t, tt.json)}), strings.TrimPrefix(tt.want, "\n"); got != want {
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
	pressCtrlT := func() {
		updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlT})
		m = updated.(model)
	}

	pressCtrlT()
	view := m.View()
	for _, want := range []string{"array, 3 items", "├ age   number", "└ tags  [0..3] string"} {
		if !strings.Contains(view, want) {
			t.Errorf("the tree of .users does not show %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "Aiko") {
		t.Error("the tree shows a value")
	}
	if got := len(m.jsonOutputView.GetJsonData().([]interface{})); got != 3 || m.queryEval != ".users" {
		t.Errorf("Ctrl+S would save %d items of %s, want 3 items of .users", got, m.queryEval)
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
	if view := updated.View(); !strings.Contains(view, "the query failed") || !strings.Contains(view, "├ ") {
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
