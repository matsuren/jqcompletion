package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadStdinToFile(t *testing.T) {
	t.Run("reads data and writes to file", func(t *testing.T) {
		tmpDir := t.TempDir()
		dstPath := filepath.Join(tmpDir, "out.json")
		input := `{"key": "value"}`

		err := readStdinToFile(strings.NewReader(input), dstPath)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		got, err := os.ReadFile(dstPath)
		if err != nil {
			t.Fatalf("failed to read output file: %v", err)
		}
		if string(got) != input {
			t.Errorf("got %q, want %q", string(got), input)
		}
	})

	t.Run("writes empty input", func(t *testing.T) {
		tmpDir := t.TempDir()
		dstPath := filepath.Join(tmpDir, "out.json")

		err := readStdinToFile(strings.NewReader(""), dstPath)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		got, err := os.ReadFile(dstPath)
		if err != nil {
			t.Fatalf("failed to read output file: %v", err)
		}
		if string(got) != "" {
			t.Errorf("got %q, want empty", string(got))
		}
	})

	t.Run("returns error for invalid dest path", func(t *testing.T) {
		err := readStdinToFile(strings.NewReader("data"), "/nonexistent/dir/file.json")
		if err == nil {
			t.Fatal("expected error for invalid path, got nil")
		}
	})
}

func TestJqCommand(t *testing.T) {
	tests := []struct {
		name    string
		query   string
		isSlurp bool
		want    string
	}{
		{"plain", ".user.name", false, `jq '.user.name'`},
		{"slurp", ".[].name", true, `jq -s '.[].name'`},
		{"single quote", `."it's"`, false, `jq '."it'\''s"'`},
		{"slurp with two single quotes", `."'a'"`, true, `jq -s '."'\''a'\''"'`},
		{"other shell characters", `."$HOME" | "\(.a)"`, false, `jq '."$HOME" | "\(.a)"'`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := jqCommand(tt.query, tt.isSlurp); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}
