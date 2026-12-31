package main

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/exp/teatest"
	"github.com/matsuren/jqcompletion/queryview"
)

const longText = "The connection to the database failed because of a Timeout after 30 seconds"

func TestValueSearch(t *testing.T) {
	tests := []struct {
		name, json, typed string
		want              []string
	}{
		{"value outside arrays", shop, "/tokyo", []string{`.config.region`}},
		{"field of an array item", shop, "/ben", []string{`.users[] | select(.name == "Ben")`}},
		{"number", shop, "/31", []string{`.users[] | select(.age == 31)`}},
		{"list in an array item", shop, "/admin", []string{`.users[] | select(any(.tags[]; . == "admin"))`}},
		{"list outside arrays", `{"tags": ["red", "blue"]}`, "/red", []string{`.tags[] | select(. == "red")`}},
		{"array file", `["red", "blue"]`, "/red", []string{`.[] | select(. == "red")`}},
		{"nested arrays", `[{"orders": [{"item": "Pen"}]}]`, "/pen", []string{`.[].orders[] | select(.item == "Pen")`}},
		{"nested lists", `[{"grid": [[1, 2]]}]`, "/2", []string{`.[] | select(any(.grid[][]; . == 2))`}},
		{"boolean", `[{"on": true}]`, "/true", []string{`.[] | select(.on == true)`}},
		{"key that needs quotes", `[{"team-a": "x"}]`, "/x", []string{`.[] | select(."team-a" == "x")`}},
		{"text with quotes", `[{"a": "say \"hi\""}]`, `/"hi"`, []string{`.[] | select(.a == "say \"hi\"")`}},
		{"characters with a meaning in regular expressions", `[{"a": "1.5 (x)"}, {"a": "125"}]`, "/1.5 (", []string{`.[] | select(.a == "1.5 (x)")`}},
		{"repeated value", `[{"a": "x"}, {"a": "x"}]`, "/x", []string{`.[] | select(.a == "x")`}},
		{"same value in two fields", `[{"b": "x", "a": "x"}]`, "/x", []string{`.[] | select(.a == "x")`, `.[] | select(.b == "x")`}},
		{"best match first", `[{"a": "a bob"}, {"a": "bobby"}, {"a": "Bob"}]`, "/bob", []string{`.[] | select(.a == "Bob")`, `.[] | select(.a == "bobby")`, `.[] | select(.a == "a bob")`}},
		{"long text", `[{"log": "` + longText + `"}]`, "/timeout", []string{`.[] | select(.log | strings | contains("Timeout"))`}},
		{"long text in a list", `[{"logs": ["` + longText + `"]}]`, "/timeout", []string{`.[] | select(any(.logs[] | strings; contains("Timeout")))`}},
		{"characters that the input removes", `[{"a": "caf\ufffd"}, {"a": "x\u0085"}]`, "/", []string{`.[] | select(.a == "caf\ufffd")`, `.[] | select(.a == "x\u0085")`}},
		{"key with characters that the input removes", `[{"caf\ufffd": "x"}]`, "/x", []string{`.[] | select(."caf\ufffd" == "x")`}},
		{"key missing in some items", `[{"a": {"b": [1]}}, {}, {"a": null}]`, "/1", []string{`.[] | select(any(.a.b[]?; . == 1))`}},
		{"array and object at the same path", `[{"a": [{"c": 1}]}, {"a": {"x": 5}}]`, "/1", []string{`.[].a[] | select(.c? == 1)`}},
		{"null is not a value", `[{"a": null}]`, "/null", []string{}},
		{"no match", shop, "/osaka", []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := queriesOf(rowsFor(newCompletionEngine(parseJson(t, tt.json)), tt.typed))
			if !slices.Equal(got, tt.want) {
				t.Errorf("rows for %q:\ngot  %q\nwant %q", tt.typed, got, tt.want)
			}
		})
	}
}

func TestValueSearchLimitsRows(t *testing.T) {
	var items []interface{}
	for i := range 2 * maxValueRows {
		items = append(items, fmt.Sprintf("item %d", i))
	}
	items = append(items, "item")
	rows := queriesOf(rowsFor(newCompletionEngine(items), "/item"))
	if len(rows) != maxValueRows || rows[0] != `.[] | select(. == "item")` {
		t.Errorf("got %d rows, first %q, want %d rows and the whole match first", len(rows), rows[0], maxValueRows)
	}
}

func TestValueSearchRowsFindTheValueWithoutErrors(t *testing.T) {
	const mixed = `[
		{"id": 1, "a": {"b": {"c": "deep"}}, "tags": ["red", 7, ["inner"]], "log": "` + longText + `"},
		{"id": 2, "a": "text", "tags": null, "log": 5},
		{"id": 3, "a": {"b": "short"}, "tags": "red", "log": ["` + longText + `"]},
		{"id": 4, "a": {"b": [{"c": "in list"}]}, "日本": "東京", "x.y": {"it's": false}, "": 1.5},
		{"a": [{"c": 1}], "b": {"x": 5}}, {"a": {"x": 5}, "b": [[2], {"y": [3]}]}, "caf\ufffd",
		"plain", 12345678901, [["nested"]], null, {}
	]`
	for _, text := range []string{shop, mixed, `{"wrapped": ` + mixed + `}`, `"only"`, `{}`, `[]`} {
		data := parseJson(t, text)
		for _, value := range listValues(data) {
			for _, matched := range []string{"", value.text[:min(3, len(value.text))]} {
				query := value.query(matched)
				if hasIterationError(query, data) {
					t.Errorf("%s stops with an error in jq", query)
				}
				result, err := QueryJsonData(query, data)
				if err != nil {
					t.Errorf("%s: %v", query, err)
				}
				if !containsValue(result, value.value) {
					t.Errorf("%s does not find %v", query, value.value)
				}
			}
		}
	}
}

func containsValue(data, value interface{}) bool {
	switch data := data.(type) {
	case []interface{}:
		return slices.ContainsFunc(data, func(item interface{}) bool { return containsValue(item, value) })
	case map[string]interface{}:
		for _, item := range data {
			if containsValue(item, value) {
				return true
			}
		}
		return false
	default:
		return reflect.DeepEqual(data, value)
	}
}

func TestValueSearchKeys(t *testing.T) {
	const ben = `.users[] | select(.name == "Ben")`
	wait := 300 * time.Millisecond
	tests := []struct {
		name      string
		keys      []interface{}
		wantInput string
		wantEval  string
	}{
		{"typing shows the record", []interface{}{"/ben", wait}, "/ben", ben},
		{"Enter accepts the row", []interface{}{"/ben", wait, tea.KeyEnter, wait}, ben, ben},
		{"Enter before the list is ready", []interface{}{"/ben", tea.KeyEnter, wait}, ben, ben},
		{"Tab accepts the row", []interface{}{"/ben", wait, tea.KeyTab, wait}, ben, ben},
		{"pipe continues from the record", []interface{}{"/ben", wait, "|", "ag", wait}, ben + " | ag", ben + " | .age"},
		{"pipe with an open bracket in the text", []interface{}{"/x (", wait, "|"}, `.note | `, ".note"},
		{"Enter without a match keeps the input and the output", []interface{}{".store", wait, tea.KeyEnter, tea.KeyCtrlU, "/osaka", wait, tea.KeyEnter, wait}, "/osaka", ".store"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			m := initializeModel()
			data := parseJson(t, shop).(map[string]interface{})
			data["note"] = "x (y"
			m.SetJsonData(data)
			tm := teatest.NewTestModel(t, m, teatest.WithInitialTermSize(100, 40))
			time.Sleep(100 * time.Millisecond)
			for _, key := range tt.keys {
				switch key := key.(type) {
				case string:
					tm.Type(key)
				case time.Duration:
					time.Sleep(key)
				case tea.KeyType:
					tm.Send(tea.KeyMsg{Type: key})
				}
			}
			if err := tm.Quit(); err != nil {
				t.Fatal(err)
			}
			final := finalModel(t, tm)
			if got := final.jsonKeyView.CurrentQuery(); got != tt.wantInput {
				t.Errorf("input = %q, want %q", got, tt.wantInput)
			}
			if got := final.queryEval; got != tt.wantEval {
				t.Errorf("evaluated = %q, want %q", got, tt.wantEval)
			}
			if strings.HasPrefix(final.queryEval, valueSearchPrefix) {
				t.Errorf("the printed query %q is not jq", final.queryEval)
			}
		})
	}
}

type slowEngine struct{ delay time.Duration }

func (e slowEngine) Query(ctx context.Context, _ string) ([]queryview.Suggestion, error) {
	select {
	case <-time.After(e.delay):
		return []queryview.Suggestion{{Query: ".found"}}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func TestKeyDuringSlowSearchKeepsSearching(t *testing.T) {
	for _, key := range []tea.KeyMsg{{Type: tea.KeyEnter}, {Type: tea.KeyTab}} {
		t.Run(key.String(), func(t *testing.T) { testKeyDuringSlowSearch(t, key) })
	}
}

func testKeyDuringSlowSearch(t *testing.T, key tea.KeyMsg) {
	t.Helper()
	m := initializeModel()
	m.SetJsonData(parseJson(t, `{"found": 1}`))
	m.jsonKeyView.SetEngine(slowEngine{400 * time.Millisecond})
	m.jsonKeyView.SetQuery("/x")
	started := time.Now()
	updated, cmd := m.Update(key)
	if waited := time.Since(started); waited > 350*time.Millisecond {
		t.Errorf("the key blocked for %v", waited)
	}
	if cmd == nil {
		t.Fatal("the search stops after the key")
	}
	updated, _ = updated.Update(cmd())
	final := updated.(model)
	if got := final.jsonKeyView.GetItems(); !slices.Equal(got, []string{".found"}) {
		t.Errorf("rows = %q, want the row of the slow search", got)
	}
	if got := final.jsonKeyView.CurrentQuery(); got != "/x" {
		t.Errorf("input = %q, want /x", got)
	}
}

// newSlowValueEngine needs delay for the first value search.
func newSlowValueEngine(data interface{}, delay time.Duration) *completionEngine {
	e := newCompletionEngine(data)
	e.listOnce.Do(func() {
		time.AfterFunc(delay, func() {
			e.values = listValues(e.data)
			close(e.valuesReady)
		})
	})
	return e
}

func TestValueSearchWaitsForTheFirstList(t *testing.T) {
	t.Parallel()
	engine := newSlowValueEngine([]interface{}{"x"}, suggestionLimit+200*time.Millisecond)
	if rows := rowsFor(engine, "/x"); len(rows) != 1 {
		t.Errorf("got %v, want the value after a slow start", rows)
	}
}

func TestTypingDuringTheFirstValueSearch(t *testing.T) {
	t.Parallel()
	const x = `.[] | select(. == "x")`
	for typed, want := range map[string]string{"/x|len": x + " | len", "/x\r": x, "/x\t": x} {
		m := initializeModel()
		m.SetJsonData([]interface{}{"x"})
		m.engine = newSlowValueEngine([]interface{}{"x"}, 600*time.Millisecond)
		m.jsonKeyView.SetEngine(m.engine)
		var updated tea.Model = m
		for _, r := range typed {
			key := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}
			switch r {
			case '\r':
				key = tea.KeyMsg{Type: tea.KeyEnter}
			case '\t':
				key = tea.KeyMsg{Type: tea.KeyTab}
			}
			updated, _ = updated.Update(key)
		}
		if got := updated.(model).jsonKeyView.CurrentQuery(); got != want {
			t.Errorf("input after %q = %q, want %q", typed, got, want)
		}
	}
}

func TestEnterEvaluatesTheValueImmediately(t *testing.T) {
	m := initializeModel()
	m.SetJsonData(parseJson(t, shop))
	m.jsonKeyView.SetQuery("/ben")
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if got, want := updated.(model).queryEval, `.users[] | select(.name == "Ben")`; got != want {
		t.Errorf("evaluated = %q, want %q", got, want)
	}
}

func TestCtrlSEndsTheValueSearch(t *testing.T) {
	t.Setenv("EDITOR", "true")
	m := initializeModel()
	m.SetJsonData(parseJson(t, shop))
	tm := teatest.NewTestModel(t, m, teatest.WithInitialTermSize(100, 40))
	time.Sleep(100 * time.Millisecond)
	tm.Type("/ben")
	time.Sleep(300 * time.Millisecond)
	tm.Send(tea.KeyMsg{Type: tea.KeyCtrlS})
	time.Sleep(300 * time.Millisecond)
	tm.Type(".age")
	tm.Send(tea.KeyMsg{Type: tea.KeyEnter})
	if err := tm.Quit(); err != nil {
		t.Fatal(err)
	}
	final := finalModel(t, tm)
	if got, want := final.queryHist+final.queryEval, `.users[] | select(.name == "Ben")|.age`; got != want {
		t.Errorf("printed query = %q, want %q", got, want)
	}
}

func TestCancelledSearchDoesNotEmptyTheList(t *testing.T) {
	m := initializeModel()
	m.jsonKeyView.SetEngine(newSlowValueEngine([]interface{}{"x"}, 200*time.Millisecond))
	m.jsonKeyView.SetQuery("/x")
	first := make(chan tea.Msg, 1)
	cancelled, latest := m.jsonKeyView.RefreshSuggestions(), m.jsonKeyView.RefreshSuggestions()
	go func() { first <- cancelled() }()
	time.Sleep(50 * time.Millisecond)
	for _, msg := range []tea.Msg{latest(), <-first} {
		m.jsonKeyView, _ = m.jsonKeyView.Update(msg)
	}
	if got, want := m.jsonKeyView.GetItems(), []string{`.[] | select(. == "x")`}; !slices.Equal(got, want) {
		t.Errorf("rows = %q, want %q", got, want)
	}
}

func TestCtrlSKeepsASearchWithoutResult(t *testing.T) {
	t.Setenv("EDITOR", "true")
	m := initializeModel()
	m.SetJsonData(parseJson(t, shop))
	tm := teatest.NewTestModel(t, m, teatest.WithInitialTermSize(100, 40))
	time.Sleep(100 * time.Millisecond)
	tm.Type(".config")
	tm.Send(tea.KeyMsg{Type: tea.KeyEnter})
	tm.Send(tea.KeyMsg{Type: tea.KeyCtrlU})
	tm.Type("/osaka")
	time.Sleep(300 * time.Millisecond)
	tm.Send(tea.KeyMsg{Type: tea.KeyCtrlS})
	time.Sleep(300 * time.Millisecond)
	tm.Send(tea.KeyMsg{Type: tea.KeyEnter})
	if err := tm.Quit(); err != nil {
		t.Fatal(err)
	}
	final := finalModel(t, tm)
	if got := final.jsonKeyView.CurrentQuery(); got != "/osaka" {
		t.Errorf("input = %q, want /osaka", got)
	}
	if got := final.queryHist + final.queryEval; got != ".config|." {
		t.Errorf("printed query = %q, want .config|.", got)
	}
}

type lateEngine struct{}

func (lateEngine) Query(ctx context.Context, _ string) ([]queryview.Suggestion, error) {
	<-ctx.Done()
	return []queryview.Suggestion{{Query: ".store"}}, nil
}

func TestTabAcceptsCompleteRowsThatAreLate(t *testing.T) {
	m := initializeModel()
	m.jsonKeyView.SetEngine(lateEngine{})
	m.jsonKeyView.SetQuery("sto")
	m.jsonKeyView, _ = m.jsonKeyView.Update(tea.KeyMsg{Type: tea.KeyTab})
	if got := m.jsonKeyView.CurrentQuery(); got != ".store" {
		t.Errorf("query = %q, want .store", got)
	}
}

func TestSearchThatStartsLateDoesNotReplaceTheLatest(t *testing.T) {
	m := initializeModel()
	m.jsonKeyView.SetEngine(newCompletionEngine([]interface{}{"b", "be"}))
	m.jsonKeyView.SetQuery("/b")
	older := m.jsonKeyView.RefreshSuggestions()
	m.jsonKeyView.SetQuery("/be")
	latest := m.jsonKeyView.RefreshSuggestions()
	for _, msg := range []tea.Msg{latest(), older()} {
		m.jsonKeyView, _ = m.jsonKeyView.Update(msg)
	}
	if got, want := m.jsonKeyView.GetItems(), []string{`.[] | select(. == "be")`}; !slices.Equal(got, want) {
		t.Errorf("rows = %q, want %q", got, want)
	}
}

func TestNewDataReplacesARunningSearch(t *testing.T) {
	m := initializeModel()
	m.jsonKeyView.SetEngine(newCompletionEngine([]interface{}{"old x"}))
	m.jsonKeyView.SetQuery("/x")
	old := m.jsonKeyView.RefreshSuggestions()
	m.jsonKeyView.SetEngine(newCompletionEngine([]interface{}{"new x"}))
	latest := m.jsonKeyView.RefreshSuggestions()
	for _, msg := range []tea.Msg{latest(), old()} {
		m.jsonKeyView, _ = m.jsonKeyView.Update(msg)
	}
	if got, want := m.jsonKeyView.GetItems(), []string{`.[] | select(. == "new x")`}; !slices.Equal(got, want) {
		t.Errorf("rows = %q, want %q", got, want)
	}
}

func TestCtrlSSavesTheHighlightedValue(t *testing.T) {
	m := initializeModel()
	m.SetJsonData(parseJson(t, shop))
	m = m.UpdateJsonOutputViewByQuery(".config")
	m.jsonKeyView.SetQuery("/ben")
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	if got, want := updated.(model).queryHist, `.users[] | select(.name == "Ben")|`; got != want {
		t.Errorf("history = %q, want %q", got, want)
	}
}

func TestCtrlSRefusesAValueWithoutResult(t *testing.T) {
	m := initializeModel()
	m.SetJsonData(parseJson(t, shop))
	m = m.UpdateJsonOutputViewByQuery(".config")
	m.jsonKeyView.SetEngine(slowEngine{0}) // its row .found has no result
	m.jsonKeyView.SetQuery("/ben")
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	if got := updated.(model).queryHist; got != "" || cmd != nil {
		t.Errorf("history = %q, want nothing saved", got)
	}
}
