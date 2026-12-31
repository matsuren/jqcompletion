package main

import "fmt"

type kind uint8

const (
	kindNull kind = 1 << iota
	kindBoolean
	kindNumber
	kindString
	kindArray
	kindObject
)

func kindOf(v interface{}) kind {
	switch v.(type) {
	case nil:
		return kindNull
	case bool:
		return kindBoolean
	case string:
		return kindString
	case []interface{}:
		return kindArray
	case map[string]interface{}:
		return kindObject
	default:
		return kindNumber
	}
}

func jqLength(v interface{}) (size int, ok bool) {
	switch v := v.(type) {
	case []interface{}:
		return len(v), true
	case map[string]interface{}:
		return len(v), true
	case string:
		return len([]rune(v)), true
	default:
		return 0, false
	}
}

func outputTitle(output interface{}, count int) string {
	if count == 0 {
		return ""
	}
	if count > 1 {
		return plural(count, "result")
	}
	size, _ := jqLength(output)
	switch kindOf(output) {
	case kindArray:
		return "array, " + plural(size, "item")
	case kindObject:
		return "object, " + plural(size, "key")
	case kindString:
		return "string, " + plural(size, "character")
	case kindNumber:
		return "number"
	case kindBoolean:
		return "boolean"
	default:
		return "null"
	}
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}
