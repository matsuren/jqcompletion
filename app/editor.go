package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

var errEmptyInput = fmt.Errorf("empty input")

type editorClosedMsg struct {
	err error
}

// viewInEditor opens a temporary read-only copy of jsonData.
func viewInEditor(jsonData interface{}) tea.Cmd {
	jsonPath, err := getTempJsonPath()
	if err == nil {
		err = SaveJsonToFile(jsonPath, jsonData)
	}
	closed := func(err error) tea.Msg {
		_ = os.Remove(jsonPath)
		return editorClosedMsg{err}
	}
	if err != nil {
		return func() tea.Msg { return closed(err) }
	}
	openEditor := tea.ExecProcess(editorFileExecCmd(jsonPath, true), closed)
	// Bubble Tea turns the mouse off for the editor and does not turn it on again
	return tea.Sequence(openEditor, tea.EnableMouseCellMotion)
}

func editFileExecCmd(filepath string) *exec.Cmd {
	return editorFileExecCmd(filepath, false)
}

func editorFileExecCmd(filepath string, readOnly bool) *exec.Cmd {
	editor := os.Getenv("EDITOR")
	if editor == "" {
		editor = "vim"
	}
	var c *exec.Cmd
	if readOnly && (editor == "vim" || editor == "nvim") {
		c = exec.Command(editor, "-R", filepath)
	} else {
		c = exec.Command(editor, filepath)
	}
	c.Stdin = os.Stdin
	c.Stdout = os.Stdout
	return c
}

func getTempJsonPath() (string, error) {
	f, err := os.CreateTemp("", fmt.Sprintf("tmp_jqc%s_*.json", time.Now().Format("2006-01-02T15:04:05")))
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	return f.Name(), nil
}

func copyFile(src, dst string) error {
	// Open the source file
	sourceFile, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("open source file: %w", err)
	}
	defer func() { _ = sourceFile.Close() }()

	// Create or truncate the destination file
	// The os.O_TRUNC flag ensures any existing file is truncated (overwritten)
	destFile, err := os.OpenFile(dst, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0o666)
	if err != nil {
		return fmt.Errorf("open dest file: %w", err)
	}
	defer func() { _ = destFile.Close() }()

	// Copy the contents
	_, err = io.Copy(destFile, sourceFile)
	if err != nil {
		return fmt.Errorf("copy files: %w", err)
	}

	return nil
}

// unmarshalExact is json.Unmarshal, but it returns a long integer, such as an ID, as a json.Number.
// A float64 would change its digits.
func unmarshalExact(data []byte, v *interface{}) error {
	if !json.Valid(data) {
		return json.Unmarshal(data, v) // describes the error
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(v); err != nil {
		return err
	}
	*v = otherNumbersToFloat(*v)
	return nil
}

func otherNumbersToFloat(v interface{}) interface{} {
	switch v := v.(type) {
	case []interface{}:
		for i, item := range v {
			v[i] = otherNumbersToFloat(item)
		}
	case map[string]interface{}:
		for key, value := range v {
			v[key] = otherNumbersToFloat(value)
		}
	case json.Number:
		// A float64 keeps all integers with up to 15 digits
		isLongInteger := len(v) > 15 && !strings.ContainsAny(v.String(), ".eE")
		if isLongInteger {
			return v
		}
		number, _ := v.Float64() // infinite if the number is too large
		finite, _ := replaceNonFinite(number)
		return finite
	}
	return v
}

func LoadJsonFile(jsonPath string) (interface{}, bool, error) {
	logger.Debug("Loading:", "jsonPath", jsonPath)
	// Read the JSON file
	jsonData, err := os.ReadFile(jsonPath)
	if err != nil {
		return nil, false, fmt.Errorf("error reading file: %w", err)
	}
	if len(bytes.TrimSpace(jsonData)) == 0 {
		return nil, false, errEmptyInput
	}
	// Parse the JSON
	logger.Debug("Parsing:", "jsonPath", jsonPath)
	var rawJsonData interface{}
	err = unmarshalExact(jsonData, &rawJsonData)
	if err == nil {
		logger.Debug("Done LoadJsonFile")
		return rawJsonData, false, nil
	}

	// Try parsing as JSONL (one JSON value per line)
	origErr := err
	lines := bytes.Split(jsonData, []byte("\n"))
	var items []interface{}
	for _, line := range lines {
		trimmed := bytes.TrimSpace(line)
		if len(trimmed) == 0 {
			continue
		}
		var item interface{}
		if err := unmarshalExact(trimmed, &item); err != nil {
			return nil, false, fmt.Errorf("error parsing JSONL line: %w", err)
		}
		items = append(items, item)
	}
	if len(items) < 2 {
		return nil, false, fmt.Errorf("error unmarshalling JSON: %w", origErr)
	}
	logger.Debug("Done LoadJsonFile (JSONL slurp mode)")
	return interface{}(items), true, nil
}

func SaveJsonToFile(jsonPath string, jsonData interface{}) error {
	// Convert jsonData to formatted JSON bytes
	resultBytes, err := json.MarshalIndent(jsonData, "", "  ")
	if err != nil {
		return fmt.Errorf("error marshalling JSON: %w", err)
	}
	err = os.WriteFile(jsonPath, resultBytes, 0o644)
	if err != nil {
		return fmt.Errorf("error writing file: %w", err)
	}
	return nil
}
