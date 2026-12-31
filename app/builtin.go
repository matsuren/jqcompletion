package main

import (
	"fmt"
	"regexp"
	"slices"
)

type builtin struct {
	name           string
	accepts        kind
	argumentSource string
}

const (
	sameInput   = "."
	eachElement = ".[]"
	// unknownInput stands for the argument of a function that is not in the table. Completing it is unsafe:
	// a row such as "repeat(.a)" never ends, and the app evaluates the highlighted row.
	unknownInput = "empty"
)

const kindScalar = kindString | kindNumber | kindBoolean

var builtinsInDisplayOrder = []builtin{
	{"length", kindString | kindArray | kindObject, ""},
	{"keys", kindObject, ""},
	{"map", kindArray, eachElement},
	{"select", kindScalar | kindObject, sameInput},
	{"sort_by", kindArray, eachElement},
	{"unique", kindArray, ""},
	{"to_entries", kindObject, ""},
}

func (b builtin) text() string {
	if b.argumentSource != "" {
		return b.name + "("
	}
	return b.name
}

func (b builtin) hint(input interface{}) string {
	size, ok := jqLength(input)
	switch {
	case ok && b.name == "length":
		return fmt.Sprintf("= %d", size)
	case ok && b.name == "keys":
		return fmt.Sprintf("[%d]", size)
	default:
		return ""
	}
}

var functionName = regexp.MustCompile(`([A-Za-z_][A-Za-z0-9_]*)\s*$`)

var keywordsBeforeGroup = []string{"and", "or", "if", "then", "elif", "else"}

func argumentInput(text string) string {
	name := functionName.FindStringSubmatch(text)
	if name == nil || slices.Contains(keywordsBeforeGroup, name[1]) {
		return sameInput
	}
	for _, b := range builtinsInDisplayOrder {
		if b.name == name[1] && b.argumentSource != "" {
			return b.argumentSource
		}
	}
	return unknownInput
}
