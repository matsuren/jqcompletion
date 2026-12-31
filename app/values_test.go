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
		{"null is not a value", `[{"a": null}]`, "/null", []string{}},
		{"no match", shop, "/osaka", []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := queriesOf(newCompletionEngine(parseJson(t, tt.json)).Query(context.Background(), tt.typed))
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
	rows := queriesOf(newCompletionEngine(items).Query(context.Background(), "/item"))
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
