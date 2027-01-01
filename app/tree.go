package app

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
	steps []string
}

type treeLine struct {
	text  string
	steps []string
}

func treeText(lines []treeLine) string {
	texts := make([]string, 0, len(lines))
	for _, line := range lines {
		texts = append(texts, line.text)
	}
	return strings.Join(texts, "\n")
}

func keyTree(values []interface{}) []treeLine {
	root := &pathNode{}
	for _, v := range values {
		root.add(v)
	}
	var lines []treeLine
	if typeName := root.typeName(); typeName != "" {
		lines = append(lines, treeLine{text: typeName})
	}
	return root.appendTree(lines, "", nil)
}

func (n *pathNode) appendTree(lines []treeLine, indent string, steps []string) []treeLine {
	entries := n.treeEntries(steps)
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
		text := indent + branch + entry.label
		if typeName := entry.node.typeName(); typeName != "" {
			text += strings.Repeat(" ", max(typeColumn-lipgloss.Width(entry.label), 0)+2) + typeName
		}
		lines = append(lines, treeLine{text, entry.steps})
		lines = entry.node.appendTree(lines, indent+childIndent, entry.steps)
	}
	return lines
}

func (n *pathNode) treeEntries(steps []string) []treeEntry {
	var entries []treeEntry
	for key, field := range n.fields {
		access := fieldAccess(key)
		label := strings.TrimPrefix(access, ".")
		if field.count < n.objects {
			label += "?"
		}
		entries = append(entries, treeEntry{label, field, slices.Concat(steps, []string{access})})
	}
	slices.SortFunc(entries, func(a, b treeEntry) int { return strings.Compare(a.label, b.label) })
	if n.element != nil {
		itemSteps := slices.Concat(steps, []string{"[]"})
		itemEntries := n.element.treeEntries(itemSteps)
		mixesObjectAndItemKeys := len(entries) > 0 && len(itemEntries) > 0
		if mixesObjectAndItemKeys {
			return append(entries, treeEntry{"[]", n.element, itemSteps})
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
