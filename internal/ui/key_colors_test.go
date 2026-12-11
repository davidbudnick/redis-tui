package ui

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/davidbudnick/redis-tui/internal/types"
)

// sgrPattern matches one ANSI style sequence.
var sgrPattern = regexp.MustCompile("\x1b\\[[0-9;:]*m")

// plainText strips ANSI style sequences from s.
func plainText(s string) string {
	return sgrPattern.ReplaceAllString(s, "")
}

// idKeys returns n keys of the form prefix:<id>:suffix with distinct numeric ids starting at base.
func idKeys(prefix, suffix string, base, n int) []string {
	out := make([]string, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, fmt.Sprintf("%s:%d:%s", prefix, base+i, suffix))
	}
	return out
}

// redisKeys wraps names as hash keys.
func redisKeys(names ...string) []types.RedisKey {
	out := make([]types.RedisKey, 0, len(names))
	for _, n := range names {
		out = append(out, types.RedisKey{Key: n, Type: types.KeyTypeHash})
	}
	return out
}

// paletteCode is the SGR fragment lipgloss writes for palette slot i.
func paletteCode(i int) string {
	return "38;5;" + idPalette[i] + "m"
}

// hasRainbow reports whether s carries any palette color.
func hasRainbow(s string) bool {
	for i := range idPalette {
		if strings.Contains(s, paletteCode(i)) {
			return true
		}
	}
	return false
}

// painted renders text in base colored by palette slot.
func painted(base lipgloss.Style, slot int, text string) string {
	return base.Foreground(lipgloss.Color(idPalette[slot])).Render(text)
}

// mixedKeys are two user groups sharing one id folder, one order group, and a folder with no folded keys.
func mixedKeys() []string {
	out := append(idKeys("user", "profile", 1, minIDSiblings), idKeys("user", "settings", 1, minIDSiblings)...)
	out = append(out, idKeys("order", "items", 500, minIDSiblings)...)
	return append(out, "misc:a:x", "misc:b:y", "config")
}

func TestBuildKeyColors(t *testing.T) {
	var wrap []string
	for _, p := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i"} {
		wrap = append(wrap, idKeys(p, "v", 100, minIDSiblings)...)
	}
	var shared []string
	for g := 0; g < 9; g++ {
		shared = append(shared, idKeys("p", fmt.Sprintf("s%d", g), 1, minIDSiblings)...)
	}
	tests := []struct {
		name    string
		keys    []string
		sep     string
		slots   map[int]int
		folders map[string]int
	}{
		{
			name:    "groups share colors and folders take their one group",
			keys:    mixedKeys(),
			sep:     ":",
			slots:   map[int]int{0: 1, 9: 1, 10: 2, 20: 0, 29: 0, 30: -1, 32: -1},
			folders: map[string]int{"user": -1, "user:<id>": -1, "user:<id>:profile": 1, "user:<id>:settings": 2, "order": 0, "order:<id>": 0, "order:<id>:items": 0, "misc": absentSlot, "config": absentSlot},
		},
		{
			name:    "palette wraps when groups outnumber it",
			keys:    wrap,
			sep:     ":",
			slots:   map[int]int{0: 0, 70: 7, 80: 0},
			folders: map[string]int{"a": 0, "h": 7, "i": 0, "i:<id>:v": 0},
		},
		{
			name:    "folder mixing groups that wrap to one slot stays plain",
			keys:    shared,
			sep:     ":",
			slots:   map[int]int{0: 0, 80: 0},
			folders: map[string]int{"p": -1, "p:<id>": -1, "p:<id>:s0": 0, "p:<id>:s8": 0},
		},
		{
			name:    "multi-byte separator",
			keys:    strings.Split(strings.ReplaceAll(strings.Join(idKeys("a", "c", 1, minIDSiblings), ","), ":", "::"), ","),
			sep:     "::",
			slots:   map[int]int{0: 0},
			folders: map[string]int{"a": 0, "a::<id>": 0, "a::<id>::c": 0},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			slots, folders := buildKeyColors(redisKeys(tt.keys...), tt.sep)
			for i, want := range tt.slots {
				if slots[i] != want {
					t.Errorf("slot[%d] = %d, want %d", i, slots[i], want)
				}
			}
			for p, want := range tt.folders {
				got, ok := folders[p]
				if !ok {
					got = absentSlot
				}
				if got != want {
					t.Errorf("folder %q = %d, want %d", p, got, want)
				}
			}
		})
	}
}

// absentSlot marks a folder path that must not be in the folder map.
const absentSlot = -99

func TestFlatKeyCell(t *testing.T) {
	key := "user:12345:profile"
	long := escapeControl("user:12345:" + strings.Repeat("é", 40))[:27] + "..."
	tests := []struct {
		name     string
		text     string
		slot     int
		width    int
		selected bool
		ok       bool
		pad      int
	}{
		{name: "no ids", text: "config", slot: -1, width: 20},
		{name: "whole name colored", text: key, slot: 3, width: 24, ok: true, pad: 6},
		{name: "selected", text: key, slot: 3, width: 24, selected: true, ok: true, pad: 6},
		{name: "truncated by bytes", text: long, slot: 2, width: 30, ok: true, pad: 30 - len([]rune(long))},
		{name: "escaped control", text: escapeControl("a\tb:12345:c"), slot: 1, width: 20, ok: true, pad: 8},
		{name: "no room to pad", text: key, slot: 5, width: 10, ok: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := flatKeyCell(tt.text, tt.slot, tt.width, tt.selected)
			if ok != tt.ok {
				t.Fatalf("ok = %v, want %v", ok, tt.ok)
			}
			if !ok {
				return
			}
			pad := strings.Repeat(" ", tt.pad)
			want := painted(normalStyle, tt.slot, tt.text) + pad
			if tt.selected {
				want = selectedStyle.Underline(true).Render(tt.text) + selectedStyle.Render(pad)
			}
			if got != want {
				t.Errorf("cell = %q, want %q", got, want)
			}
			if tt.selected && hasRainbow(got) {
				t.Errorf("selected cell carries a rainbow color: %q", got)
			}
		})
	}
}

func TestKeyListRowsColored(t *testing.T) {
	long := strings.Repeat("x", 45)
	names := append(append(idKeys("user", "profile", 1, minIDSiblings), idKeys("order", "items", 500, minIDSiblings)...), "config")
	names = append(names, idKeys(long, "v", 1, minIDSiblings)...)
	tests := []struct {
		name   string
		render func(m Model) string
		width  int
		old    func(name string, selected bool) string
	}{
		{
			name:   "width aware",
			render: func(m Model) string { return m.buildKeysListPanel(100) },
			width:  76,
			old: func(name string, selected bool) string {
				if selected {
					return selectedStyle.Render("▶ ") + selectedStyle.Render(fmt.Sprintf("%-76s", name))
				}
				return "  " + normalStyle.Render(fmt.Sprintf("%-76s", name))
			},
		},
		{
			name:   "narrow",
			render: func(m Model) string { return m.viewKeysListOnly() },
			width:  40,
			old: func(name string, selected bool) string {
				if selected {
					return selectedStyle.Render("▶ " + fmt.Sprintf("%-40s %-12s %-15s", name, types.KeyTypeHash, "∞"))
				}
				return normalStyle.Render("  ") + fmt.Sprintf("%-40s ", name)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := groupModel(t, names...)
			m.Height = 80
			slots, _ := m.keyColors()
			if slots[0] == slots[minIDSiblings] {
				t.Fatalf("neighbouring groups share slot %d", slots[0])
			}
			for _, sel := range []int{20, 0} {
				m.SelectedKeyIdx = sel
				out := tt.render(m)
				for i, k := range m.Keys {
					text := escapeControl(k.Key)
					if len(text) > tt.width {
						text = text[:tt.width-3] + "..."
					}
					want := painted(normalStyle, max(slots[i], 0), text)
					switch {
					case slots[i] < 0:
						want = tt.old(text, i == sel)
					case i == sel:
						want = selectedStyle.Underline(true).Render(text)
					}
					if !strings.Contains(out, want) {
						t.Errorf("sel %d: key %q rendered wrong, want %q in:\n%s", sel, k.Key, want, out)
					}
				}
				for _, line := range strings.Split(out, "\n") {
					if strings.Contains(line, "▶") && hasRainbow(line) {
						t.Errorf("selected row carries a rainbow color: %q", line)
					}
				}
			}
		})
	}
}

func TestGroupRowsColored(t *testing.T) {
	var lead []string
	for i := 1; i <= minIDSiblings; i++ {
		lead = append(lead, fmt.Sprintf("q:%d:s%d", i, i))
	}
	tests := []struct {
		name     string
		keys     []string
		open     []string
		keyWidth int
		folders  map[string]int
	}{
		{
			name:     "single and mixed group folders",
			keys:     mixedKeys(),
			open:     []string{"user", "user:<id>", "user:<id>:profile", "user:<id>:settings", "order", "order:<id>", "order:<id>:items", "misc"},
			keyWidth: 60,
			folders:  map[string]int{"user": -1, "user:<id>": -1, "user:<id>:profile": 1, "user:<id>:settings": 2, "order": 0, "order:<id>": 0, "order:<id>:items": 0, "misc": -1},
		},
		{
			name:     "collapsed leads and truncation",
			keys:     lead,
			open:     []string{"q", "q:<id>"},
			keyWidth: 14,
			folders:  map[string]int{"q": -1, "q:<id>": -1},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := groupModel(t, tt.keys...)
			m.Height = 80
			m.SelectedKeyIdx = len(m.Keys) - 1
			flat := m.buildKeysListPanel(200)
			m.enterGroupView()
			for _, p := range tt.open {
				m.groupOpen[p] = true
			}
			rows := m.groupRows()
			slots, _ := m.keyColors()
			for sel := range rows {
				m.groupIdx = sel
				lines := strings.Split(m.buildGroupRows(tt.keyWidth, 12, 100), "\n")
				for i, r := range rows {
					line := lines[i]
					label, tail, base, slot := escapeControl(r.name), "", normalStyle, -1
					if r.group {
						icon := "▸ "
						if r.open {
							icon = "▾ "
						}
						label, base = icon+label, keyStyle
						tail = fmt.Sprintf("  %d", r.count)
						if r.ids > 0 {
							tail = fmt.Sprintf("  %d × %s", r.ids, r.kinds)
							if r.kinds == "" {
								tail = fmt.Sprintf("  %d ids", r.ids)
							}
						}
						want, ok := tt.folders[r.path]
						if !ok {
							t.Fatalf("no expectation for folder %q", r.path)
						}
						slot = want
					} else {
						slot = slots[r.keyIdx]
						if slot >= 0 && r.keyIdx != len(m.Keys)-1 && !strings.Contains(flat, painted(normalStyle, slot, escapeControl(m.Keys[r.keyIdx].Key))) {
							t.Errorf("flat list does not use leaf color %d for %q", slot, m.Keys[r.keyIdx].Key)
						}
					}
					label = truncateRunes(label, max(tt.keyWidth-len([]rune(r.guide))-len([]rune(tail)), 4))
					pad := strings.Repeat(" ", max(tt.keyWidth-len([]rune(r.guide+label+tail)), 0))
					var want string
					switch {
					case i == sel && slot >= 0:
						want = selectedStyle.Render("▶ "+r.guide) + selectedStyle.Underline(true).Render(label) + selectedStyle.Render(tail+pad)
					case i == sel:
						want = selectedStyle.Render("▶ " + r.guide + label + tail + pad)
					case slot >= 0:
						want = "  " + dimStyle.Render(r.guide) + painted(base, slot, label) + dimStyle.Render(tail) + pad
					default:
						want = "  " + dimStyle.Render(r.guide) + base.Render(label) + dimStyle.Render(tail) + pad
					}
					if !strings.HasPrefix(line, want) {
						t.Errorf("sel %d row %q:\n got %q\nwant %q", sel, r.path, line, want)
					}
					if i == sel && hasRainbow(line) {
						t.Errorf("selected row carries a rainbow color: %q", line)
					}
					if slot < 0 && hasRainbow(line) {
						t.Errorf("uncolored row %q carries a rainbow color: %q", r.path, line)
					}
				}
			}
			if tt.keyWidth == 14 && !strings.Contains(plainText(m.buildGroupRows(tt.keyWidth, 12, 100)), "…") {
				t.Errorf("expected truncated leaves")
			}
		})
	}
}

func TestKeyColorsCache(t *testing.T) {
	m := groupModel(t, idKeys("user", "profile", 1, minIDSiblings)...)
	slots, folders := m.keyColors()
	again, againFolders := m.keyColors()
	if &slots[0] != &again[0] || fmt.Sprintf("%p", folders) != fmt.Sprintf("%p", againFolders) {
		t.Errorf("keyColors rebuilt for unchanged keys")
	}
	m.groupSep = "/"
	if s, f := m.keyColors(); &s[0] == &slots[0] || s[0] != -1 || len(f) != 0 {
		t.Errorf("separator change should rebuild without ids, slots=%v folders=%v", s, f)
	}
	m.groupSep = ""
	m.idMemo.reset()
	if m.idMemo.slots != nil || m.idMemo.folders != nil {
		t.Errorf("reset kept slots")
	}
	slots, _ = m.keyColors()
	m.Keys = append([]types.RedisKey(nil), m.Keys...)
	if s, _ := m.keyColors(); &s[0] == &slots[0] {
		t.Errorf("new key slice should rebuild")
	}
	m.Keys[0].Key = "renamed"
	m.SortBy = "name"
	m.sortKeys()
	if m.idMemo.slots != nil {
		t.Errorf("sorting should reset the color cache")
	}
	var nilCache *keyColorCache
	nilCache.reset()
	m.idMemo = nil
	if s, _ := m.keyColors(); len(s) != len(m.Keys) {
		t.Errorf("uncached keyColors slots = %v", s)
	}
}
