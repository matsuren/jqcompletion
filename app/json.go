package main

import (
	"fmt"
	"log/slog"
	"os"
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

// runQuery returns each result of queryStr as one element.
func runQuery(queryStr string, jsonData interface{}) ([]interface{}, error) {
	query, err := gojq.Parse(queryStr)
	if err != nil {
		return nil, fmt.Errorf("failed to parse query: %w", err)
	}
	code, err := gojq.Compile(query)
	if err != nil {
		return nil, fmt.Errorf("failed to compile query: %w", err)
	}
	iter := code.Run(jsonData)
	var results []interface{}
	nonNilCount := 0
	hasError := false
	for {
		v, ok := iter.Next()
		if !ok {
			break
		}
		if _, ok := v.(error); ok {
			// Replace iteration errors with null (e.g., when a JSONL line lacks a key)
			hasError = true
			results = append(results, nil)
			continue
		}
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
	results, err := runQuery(queryStr, jsonData)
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
	results, err := runQuery(queryStr, jsonData)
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

func RobustQueryJsonData(queryStr string, jsonData interface{}) (evaluated string, output interface{}, count int) {
	for _, query := range generateQueryCandidates(queryStr) {
		results, err := runQuery(query, jsonData)
		logger.Debug(fmt.Sprintf("query: %v and got: %v, %v", query, results, err))
		if err == nil {
			return query, joinResults(results), len(results)
		}
	}
	return "", "ERROR: Cannot find", 0
}

func generateQueryCandidates(queryStr string) []string {
	if queryStr == "keys" {
		return []string{"keys"}
	}
	parts := strings.Split(strings.Trim(queryStr, "."), ".")
	candidates := make([]string, 0, len(parts)+1)
	// Generate queries from most specific to least specific
	// Example: .user.wrongkey -> .user -> .
	for i := 0; i <= len(parts); i++ {
		subParts := parts[:len(parts)-i]
		candidates = append(candidates, "."+strings.Join(subParts, "."))
	}
	logger.Debug("Show generated", "candidates", candidates)
	return candidates
}
