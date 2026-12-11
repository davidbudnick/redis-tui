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

// keyColorCache holds the palette slot of every key and of every tree folder over folded keys for one key slice and separator.
type keyColorCache struct {
	keys    []types.RedisKey
	sep     string
	slots   []int
	folders map[string]int
}

// reset drops the cached slots so the next keyColors call rebuilds them.
func (c *keyColorCache) reset() {
	if c != nil {
		*c = keyColorCache{}
	}
}

// buildKeyColors gives each placeholder path a palette slot in sorted order, -1 for keys without ids, and maps each tree folder
// path over folded keys to the slot of its one group, or -1 when its folded keys span several groups.
func buildKeyColors(keys []types.RedisKey, sep string) ([]int, map[string]int) {
	parts, folded, _ := foldIDs(keys, sep)
	slots, paths := make([]int, len(keys)), make([]string, len(keys))
	order := map[string]int{}
	for i := range keys {
		slots[i] = -1
		if len(folded[i]) > 0 {
			paths[i] = strings.Join(parts[i], sep)
			order[paths[i]] = 0
		}
	}
	for n, p := range slices.Sorted(maps.Keys(order)) {
		order[p] = n
	}
	folders := map[string]int{}
	for i := range keys {
		if len(folded[i]) == 0 {
			continue
		}
		g, path := order[paths[i]], ""
		slots[i] = g % len(idPalette)
		for _, part := range parts[i] {
			path = joinPath(path, part, sep)
			if s, ok := folders[path]; !ok {
				folders[path] = g
			} else if s != g {
				folders[path] = -1
			}
		}
	}
	for p, g := range folders {
		if g >= 0 {
			folders[p] = g % len(idPalette)
		}
	}
	return slots, folders
}

// idSep returns the grouping separator, detecting it from the keys when none is chosen yet.
func (m Model) idSep() string {
	if m.groupSep != "" {
		return m.groupSep
	}
	return detectSeparator(m.Keys)
}

// keyColors returns the key and folder palette slots of m.Keys, rebuilding them only when the keys or separator change.
func (m Model) keyColors() ([]int, map[string]int) {
	c := m.idMemo
	if c == nil {
		return buildKeyColors(m.Keys, m.idSep())
	}
	if c.slots == nil || c.sep != m.groupSep || len(c.keys) != len(m.Keys) || len(m.Keys) > 0 && &c.keys[0] != &m.Keys[0] {
		*c = keyColorCache{keys: m.Keys, sep: m.groupSep}
		c.slots, c.folders = buildKeyColors(m.Keys, m.idSep())
	}
	return c.slots, c.folders
}

// keyColorStyle returns base colored by slot, or the selection style underlined on the selected row.
func keyColorStyle(base lipgloss.Style, slot int, selected bool) lipgloss.Style {
	if selected {
		return selectedStyle.Underline(true)
	}
	return base.Foreground(lipgloss.Color(idPalette[slot]))
}

// flatKeyCell renders the shown key name padded to width in its group color; ok is false when the key has no folded id.
func flatKeyCell(name string, slot, width int, selected bool) (string, bool) {
	if slot < 0 {
		return "", false
	}
	cell := keyColorStyle(normalStyle, slot, selected).Render(name)
	pad := strings.Repeat(" ", max(width-utf8.RuneCountInString(name), 0))
	if selected {
		return cell + selectedStyle.Render(pad), true
	}
	return cell + pad, true
}
