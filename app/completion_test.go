package main

import (
	"encoding/json"
	"slices"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/matsuren/jqcompletion/queryview"
)

const shop = `{
  "store": "north",
  "users": [
    {"name": "Aiko", "age": 31, "tags": ["admin", "ops"]},
    {"name": "Ben", "age": 24, "tags": []},
    {"name": "Chika", "age": 45, "tags": ["ops", "dev", "oncall"]}
  ],
  "config": {"region": "tokyo", "retries": 3}
}`

func parseJson(t *testing.T, text string) interface{} {
	t.Helper()
	var data interface{}
	if err := json.Unmarshal([]byte(text), &data); err != nil {
		t.Fatal(err)
	}
	return data
}

func queriesOf(rows []queryview.Suggestion) []string {
	queries := make([]string, 0, len(rows))
	for _, row := range rows {
		queries = append(queries, row.Query)
	}
	return queries
}

func TestCompletionFirstRow(t *testing.T) {
	tests := []struct {
		name, json, typed string
		want              queryview.Suggestion
	}{
		{"path", shop, "users", queryview.Suggestion{Query: ".users", Hint: "[3]"}},
		{"arrays that differ in length", shop, ".users[].tags", queryview.Suggestion{Query: ".users[].tags", Hint: "[0..3]"}},
		{"path that is not an array", shop, "region", queryview.Suggestion{Query: ".config.region"}},
		{"array file", `[{"id": 1}, {"id": 2}]`, "id", queryview.Suggestion{Query: ".[].id"}},
		{"whole array file", `[1, 2]`, "", queryview.Suggestion{Query: ".", Hint: "[2]"}},
		{"key that needs quotes", `{"foo-bar": [1, 2]}`, "foo-bar", queryview.Suggestion{Query: `."foo-bar"`, Hint: "[2]"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows := newCompletionEngine(parseJson(t, tt.json)).Query(tt.typed)
			if len(rows) == 0 {
				t.Fatalf("no rows for %q, want %v", tt.typed, tt.want)
			}
			if rows[0] != tt.want {
				t.Errorf("first row for %q = %v, want %v", tt.typed, rows[0], tt.want)
			}
		})
	}
}

func TestCompletionMarksArraysThatAreNotAlwaysThere(t *testing.T) {
	engine := newCompletionEngine(parseJson(t, `[
		{"name": "Alice", "items": [{"id": 1, "parts": [1]}]},
		{"name": "Bob"}
	]`))
	want := []string{
		".", ".[]", ".[].items", ".[].items[]?", ".[].items[]?.id",
		".[].items[]?.parts", ".[].items[]?.parts[]", ".[].name",
	}
	got := queriesOf(engine.Query("."))
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("rows = %v, want %v", got, want)
	}
}

func TestTabCompletesWhatIsTyped(t *testing.T) {
	m := initializeModel()
	m.SetJsonData(parseJson(t, shop))
	m.jsonKeyView.SetItems([]queryview.Suggestion{{Query: "."}})
	m.jsonKeyView, _ = m.jsonKeyView.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("users")})
	m.jsonKeyView, _ = m.jsonKeyView.Update(tea.KeyMsg{Type: tea.KeyTab})
	if got := m.jsonKeyView.CurrentQuery(); got != ".users" {
		t.Errorf("query = %q, want .users", got)
	}
}
