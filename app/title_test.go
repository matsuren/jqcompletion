package main

import (
	"context"
	"testing"
)

func TestOutputTitle(t *testing.T) {
	data := map[string]interface{}{
		"users": []interface{}{
			map[string]interface{}{"name": "Aiko"},
			map[string]interface{}{"name": "Ben"},
		},
		"city":  "東京",
		"open":  true,
		"empty": []interface{}{},
	}
	tests := []struct{ query, want string }{
		{".", "object, 4 keys"},
		{".users", "array, 2 items"},
		{".users[]", "2 results"},
		{".users[0]", "object, 1 key"},
		{".empty", "array, 0 items"},
		{".city", "string, 2 characters"},
		{".users | length", "number"},
		{".open", "boolean"},
	}
	for _, tt := range tests {
		_, output, count := RobustQueryJsonData(context.Background(), tt.query, data)
		if got := outputTitle(output, count); got != tt.want {
			t.Errorf("title of %q = %q, want %q", tt.query, got, tt.want)
		}
	}
}
