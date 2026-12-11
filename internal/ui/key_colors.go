package ui

import (
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"charm.land/lipgloss/v2"
	"github.com/davidbudnick/redis-tui/internal/types"
)

// idPalette is the rainbow of 256-color codes that id groups cycle through: red, orange, yellow, green, teal, blue, violet, magenta.
var idPalette = []string{"203", "208", "220", "113", "44", "75", "141", "207"}

// keyColorCache holds the folded id spans and palette slot of every key for one key slice and separator.
type keyColorCache struct {
	keys  []types.RedisKey
	sep   string
	spans [][][2]int
	slots []int
}

// reset drops the cached spans so the next keyColors call rebuilds them.
func (c *keyColorCache) reset() {
	if c != nil {
		*c = keyColorCache{}
	}
}

// keyPiece is a run of escaped key text, flagged when it is a folded id.
type keyPiece struct {
	text string
	id   bool
}

// buildKeyColors finds the byte spans of each key's folded ids and gives each placeholder path a palette slot in sorted order, -1 for keys without ids.
func buildKeyColors(keys []types.RedisKey, sep string) ([][][2]int, []int) {
	parts, folded, _ := foldIDs(keys, sep)
	spans, slots, paths := make([][][2]int, len(keys)), make([]int, len(keys)), make([]string, len(keys))
	order := map[string]int{}
	for i, k := range keys {
		slots[i] = -1
		if len(folded[i]) == 0 {
			continue
		}
		off, j := 0, 0
		for d, seg := range strings.Split(k.Key, sep) {
			if j < len(folded[i]) && seg == folded[i][j] && parts[i][d] == idPlaceholder(seg) {
				spans[i] = append(spans[i], [2]int{off, off + len(seg)})
				j++
			}
			off += len(seg) + len(sep)
		}
		paths[i] = strings.Join(parts[i], sep)
		order[paths[i]] = 0
	}
	for n, p := range slices.Sorted(maps.Keys(order)) {
		order[p] = n % len(idPalette)
	}
	for i := range keys {
		if len(folded[i]) > 0 {
			slots[i] = order[paths[i]]
		}
	}
	return spans, slots
}

// idSep returns the grouping separator, detecting it from the keys when none is chosen yet.
func (m Model) idSep() string {
	if m.groupSep != "" {
		return m.groupSep
	}
	return detectSeparator(m.Keys)
}

// keyColors returns the id spans and palette slots of m.Keys, rebuilding them only when the keys or separator change.
func (m Model) keyColors() ([][][2]int, []int) {
	c := m.idMemo
	if c == nil {
		return buildKeyColors(m.Keys, m.idSep())
	}
	if c.spans == nil || c.sep != m.groupSep || len(c.keys) != len(m.Keys) || len(m.Keys) > 0 && &c.keys[0] != &m.Keys[0] {
		*c = keyColorCache{keys: m.Keys, sep: m.groupSep}
		c.spans, c.slots = buildKeyColors(m.Keys, m.idSep())
	}
	return c.spans, c.slots
}

// keyPieces splits key at its id spans into escaped runs, led by the plain lead text.
func keyPieces(lead, key string, spans [][2]int) []keyPiece {
	out := []keyPiece{{text: escapeControl(lead)}}
	at := 0
	for _, s := range spans {
		out = append(out, keyPiece{text: escapeControl(key[at:s[0]])}, keyPiece{text: escapeControl(key[s[0]:s[1]]), id: true})
		at = s[1]
	}
	return append(out, keyPiece{text: escapeControl(key[at:])})
}

// pieceLen measures text in runes or bytes.
func pieceLen(text string, runes bool) int {
	if runes {
		return utf8.RuneCountInString(text)
	}
	return len(text)
}

// clipPieces keeps the first keep units of pieces and appends tail as plain text.
func clipPieces(pieces []keyPiece, keep int, runes bool, tail string) []keyPiece {
	out := make([]keyPiece, 0, len(pieces)+1)
	for _, p := range pieces {
		if n := pieceLen(p.text, runes); n < keep {
			keep -= n
			out = append(out, p)
			continue
		}
		if runes {
			p.text = string([]rune(p.text)[:keep])
		} else {
			p.text = p.text[:keep]
		}
		out = append(out, p)
		break
	}
	return append(out, keyPiece{text: tail})
}

// groupIDStyle returns the style for a key's id runs, underlined on the selected row and colored by slot elsewhere.
func groupIDStyle(slot int, selected bool) lipgloss.Style {
	if selected {
		return selectedStyle.Underline(true)
	}
	return lipgloss.NewStyle().Foreground(lipgloss.Color(idPalette[slot]))
}

// styledKey renders lead+key cut to width with tail, its id runs styled by slot, and returns the plain text it shows.
func styledKey(lead, key string, spans [][2]int, slot, width int, runes bool, tail string, selected bool) (string, string) {
	pieces := keyPieces(lead, key, spans)
	var plain strings.Builder
	for _, p := range pieces {
		plain.WriteString(p.text)
	}
	if pieceLen(plain.String(), runes) > width {
		pieces = clipPieces(pieces, width-utf8.RuneCountInString(tail), runes, tail)
		plain.Reset()
		for _, p := range pieces {
			plain.WriteString(p.text)
		}
	}
	base, id := normalStyle, groupIDStyle(slot, selected)
	if selected {
		base = selectedStyle
	}
	var b strings.Builder
	for _, p := range pieces {
		switch {
		case p.text == "":
		case p.id:
			b.WriteString(id.Render(p.text))
		default:
			b.WriteString(base.Render(p.text))
		}
	}
	return b.String(), plain.String()
}

// flatKeyCell renders key i of the flat list padded to width with its ids colored; ok is false when the key has no folded id.
func flatKeyCell(key string, spans [][2]int, slot, width int, selected bool) (string, bool) {
	if slot < 0 {
		return "", false
	}
	out, plain := styledKey("", key, spans, slot, width, false, "...", selected)
	pad := strings.Repeat(" ", max(width-utf8.RuneCountInString(plain), 0))
	if selected {
		return out + selectedStyle.Render(pad), true
	}
	return out + pad, true
}

// groupLeafLabel renders a grouped leaf whose name ends in its key with the key's ids colored; ok is false for groups and keys without ids.
func groupLeafLabel(r groupRow, keys []types.RedisKey, spans [][][2]int, slots []int, width int, selected bool) (string, string, bool) {
	if r.group || slots[r.keyIdx] < 0 || !strings.HasSuffix(r.name, keys[r.keyIdx].Key) {
		return "", "", false
	}
	key := keys[r.keyIdx].Key
	out, plain := styledKey(r.name[:len(r.name)-len(key)], key, spans[r.keyIdx], slots[r.keyIdx], width, true, "…", selected)
	return out, plain, true
}
