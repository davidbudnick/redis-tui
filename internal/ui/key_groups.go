package ui

import (
	"fmt"
	"hash/maphash"
	"sort"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/davidbudnick/redis-tui/internal/types"
)

// groupSeparators lists the delimiters the grouped view cycles through; the first five are auto-detected.
var groupSeparators = []string{":", "/", "|", "#", ".", "-", "_"}

// minIDSiblings is how many distinct id segments under one prefix fold into a single placeholder.
const minIDSiblings = 10

// globEscaper escapes Redis glob metacharacters so a key segment matches literally.
var globEscaper = strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`, `]`, `\]`)

// groupRow is one visible line of the grouped key tree.
type groupRow struct {
	path   string
	glob   string
	name   string
	guide  string
	depth  int
	group  bool
	open   bool
	count  int
	ids    int
	kinds  string
	keyIdx int
}

// groupNode is a prefix in the key tree; keyIdx is -1 unless a key ends exactly here, ids is set on id placeholders.
type groupNode struct {
	name     string
	path     string
	glob     string
	children map[string]*groupNode
	count    int
	ids      int
	keyIdx   int
	sorted   []*groupNode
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

// idPlaceholder returns the placeholder an id-like segment folds into, or "" when part reads as a name.
func idPlaceholder(part string) string {
	n := len(part)
	if n > 2 && part[0] == '{' && part[n-1] == '}' {
		return "{id}"
	}
	digits, hex, token := 0, true, true
	for i := 0; i < n; i++ {
		switch b := part[i]; {
		case b >= '0' && b <= '9':
			digits++
		case b >= 'a' && b <= 'f', b >= 'A' && b <= 'F':
		case b >= 'g' && b <= 'z', b >= 'G' && b <= 'Z', b == '-', b == '_':
			hex = false
		default:
			hex, token = false, false
		}
	}
	if digits > 0 && (digits == n || hex && n >= 8 || token && n >= 16) {
		return "<id>"
	}
	return ""
}

// foldIDs splits each key on sep and swaps an inner segment for an id placeholder wherever at least
// minIDSiblings distinct ids share its prefix; it returns the parts, the folded ids, and the id count per placeholder path.
func foldIDs(keys []types.RedisKey, sep string) ([][]string, [][]string, map[string]int) {
	parts := make([][]string, len(keys))
	prefix := make([]string, len(keys))
	folded := make([][]string, len(keys))
	for i, k := range keys {
		parts[i] = strings.Split(k.Key, sep)
	}
	counts := map[string]int{}
	for d, more := 0, true; more; d++ {
		more = false
		seen := map[string]map[string]bool{}
		for i, p := range parts {
			if d >= len(p)-1 {
				continue
			}
			more = true
			if ph := idPlaceholder(p[d]); ph != "" {
				at := joinPath(prefix[i], ph, sep)
				if seen[at] == nil {
					seen[at] = map[string]bool{}
				}
				seen[at][p[d]] = true
			}
		}
		for i, p := range parts {
			if d >= len(p)-1 {
				continue
			}
			at := joinPath(prefix[i], idPlaceholder(p[d]), sep)
			if n := len(seen[at]); n >= minIDSiblings {
				counts[at] = n
				folded[i] = append(folded[i], p[d])
				p[d] = idPlaceholder(p[d])
			}
			prefix[i] = joinPath(prefix[i], p[d], sep)
		}
	}
	return parts, folded, counts
}

// joinPath appends part to the tree path prefix.
func joinPath(prefix, part, sep string) string {
	if prefix == "" {
		return part
	}
	return prefix + sep + part
}

// buildGroupTree splits every key on sep into a prefix tree that counts the keys under each node,
// folding repeated ids into placeholders whose keys hang below them as leaves named by their ids.
func buildGroupTree(keys []types.RedisKey, sep string) *groupNode {
	root := &groupNode{children: map[string]*groupNode{}, keyIdx: -1}
	parts, folded, counts := foldIDs(keys, sep)
	for i := range keys {
		node := root
		node.count++
		segs := parts[i]
		if ids := folded[i]; len(ids) > 0 {
			segs = append(segs, strings.Join(ids, sep))
		}
		for j, part := range segs {
			child := node.children[part]
			if child == nil {
				path := joinPath(node.path, part, sep)
				name, glob := part, globEscaper.Replace(part)
				if j == len(segs)-1 && len(folded[i]) > 0 {
					name = keys[i].Key
				}
				if counts[path] > 0 {
					glob = "*"
				}
				if node != root {
					glob = node.glob + globEscaper.Replace(sep) + glob
				}
				child = &groupNode{name: name, path: path, glob: glob, children: map[string]*groupNode{}, ids: counts[path], keyIdx: -1}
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

// sortedChildren returns groups before keys, each alphabetical, sorting once per node.
func (n *groupNode) sortedChildren() []*groupNode {
	if n.sorted != nil {
		return n.sorted
	}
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
	n.sorted = out
	return out
}

// kinds lists the child names of an id placeholder, or "" when it has none or too many to name.
func (n *groupNode) kinds() string {
	if n.ids == 0 || len(n.children) > 5 {
		return ""
	}
	names := make([]string, 0, len(n.children))
	for _, c := range n.sortedChildren() {
		names = append(names, c.name)
	}
	return strings.Join(names, "·")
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
		rows = append(rows, groupRow{path: c.path, glob: c.glob, name: c.name, guide: prefix + branch, depth: depth, group: true, open: open[c.path], count: c.count, ids: c.ids, kinds: c.kinds(), keyIdx: -1})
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

// groupCache holds the grouped rows built for one key slice, separator and set of open groups.
type groupCache struct {
	keys []types.RedisKey
	sep  string
	tree *groupNode
	open uint64
	rows []groupRow
}

// openSeed seeds the open-group fingerprint.
var openSeed = maphash.MakeSeed()

// reset drops the cached rows so the next groupRows call rebuilds them.
func (c *groupCache) reset() {
	if c != nil {
		*c = groupCache{}
	}
}

// openPrint fingerprints the set of open group paths.
func openPrint(open map[string]bool) uint64 {
	var h uint64
	for p, ok := range open {
		if ok {
			h ^= maphash.String(openSeed, p)
		}
	}
	return h
}

// groupRows returns the visible rows of the grouped key view, rebuilding the tree only when the keys or separator change
// and the rows only when the open groups change too.
func (m Model) groupRows() []groupRow {
	c, open := m.groupMemo, openPrint(m.groupOpen)
	if c == nil {
		return flattenGroups(buildGroupTree(m.Keys, m.groupSep), m.groupOpen, "", 0, nil)
	}
	if c.tree == nil || c.sep != m.groupSep || len(c.keys) != len(m.Keys) || len(m.Keys) > 0 && &c.keys[0] != &m.Keys[0] {
		*c = groupCache{keys: m.Keys, sep: m.groupSep, tree: buildGroupTree(m.Keys, m.groupSep)}
	}
	if c.rows == nil || c.open != open {
		c.rows, c.open = flattenGroups(c.tree, m.groupOpen, "", 0, nil), open
	}
	return c.rows
}

// enterGroupView switches the key list to the grouped tree with every group collapsed.
func (m *Model) enterGroupView() {
	m.groupView = true
	if m.groupSep == "" {
		m.groupSep = detectSeparator(m.Keys)
	}
	m.groupOpen = map[string]bool{}
	m.groupMemo = &groupCache{}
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
			return m.openGroup(row.path, row.glob)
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
			return m.openGroup(row.path, row.glob)
		}
	}
	if len(rows) > 0 && !row.group {
		m.SelectedKeyIdx = row.keyIdx
		return m, nil, false
	}
	return m, nil, !groupSafeKeys[key]
}

// openGroup expands the group at path and, while the scan is incomplete, loads every key under it.
func (m Model) openGroup(path, glob string) (Model, tea.Cmd, bool) {
	m.groupOpen[path] = true
	if m.KeyCursor == 0 || (m.KeyPattern != "" && m.KeyPattern != "*") {
		return m, nil, true
	}
	load, gen := m.Cmds.LoadGroupKeys(glob, glob+globEscaper.Replace(m.groupSep)+"*"), m.keysGen
	return m, func() tea.Msg {
		msg := load()
		if g, ok := msg.(types.GroupKeysLoadedMsg); ok {
			g.Gen = gen
			msg = g
		}
		return msg
	}, true
}

// moveGroup selects row i, syncing the list selection and preview when it is a key.
func (m Model) moveGroup(rows []groupRow, i int) (Model, tea.Cmd, bool) {
	if len(rows) == 0 {
		return m, nil, true
	}
	m.groupIdx = min(max(i, 0), len(rows)-1)
	if r := rows[m.groupIdx]; !r.group {
		m.SelectedKeyIdx = r.keyIdx
		return m, m.settleKeyPreview(), true
	}
	return m, nil, true
}

// buildGroupRows renders up to visible rows of the grouped key tree in the list columns.
func (m Model) buildGroupRows(keyWidth, typeWidth, visible int) string {
	var b strings.Builder
	rows := m.groupRows()
	sep := m.keySep()
	sel, start, end := windowRange(m.groupIdx, len(rows), visible)
	for i := start; i < end; i++ {
		r := rows[i]
		name, icon, tail := escapeControl(r.name), "", ""
		if r.group {
			icon = "▸ "
			if r.open {
				icon = "▾ "
			}
			tail = fmt.Sprintf("  %d", r.count)
			if r.ids > 0 {
				tail = fmt.Sprintf("  %d × %s", r.ids, r.kinds)
				if r.kinds == "" {
					tail = fmt.Sprintf("  %d ids", r.ids)
				}
			}
		}
		width := max(keyWidth-utf8.RuneCountInString(r.guide)-utf8.RuneCountInString(tail), 4)
		label := truncateRunes(icon+name, width)
		cut, ell := label[len(icon):], ""
		if label != icon+name {
			cut, ell = strings.TrimSuffix(cut, "…"), "…"
		}
		pad := strings.Repeat(" ", max(keyWidth-utf8.RuneCountInString(r.guide+label+tail), 0))
		nameStyle, iconPart, color := normalStyle, "", ""
		if r.ids > 0 {
			color = idColor
		}
		if r.group {
			first, _, _ := strings.Cut(name, sep)
			iconColor := color
			if iconColor == "" {
				iconColor = segmentColor(first)
			}
			nameStyle = keyStyle
			iconPart = keyStyle.Foreground(lipgloss.Color(iconColor)).Render(icon)
		}
		if i == sel {
			b.WriteString(selectedStyle.Render("▶ "+r.guide+icon) + paintKey(nameStyle, name, cut, sep, color, true) + selectedStyle.Render(ell+tail+pad))
		} else {
			b.WriteString("  " + dimStyle.Render(r.guide) + iconPart + paintKey(nameStyle, name, cut, sep, color, false) + normalStyle.Render(ell) + dimStyle.Render(tail) + pad)
		}
		if !r.group {
			key := m.Keys[r.keyIdx]
			b.WriteString("  " + getTypeStyle(key.Type).Render(fmt.Sprintf("%-*s", typeWidth, key.Type)) + "  " + dimStyle.Render(shortTTL(key)))
		}
		b.WriteString("\n")
	}
	return b.String()
}
