package main

import (
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/itchyny/gojq"
	"github.com/matsuren/jqcompletion/queryview"
)

// valueSearchPrefix starts a value search. No jq query can start with it.
const valueSearchPrefix = "/"

const (
	maxValueRows = 500
	// A query that contains a longer text is hard to read, so it contains only the part that matches.
	maxWholeText = 60
)

// valueNode is a path in the data, such as .users[].name. All array items share one node.
type valueNode struct {
	steps  []string // such as ".users", "[]", ".name", with ? after a step that fails on some values
	fields map[string]*valueNode
	item   *valueNode
	seen   map[interface{}]bool
}

type foundValue struct {
	node  *valueNode
	value interface{}
	text  string
}

// listValues returns each different value of each path in jsonData, without null.
func listValues(jsonData interface{}) []foundValue {
	var values []foundValue
	child := func(parent *valueNode, step string) *valueNode {
		steps := append(slices.Clip(parent.steps), step)
		if hasIterationError(joinSteps(steps), jsonData) {
			steps[len(steps)-1] += "?"
		}
		return &valueNode{steps: steps, fields: map[string]*valueNode{}, seen: map[interface{}]bool{}}
	}
	var visit func(node *valueNode, v interface{})
	visit = func(node *valueNode, v interface{}) {
		switch v := v.(type) {
		case nil:
		case map[string]interface{}:
			for _, key := range slices.Sorted(maps.Keys(v)) {
				if node.fields[key] == nil {
					node.fields[key] = child(node, fieldAccess(key))
				}
				visit(node.fields[key], v[key])
			}
		case []interface{}:
			if node.item == nil && len(v) > 0 {
				node.item = child(node, "[]")
			}
			for _, item := range v {
				visit(node.item, item)
			}
		default:
			if node.seen[v] {
				return
			}
			node.seen[v] = true
			text, isString := v.(string)
			if !isString {
				text = literal(v)
			}
			values = append(values, foundValue{node, v, text})
		}
	}
	visit(&valueNode{fields: map[string]*valueNode{}, seen: map[interface{}]bool{}}, jsonData)
	return values
}

func literal(v interface{}) string {
	text, _ := gojq.Marshal(v) // never fails for a JSON value
	return string(text)
}

func joinSteps(steps []string) string {
	path := strings.Join(steps, "")
	if !strings.HasPrefix(path, ".") {
		path = "." + path
	}
	return path
}

func isIteration(step string) bool { return strings.HasPrefix(step, "[]") }

// query returns a jq query that selects the array items with this value.
// matched is the part of the text that the user searched for.
func (f foundValue) query(matched string) string {
	steps := f.node.steps
	lastField := len(steps) - 1
	for lastField >= 0 && isIteration(steps[lastField]) {
		lastField--
	}
	// The record is the innermost array item that has the value in one of its fields
	record := lastField
	for record >= 0 && !isIteration(steps[record]) {
		record--
	}
	isList := lastField < len(steps)-1
	if record < 0 {
		if !isList {
			return joinSteps(steps)
		}
		record, isList = len(steps)-1, false
	}

	records, field, value := joinSteps(steps[:record+1]), joinSteps(steps[record+1:]), literal(f.value)
	isPart := matched != "" && len([]rune(f.text)) > maxWholeText
	var condition string
	switch {
	case isPart && isList:
		condition = fmt.Sprintf("any(%s | strings; contains(%s))", field, literal(matched))
	case isPart:
		condition = fmt.Sprintf("%s | contains(%s)", pipe(field, "strings"), literal(matched))
	case isList:
		condition = fmt.Sprintf("any(%s; . == %s)", field, value)
	default:
		condition = fmt.Sprintf("%s == %s", field, value)
	}
	return fmt.Sprintf("%s | select(%s)", records, condition)
}

// searchValues lists whole matches first, then values that start with needle, then the others.
func searchValues(ctx context.Context, needle string, values []foundValue) []queryview.Suggestion {
	pattern, err := regexp.Compile("(?i)" + regexp.QuoteMeta(needle))
	if err != nil {
		return nil
	}
	var whole, start, inside []string
	seen := map[string]bool{}
	for _, value := range values {
		if ctx.Err() != nil {
			return nil
		}
		at := pattern.FindStringIndex(value.text)
		if at == nil {
			continue
		}
		group := &inside
		switch {
		case at[0] == 0 && at[1] == len(value.text):
			group = &whole
		case at[0] == 0:
			group = &start
		}
		if len(*group) == maxValueRows {
			continue
		}
		if query := value.query(value.text[at[0]:at[1]]); !seen[query] {
			seen[query] = true
			*group = append(*group, query)
		}
	}
	queries := slices.Concat(whole, start, inside)
	rows := make([]queryview.Suggestion, 0, maxValueRows)
	for _, query := range queries[:min(len(queries), maxValueRows)] {
		rows = append(rows, queryview.Suggestion{Query: query})
	}
	return rows
}
