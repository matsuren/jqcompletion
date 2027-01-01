package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/itchyny/gojq"
	"github.com/matsuren/jqcompletion/queryview"
	"github.com/sahilm/fuzzy"
)

// Some queries, such as "repeat(1)", never end. These limits stop them.
const (
	suggestionLimit = 2 * time.Second
	outputLimit     = 10 * time.Second
)

type completionEngine struct {
	data        interface{}
	stages      sync.Map
	values      []foundValue // written once, before valuesReady is closed
	valuesReady chan struct{}
	listOnce    sync.Once
}

type stage struct {
	builtins []queryview.Suggestion
	paths    []queryview.Suggestion
}

func newCompletionEngine(jsonData interface{}) *completionEngine {
	e := &completionEngine{data: jsonData, valuesReady: make(chan struct{})}
	e.stages.Store(".", newStage([]interface{}{e.data}))
	return e
}

func newStage(inputs []interface{}) stage {
	var found kind
	for _, input := range inputs {
		found |= kindOf(input)
	}
	nonNull := found &^ kindNull
	s := stage{paths: listPaths(inputs)}
	for _, b := range builtinsInDisplayOrder {
		acceptsAll := nonNull&^b.accepts == 0
		if nonNull == 0 || !acceptsAll {
			continue
		}
		row := queryview.Suggestion{Query: b.text()}
		if len(inputs) == 1 {
			row.Hint = b.hint(inputs[0])
		}
		s.builtins = append(s.builtins, row)
	}
	return s
}

func (e *completionEngine) stageAfter(ctx context.Context, query string) stage {
	if known, ok := e.stages.Load(query); ok {
		return known.(stage)
	}
	var s stage
	if outputs, err := runQuery(ctx, query, e.data); err == nil {
		s = newStage(outputs)
	}
	if ctx.Err() == nil {
		e.stages.Store(query, s)
	}
	return s
}

// Query returns an error if ctx ended the search before it was complete.
func (e *completionEngine) Query(ctx context.Context, query string) ([]queryview.Suggestion, error) {
	needle, isValueSearch := strings.CutPrefix(query, valueSearchPrefix)
	if _, hasLimit := ctx.Deadline(); isValueSearch && hasLimit {
		// A key press has a limit. In a value search the input is not a jq query, so the key needs a row.
		ctx = context.WithoutCancel(ctx)
	}

	var rows []queryview.Suggestion
	if isValueSearch {
		rows = e.findValues(ctx, needle)
	} else {
		var stop context.CancelFunc
		ctx, stop = context.WithTimeout(ctx, suggestionLimit)
		defer stop()
		rows = e.complete(ctx, query)
	}
	if len(rows) == 0 && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return rows, nil
}

func (e *completionEngine) complete(ctx context.Context, query string) []queryview.Suggestion {
	if query == "" {
		query = "."
	}
	pos := locateCursor(query)
	if pos.before != "" {
		query = withKeyDot(query, e.data)
		pos = locateCursor(query)
	}
	s := e.stageAfter(ctx, pos.input)
	names, paths := s.builtins, s.paths
	atStart := pos.before == ""
	if atStart {
		names = slices.DeleteFunc(slices.Clone(names), func(name queryview.Suggestion) bool {
			return isKey(name.Query, paths)
		})
		whole := queryview.Suggestion{Query: "."}
		if items, ok := e.data.([]interface{}); ok {
			whole.Hint = fmt.Sprintf("[%d]", len(items))
		}
		paths = append([]queryview.Suggestion{whole}, paths...)
	}
	if strings.HasPrefix(pos.word, ".") {
		names = nil
	}

	var rows []queryview.Suggestion
	if atStart || pos.queryClosers != "" {
		rows = slices.Concat(match(pos.word, paths), match(pos.word, names))
	} else {
		rows = match(pos.word, slices.Concat(names, paths))
	}
	for _, exact := range []string{fieldAccess(pos.word), pos.word} {
		if i := slices.IndexFunc(rows, func(row queryview.Suggestion) bool { return row.Query == exact }); i > 0 {
			row := rows[i]
			rows = slices.Insert(slices.Delete(rows, i, i+1), 0, row)
		}
	}
	if len(rows) == 0 {
		closed := query + pos.queryClosers
		if _, err := runQuery(ctx, closed, e.data); err != nil {
			return nil
		}
		return []queryview.Suggestion{{Query: closed}}
	}
	for i := range rows {
		rows[i].Query = pos.before + rows[i].Query
		if !strings.HasSuffix(rows[i].Query, "(") {
			rows[i].Query += pos.rowClosers
		}
	}
	return rows
}

// findValues lists the values of the data first, if no search did this before.
// That can take seconds for a large file, so it continues when ctx ends.
func (e *completionEngine) findValues(ctx context.Context, needle string) []queryview.Suggestion {
	e.listOnce.Do(func() {
		go func() {
			e.values = listValues(e.data)
			close(e.valuesReady)
		}()
	})
	select {
	case <-e.valuesReady:
		return searchValues(ctx, needle, e.values)
	case <-ctx.Done():
		return nil
	}
}

func isKey(name string, paths []queryview.Suggestion) bool {
	return slices.ContainsFunc(paths, func(path queryview.Suggestion) bool { return path.Query == "."+name })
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

func (e *completionEngine) PipeKeepsTyped(ctx context.Context, typed string, moved bool) bool {
	if strings.HasPrefix(typed, valueSearchPrefix) {
		return false
	}
	if locateCursor(typed).queryClosers != "" {
		return true
	}
	if moved {
		return false
	}
	if withKeyDot(typed, e.data) != typed {
		return false
	}
	_, err := runQuery(ctx, typed, e.data)
	return err == nil || errors.Is(err, context.DeadlineExceeded)
}

type cursor struct {
	input                    string
	before                   string
	word                     string
	queryClosers, rowClosers string
}

func locateCursor(query string) cursor {
	type stageStart struct {
		input   string
		start   int
		updated string
	}
	type bracket struct {
		opened int
		closer string
		outer  stageStart
	}
	current := stageStart{input: "."}
	var open []bracket
	inString := false
	for i := 0; i < len(query); i++ {
		if inString {
			switch query[i] {
			case '\\':
				i++
			case '"':
				inString = false
			}
			continue
		}
		switch query[i] {
		case '"':
			inString = true
		case '|':
			output := pipe(current.input, strings.TrimSpace(query[current.start:i]))
			if strings.HasPrefix(query[i:], "|=") {
				current.updated = output
			} else {
				current = stageStart{input: output, start: i + 1}
			}
		case '(':
			open = append(open, bracket{i, ")", current})
			input := current.input
			if current.updated != "" {
				input = current.updated
			}
			current = stageStart{input: pipe(input, argumentInput(query[:i])), start: i + 1}
		case '[':
			open = append(open, bracket{i, "]", current})
			if opensArray(query[:i]) {
				current.start = i + 1
			}
		case '{':
			open = append(open, bracket{i, "}", current})
		case ')', ']', '}':
			if last := len(open) - 1; last >= 0 {
				current, open = open[last].outer, open[:last]
			}
		}
	}
	at := cursor{
		input:  current.input,
		before: query[:current.start],
		word:   strings.TrimSpace(query[current.start:]),
	}
	if strings.HasSuffix(at.before, "|") {
		at.before += " "
	}
	for i := len(open) - 1; i >= 0; i-- {
		at.queryClosers += open[i].closer
		if open[i].opened < current.start {
			at.rowClosers += open[i].closer
		}
	}
	return at
}

func opensArray(beforeBracket string) bool {
	return beforeBracket == "" || strings.ContainsAny(beforeBracket[len(beforeBracket)-1:], " |,:([{")
}

func (e *completionEngine) queryBelow(base string, steps []string, baseOutput []interface{}) (string, error) {
	parsed, err := gojq.Parse(base)
	if err != nil {
		return "", fmt.Errorf("failed to parse query: %w", err)
	}
	steps = slices.Clone(steps)
	for i, step := range steps {
		if isIteration(step) {
			steps[i] = iterationStep(strings.Join(steps[:i], ""), baseOutput)
		}
	}
	query := strings.TrimSpace(base)
	canHaveComment := strings.Contains(query, "#")
	if canHaveComment {
		// String leaves out comments, which would hide the steps
		query = parsed.String()
	}
	isPath := parsed.FuncDefs == nil && parsed.Term != nil &&
		(parsed.Term.Type == gojq.TermTypeIdentity || parsed.Term.Type == gojq.TermTypeIndex)
	if isPath && query != "." {
		longer := query + strings.Join(steps, "")
		rows, _ := e.Query(context.Background(), longer)
		refreshSelectsIt := len(rows) == 0 || rows[0].Query == longer
		if refreshSelectsIt {
			return longer, nil
		}
	}
	return pipe(query, joinSteps(steps)), nil
}

func pipe(first, second string) string {
	switch {
	case first == ".":
		return second
	case second == ".":
		return first
	default:
		return first + " | " + second
	}
}
