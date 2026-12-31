package main

import (
	"slices"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

var kindNames = []struct {
	kind kind
	name string
}{
	{kindBoolean, "boolean"},
	{kindNumber, "number"},
	{kindString, "string"},
	{kindArray, "array"},
	{kindObject, "object"},
	{kindNull, "null"},
}

const maxTypeColumn = 24

type treeEntry struct {
	label string
	node  *pathNode
}

func keyTree(values []interface{}) string {
	root := &pathNode{}
	for _, v := range values {
		root.add(v)
	}
	var lines []string
	if typeName := root.typeName(); typeName != "" {
		lines = append(lines, typeName)
	}
	return strings.Join(root.appendTree(lines, ""), "\n")
}

func (n *pathNode) appendTree(lines []string, indent string) []string {
	entries := n.treeEntries()
	typeColumn := 0
	for _, entry := range entries {
		typeColumn = max(typeColumn, lipgloss.Width(entry.label))
	}
	typeColumn = min(typeColumn, maxTypeColumn)
	for i, entry := range entries {
		branch, childIndent := "├ ", "│ "
		if i == len(entries)-1 {
			branch, childIndent = "└ ", "  "
		}
		line := indent + branch + entry.label
		if typeName := entry.node.typeName(); typeName != "" {
			line += strings.Repeat(" ", max(typeColumn-lipgloss.Width(entry.label), 0)+2) + typeName
		}
		lines = entry.node.appendTree(append(lines, line), indent+childIndent)
	}
	return lines
}

func (n *pathNode) treeEntries() []treeEntry {
	var entries []treeEntry
	for key, field := range n.fields {
		label := strings.TrimPrefix(fieldAccess(key), ".")
		if field.count < n.objects {
			label += "?"
		}
		entries = append(entries, treeEntry{label, field})
	}
	slices.SortFunc(entries, func(a, b treeEntry) int { return strings.Compare(a.label, b.label) })
	if n.element != nil {
		itemEntries := n.element.treeEntries()
		mixesObjectAndItemKeys := len(entries) > 0 && len(itemEntries) > 0
		if mixesObjectAndItemKeys {
			return append(entries, treeEntry{"[]", n.element})
		}
		return append(entries, itemEntries...)
	}
	return entries
}

func (n *pathNode) typeName() string {
	keysShowThatItIsAnObject := n.kinds == kindObject && len(n.fields) > 0
	if keysShowThatItIsAnObject {
		return ""
	}
	var names []string
	for _, k := range kindNames {
		if n.kinds&k.kind == 0 {
			continue
		}
		name := k.name
		if k.kind == kindArray {
			name = n.lengthHint()
			if n.element != nil {
				name = strings.TrimSpace(name + " " + n.element.itemTypeName())
			}
		}
		names = append(names, name)
	}
	return strings.Join(names, " | ")
}

func (n *pathNode) itemTypeName() string {
	name := n.typeName()
	if strings.Contains(name, " | ") {
		return "(" + name + ")"
	}
	return name
}
