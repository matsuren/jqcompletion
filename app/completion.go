package main

import (
	"fmt"
	"slices"
	"time"

	"github.com/matsuren/jqcompletion/queryview"
	"github.com/sahilm/fuzzy"
)

// Some queries, such as "repeat(1)", never end. This limit stops them.
const outputLimit = 10 * time.Second

type completionEngine struct {
	paths []queryview.Suggestion
}

func newCompletionEngine(jsonData interface{}) *completionEngine {
	whole := queryview.Suggestion{Query: "."}
	if items, ok := jsonData.([]interface{}); ok {
		whole.Hint = fmt.Sprintf("[%d]", len(items))
	}
	paths := listPaths([]interface{}{jsonData})
	return &completionEngine{paths: append([]queryview.Suggestion{whole}, paths...)}
}

func (e *completionEngine) Query(query string) []queryview.Suggestion {
	return match(query, e.paths)
}

type suggestionSource []queryview.Suggestion

func (s suggestionSource) String(i int) string { return s[i].Query }
func (s suggestionSource) Len() int            { return len(s) }

func match(word string, rows []queryview.Suggestion) []queryview.Suggestion {
	if word == "" {
		return slices.Clone(rows)
	}
	matches := fuzzy.FindFrom(word, suggestionSource(rows))
	matched := make([]queryview.Suggestion, 0, len(matches))
	for _, m := range matches {
		matched = append(matched, rows[m.Index])
	}
	return matched
}
