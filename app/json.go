package main

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"math"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/itchyny/gojq"
)

var (
	logLevel = new(slog.LevelVar)
	logger   = slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: logLevel,
	}))
)

func SetLogLevel(level slog.Level) {
	logLevel.Set(level)
}

func GetKeys(jsonData interface{}) ([]string, error) {
	query, err := gojq.Parse("keys")
	if err != nil {
		return nil, fmt.Errorf("failed to parse query: %w", err)
	}

	code, err := gojq.Compile(query)
	if err != nil {
		return nil, fmt.Errorf("failed to compile query: %w", err)
	}

	iter := code.Run(jsonData)
	result, ok := iter.Next()
	if !ok {
		return []string{}, nil
	}

	if err, ok := result.(error); ok {
		return nil, fmt.Errorf("failed to execute query: %w", err)
	}

	keys, ok := result.([]interface{})
	if !ok {
		return nil, fmt.Errorf("unexpected result type: %T", result)
	}

	// Convert []interface{} to []string
	strKeys := make([]string, len(keys))
	for i, key := range keys {
		strKey, ok := key.(string)
		if !ok {
			return nil, fmt.Errorf("key at index %d is not a string: %v", i, key)
		}
		strKeys[i] = strKey
	}

	return strKeys, nil
}

// hasIterationError checks if running queryStr on jsonData produces any iteration error
// (e.g., "null has no elements" when a key is missing in some array elements).
func hasIterationError(queryStr string, jsonData interface{}) bool {
	query, err := gojq.Parse(queryStr)
	if err != nil {
		return false
	}
	code, err := gojq.Compile(query)
	if err != nil {
		return false
	}
	iter := code.Run(jsonData)
	for {
		v, ok := iter.Next()
		if !ok {
			break
		}
		if _, ok := v.(error); ok {
			return true
		}
	}
	return false
}

// replaceNonFinite replaces the numbers that JSON cannot hold, as jq does when it prints them.
func replaceNonFinite(v interface{}) (replacement interface{}, replaced bool) {
	switch v := v.(type) {
	case float64:
		if math.IsNaN(v) {
			return nil, true
		}
		if math.IsInf(v, 0) {
			return math.Copysign(math.MaxFloat64, v), true
		}
	case []interface{}:
		var changed []interface{}
		for i, item := range v {
			if replacement, replaced := replaceNonFinite(item); replaced {
				if changed == nil {
					changed = slices.Clone(v)
				}
				changed[i] = replacement
			}
		}
		if changed != nil {
			return changed, true
		}
	case map[string]interface{}:
		var changed map[string]interface{}
		for key, value := range v {
			if replacement, replaced := replaceNonFinite(value); replaced {
				if changed == nil {
					changed = maps.Clone(v)
				}
				changed[key] = replacement
			}
		}
		if changed != nil {
			return changed, true
		}
	}
	return v, false
}

// runQuery returns each result of queryStr as one element.
func runQuery(ctx context.Context, queryStr string, jsonData interface{}) ([]interface{}, error) {
	query, err := gojq.Parse(queryStr)
	if err != nil {
		return nil, fmt.Errorf("failed to parse query: %w", err)
	}
	code, err := gojq.Compile(query)
	if err != nil {
		return nil, fmt.Errorf("failed to compile query: %w", err)
	}
	iter := code.RunWithContext(ctx, jsonData)
	var results []interface{}
	nonNilCount := 0
	hasError := false
	for {
		v, ok := iter.Next()
		if !ok {
			break
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if _, ok := v.(error); ok {
			// Replace iteration errors with null (e.g., when a JSONL line lacks a key)
			hasError = true
			results = append(results, nil)
			continue
		}
		v, _ = replaceNonFinite(v)
		if v != nil {
			nonNilCount++
		}
		results = append(results, v)
	}

	if len(results) == 0 || (nonNilCount == 0 && !hasError) {
		return nil, fmt.Errorf("empty results")
	}
	if nonNilCount == 0 && hasError {
		return nil, fmt.Errorf("query produced only errors")
	}
	return results, nil
}

func joinResults(results []interface{}) interface{} {
	if len(results) == 1 {
		return results[0]
	}
	return results
}

// QueryJsonData returns a single result as is, and multiple results as one array.
func QueryJsonData(queryStr string, jsonData interface{}) (interface{}, error) {
	results, err := runQuery(context.Background(), queryStr, jsonData)
	if err != nil {
		return nil, err
	}
	return joinResults(results), nil
}

// historyQuery returns a jq query that gives the output of queryStr as one value.
// It fails if queryStr causes any error, because jq stops at the first one.
func historyQuery(queryStr string, jsonData interface{}) (string, error) {
	if hasIterationError(queryStr, jsonData) {
		return "", fmt.Errorf("query has errors: %s", queryStr)
	}
	results, err := runQuery(context.Background(), queryStr, jsonData)
	if err != nil {
		return "", err
	}
	query, err := gojq.Parse(queryStr)
	if err != nil {
		return "", fmt.Errorf("failed to parse query: %w", err)
	}
	// String leaves out comments, which would hide the text that follows the query
	if len(results) == 1 {
		return query.String(), nil
	}
	return "[" + query.String() + "]", nil
}

func RobustQueryJsonData(ctx context.Context, queryStr string, jsonData interface{}) (evaluated string, output interface{}, count int) {
	for _, query := range generateQueryCandidates(queryStr, jsonData) {
		results, err := runQuery(ctx, query, jsonData)
		logger.Debug(fmt.Sprintf("query: %v and got: %v, %v", query, results, err))
		if ctx.Err() != nil {
			return "", "ERROR: The query takes too long", 0
		}
		if err == nil {
			return query, joinResults(results), len(results)
		}
	}
	return "", "ERROR: Cannot find", 0
}

var leadingKey = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*|[0-9]+|"(?:[^"\\]|\\.)*")\s*(\(?)`)

func withKeyDot(queryStr string, jsonData interface{}) string {
	fields, isObject := jsonData.(map[string]interface{})
	match := leadingKey.FindStringSubmatch(queryStr)
	if !isObject || match == nil {
		return queryStr
	}
	key := match[1]
	if unquoted, err := gojq.Parse(key); err == nil && unquoted.Term != nil && unquoted.Term.Str != nil {
		key = unquoted.Term.Str.Str
	}
	isFunctionCall := match[2] == "("
	if _, isKey := fields[key]; !isKey || isFunctionCall {
		return queryStr
	}
	return fieldAccess(key) + queryStr[len(match[1]):]
}

// Example: .user.wrongkey -> .user -> .
func generateQueryCandidates(queryStr string, jsonData interface{}) []string {
	var candidates []string
	for rest := strings.TrimSpace(queryStr); rest != ""; {
		if dotted := withKeyDot(rest, jsonData); dotted != rest {
			candidates = append(candidates, dotted)
		}
		candidates = append(candidates, rest)
		if !strings.HasPrefix(rest, ".") {
			candidates = append(candidates, "."+rest)
		}
		cut := max(strings.LastIndexAny(rest, ".|"), 0)
		rest = strings.TrimSpace(rest[:cut])
	}
	candidates = append(candidates, ".")
	logger.Debug("Show generated", "candidates", candidates)
	return candidates
}
