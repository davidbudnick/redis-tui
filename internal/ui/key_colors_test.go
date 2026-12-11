package ui

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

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

func TestBuildKeyColors(t *testing.T) {
	var wrap []string
	for _, p := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i"} {
		wrap = append(wrap, idKeys(p, "v", 100, minIDSiblings)...)
	}
	tests := []struct {
		name  string
		keys  []string
		sep   string
		check func(t *testing.T, keys []types.RedisKey, spans [][][2]int, slots []int)
	}{
		{
			name: "same group shares a color and neighbours differ",
			keys: append(append(idKeys("user", "profile", 1, minIDSiblings), idKeys("order", "items", 500, minIDSiblings)...), "config"),
			sep:  ":",
			check: func(t *testing.T, keys []types.RedisKey, spans [][][2]int, slots []int) {
				for i := 1; i < minIDSiblings; i++ {
					if slots[i] != slots[0] || slots[minIDSiblings+i] != slots[minIDSiblings] {
						t.Errorf("keys in one group got different slots: %v", slots)
					}
				}
				if slots[0] != 1 || slots[minIDSiblings] != 0 {
					t.Errorf("slots follow sorted paths, got user=%d order=%d", slots[0], slots[minIDSiblings])
				}
				if s := spans[0]; len(s) != 1 || keys[0].Key[s[0][0]:s[0][1]] != "1" {
					t.Errorf("user span = %v", s)
				}
				if last := len(keys) - 1; slots[last] != -1 || spans[last] != nil {
					t.Errorf("key without ids got slot %d spans %v", slots[last], spans[last])
				}
			},
		},
		{
			name: "palette wraps when groups outnumber it",
			keys: wrap,
			sep:  ":",
			check: func(t *testing.T, _ []types.RedisKey, _ [][][2]int, slots []int) {
				for g := 0; g < 9; g++ {
					if want := g % len(idPalette); slots[g*minIDSiblings] != want {
						t.Errorf("group %d slot = %d, want %d", g, slots[g*minIDSiblings], want)
					}
				}
			},
		},
		{
			name: "unfolded id-like segment stays plain",
			keys: idKeys("7:x", "y", 20, minIDSiblings),
			sep:  ":",
			check: func(t *testing.T, keys []types.RedisKey, spans [][][2]int, _ []int) {
				if s := spans[3]; len(s) != 1 || keys[3].Key[s[0][0]:s[0][1]] != "23" {
					t.Errorf("spans = %v", s)
				}
			},
		},
		{
			name: "multi-byte separator offsets",
			keys: strings.Split(strings.ReplaceAll(strings.Join(idKeys("a", "c", 1, minIDSiblings), ","), ":", "::"), ","),
			sep:  "::",
			check: func(t *testing.T, keys []types.RedisKey, spans [][][2]int, _ []int) {
				if s := spans[0]; len(s) != 1 || keys[0].Key[s[0][0]:s[0][1]] != "1" {
					t.Errorf("spans = %v", s)
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			keys := redisKeys(tt.keys...)
			spans, slots := buildKeyColors(keys, tt.sep)
			tt.check(t, keys, spans, slots)
		})
	}
}

func TestFlatKeyCell(t *testing.T) {
	key := "user:12345:profile"
	spans := [][2]int{{5, 10}}
	long := "user:12345:" + strings.Repeat("é", 40)
	tests := []struct {
		name      string
		key       string
		slot      int
		width     int
		selected  bool
		ok        bool
		wantPlain string
		color     bool
	}{
		{name: "no ids", key: "config", slot: -1, width: 20},
		{name: "colored", key: key, slot: 3, width: 24, ok: true, wantPlain: key + "      ", color: true},
		{name: "selected", key: key, slot: 3, width: 24, selected: true, ok: true, wantPlain: key + "      "},
		{name: "truncated plain tail", key: long, slot: 2, width: 30, ok: true, wantPlain: escapeControl(long)[:27] + "..." + strings.Repeat(" ", 30-len([]rune(escapeControl(long)[:27]))-3), color: true},
		{name: "truncated inside id", key: key, slot: 2, width: 10, ok: true, wantPlain: "user:12...", color: true},
		{name: "escaped control", key: "a\tb:12345:c", slot: 1, width: 20, ok: true, wantPlain: `a\tb:12345:c` + strings.Repeat(" ", 8), color: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sp := spans
			if tt.key == "a\tb:12345:c" {
				sp = [][2]int{{4, 9}}
			}
			got, ok := flatKeyCell(tt.key, sp, tt.slot, tt.width, tt.selected)
			if ok != tt.ok {
				t.Fatalf("ok = %v, want %v", ok, tt.ok)
			}
			if !ok {
				return
			}
			if p := plainText(got); p != tt.wantPlain {
				t.Errorf("plain = %q, want %q", p, tt.wantPlain)
			}
			if has := strings.Contains(got, paletteCode(tt.slot)); has != tt.color {
				t.Errorf("palette color present = %v, want %v: %q", has, tt.color, got)
			}
			if tt.selected {
				for i := range idPalette {
					if strings.Contains(got, paletteCode(i)) {
						t.Errorf("selected row carries rainbow color %d: %q", i, got)
					}
				}
				if !strings.Contains(got, selectedStyle.Underline(true).Render("12345")) {
					t.Errorf("selected id not underlined: %q", got)
				}
			}
			if !tt.selected && strings.HasSuffix(tt.wantPlain, " ") && !strings.HasSuffix(got, " ") {
				t.Errorf("padding should sit outside the styles: %q", got)
			}
		})
	}
}

func TestKeyListRowsColored(t *testing.T) {
	names := append(append(idKeys("user", "profile", 1, minIDSiblings), idKeys("order", "items", 500, minIDSiblings)...), "config")
	tests := []struct {
		name   string
		render func(m Model) string
		width  int
	}{
		{name: "width aware", render: func(m Model) string { return m.buildKeysListPanel(100) }, width: 76},
		{name: "narrow", render: func(m Model) string { return m.viewKeysListOnly() }, width: 40},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := groupModel(t, names...)
			m.Height = 60
			m.SelectedKeyIdx = len(names) - 1
			out := tt.render(m)
			if !strings.Contains(out, paletteCode(1)) || !strings.Contains(out, paletteCode(0)) {
				t.Errorf("rows missing group colors:\n%s", out)
			}
			for _, line := range strings.Split(out, "\n") {
				if strings.Contains(line, "user:") && !strings.Contains(line, paletteCode(1)) || strings.Contains(line, "order:") && !strings.Contains(line, paletteCode(0)) {
					t.Errorf("row colored with the wrong group: %q", line)
				}
			}
			selected := selectedStyle.Render("▶ " + fmt.Sprintf("%-40s %-12s %-15s", "config", types.KeyTypeHash, "∞"))
			if tt.width != 40 {
				selected = selectedStyle.Render(fmt.Sprintf("%-*s", tt.width, "config"))
			}
			if !strings.Contains(out, selected) {
				t.Errorf("selected key without ids changed:\n%s", out)
			}
			m.SelectedKeyIdx = 0
			out = tt.render(m)
			if tt.width == 40 {
				if !strings.Contains(out, normalStyle.Render("  ")+fmt.Sprintf("%-40s ", "config")) {
					t.Errorf("plain key without ids changed:\n%s", out)
				}
			} else if !strings.Contains(out, normalStyle.Render(fmt.Sprintf("%-*s", tt.width, "config"))) {
				t.Errorf("plain key without ids changed:\n%s", out)
			}
			first := strings.Split(out, "\n")
			for _, line := range first {
				if strings.Contains(line, "user:1:profile") && strings.Contains(line, paletteCode(1)) {
					t.Errorf("selected row carries a rainbow color: %q", line)
				}
			}
			if !strings.Contains(plainText(out), "▶ user:1:profile") {
				t.Errorf("selected row lost its key text:\n%s", plainText(out))
			}
		})
	}
}

func TestGroupLeavesMatchFlatColors(t *testing.T) {
	m := groupModel(t, append(idKeys("user", "profile", 1, minIDSiblings), idKeys("order", "items", 500, minIDSiblings)...)...)
	m.enterGroupView()
	for _, p := range []string{"user", "user:<id>", "user:<id>:profile", "order", "order:<id>", "order:<id>:items"} {
		m.groupOpen[p] = true
	}
	m.Height = 80
	out := m.buildKeysListPanel(100)
	for _, line := range strings.Split(out, "\n") {
		switch {
		case strings.Contains(line, "▶"):
			if !strings.Contains(plainText(line), "order") {
				t.Errorf("selected row text: %q", plainText(line))
			}
		case strings.Contains(line, "user:1"):
			if !strings.Contains(line, paletteCode(1)) {
				t.Errorf("user leaf not in its flat color: %q", line)
			}
		case strings.Contains(line, "order:5"):
			if !strings.Contains(line, paletteCode(0)) {
				t.Errorf("order leaf not in its flat color: %q", line)
			}
		case strings.Contains(line, "<id>"):
			if strings.Contains(line, paletteCode(0)) || strings.Contains(line, paletteCode(1)) {
				t.Errorf("group row colored: %q", line)
			}
		}
	}
	rows := m.groupRows()
	for i, r := range rows {
		if !r.group {
			m.groupIdx = i
			break
		}
	}
	out = m.buildKeysListPanel(100)
	if !strings.Contains(out, selectedStyle.Underline(true).Render("500")) {
		t.Errorf("selected grouped leaf id not underlined:\n%s", out)
	}
}

func TestGroupLeafLabel(t *testing.T) {
	keys := redisKeys("user:12345:profile", "plain")
	spans := [][][2]int{{{5, 10}}, nil}
	slots := []int{4, -1}
	tests := []struct {
		name      string
		row       groupRow
		width     int
		ok        bool
		wantPlain string
	}{
		{name: "group row", row: groupRow{group: true, keyIdx: -1}},
		{name: "key without ids", row: groupRow{name: "plain", keyIdx: 1}, width: 20},
		{name: "name without key", row: groupRow{name: "12345", keyIdx: 0}, width: 20},
		{name: "full key", row: groupRow{name: "user:12345:profile", keyIdx: 0}, width: 30, ok: true, wantPlain: "user:12345:profile"},
		{name: "collapsed lead", row: groupRow{name: "x:user:12345:profile", keyIdx: 0}, width: 30, ok: true, wantPlain: "x:user:12345:profile"},
		{name: "truncated", row: groupRow{name: "user:12345:profile", keyIdx: 0}, width: 8, ok: true, wantPlain: "user:12…"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, plain, ok := groupLeafLabel(tt.row, keys, spans, slots, tt.width, false)
			if ok != tt.ok || plain != tt.wantPlain {
				t.Fatalf("got ok=%v plain=%q, want ok=%v plain=%q", ok, plain, tt.ok, tt.wantPlain)
			}
			if ok && (plainText(got) != plain || !strings.Contains(got, paletteCode(4))) {
				t.Errorf("rendered = %q", got)
			}
			if ok && plain != truncateRunes(tt.row.name, tt.width) {
				t.Errorf("plain %q differs from truncateRunes", plain)
			}
		})
	}
}

func TestKeyColorsCache(t *testing.T) {
	m := groupModel(t, idKeys("user", "profile", 1, minIDSiblings)...)
	spans, _ := m.keyColors()
	again, _ := m.keyColors()
	if &spans[0] != &again[0] {
		t.Errorf("keyColors rebuilt for unchanged keys")
	}
	m.groupSep = "/"
	if s, slots := m.keyColors(); &s[0] == &spans[0] || slots[0] != -1 {
		t.Errorf("separator change should rebuild without ids, slots=%v", slots)
	}
	m.groupSep = ""
	m.idMemo.reset()
	if m.idMemo.spans != nil {
		t.Errorf("reset kept spans")
	}
	spans, _ = m.keyColors()
	m.Keys = append([]types.RedisKey(nil), m.Keys...)
	if s, _ := m.keyColors(); &s[0] == &spans[0] {
		t.Errorf("new key slice should rebuild")
	}
	m.Keys[0].Key = "renamed"
	m.SortBy = "name"
	m.sortKeys()
	if m.idMemo.spans != nil {
		t.Errorf("sorting should reset the color cache")
	}
	var nilCache *keyColorCache
	nilCache.reset()
	m.idMemo = nil
	if _, slots := m.keyColors(); len(slots) != len(m.Keys) {
		t.Errorf("uncached keyColors slots = %v", slots)
	}
}
