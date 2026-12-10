package ui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/davidbudnick/redis-tui/internal/types"
)

func groupModel(t *testing.T, keys ...string) Model {
	t.Helper()
	m, _, _ := newTestModel(t)
	m.Width, m.Height = 160, 30
	for _, k := range keys {
		m.Keys = append(m.Keys, types.RedisKey{Key: k, Type: types.KeyTypeHash})
	}
	return m
}

func rowNames(rows []groupRow) string {
	var out []string
	for _, r := range rows {
		out = append(out, r.guide+r.name)
	}
	return strings.Join(out, "|")
}

func pressGroup(t *testing.T, m Model, msg tea.KeyPressMsg) (Model, tea.Cmd) {
	t.Helper()
	got, cmd := m.handleKeysScreen(msg)
	return got.(Model), cmd
}

func TestDetectSeparator(t *testing.T) {
	cases := map[string][]string{
		":": {"a:b", "a:c"},
		"/": {"x/y", "x/z", "w"},
		"|": {"a|b"},
		"#": {"a#b"},
		".": {"a.b"},
	}
	for want, keys := range cases {
		if got := detectSeparator(groupModel(t, keys...).Keys); got != want {
			t.Errorf("detectSeparator(%v) = %q, want %q", keys, got, want)
		}
	}
	if got := detectSeparator(nil); got != ":" {
		t.Errorf("empty = %q", got)
	}
	if got := detectSeparator(groupModel(t, "plain", "other").Keys); got != ":" {
		t.Errorf("no delimiter = %q", got)
	}
}

func TestGroupRowsTree(t *testing.T) {
	m := groupModel(t, "app-v1:s1:a", "app-v1:s1:b", "app-v1:v2:c", "app-v1", "solo")
	m.groupSep = ":"
	m.groupOpen = map[string]bool{"app-v1": true, "app-v1:s1": true}
	want := "app-v1|├─ app-v1|├─ s1|│  ├─ a|│  └─ b|└─ v2:c|solo"
	if got := rowNames(m.groupRows()); got != want {
		t.Errorf("rows = %q\nwant   %q", got, want)
	}
	rows := m.groupRows()
	if !rows[0].group || rows[0].count != 4 || rows[2].count != 2 || rows[3].keyIdx != 0 || rows[1].keyIdx != 3 || rows[5].group || rows[5].keyIdx != 2 {
		t.Errorf("row data = %+v", rows)
	}
}

func TestGroupViewNavigation(t *testing.T) {
	m := groupModel(t, "app:users:1", "app:users:2", "app:cache:x", "zed", "app:cache:y")
	m.SelectedKeyIdx = 1
	m, _ = pressGroup(t, m, keyMsg('z'))
	if !m.groupView || m.groupSep != ":" || len(m.groupOpen) != 0 || rowNames(m.groupRows()) != "app|zed" {
		t.Fatalf("enter group view collapsed: view=%v sep=%q open=%v rows=%q", m.groupView, m.groupSep, m.groupOpen, rowNames(m.groupRows()))
	}
	m, _ = pressGroup(t, m, tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	if !m.groupOpen["app"] {
		t.Fatal("space opens a group")
	}
	m, _ = pressGroup(t, m, keyMsg('j'))
	if m.groupIdx != 1 {
		t.Fatalf("j = %d", m.groupIdx)
	}
	m, _ = pressGroup(t, m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if !m.groupOpen["app:cache"] {
		t.Fatal("enter on a group opens it")
	}
	m, cmd := pressGroup(t, m, keyMsg('j'))
	if m.SelectedKeyIdx != 2 || cmd == nil {
		t.Errorf("moving onto a key selects it and loads preview: %d", m.SelectedKeyIdx)
	}
	if m, cmd = pressGroup(t, m, tea.KeyPressMsg{Code: tea.KeyRight}); cmd != nil || m.groupIdx != 2 {
		t.Errorf("right on a key is a no-op: %d", m.groupIdx)
	}
	m, _ = pressGroup(t, m, tea.KeyPressMsg{Code: tea.KeyLeft})
	if m.groupIdx != 1 {
		t.Errorf("left on a key jumps to its group: %d", m.groupIdx)
	}
	m, _ = pressGroup(t, m, tea.KeyPressMsg{Code: tea.KeyLeft})
	if m.groupOpen["app:cache"] {
		t.Error("left on an open group closes it")
	}
	m, _ = pressGroup(t, m, tea.KeyPressMsg{Code: tea.KeyRight})
	if !m.groupOpen["app:cache"] {
		t.Error("right opens the group")
	}
	m, _ = pressGroup(t, m, keyMsg('k'))
	m, _ = pressGroup(t, m, tea.KeyPressMsg{Code: tea.KeyLeft})
	m, _ = pressGroup(t, m, tea.KeyPressMsg{Code: tea.KeyLeft})
	if m.groupIdx != 0 || m.groupOpen["app"] {
		t.Errorf("left on a top-level open group closes it, then stays: idx=%d", m.groupIdx)
	}
	for _, k := range []tea.KeyPressMsg{{Code: tea.KeyEnd}, {Code: tea.KeyHome}, {Code: tea.KeyPgDown}, {Code: tea.KeyPgUp}} {
		m, _ = pressGroup(t, m, k)
	}
	if m.groupIdx != 0 {
		t.Errorf("paging = %d", m.groupIdx)
	}
	m, _ = pressGroup(t, m, keyMsg('G'))
	if rows := m.groupRows(); m.groupIdx != len(rows)-1 {
		t.Errorf("G = %d", m.groupIdx)
	}
	m, _ = pressGroup(t, m, keyMsg('g'))
	if m.groupIdx != 0 || !m.groupView {
		t.Errorf("g goes to the top and stays grouped: %d", m.groupIdx)
	}
	m, _ = pressGroup(t, m, keyMsg('G'))
	m, _ = pressGroup(t, m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.CurrentKey == nil || m.CurrentKey.Key != "zed" {
		t.Errorf("enter on a key opens it: %+v", m.CurrentKey)
	}
	m, _ = pressGroup(t, m, keyMsg('z'))
	if m.groupView {
		t.Error("g leaves the group view")
	}
}

func TestGroupOpenLoadsMissingKeys(t *testing.T) {
	m, redis, _ := newTestModel(t)
	if err := redis.Connect(types.Connection{Name: "t", Host: "localhost", Port: 6379}); err != nil {
		t.Fatalf("connect failed: %v", err)
	}
	for _, k := range []string{"m:a:list", "m:a:cats", "m:a:items"} {
		redis.SetKey(k, types.RedisValue{}, types.KeyTypeHash, 0)
	}
	m.Keys = []types.RedisKey{{Key: "m:a:list"}, {Key: "m:a:cats"}}
	m.KeyCursor = 7
	m.enterGroupView()
	m, cmd := pressGroup(t, m, tea.KeyPressMsg{Code: tea.KeyRight})
	if !m.groupOpen["m"] || cmd == nil {
		t.Fatal("opening a group on a partial scan loads its keys")
	}
	got, _ := m.Update(cmd())
	m = got.(Model)
	if len(m.Keys) != 3 || m.Keys[2].Key != "m:a:items" {
		t.Errorf("keys after group load = %+v", m.Keys)
	}
	got, _ = m.Update(types.GroupKeysLoadedMsg{Prefix: "m:", Keys: m.Keys[:1], More: true})
	if m = got.(Model); !strings.Contains(m.StatusMsg, `first 1 keys under "m:"`) {
		t.Errorf("capped group load = %q", m.StatusMsg)
	}
	got, _ = m.Update(types.GroupKeysLoadedMsg{Err: errors.New("boom")})
	if m = got.(Model); !strings.Contains(m.StatusMsg, "boom") || len(m.Keys) != 3 {
		t.Errorf("group load error = %q", m.StatusMsg)
	}
	m.groupOpen["m"] = false
	m.KeyPattern = "m:a:l*"
	if m, cmd = pressGroup(t, m, tea.KeyPressMsg{Code: tea.KeyEnter}); cmd != nil || !m.groupOpen["m"] {
		t.Error("a filtered scan opens the group without loading")
	}
	m, _ = pressGroup(t, m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.groupOpen["m"] {
		t.Error("enter closes an open group")
	}
}

func TestGroupViewGuardsAndDelimiter(t *testing.T) {
	m := groupModel(t, "a/b", "a/c")
	m, _ = pressGroup(t, m, keyMsg('z'))
	if m.groupSep != "/" {
		t.Fatalf("auto separator = %q", m.groupSep)
	}
	m.groupIdx = 0
	m, _ = pressGroup(t, m, keyMsg('d'))
	if m.Screen == types.ScreenConfirmDelete {
		t.Error("d on a group row must not delete the last selected key")
	}
	m, _ = pressGroup(t, m, keyMsg('i'))
	m, _ = pressGroup(t, m, keyMsg('s'))
	if m.groupSep != "|" || !strings.Contains(m.StatusMsg, `"|"`) {
		t.Errorf("delimiter cycle = %q %q", m.groupSep, m.StatusMsg)
	}
	m.groupSep = "_"
	m, _ = pressGroup(t, m, keyMsg('s'))
	if m.groupSep != ":" {
		t.Errorf("delimiter wraps = %q", m.groupSep)
	}
	m, _ = pressGroup(t, m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.groupView {
		t.Error("esc leaves the group view")
	}
	empty := groupModel(t)
	empty, _ = pressGroup(t, empty, keyMsg('z'))
	empty, cmd := pressGroup(t, empty, keyMsg('j'))
	if cmd != nil || empty.groupIdx != 0 {
		t.Error("moving in an empty tree is a no-op")
	}
	empty, _ = pressGroup(t, empty, keyMsg('d'))
	if empty.Screen == types.ScreenConfirmDelete {
		t.Error("d with no rows is ignored")
	}
}

func TestBuildGroupRowsView(t *testing.T) {
	m := groupModel(t, "lib:s1:a", "lib:s1:b", "other")
	m.Keys[0].Type = types.KeyTypeProtobuf
	m, _ = pressGroup(t, m, keyMsg('z'))
	m.groupOpen["lib"] = true
	m.groupOpen["lib:s1"] = true
	out := m.buildKeysListPanel(80)
	for _, want := range []string{"▾ lib", "2", "▾ s1", "└─ ", "protobuf", "other"} {
		if !strings.Contains(out, want) {
			t.Errorf("group view missing %q:\n%s", want, out)
		}
	}
	m.groupOpen["lib"] = false
	if out := m.buildKeysListPanel(80); !strings.Contains(out, "▸ lib") {
		t.Errorf("closed group icon:\n%s", out)
	}
	if got := m.keysPageInfo(); got != `grouped by ":"` {
		t.Errorf("page info = %q", got)
	}
	m.KeyCursor = 5
	if got := m.keysPageInfo(); !strings.Contains(got, "l:more") {
		t.Errorf("page info with cursor = %q", got)
	}
	if out := m.viewKeys(); !strings.Contains(out, "s:separator") {
		t.Errorf("group help missing from footer")
	}
}

func TestGroupViewNarrowList(t *testing.T) {
	m := groupModel(t, "app:a", "app:b", "zed:c")
	m.Width = 80
	m.enterGroupView()
	m.KeyCursor = 5
	out := m.viewKeys()
	if !strings.Contains(out, "▸ app") || !strings.Contains(out, "l:load more") || strings.Contains(out, "app:a") {
		t.Errorf("narrow grouped view should draw the collapsed tree:\n%s", out)
	}
	m.KeyCursor = 0
	if out := m.viewKeys(); strings.Contains(out, "l:load more") {
		t.Errorf("no load-more hint without a cursor:\n%s", out)
	}
}

func TestListFooterShowsStatus(t *testing.T) {
	m, _, _ := newTestModel(t)
	m.Width, m.Height = 100, 24
	m.StatusMsg = "Error: config save rejected"
	m.RedisConfigParams = []types.RedisConfigParam{{Name: "maxmemory", Value: "0"}}
	if out := m.viewRedisConfig(); !strings.Contains(out, "Error: config save rejected") {
		t.Errorf("config list footer missing status:\n%s", out)
	}
	m.RedisConfigParams = nil
	if out := m.viewRedisConfig(); !strings.Contains(out, "Error: config save rejected") {
		t.Errorf("empty config list footer missing status:\n%s", out)
	}
	m.SlowLogEntries = []types.SlowLogEntry{{ID: 1, Args: []string{"GET", "a"}}}
	m.slowLogDetail = true
	if out := m.viewSlowLog(); !strings.Contains(out, "Error: config save rejected") {
		t.Errorf("slow log entry footer missing status:\n%s", out)
	}
}

func TestConfigEditFitsScreen(t *testing.T) {
	for _, width := range []int{50, 80, 120} {
		m, _, _ := newTestModel(t)
		m.Width, m.Height = width, 24
		m.RedisConfigParams = []types.RedisConfigParam{{Name: "maxmemory", Value: "0"}}
		m.EditingConfigParam = "maxmemory"
		m.Inputs.ConfigEditInput.SetValue(strings.Repeat("v", 200))
		m.Inputs.ConfigEditInput.Focus()
		for line := range strings.SplitSeq(m.viewRedisConfig(), "\n") {
			if lipgloss.Width(line) > width {
				t.Errorf("width %d: edit row wider than screen (%d): %q", width, lipgloss.Width(line), line)
			}
		}
	}
}
