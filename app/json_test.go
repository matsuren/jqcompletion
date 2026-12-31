package main

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"reflect"
	"sort"
	"testing"
)

func TestFuzzyFind(t *testing.T) {
	query := "banana"
	candidates := []string{"apple", "banana", "cherry"}
	expected := []string{"banana"}

	result := FuzzyFind(query, candidates)

	if !reflect.DeepEqual(result, expected) {
		t.Errorf("FuzzyFind(%q, %v) = %v, want %v", query, candidates, result, expected)
	}
}

func TestGetKeys(t *testing.T) {
	input := map[string]interface{}{
		"user": map[string]interface{}{
			"name": "John",
			"age":  30,
		},
		"status": "active",
	}
	want := []string{"status", "user"}
	wantErr := false

	got, err := GetKeys(input)

	// Check error cases
	if (err != nil) != wantErr {
		t.Errorf("error = %v, wantErr %v", err, wantErr)
		return
	}

	if wantErr {
		return
	}

	// Sort both slices for comparison
	sort.Strings(got)
	sort.Strings(want)

	// Use reflect.DeepEqual for comparison
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Got %v, want %v", got, want)
	}
}

func TestGetUnnestedKeys(t *testing.T) {
	input := map[string]interface{}{
		"user": map[string]interface{}{
			"name": "John",
			"age":  30,
		},
		"status": "active",
	}
	want := []string{".status", ".user", ".user.age", ".user.name"}

	got, err := GetUnnestedKeys(input)
	// Check error cases
	if err != nil {
		t.Errorf("Got error: %v", err)
		return
	}

	// Sort both slices for comparison
	sort.Strings(got)
	sort.Strings(want)

	// Use reflect.DeepEqual for comparison
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Got %v, want %v", got, want)
	}
}

func TestJoinPath(t *testing.T) {
	input := []interface{}{"status", "user", 0, "id"}
	want := ".status.user[].id"
	got := JoinPath(input)

	if got != want {
		t.Errorf("Got %v, want %v", got, want)
	}
}

func TestQueryJsonData(t *testing.T) {
	input := map[string]interface{}{
		"user": map[string]interface{}{
			"name": "John",
			"age":  30,
		},
		"status": "active",
	}
	got, err := QueryJsonData(".", input)
	if err != nil {
		t.Errorf("Got err: %v", err)
	}

	if !reflect.DeepEqual(input, got) {
		t.Errorf("Got %v, want %v", got, input)
	}
}

func TestRobustQueryJsonData(t *testing.T) {
	input := map[string]interface{}{
		"user": map[string]interface{}{
			"name": "John",
			"age":  30,
		},
		"status": "active",
	}

	want := struct {
		result map[string]interface{}
		query  string
	}{
		result: map[string]interface{}{
			"name": "John",
			"age":  30,
		},
		query: ".user",
	}

	gotQuery, got, _ := RobustQueryJsonData(".user.wrongkey", input)
	if !reflect.DeepEqual(got, want.result) {
		t.Errorf("Got %v, want %v", got, want)
	}

	if !reflect.DeepEqual(gotQuery, want.query) {
		t.Errorf("Got %v, want %v", gotQuery, want.query)
	}
}

func TestRobustQueryJsonData2(t *testing.T) {
	SetLogLevel(slog.LevelInfo)

	filePath := "../data/sample.json"
	jsonData, err := os.ReadFile(filePath)
	if err != nil {
		fmt.Printf("Error reading file: %v\n", err)
		os.Exit(1)
	}

	// Parse the JSON
	var data interface{}
	err = json.Unmarshal(jsonData, &data)
	if err != nil {
		fmt.Printf("Error parsing JSON: %v\n", err)
		os.Exit(1)
	}

	inputQuery := ".results[].aaa"

	want := struct {
		result interface{}
		query  string
	}{
		result: []map[string]string{
			{
				"level":   "Info",
				"message": "Info message",
			},
			{
				"level":   "Debug",
				"message": "Debug message",
			},
		},
		query: ".results[]",
	}

	gotQuery, got, _ := RobustQueryJsonData(inputQuery, data)
	if !reflect.DeepEqual(gotQuery, want.query) {
		t.Errorf("Got %v, want %v", gotQuery, want.query)
	}
	if !reflect.DeepEqual(jsonDataToStrings(got), jsonDataToStrings(want.result)) {
		t.Errorf("Got %v, want %v", got, want.result)
	}
}

func TestRobustQueryJsonData3(t *testing.T) {
	SetLogLevel(slog.LevelInfo)

	filePath := "../data/sample.json"
	jsonData, err := os.ReadFile(filePath)
	if err != nil {
		fmt.Printf("Error reading file: %v\n", err)
		os.Exit(1)
	}

	// Parse the JSON
	var data interface{}
	err = json.Unmarshal(jsonData, &data)
	if err != nil {
		fmt.Printf("Error parsing JSON: %v\n", err)
		os.Exit(1)
	}

	inputQuery := ".details[].size"

	want := struct {
		result interface{}
		query  string
	}{
		result: []interface{}{
			"big",
			"small",
			nil,
		},
		query: ".details[].size",
	}

	gotQuery, got, _ := RobustQueryJsonData(inputQuery, data)
	if !reflect.DeepEqual(gotQuery, want.query) {
		t.Errorf("Got %v, want %v", gotQuery, want.query)
	}
	if !reflect.DeepEqual(jsonDataToStrings(got), jsonDataToStrings(want.result)) {
		t.Errorf("Got %v, want %v", got, want.result)
	}
}

func TestAddTryOperators(t *testing.T) {
	data := []interface{}{
		map[string]interface{}{
			"name":  "Alice",
			"items": []interface{}{map[string]interface{}{"id": float64(1)}},
		},
		map[string]interface{}{
			"name": "Bob",
		},
	}

	tests := []struct {
		input string
		want  string
	}{
		{".[].name", ".[].name"},              // all objects have name, no ? needed
		{".[].items[].id", ".[].items[]?.id"}, // items missing in Bob, ? after items[]
		{".[].items[]", ".[].items[]?"},       // same for shorter path
		{".[]", ".[]"},                        // top-level array, no error
	}
	for _, tt := range tests {
		got := addTryOperators(tt.input, data)
		if got != tt.want {
			t.Errorf("addTryOperators(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestHistoryQuery(t *testing.T) {
	const input = `[{"items": [{"id": 1}]}, {"x": 1}, {"items": [{"id": 3}]}]`
	tests := []struct {
		name  string
		query string
		want  string // empty if the query must be refused
	}{
		{"multiple results", ".[].x", "[.[].x]"},
		{"single result", ".[1].x", ".[1].x"},
		{"errors are skipped by the query", ".[].items[]?.id", "[.[].items[]?.id]"},
		{"error is caught by the query", `.[] | try .items[] catch "none"`, `[.[] | try .items[] catch "none"]`},
		{"comment with multiple results", ".[1:][] # rest", "[.[1:][]]"},
		{"comment with single result", ".[1] # second", ".[1]"},
		{"error in a path", ".[].items[].id", ""},
		{"error in brackets", ".[] | [.items[].id]", ""},
		{"error in a function", ".[] | select(.items[].id > 0)", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var data interface{}
			if err := json.Unmarshal([]byte(input), &data); err != nil {
				t.Fatal(err)
			}
			got, err := historyQuery(tt.query, data)
			if tt.want == "" {
				if err == nil {
					t.Fatalf("got %s, want an error", got)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Fatalf("got %s (err %v), want %s", got, err, tt.want)
			}
			displayed, err := QueryJsonData(tt.query, data)
			if err != nil {
				t.Fatal(err)
			}
			if again, err := QueryJsonData(got+"|.", data); err != nil || !reflect.DeepEqual(again, displayed) {
				t.Errorf("%s|. gives %v (err %v), want %v", got, again, err, displayed)
			}
		})
	}
}

func TestQueryJsonData_HeterogeneousArray(t *testing.T) {
	// Simulates slurped JSONL where some objects lack a key with nested arrays
	data := []interface{}{
		map[string]interface{}{
			"name":  "Alice",
			"items": []interface{}{map[string]interface{}{"id": float64(1)}, map[string]interface{}{"id": float64(2)}},
		},
		map[string]interface{}{
			"name": "Bob",
		},
	}

	// .[].items[].id — should return results from Alice and null for Bob
	result, err := QueryJsonData(".[].items[].id", data)
	if err != nil {
		t.Fatalf("Expected no error, got: %v", err)
	}
	got := jsonDataToStrings(result)
	want := jsonDataToStrings([]interface{}{float64(1), float64(2), nil})
	if got != want {
		t.Errorf("Got %v, want %v", got, want)
	}
}

func jsonDataToStrings(jsonData interface{}) string {
	resultBytes, err := json.MarshalIndent(jsonData, "", "  ")
	if err != nil {
		return "error"
	}
	return string(resultBytes)
}

func TestLoadJsonFile(t *testing.T) {
	t.Run("Valid JSON File", func(t *testing.T) {
		// Create a temporary JSON file
		tmpFile, err := os.CreateTemp("", "jqctest*.json")
		if err != nil {
			t.Fatalf("Failed to create temp file: %v", err)
		}
		defer func() { _ = os.Remove(tmpFile.Name()) }()

		jsonContent := `{"key": "value"}`
		if _, err := tmpFile.Write([]byte(jsonContent)); err != nil {
			t.Fatalf("Failed to write to temp file: %v", err)
		}
		defer func() { _ = tmpFile.Close() }()

		// Call the function
		result, _, err := LoadJsonFile(tmpFile.Name())
		if err != nil {
			t.Errorf("Unexpected error: %v", err)
		}

		// Verify the result
		expected := map[string]interface{}{"key": "value"}
		if result == nil {
			t.Errorf("Expected non-nil result")
		}

		if !reflect.DeepEqual(jsonDataToStrings(result), jsonDataToStrings(expected)) {
			t.Errorf("Got %v, want %v", result, expected)
		}
	})

	t.Run("Invalid JSON File", func(t *testing.T) {
		tmpFile, err := os.CreateTemp("", "invalid.json")
		if err != nil {
			t.Fatalf("Failed to create temp file: %v", err)
		}
		defer func() { _ = os.Remove(tmpFile.Name()) }()

		if _, err := tmpFile.Write([]byte("invalid json")); err != nil {
			t.Fatalf("Failed to write to temp file: %v", err)
		}
		defer func() { _ = tmpFile.Close() }()

		_, _, err = LoadJsonFile(tmpFile.Name())
		if err == nil {
			t.Errorf("Expected an error for invalid JSON but got none")
		}
	})

	t.Run("Non-Existent File", func(t *testing.T) {
		_, _, err := LoadJsonFile("non_existent_file.json")
		if err == nil {
			t.Errorf("Expected an error for non-existent file but got none")
		}
	})
}

func TestSuggestedPathsFindSpecialKeys(t *testing.T) {
	tests := []struct {
		key  string
		want string
	}{
		{"plain_key1", `.outer.plain_key1`},
		{"team-a", `.outer."team-a"`},
		{"first name", `.outer."first name"`},
		{"example.com", `.outer."example.com"`},
		{"2024", `.outer."2024"`},
		{"", `.outer.""`},
		{"名前", `.outer."名前"`},
		{"R&D", `.outer."R&D"`},
		{`say "hi"`, `.outer."say \"hi\""`},
		{`a\(b)`, `.outer."a\\(b)"`},
		{"items[]", `.outer."items[]"`},
	}
	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			data := map[string]interface{}{"outer": map[string]interface{}{tt.key: "found"}}
			paths, err := GetUnnestedKeys(data)
			if err != nil {
				t.Fatal(err)
			}
			if want := []string{".outer", tt.want}; !reflect.DeepEqual(paths, want) {
				t.Fatalf("paths: got %q, want %q", paths, want)
			}
			gotQuery, got, _ := RobustQueryJsonData(tt.want, data)
			if gotQuery != tt.want || got != "found" {
				t.Errorf("got %v from %s, want found from %s", got, gotQuery, tt.want)
			}
		})
	}
}

func TestRobustQueryFallsBackToQuotedKey(t *testing.T) {
	data := map[string]interface{}{"example.com": map[string]interface{}{"port": 80}}
	gotQuery, got, _ := RobustQueryJsonData(`."example.com".wrongkey`, data)
	if want := `."example.com"`; gotQuery != want {
		t.Errorf("query: got %s, want %s", gotQuery, want)
	}
	if want := data["example.com"]; !reflect.DeepEqual(got, want) {
		t.Errorf("result: got %v, want %v", got, want)
	}
}
