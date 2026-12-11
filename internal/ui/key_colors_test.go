package ui

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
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

// colorCode is the SGR fragment lipgloss writes for 256-color code c.
func colorCode(c string) string {
	return "38;5;" + c + "m"
}

// hasRainbow reports whether s carries any palette color.
func hasRainbow(s string) bool {
	for _, c := range segmentPalette {
		if strings.Contains(s, colorCode(c)) {
			return true
		}
	}
	return false
}

// seg renders text in base colored by the 256-color code c.
func seg(base lipgloss.Style, c, text string) string {
	return base.Foreground(lipgloss.Color(c)).Render(text)
}

// colon is a plain rendered separator.
var colon = normalStyle.Render(":")

// shopKeys are ten order keys with folded ids followed by keys without ids.
func shopKeys() []string {
	return append(idKeys("order", "items", 1001, minIDSiblings), "stats:daily", "stats:weekly", "config:app")
}

func TestSegmentColor(t *testing.T) {
	tests := []struct {
		seg  string
		want string
	}{
		{"order", "203"},
		{"items", "113"},
		{"stats", "113"},
		{"daily", "220"},
		{"config", "203"},
		{"app", "220"},
		{"1001", "208"},
		{"1002", "208"},
		{"1003", "208"},
		{"{u1}", "208"},
		{"{550e8400-e29b-41d4-a716-446655440000}", "208"},
		{"550e8400-e29b-41d4-a716-446655440000", "208"},
		{"deadbeef01", "208"},
		{"<id>", segmentColor("<id>")},
	}
	for _, tt := range tests {
		t.Run(tt.seg, func(t *testing.T) {
			if got := segmentColor(tt.seg); got != tt.want {
				t.Errorf("segmentColor(%q) = %s, want %s", tt.seg, got, tt.want)
			}
		})
	}
	for _, name := range []string{"2024-01-15", "abc123", "10.0.0.1", "v1", "user", "<id>"} {
		t.Run("name "+name, func(t *testing.T) {
			if got := segmentColor(name); got == idColor || !slices.Contains(nameColors, got) {
				t.Errorf("segmentColor(%q) = %s, want a name color", name, got)
			}
		})
	}
	seen := map[string]bool{}
	for i := 0; i < 500; i++ {
		c := segmentColor(fmt.Sprintf("seg%d", i))
		if c == idColor {
			t.Fatalf("named segment took the id color")
		}
		seen[c] = true
	}
	if want := []string{"203", "220", "113", "44", "75", "141", "207"}; !slices.Equal(nameColors, want) || len(seen) != len(want) || idColor != "208" {
		t.Errorf("nameColors = %v, seen %d, idColor %s", nameColors, len(seen), idColor)
	}
}

func TestPaintKey(t *testing.T) {
	tests := []struct {
		name     string
		full     string
		cut      string
		color    string
		base     lipgloss.Style
		selected bool
		want     string
	}{
		{"every segment", "order:1001:items", "order:1001:items", "", normalStyle, false, seg(normalStyle, "203", "order") + colon + seg(normalStyle, "208", "1001") + colon + seg(normalStyle, "113", "items")},
		{"no ids", "stats:daily", "stats:daily", "", normalStyle, false, seg(normalStyle, "113", "stats") + colon + seg(normalStyle, "220", "daily")},
		{"cut id fragment", "order:1001:items", "order:10", "", normalStyle, false, seg(normalStyle, "203", "order") + colon + seg(normalStyle, "208", "10")},
		{"cut name fragment keeps full color", "order:1001:items", "order:1001:it", "", normalStyle, false, seg(normalStyle, "203", "order") + colon + seg(normalStyle, "208", "1001") + colon + seg(normalStyle, "113", "it")},
		{"cut at separator", "stats:daily", "stats:", "", normalStyle, false, seg(normalStyle, "113", "stats") + colon + seg(normalStyle, "220", "")},
		{"folder base", "order", "order", "", keyStyle, false, seg(keyStyle, "203", "order")},
		{"last segment id", "user:1001", "user:1001", "", normalStyle, false, seg(normalStyle, segmentColor("user"), "user") + colon + seg(normalStyle, "208", "1001")},
		{"fixed color", "<id>:items", "<id>:items", idColor, keyStyle, false, seg(keyStyle, "208", "<id>") + colon + seg(keyStyle, "208", "items")},
		{"selected underlined", "order:1001:items", "order:1001:items", "", normalStyle, true, selectedStyle.Underline(true).Render("order:1001:items")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := paintKey(tt.base, tt.full, tt.cut, ":", tt.color, tt.selected)
			if got != tt.want {
				t.Errorf("paintKey = %q, want %q", got, tt.want)
			}
			if plainText(got) != tt.cut {
				t.Errorf("plain text %q, want %q", plainText(got), tt.cut)
			}
			if tt.selected && (hasRainbow(got) || !strings.Contains(got, "4")) {
				t.Errorf("selected key should be underlined without rainbow: %q", got)
			}
		})
	}
}

func TestKeyListRowsColored(t *testing.T) {
	long := "audit:" + strings.Repeat("x", 80)
	names := append(shopKeys(), long)
	tests := []struct {
		name   string
		render func(m Model) string
		width  int
	}{
		{"width aware", func(m Model) string { return m.buildKeysListPanel(100) }, 76},
		{"narrow", func(m Model) string { return m.viewKeysListOnly() }, 40},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := groupModel(t, names...)
			m.Height = 80
			m.SelectedKeyIdx = 11
			out := tt.render(m)
			pad := func(n int) string { return strings.Repeat(" ", tt.width-n) }
			xs := strings.Repeat("x", tt.width-9)
			wants := []string{
				seg(normalStyle, "203", "order") + colon + seg(normalStyle, "208", "1001") + colon + seg(normalStyle, "113", "items") + normalStyle.Render("") + pad(16),
				seg(normalStyle, "203", "order") + colon + seg(normalStyle, "208", "1010") + colon + seg(normalStyle, "113", "items"),
				seg(normalStyle, "113", "stats") + colon + seg(normalStyle, "220", "daily"),
				seg(normalStyle, "203", "config") + colon + seg(normalStyle, "220", "app"),
				seg(normalStyle, segmentColor("audit"), "audit") + colon + seg(normalStyle, segmentColor(strings.Repeat("x", 80)), xs) + normalStyle.Render("..."),
				selectedStyle.Render("▶ ") + selectedStyle.Underline(true).Render("stats:weekly") + selectedStyle.Render(pad(12)),
			}
			for _, want := range wants {
				if !strings.Contains(out, want) {
					t.Errorf("missing %q in:\n%s", want, out)
				}
			}
			col := -1
			for _, line := range strings.Split(out, "\n") {
				plain := plainText(line)
				if !strings.Contains(plain, " hash") {
					continue
				}
				if c := utf8.RuneCountInString(plain[:strings.Index(plain, " hash")]); col < 0 {
					col = c
				} else if c != col {
					t.Errorf("type column at %d, want %d: %q", c, col, plain)
				}
				if strings.Contains(line, "▶") && hasRainbow(line) {
					t.Errorf("selected row carries a rainbow color: %q", line)
				}
				if strings.Contains(line, "▶") != strings.Contains(line, "4;") && !strings.Contains(line, ";4m") {
					t.Errorf("only the selected key should be underlined: %q", line)
				}
			}
			if col < 0 || strings.Count(out, colorCode("208")) != minIDSiblings {
				t.Errorf("want %d id colors and aligned columns, got %d", minIDSiblings, strings.Count(out, colorCode("208")))
			}
			if typeCell := getTypeStyle(types.KeyTypeHash).Render(fmt.Sprintf("%-12s", types.KeyTypeHash)); !strings.Contains(out, typeCell) {
				t.Errorf("type column restyled")
			}
		})
	}
}

func TestKeyIDsColoredWithoutFolding(t *testing.T) {
	uuid := "550e8400-e29b-41d4-a716-446655440000"
	user := func(id string) string {
		return seg(normalStyle, segmentColor("user"), "user") + colon + seg(normalStyle, "208", id)
	}
	order := func(id string) string {
		return seg(normalStyle, "203", "order") + colon + seg(normalStyle, "208", id) + colon + seg(normalStyle, "113", "items")
	}
	tests := []struct {
		name     string
		keys     []string
		filtered []string
		ids      int
		want     []string
	}{
		{"short id set", []string{"user:1001", "user:1002", "user:1003"}, nil, 3, []string{user("1001"), user("1002"), user("1003")}},
		{"bare uuid last", []string{"library:v1:catalog:" + uuid}, nil, 1, []string{colon + seg(normalStyle, "208", uuid)}},
		{"braced uuid", []string{"cart:{" + uuid + "}:v"}, nil, 1, []string{colon + seg(normalStyle, "208", "{"+uuid+"}") + colon}},
		{"not ids", []string{"log:2024-01-15", "tok:abc123", "host:10.0.0.1"}, nil, 0, []string{seg(normalStyle, segmentColor("2024-01-15"), "2024-01-15")}},
		{"filter below siblings", shopKeys(), []string{"stats:daily", "order:1001:items", "config:app", "order:1002:items"}, 2, []string{order("1001"), order("1002"), seg(normalStyle, "113", "stats") + colon + seg(normalStyle, "220", "daily")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := groupModel(t, append(tt.keys, "zz")...)
			m.Height = 80
			m.SelectedKeyIdx = len(tt.keys)
			before := m.buildKeysListPanel(120)
			if tt.filtered != nil {
				m.Keys = redisKeys(append(tt.filtered, "zz")...)
				m.SelectedKeyIdx = len(tt.filtered)
			}
			out := m.buildKeysListPanel(120)
			for _, want := range tt.want {
				if !strings.Contains(out, want) {
					t.Errorf("missing %q in:\n%s", want, out)
				}
				if tt.filtered != nil && !strings.Contains(before, want) {
					t.Errorf("%q not shared before filtering", want)
				}
			}
			if got := strings.Count(out, colorCode("208")); got != tt.ids {
				t.Errorf("id colors = %d, want %d", got, tt.ids)
			}
		})
	}
}

func TestGroupRowsColored(t *testing.T) {
	m := groupModel(t, shopKeys()...)
	m.Height = 80
	flat := m.buildKeysListPanel(200)
	m.enterGroupView()
	for _, p := range []string{"order", "order:<id>", "order:<id>:items", "stats"} {
		m.groupOpen[p] = true
	}
	rows := m.groupRows()
	find := func(name string) int {
		for i, r := range rows {
			if r.name == name {
				return i
			}
		}
		t.Fatalf("no row %q in %s", name, rowNames(rows))
		return -1
	}
	sel := selectedStyle.Underline(true)
	ttl := "  " + dimStyle.Render("∞")
	typ := "  " + getTypeStyle(types.KeyTypeHash).Render(fmt.Sprintf("%-12s", types.KeyTypeHash))
	tests := []struct {
		name     string
		row      string
		keyWidth int
		selected bool
		want     string
	}{
		{"folder", "order", 40, false, "  " + dimStyle.Render("") + seg(keyStyle, "203", "▾ ") + seg(keyStyle, "203", "order") + normalStyle.Render("") + dimStyle.Render("  10") + strings.Repeat(" ", 29)},
		{"id placeholder", "<id>", 40, false, "  " + dimStyle.Render("└─ ") + seg(keyStyle, "208", "▾ ") + seg(keyStyle, "208", "<id>") + normalStyle.Render("") + dimStyle.Render("  10 × items")},
		{"nested folder", "items", 40, false, "  " + dimStyle.Render("   └─ ") + seg(keyStyle, "113", "▾ ") + seg(keyStyle, "113", "items") + normalStyle.Render("") + dimStyle.Render("  10")},
		{"folded leaf", "order:1001:items", 40, false, "  " + dimStyle.Render("      ├─ ") + seg(normalStyle, "203", "order") + colon + seg(normalStyle, "208", "1001") + colon + seg(normalStyle, "113", "items") + normalStyle.Render("") + dimStyle.Render("") + strings.Repeat(" ", 15) + typ + ttl},
		{"plain leaf", "daily", 40, false, "  " + dimStyle.Render("├─ ") + seg(normalStyle, "220", "daily")},
		{"collapsed chain", "config:app", 40, false, "  " + dimStyle.Render("") + seg(normalStyle, "203", "config") + colon + seg(normalStyle, "220", "app")},
		{"truncated leaf", "order:1001:items", 18, false, "  " + dimStyle.Render("      ├─ ") + seg(normalStyle, "203", "order") + colon + seg(normalStyle, "208", "10") + normalStyle.Render("…") + dimStyle.Render("") + typ},
		{"truncated folder", "<id>", 8, false, "  " + dimStyle.Render("└─ ") + seg(keyStyle, "208", "▾ ") + seg(keyStyle, "208", "<") + normalStyle.Render("…") + dimStyle.Render("  10 × items")},
		{"selected folder", "order", 40, true, selectedStyle.Render("▶ ▾ ") + sel.Render("order") + selectedStyle.Render("  10"+strings.Repeat(" ", 29))},
		{"selected leaf", "order:1001:items", 18, true, selectedStyle.Render("▶       ├─ ") + sel.Render("order:10") + selectedStyle.Render("…") + typ + ttl},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			i := find(tt.row)
			m.groupIdx = (i + 1) % len(rows)
			if tt.selected {
				m.groupIdx = i
			}
			line := strings.Split(m.buildGroupRows(tt.keyWidth, 12, 100), "\n")[i]
			if !strings.HasPrefix(line, tt.want) {
				t.Errorf("row %q:\n got %q\nwant %q", tt.row, line, tt.want)
			}
			if tt.selected && (hasRainbow(line) || !strings.Contains(line, "4")) {
				t.Errorf("selected row should be underlined without rainbow: %q", line)
			}
		})
	}
	tree := m.buildGroupRows(40, 12, 100)
	for _, want := range []string{
		seg(normalStyle, "203", "order") + colon + seg(normalStyle, "208", "1002") + colon + seg(normalStyle, "113", "items"),
		seg(normalStyle, "113", "stats") + colon + seg(normalStyle, "75", "weekly"),
	} {
		if !strings.Contains(flat, want) {
			t.Errorf("flat list missing %q", want)
		}
	}
	if !strings.Contains(tree, seg(keyStyle, "113", "stats")) || !strings.Contains(tree, seg(normalStyle, "75", "weekly")) {
		t.Errorf("tree does not share segment colors with the flat list:\n%s", tree)
	}
}

func TestKeySepStableAcrossFilterAndPaging(t *testing.T) {
	m, _, _ := newTestModel(t)
	load := func(cursor uint64, names ...string) {
		t.Helper()
		keys := make([]types.RedisKey, 0, len(names))
		for _, n := range names {
			keys = append(keys, types.RedisKey{Key: n})
		}
		m.KeyCursor = cursor
		result, _ := m.handleKeysLoadedMsg(types.KeysLoadedMsg{Keys: keys})
		m = result.(Model)
	}
	order := seg(normalStyle, segmentColor("order:1001:items"), "order:1001:items")
	check := func(step, want string) {
		t.Helper()
		if got := m.keySep(); got != want {
			t.Errorf("%s: keySep = %q, want %q", step, got, want)
		}
		if cell := m.flatKeyCell(m.keySep(), 0, 40, false); want == "/" && !strings.Contains(cell, order) {
			t.Errorf("%s: order key recolored: %q", step, cell)
		}
	}
	load(0, "order:1001:items", "app/config", "app/stats")
	check("first load", "/")
	load(0, "order:1001:items")
	check("filtered to order*", "/")
	load(7, "a:b", "c:d", "e:f", "g:h")
	check("paged in", "/")
	m.enterGroupView()
	for _, k := range []string{"s", "s", "z"} {
		m, _, _ = m.handleGroupKey(tea.KeyPressMsg{Text: k, Code: rune(k[0])})
	}
	check("cycled with s", "|")
	result, _ := m.handleConnectedMsg(types.ConnectedMsg{})
	if result.(Model).colorSep != "" {
		t.Errorf("connect kept the pinned separator")
	}
}

// TestKeySepRedetectedAfterDBSwitch checks a successful database switch lets the next load pick its own separator.
func TestKeySepRedetectedAfterDBSwitch(t *testing.T) {
	m, _, _ := newTestModel(t)
	load := func(names ...string) {
		t.Helper()
		keys := make([]types.RedisKey, 0, len(names))
		for _, n := range names {
			keys = append(keys, types.RedisKey{Key: n})
		}
		result, _ := m.handleKeysLoadedMsg(types.KeysLoadedMsg{Keys: keys})
		m = result.(Model)
	}
	load("user:1001:name", "user:1002:name")
	if got := m.keySep(); got != ":" {
		t.Fatalf("colon load: keySep = %q, want %q", got, ":")
	}
	result, _ := m.handleDBSwitchedMsg(types.DBSwitchedMsg{Err: errors.New("boom")})
	if got := result.(Model).colorSep; got != ":" {
		t.Errorf("failed switch: colorSep = %q, want %q", got, ":")
	}
	result, _ = m.handleDBSwitchedMsg(types.DBSwitchedMsg{DB: 1})
	m = result.(Model)
	load("user/1001", "user/1002")
	if got := m.keySep(); got != "/" {
		t.Errorf("after switch: keySep = %q, want %q", got, "/")
	}
}
