package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestEditFile(t *testing.T) {
	jsonPath, err := getTempJsonPath()
	if err != nil {
		t.Errorf("Got error: %v", err)
	}
	defer func() { _ = os.Remove(jsonPath) }()
	editorFileExecCmd(jsonPath)
	// cmd.Run() will block
}

func TestEditorCopyFile(t *testing.T) {
	jsonPath, err := getTempJsonPath()
	defer func() { _ = os.Remove(jsonPath) }()
	if err != nil {
		t.Fatal(err)
	}
	err = copyFile("../data/sample.json", jsonPath)
	if err != nil {
		t.Fatal(err)
	}
}

func TestEditorSaveJsonToFile(t *testing.T) {
	jsonPath, err := getTempJsonPath()
	defer func() { _ = os.Remove(jsonPath) }()
	if err != nil {
		t.Fatal(err)
	}
	jsonData, _, err := LoadJsonFile("../data/sample.json")
	if err != nil {
		t.Fatal(err)
	}
	err = SaveJsonToFile(jsonPath, jsonData)
	if err != nil {
		t.Fatal(err)
	}
}

func TestLoadJsonFile_JSONL(t *testing.T) {
	data, isSlurp, err := LoadJsonFile("../data/sample.jsonl")
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if !isSlurp {
		t.Error("Expected isSlurp=true for JSONL input")
	}
	arr, ok := data.([]interface{})
	if !ok {
		t.Fatalf("Expected []interface{}, got %T", data)
	}
	if len(arr) != 3 {
		t.Errorf("Expected 3 items, got %d", len(arr))
	}
	first, ok := arr[0].(map[string]interface{})
	if !ok {
		t.Fatalf("Expected map for first item, got %T", arr[0])
	}
	if first["name"] != "Alice" {
		t.Errorf("Expected name=Alice, got %v", first["name"])
	}
}

func TestLoadJsonFile_SingleJSON(t *testing.T) {
	data, isSlurp, err := LoadJsonFile("../data/sample.json")
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if isSlurp {
		t.Error("Expected isSlurp=false for single JSON input")
	}
	m, ok := data.(map[string]interface{})
	if !ok {
		t.Fatalf("Expected map, got %T", data)
	}
	if m["tag"] != "Tag" {
		t.Errorf("Expected tag=Tag, got %v", m["tag"])
	}
}

func TestLoadJsonFile_SingleLineJSON(t *testing.T) {
	tmpFile, err := os.CreateTemp("", "single_line*.json")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Remove(tmpFile.Name()) }()

	content := `{"key": "value"}`
	if _, err := tmpFile.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
	_ = tmpFile.Close()

	data, isSlurp, err := LoadJsonFile(tmpFile.Name())
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if isSlurp {
		t.Error("Expected isSlurp=false for single-line JSON")
	}
	expected := map[string]interface{}{"key": "value"}
	if !reflect.DeepEqual(data, expected) {
		t.Errorf("Got %v, want %v", data, expected)
	}
}

func TestLongNumbersStayExact(t *testing.T) {
	const record = `{"id":1234567890123456789,"price":1.50,"zero":-0,"big":1e400}`
	for name, text := range map[string]string{"JSON": "[" + record + "]", "JSONL": record + "\n" + record} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "in.json")
			if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
			data, _, err := LoadJsonFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if out := jsonDataToStrings(data); !strings.Contains(out, "1234567890123456789") {
				t.Errorf("numbers changed: %s", out)
			}
			for query, want := range map[string]string{
				".[0].id": "1234567890123456789",
				"[.[] | select(.id == 1234567890123456789)] | first | .id": "1234567890123456789",
				"[.[] | select(.id == 1234567890123456788)] | length":      "0",
				".[0].price * 2":     "3",
				".[0].id | tostring": `"1234567890123456789"`,
			} {
				got, err := QueryJsonData(query, data)
				if err != nil || jsonDataToStrings(got) != want {
					t.Errorf("%s = %s (err %v), want %s", query, jsonDataToStrings(got), err, want)
				}
			}
			rows := queriesOf(rowsFor(newCompletionEngine(data), "/1234567890123456789"))
			if want := []string{".[] | select(.id == 1234567890123456789)"}; !slices.Equal(rows, want) {
				t.Errorf("value search: got %q, want %q", rows, want)
			}
		})
	}
}

func TestShortNumbersHaveOneForm(t *testing.T) {
	path := filepath.Join(t.TempDir(), "in.json")
	const text = `{"n": [1.5, 1.50, 1e3, 1000, 0.000123456789012345], "items": [1, 2, 3], "end": 2.5, "average": 1.3333333333333333, "huge": -1e400}`
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	data, _, err := LoadJsonFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for query, want := range map[string]string{
		".n | unique | length":         "3",
		".huge | floor":                "-1.7976931348623157e+308",
		".average as $n | .items[:$n]": "[\n  1,\n  2\n]",
		".end as $n | .items[:$n]":     "[\n  1,\n  2,\n  3\n]",
		".n[2]":                        "1000",
	} {
		if got, err := QueryJsonData(query, data); err != nil || jsonDataToStrings(got) != want {
			t.Errorf("%s = %s (err %v), want %s", query, jsonDataToStrings(got), err, want)
		}
	}
	engine := newCompletionEngine(data)
	for typed, want := range map[string]string{"/1.5": ".n[] | select(. == 1.5)", "/1000": ".n[] | select(. == 1000)"} {
		if rows := queriesOf(rowsFor(engine, typed)); !slices.Equal(rows, []string{want}) {
			t.Errorf("rows for %s = %q, want only %q", typed, rows, want)
		}
	}
}

func TestValueSearchFindsVeryLongNumber(t *testing.T) {
	digits := strings.Repeat("1234567890", 7)
	rows := queriesOf(rowsFor(newCompletionEngine([]interface{}{json.Number(digits)}), "/123"))
	if want := []string{".[] | select(. == " + digits + ")"}; !slices.Equal(rows, want) {
		t.Errorf("rows = %q, want %q", rows, want)
	}
}
