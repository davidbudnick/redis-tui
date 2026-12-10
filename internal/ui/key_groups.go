package ui

import (
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/davidbudnick/redis-tui/internal/types"
)

// groupSeparators lists the delimiters the grouped view cycles through; the first five are auto-detected.
var groupSeparators = []string{":", "/", "|", "#", ".", "-", "_"}

// groupRow is one visible line of the grouped key tree.
type groupRow struct {
	path   string
	name   string
	guide  string
	depth  int
	group  bool
	open   bool
	count  int
	keyIdx int
}

// groupNode is a prefix in the key tree; keyIdx is -1 unless a key ends exactly here.
type groupNode struct {
	name     string
	path     string
	children map[string]*groupNode
	count    int
	keyIdx   int
}

// detectSeparator picks the first common delimiter that at least half the keys contain, defaulting to ":".
func detectSeparator(keys []types.RedisKey) string {
	for _, sep := range groupSeparators[:5] {
		n := 0
		for _, k := range keys {
			if strings.Contains(k.Key, sep) {
				n++
			}
		}
		if len(keys) > 0 && n*2 >= len(keys) {
			return sep
		}
	}
	return ":"
}

// buildGroupTree splits every key on sep into a prefix tree that counts the keys under each node.
func buildGroupTree(keys []types.RedisKey, sep string) *groupNode {
	root := &groupNode{children: map[string]*groupNode{}, keyIdx: -1}
	for i, k := range keys {
		node := root
		node.count++
		for _, part := range strings.Split(k.Key, sep) {
			child := node.children[part]
			if child == nil {
				path := part
				if node != root {
					path = node.path + sep + part
				}
				child = &groupNode{name: part, path: path, children: map[string]*groupNode{}, keyIdx: -1}
				node.children[part] = child
			}
			child.count++
			node = child
		}
		node.keyIdx = i
	}
	collapseSingles(root, sep)
	return root
}

// collapseSingles folds each prefix that holds a single key into one leaf named by the rest of that key.
func collapseSingles(n *groupNode, sep string) {
	for part, c := range n.children {
		for c.count == 1 && c.keyIdx < 0 {
			for _, gc := range c.children {
				gc.name = c.name + sep + gc.name
				c = gc
			}
		}
		n.children[part] = c
		collapseSingles(c, sep)
	}
}

// sortedChildren returns groups before keys, each alphabetical.
func (n *groupNode) sortedChildren() []*groupNode {
	out := make([]*groupNode, 0, len(n.children))
	for _, c := range n.children {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool {
		gi, gj := len(out[i].children) > 0, len(out[j].children) > 0
		if gi != gj {
			return gi
		}
		return out[i].name < out[j].name
	})
	return out
}

// flattenGroups appends the visible rows under n, drawing tree guides from prefix.
func flattenGroups(n *groupNode, open map[string]bool, prefix string, depth int, rows []groupRow) []groupRow {
	children := n.sortedChildren()
	for i, c := range children {
		branch, next := "├─ ", "│  "
		if i == len(children)-1 {
			branch, next = "└─ ", "   "
		}
		if depth == 0 {
			branch, next = "", ""
		}
		if len(c.children) == 0 {
			rows = append(rows, groupRow{path: c.path, name: c.name, guide: prefix + branch, depth: depth, keyIdx: c.keyIdx})
			continue
		}
		rows = append(rows, groupRow{path: c.path, name: c.name, guide: prefix + branch, depth: depth, group: true, open: open[c.path], count: c.count, keyIdx: -1})
		if !open[c.path] {
			continue
		}
		if c.keyIdx >= 0 {
			rows = append(rows, groupRow{path: c.path, name: c.name, guide: prefix + next + "├─ ", depth: depth + 1, keyIdx: c.keyIdx})
		}
		rows = flattenGroups(c, open, prefix+next, depth+1, rows)
	}
	return rows
}

// groupRows returns the visible rows of the grouped key view.
func (m Model) groupRows() []groupRow {
	return flattenGroups(buildGroupTree(m.Keys, m.groupSep), m.groupOpen, "", 0, nil)
}

// enterGroupView switches the key list to the grouped tree with every group collapsed.
func (m *Model) enterGroupView() {
	m.groupView = true
	if m.groupSep == "" {
		m.groupSep = detectSeparator(m.Keys)
	}
	m.groupOpen = map[string]bool{}
	m.groupIdx = 0
}

// groupSafeKeys are list commands that do not act on the selected key, so they work on a group row.
var groupSafeKeys = map[string]bool{"r": true, "l": true, "/": true, "i": true, "q": true, "O": true, "a": true, "n": true}

// handleGroupKey handles keys in the grouped view; handled is false when the list handler should run.
func (m Model) handleGroupKey(msg tea.KeyPressMsg) (Model, tea.Cmd, bool) {
	rows := m.groupRows()
	m.groupIdx = min(max(m.groupIdx, 0), max(len(rows)-1, 0))
	var row groupRow
	if len(rows) > 0 {
		row = rows[m.groupIdx]
	}
	key := msg.String()
	switch key {
	case "z", "esc":
		m.groupView = false
		return m, nil, true
	case "s":
		i := 0
		for i < len(groupSeparators) && groupSeparators[i] != m.groupSep {
			i++
		}
		m.groupSep = groupSeparators[(i+1)%len(groupSeparators)]
		m.enterGroupView()
		m.StatusMsg = fmt.Sprintf("Grouping by %q", m.groupSep)
		return m, nil, true
	case "up", "k":
		return m.moveGroup(rows, m.groupIdx-1)
	case "down", "j":
		return m.moveGroup(rows, m.groupIdx+1)
	case "pgup", "ctrl+u":
		return m.moveGroup(rows, m.groupIdx-10)
	case "pgdown", "ctrl+d":
		return m.moveGroup(rows, m.groupIdx+10)
	case "home", "g":
		return m.moveGroup(rows, 0)
	case "end", "G":
		return m.moveGroup(rows, len(rows)-1)
	case "right":
		if row.group {
			return m.openGroup(row.path)
		}
		return m, nil, true
	case "left", "h":
		if row.group && row.open {
			m.groupOpen[row.path] = false
			return m, nil, true
		}
		for i := m.groupIdx - 1; i >= 0; i-- {
			if rows[i].group && rows[i].depth < row.depth {
				return m.moveGroup(rows, i)
			}
		}
		return m, nil, true
	case "enter", "space":
		if row.group && row.open {
			m.groupOpen[row.path] = false
			return m, nil, true
		}
		if row.group {
			return m.openGroup(row.path)
		}
	}
	if len(rows) > 0 && !row.group {
		m.SelectedKeyIdx = row.keyIdx
		return m, nil, false
	}
	return m, nil, !groupSafeKeys[key]
}

// openGroup expands the group at path and, while the scan is incomplete, loads every key under it.
func (m Model) openGroup(path string) (Model, tea.Cmd, bool) {
	m.groupOpen[path] = true
	if m.KeyCursor == 0 || (m.KeyPattern != "" && m.KeyPattern != "*") {
		return m, nil, true
	}
	return m, m.Cmds.LoadGroupKeys(path + m.groupSep), true
}

// moveGroup selects row i, syncing the list selection and preview when it is a key.
func (m Model) moveGroup(rows []groupRow, i int) (Model, tea.Cmd, bool) {
	if len(rows) == 0 {
		return m, nil, true
	}
	m.groupIdx = min(max(i, 0), len(rows)-1)
	if r := rows[m.groupIdx]; !r.group {
		m.SelectedKeyIdx = r.keyIdx
		return m, m.selectKeyPreview(), true
	}
	return m, nil, true
}

// buildGroupRows renders up to visible rows of the grouped key tree in the list columns.
func (m Model) buildGroupRows(keyWidth, typeWidth, visible int) string {
	var b strings.Builder
	rows := m.groupRows()
	sel, start, end := windowRange(m.groupIdx, len(rows), visible)
	for i := start; i < end; i++ {
		r := rows[i]
		label, tail := escapeControl(r.name), ""
		if r.group {
			icon := "▸ "
			if r.open {
				icon = "▾ "
			}
			label, tail = icon+label, fmt.Sprintf("  %d", r.count)
		}
		label = truncateRunes(label, max(keyWidth-utf8.RuneCountInString(r.guide)-utf8.RuneCountInString(tail), 4))
		pad := strings.Repeat(" ", max(keyWidth-utf8.RuneCountInString(r.guide+label+tail), 0))
		if i == sel {
			b.WriteString(selectedStyle.Render("▶ " + r.guide + label + tail + pad))
		} else {
			nameStyle := normalStyle
			if r.group {
				nameStyle = keyStyle
			}
			b.WriteString("  " + dimStyle.Render(r.guide) + nameStyle.Render(label) + dimStyle.Render(tail) + pad)
		}
		if !r.group {
			key := m.Keys[r.keyIdx]
			b.WriteString("  " + getTypeStyle(key.Type).Render(fmt.Sprintf("%-*s", typeWidth, key.Type)) + "  " + dimStyle.Render(shortTTL(key)))
		}
		b.WriteString("\n")
	}
	return b.String()
}
