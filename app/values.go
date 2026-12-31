package main

import (
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode"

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
	parent *valueNode
	step   string // such as ".users" or "[]"
	fields map[string]*valueNode
	item   *valueNode
	seen   map[interface{}]bool

	objects, arrays, nulls, scalars int // number of values of each type at this path
}

func newValueNode(parent *valueNode, step string) *valueNode {
	return &valueNode{parent: parent, step: step, fields: map[string]*valueNode{}, seen: map[interface{}]bool{}}
}

func (n *valueNode) total() int { return n.objects + n.arrays + n.nulls + n.scalars }

func (n *valueNode) isField() bool { return n.parent != nil && !isIteration(n.step) }

// canBeNull tells whether the path gives null for some values, for example because a key is missing.
func (n *valueNode) canBeNull() bool {
	return n.nulls > 0 || n.isField() && (n.parent.canBeNull() || n.total() < n.parent.objects)
}

// isMixed tells whether a step before this node also iterates over the fields of objects.
// The values of those fields are not counted in the nodes.
func (n *valueNode) isMixed() bool {
	return n.parent != nil && (n.parent.isMixed() || !n.isField() && n.parent.objects > 0)
}

// steps returns the steps from the root, with ? after each step that fails on some values.
func (n *valueNode) steps() []string {
	if n.parent == nil {
		return nil
	}
	fails := n.parent.isMixed() || n.parent.scalars > 0
	if n.isField() {
		fails = fails || n.parent.arrays > 0
	} else {
		fails = fails || n.parent.canBeNull()
	}
	step := n.step
	if fails {
		step += "?"
	}
	return append(n.parent.steps(), step)
}

type foundValue struct {
	node  *valueNode
	value interface{}
	text  string
}

// listValues returns each different value of each path in jsonData, without null.
func listValues(jsonData interface{}) []foundValue {
	var values []foundValue
	var visit func(node *valueNode, v interface{})
	visit = func(node *valueNode, v interface{}) {
		switch v := v.(type) {
		case nil:
			node.nulls++
		case map[string]interface{}:
			node.objects++
			for _, key := range slices.Sorted(maps.Keys(v)) {
				if node.fields[key] == nil {
					node.fields[key] = newValueNode(node, fieldAccess(key))
				}
				visit(node.fields[key], v[key])
			}
		case []interface{}:
			node.arrays++
			if node.item == nil && len(v) > 0 {
				node.item = newValueNode(node, "[]")
			}
			for _, item := range v {
				visit(node.item, item)
			}
		default:
			node.scalars++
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
	visit(newValueNode(nil, ""), jsonData)
	return values
}

// literal returns v as jq text. It escapes the characters that the query input removes.
func literal(v interface{}) string {
	marshaled, _ := gojq.Marshal(v) // never fails for a JSON value
	var text strings.Builder
	for _, r := range string(marshaled) {
		if r == unicode.ReplacementChar || unicode.IsControl(r) {
			fmt.Fprintf(&text, `\u%04x`, r)
		} else {
			text.WriteRune(r)
		}
	}
	return text.String()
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
	steps := f.node.steps()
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
	_, isString := f.value.(string)
	isPart := isString && matched != "" && len([]rune(f.text)) > maxWholeText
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
