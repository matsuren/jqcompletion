package main

import (
	"context"
	"encoding/json"
	"slices"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/exp/teatest"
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

func rowsFor(engine *completionEngine, typed string) []queryview.Suggestion {
	rows, _ := engine.Query(context.Background(), typed)
	return rows
}

func TestCompletionFirstRow(t *testing.T) {
	tests := []struct {
		name, json, typed string
		want              queryview.Suggestion
	}{
		{"path", shop, "users", queryview.Suggestion{Query: ".users", Hint: "[3]"}},
		{"arrays that differ in length", shop, ".users[].tags", queryview.Suggestion{Query: ".users[].tags", Hint: "[0..3]"}},
		{"path that is not an array", shop, "region", queryview.Suggestion{Query: ".config.region"}},
		{"builtin at the start", shop, "keys", queryview.Suggestion{Query: "keys", Hint: "[3]"}},
		{"part of a builtin at the start", shop, "len", queryview.Suggestion{Query: "length", Hint: "= 3"}},
		{"after a pipe", shop, ".users | ", queryview.Suggestion{Query: ".users | length", Hint: "= 3"}},
		{"after a pipe without a space", shop, ".users|len", queryview.Suggestion{Query: ".users| length", Hint: "= 3"}},
		{"after two pipes", shop, ".users | last | key", queryview.Suggestion{Query: ".users | last | keys", Hint: "[3]"}},
		{"path after a pipe", shop, ".config | reg", queryview.Suggestion{Query: ".config | .region"}},
		{"builtin that takes an argument", shop, ".users | sort_", queryview.Suggestion{Query: ".users | sort_by("}},
		{"argument that receives elements", shop, ".users | sort_by(age", queryview.Suggestion{Query: ".users | sort_by(.age)"}},
		{"nested arguments", shop, ".users | map(select(age", queryview.Suggestion{Query: ".users | map(select(.age))"}},
		{"brackets that group", shop, "(.config | reg", queryview.Suggestion{Query: "(.config | .region)"}},
		{"open index bracket", shop, ".users[", queryview.Suggestion{Query: ".users[]"}},
		{"open index bracket in an argument", shop, ".users | map(.tags[", queryview.Suggestion{Query: ".users | map(.tags[])"}},
		{"open array", shop, "[.stor", queryview.Suggestion{Query: "[.store]"}},
		{"key with the name of a builtin before a pipe", `{"type": "invoice"}`, "type | len", queryview.Suggestion{Query: ".type | length", Hint: "= 7"}},
		{"space before the argument", shop, ".users | sort_by (ag", queryview.Suggestion{Query: ".users | sort_by (.age)"}},
		{"brackets after a keyword", shop, ".store and (reg", queryview.Suggestion{Query: ".store and (.config.region)"}},
		{"argument of an update", shop, ".users |= map(ag", queryview.Suggestion{Query: ".users |= map(.age)"}},
		{"key before a longer path", `{"id": 7, "info": {"date": "x"}}`, "id", queryview.Suggestion{Query: ".id"}},
		{"unclosed expression", shop, ".users | map(select(.age > 30", queryview.Suggestion{Query: ".users | map(select(.age > 30))"}},
		{"pipe inside a string", shop, `.users | map(select(.name != "a|b"`, queryview.Suggestion{Query: `.users | map(select(.name != "a|b"))`}},
		{"array file", `[{"id": 1}, {"id": 2}]`, "id", queryview.Suggestion{Query: ".[].id"}},
		{"whole array file", `[1, 2]`, "", queryview.Suggestion{Query: ".", Hint: "[2]"}},
		{"key that needs quotes", `{"foo-bar": [1, 2]}`, "foo-bar", queryview.Suggestion{Query: `."foo-bar"`, Hint: "[2]"}},
		{"key with the name of a builtin", `{"type": "invoice"}`, "type", queryview.Suggestion{Query: ".type"}},
		{"array missing from some elements", `[{"a": [{"b": 1}]}, {}]`, ".[] | b", queryview.Suggestion{Query: ".[] | .a[]?.b"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows := rowsFor(newCompletionEngine(parseJson(t, tt.json)), tt.typed)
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
	got := queriesOf(rowsFor(engine, "."))
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("rows = %v, want %v", got, want)
	}
}

func TestCompletionOffersBuiltinsForTheInputType(t *testing.T) {
	tests := []struct{ query, offered, withheld string }{
		{".users | ", "map(", "keys"},
		{".config | ", "keys", "map("},
		{".store | ", "length", "keys"},
		{".config.retries | ", "select(", "length"},
		{".config[] | ", "select(", "length"},
		{".[] | ", "length", "map("},
	}
	engine := newCompletionEngine(parseJson(t, shop))
	for _, tt := range tests {
		queries := queriesOf(rowsFor(engine, tt.query))
		if !slices.Contains(queries, tt.query+tt.offered) {
			t.Errorf("%q does not offer %s: %v", tt.query, tt.offered, queries)
		}
		if slices.Contains(queries, tt.query+tt.withheld) {
			t.Errorf("%q offers %s", tt.query, tt.withheld)
		}
	}
}

func TestCompletionHasNoRows(t *testing.T) {
	engine := newCompletionEngine(parseJson(t, shop))
	for _, typed := range []string{"nomatch", ".users | map(select(.age >", `.users | join(`, ".nothing | len", "repeat(", "repeat (", ".users |= le", ".users | until("} {
		if rows := rowsFor(engine, typed); len(rows) != 0 {
			t.Errorf("rows for %q = %v, want none", typed, rows)
		}
	}
}

func TestCompletionStopsEndlessQuery(t *testing.T) {
	engine := newCompletionEngine(parseJson(t, shop))
	done := make(chan []queryview.Suggestion, 1)
	go func() { done <- rowsFor(engine, "until(false; .)") }()
	select {
	case rows := <-done:
		if len(rows) != 0 {
			t.Errorf("rows = %v, want none", rows)
		}
	case <-time.After(5 * suggestionLimit):
		t.Fatal("Query did not return")
	}
}

// finalModel waits for the model. teatest reports that the program ended just before it hands over
// the model, so FinalModel can return nil at first.
func finalModel(t *testing.T, tm *teatest.TestModel) model {
	t.Helper()
	for range 100 {
		if final, ok := tm.FinalModel(t, teatest.WithFinalTimeout(3*time.Second)).(model); ok {
			return final
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the program ended without a model")
	return model{}
}

func TestCompletionSharesDataWithOutput(t *testing.T) {
	m := initializeModel()
	m.SetJsonData(parseJson(t, shop))
	engine := m.engine
	done := make(chan struct{})
	go func() {
		defer close(done)
		for _, query := range []string{".users | ", ".users[] | ", ".users | map(select(.age > 30"} {
			rowsFor(engine, query)
		}
	}()
	for range 20 {
		m = m.UpdateJsonOutputViewByQuery(".users | sort_by(.age)")
	}
	<-done
}

func TestPipeKey(t *testing.T) {
	pressDown := tea.KeyMsg{Type: tea.KeyDown}
	tests := []struct {
		name string
		keys []interface{}
		want string
	}{
		{"accepts the row for a partial word", []interface{}{"users|"}, ".users | "},
		{"accepts the row for a wrong path", []interface{}{".usrs|"}, ".users | "},
		{"accepts the first row when nothing is typed", []interface{}{"|"}, ". | "},
		{"keeps a path that works", []interface{}{".users|"}, ".users|"},
		{"keeps a builtin that works", []interface{}{"keys|"}, "keys|"},
		{"keeps a query that no row matches", []interface{}{".users[0]|"}, ".users[0]|"},
		{"keeps text inside brackets", []interface{}{".users | map(tags|"}, ".users | map(tags|"},
		{"keeps text inside brackets after a move", []interface{}{".users | map(a", 300 * time.Millisecond, pressDown, "|"}, ".users | map(a|"},
		{"accepts the row for a key that is also a number", []interface{}{"2024|"}, `."2024" | `},
		{"accepts the row for a key in quotes", []interface{}{`"foo-bar"|`}, `."foo-bar" | `},
		{"accepts the row the user moved to", []interface{}{".users", 300 * time.Millisecond, pressDown, "|"}, ".users[] | "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			m := initializeModel()
			data := parseJson(t, shop).(map[string]interface{})
			data["2024"], data["foo-bar"] = 1.0, 2.0
			m.SetJsonData(data)
			tm := teatest.NewTestModel(t, m, teatest.WithInitialTermSize(100, 40))
			time.Sleep(100 * time.Millisecond)
			for _, key := range tt.keys {
				switch key := key.(type) {
				case string:
					tm.Type(key)
				case time.Duration:
					time.Sleep(key)
				case tea.KeyMsg:
					tm.Send(key)
				}
			}
			if err := tm.Quit(); err != nil {
				t.Fatal(err)
			}
			final := finalModel(t, tm)
			if got := final.jsonKeyView.CurrentQuery(); got != tt.want {
				t.Errorf("query = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestUnfinishedQueryKeepsLastOutput(t *testing.T) {
	m := initializeModel()
	m.SetJsonData(parseJson(t, shop))
	tm := teatest.NewTestModel(t, m, teatest.WithInitialTermSize(100, 40))
	time.Sleep(100 * time.Millisecond)
	tm.Type(".users | length")
	time.Sleep(400 * time.Millisecond)
	tm.Type(" +")
	time.Sleep(400 * time.Millisecond)
	if err := tm.Quit(); err != nil {
		t.Fatal(err)
	}
	final := finalModel(t, tm)
	if got := jsonDataToStrings(final.jsonOutputView.GetJsonData()); got != "3" {
		t.Errorf("output = %s, want 3", got)
	}
}

func TestRobustQueryFallsBack(t *testing.T) {
	data := parseJson(t, `{"user": {"name": "John"}, "type": "invoice", "list": [{"id": 1}]}`)
	tests := []struct{ typed, want string }{
		{"user.name", ".user.name"},
		{".user | lenght", ".user"},
		{".user | .name.wrongkey", ".user | .name"},
		{".user | map(", ".user"},
		{"type", ".type"},
		{"length", "length"},
		{"[.user | length]", "[.user | length]"},
		{"nomatch", "."},
		{"type | length", ".type | length"},
		{"keys | length", "keys | length"},
		{"list[].id", ".list[].id"},
	}
	for _, tt := range tests {
		if got, _, _ := RobustQueryJsonData(context.Background(), tt.typed, data); got != tt.want {
			t.Errorf("evaluated %q for %q, want %q", got, tt.typed, tt.want)
		}
	}
}

func TestRobustQueryAddsDotForArrayFile(t *testing.T) {
	got, _, count := RobustQueryJsonData(context.Background(), "[].id", parseJson(t, `[{"id": 1}, {"id": 2}]`))
	if got != ".[].id" || count != 2 {
		t.Errorf("evaluated %q with %d results, want .[].id with 2", got, count)
	}
}

func TestNumbersOutsideJson(t *testing.T) {
	tests := []struct{ query, want string }{
		{"[nan]", "[\n  null\n]"},
		{"infinite", "1.7976931348623157e+308"},
		{".n | log", "-1.7976931348623157e+308"},
	}
	for _, tt := range tests {
		m := initializeModel()
		m.SetJsonData(parseJson(t, `{"n": 0}`))
		m = m.UpdateJsonOutputViewByQuery(tt.query)
		if got := jsonDataToStrings(m.jsonOutputView.GetJsonData()); got != tt.want {
			t.Errorf("output of %q = %s, want %s", tt.query, got, tt.want)
		}
	}
}

func TestPipeKeyDoesNotWaitForEndlessQuery(t *testing.T) {
	const endless = "until(false; .)"
	m := initializeModel()
	m.SetJsonData(parseJson(t, shop))
	m.jsonKeyView, _ = m.jsonKeyView.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(endless)})
	var background sync.WaitGroup
	for range 3 {
		background.Add(1)
		go func() {
			defer background.Done()
			rowsFor(m.engine, endless)
		}()
		time.Sleep(50 * time.Millisecond)
	}

	start := time.Now()
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("|")})
	if waited := time.Since(start); waited > time.Second {
		t.Errorf("the pipe key blocked for %v", waited)
	}
	if got := updated.(model).jsonKeyView.CurrentQuery(); got != endless+"|" {
		t.Errorf("query = %q", got)
	}
	background.Wait()
}

func TestRobustQueryStopsAtDeadline(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	evaluated, output, _ := RobustQueryJsonData(ctx, "until(false; .)", parseJson(t, shop))
	if evaluated != "" || output != "ERROR: The query takes too long" {
		t.Errorf("got %q, %v", evaluated, output)
	}
}

func TestPipeKeyDoesNotWaitForSlowStage(t *testing.T) {
	m := initializeModel()
	m.SetJsonData(parseJson(t, shop))
	m.jsonKeyView, _ = m.jsonKeyView.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("until(false; .) | le")})
	start := time.Now()
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("|")})
	if waited := time.Since(start); waited > time.Second {
		t.Errorf("the pipe key blocked for %v", waited)
	}
}

func TestFailedQueryKeepsLastOutput(t *testing.T) {
	m := initializeModel()
	m.SetJsonData(parseJson(t, shop))
	m = m.UpdateJsonOutputViewByQuery(".store").showOutput("", "ERROR: The query takes too long", 0)
	if m.queryEval != ".store" || m.jsonOutputView.GetJsonData() != "north" {
		t.Errorf("query = %q, output = %v, want .store and north", m.queryEval, m.jsonOutputView.GetJsonData())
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
