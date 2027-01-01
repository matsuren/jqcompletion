package app

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/matsuren/jqcompletion/queryview"
)

type pathNode struct {
	fields            map[string]*pathNode
	element           *pathNode
	kinds             kind
	count, objects    int
	shortest, longest int
}

func (n *pathNode) add(v interface{}) {
	isFirstArray := n.kinds&kindArray == 0
	n.kinds |= kindOf(v)
	n.count++
	switch v := v.(type) {
	case []interface{}:
		if isFirstArray {
			n.shortest, n.longest = len(v), len(v)
		}
		n.shortest, n.longest = min(n.shortest, len(v)), max(n.longest, len(v))
		if n.element == nil && len(v) > 0 {
			n.element = &pathNode{}
		}
		for _, item := range v {
			n.element.add(item)
		}
	case map[string]interface{}:
		n.objects++
		if n.fields == nil {
			n.fields = map[string]*pathNode{}
		}
		for key, value := range v {
			if n.fields[key] == nil {
				n.fields[key] = &pathNode{}
			}
			n.fields[key].add(value)
		}
	}
}

func (n *pathNode) lengthHint() string {
	switch {
	case n.kinds&kindArray == 0:
		return ""
	case n.shortest == n.longest:
		return fmt.Sprintf("[%d]", n.longest)
	default:
		return fmt.Sprintf("[%d..%d]", n.shortest, n.longest)
	}
}

func (n *pathNode) appendRows(rows []queryview.Suggestion, path string, values []interface{}) []queryview.Suggestion {
	if path != "" {
		rows = append(rows, queryview.Suggestion{Query: path, Hint: n.lengthHint()})
	}
	if n.element != nil {
		rows = n.element.appendRows(rows, path+iterationStep(path, values), values)
	}
	for key, field := range n.fields {
		rows = field.appendRows(rows, path+fieldAccess(key), values)
	}
	return rows
}

func iterationStep(path string, values []interface{}) string {
	if hasIterationError(".[]"+path+"[]", values) {
		return "[]?"
	}
	return "[]"
}

// bareKey matches the keys that jq accepts after a dot without quotes.
var bareKey = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func fieldAccess(key string) string {
	if bareKey.MatchString(key) {
		return "." + key
	}
	return "." + literal(key)
}

func listPaths(values []interface{}) []queryview.Suggestion {
	root := &pathNode{}
	for _, v := range values {
		root.add(v)
	}
	rows := root.appendRows(nil, "", values)
	for i, row := range rows {
		if strings.HasPrefix(row.Query, "[") {
			rows[i].Query = "." + row.Query
		}
	}
	slices.SortFunc(rows, func(a, b queryview.Suggestion) int { return strings.Compare(a.Query, b.Query) })
	return rows
}
