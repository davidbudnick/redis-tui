package ui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/davidbudnick/redis-tui/internal/types"
)

func seedKeys(m *Model, n int) {
	m.Keys = nil
	for i := range n {
		m.Keys = append(m.Keys, types.RedisKey{Key: string(rune('a' + i)), Type: types.KeyTypeString})
	}
}

func firstPreviewLoad(t *testing.T, cmd tea.Cmd) types.KeyPreviewLoadedMsg {
	t.Helper()
	if cmd == nil {
		t.Fatal("expected preview cmd")
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		msg = batch[0]()
	}
	if due, ok := msg.(types.PreviewDueMsg); ok {
		return types.KeyPreviewLoadedMsg{Key: due.Key}
	}
	loaded, ok := msg.(types.KeyPreviewLoadedMsg)
	if !ok {
		t.Fatalf("expected KeyPreviewLoadedMsg, got %T", msg)
	}
	return loaded
}

func assertPreviewLoad(t *testing.T, cmd tea.Cmd, wantKey string) {
	t.Helper()
	if got := firstPreviewLoad(t, cmd).Key; got != wantKey {
		t.Errorf("expected Key %q, got %q", wantKey, got)
	}
}

func TestHandleKeysScreen_Navigation(t *testing.T) {
	t.Run("down advances", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		seedKeys(&m, 3)
		result, cmd := m.handleKeysScreen(keyMsg('j'))
		model := result.(Model)
		if model.SelectedKeyIdx != 1 {
			t.Errorf("expected 1, got %d", model.SelectedKeyIdx)
		}
		assertPreviewLoad(t, cmd, "b")
	})
	t.Run("down at bottom", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		seedKeys(&m, 3)
		m.SelectedKeyIdx = 2
		result, cmd := m.handleKeysScreen(tea.KeyPressMsg{Code: tea.KeyDown})
		model := result.(Model)
		if model.SelectedKeyIdx != 2 {
			t.Errorf("expected 2, got %d", model.SelectedKeyIdx)
		}
		if cmd != nil {
			t.Error("expected nil cmd when selection unchanged")
		}
	})
	t.Run("up decrements", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		seedKeys(&m, 3)
		m.SelectedKeyIdx = 2
		result, cmd := m.handleKeysScreen(keyMsg('k'))
		model := result.(Model)
		if model.SelectedKeyIdx != 1 {
			t.Errorf("expected 1, got %d", model.SelectedKeyIdx)
		}
		assertPreviewLoad(t, cmd, "b")
	})
	t.Run("up at top", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		seedKeys(&m, 3)
		result, cmd := m.handleKeysScreen(tea.KeyPressMsg{Code: tea.KeyUp})
		model := result.(Model)
		if model.SelectedKeyIdx != 0 {
			t.Errorf("expected 0, got %d", model.SelectedKeyIdx)
		}
		if cmd != nil {
			t.Error("expected nil cmd when selection unchanged")
		}
	})
	t.Run("pgup", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		seedKeys(&m, 20)
		m.SelectedKeyIdx = 15
		result, cmd := m.handleKeysScreen(tea.KeyPressMsg{Code: tea.KeyPgUp})
		model := result.(Model)
		if model.SelectedKeyIdx != 5 {
			t.Errorf("expected 5, got %d", model.SelectedKeyIdx)
		}
		assertPreviewLoad(t, cmd, string(rune('a'+5)))
	})
	t.Run("pgup clamps at 0", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		seedKeys(&m, 5)
		m.SelectedKeyIdx = 3
		result, cmd := m.handleKeysScreen(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
		model := result.(Model)
		if model.SelectedKeyIdx != 0 {
			t.Errorf("expected 0, got %d", model.SelectedKeyIdx)
		}
		assertPreviewLoad(t, cmd, "a")
	})
	t.Run("pgdown", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		seedKeys(&m, 20)
		result, cmd := m.handleKeysScreen(tea.KeyPressMsg{Code: tea.KeyPgDown})
		model := result.(Model)
		if model.SelectedKeyIdx != 10 {
			t.Errorf("expected 10, got %d", model.SelectedKeyIdx)
		}
		assertPreviewLoad(t, cmd, string(rune('a'+10)))
	})
	t.Run("pgdown clamps", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		seedKeys(&m, 5)
		result, cmd := m.handleKeysScreen(tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl})
		model := result.(Model)
		if model.SelectedKeyIdx != 4 {
			t.Errorf("expected 4, got %d", model.SelectedKeyIdx)
		}
		assertPreviewLoad(t, cmd, "e")
	})
	t.Run("pgdown empty", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		_, cmd := m.handleKeysScreen(tea.KeyPressMsg{Code: tea.KeyPgDown})
		if cmd != nil {
			t.Error("expected nil cmd")
		}
	})
	t.Run("g home", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		seedKeys(&m, 5)
		m.SelectedKeyIdx = 3
		result, cmd := m.handleKeysScreen(keyMsg('g'))
		model := result.(Model)
		if model.SelectedKeyIdx != 0 {
			t.Errorf("expected 0, got %d", model.SelectedKeyIdx)
		}
		assertPreviewLoad(t, cmd, "a")
	})
	t.Run("home", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		seedKeys(&m, 5)
		m.SelectedKeyIdx = 3
		result, cmd := m.handleKeysScreen(tea.KeyPressMsg{Code: tea.KeyHome})
		model := result.(Model)
		if model.SelectedKeyIdx != 0 {
			t.Errorf("expected 0, got %d", model.SelectedKeyIdx)
		}
		assertPreviewLoad(t, cmd, "a")
	})
	t.Run("home empty no-cmd", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		_, cmd := m.handleKeysScreen(tea.KeyPressMsg{Code: tea.KeyHome})
		if cmd != nil {
			t.Error("expected nil cmd")
		}
	})
	t.Run("end", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		seedKeys(&m, 5)
		result, cmd := m.handleKeysScreen(tea.KeyPressMsg{Code: tea.KeyEnd})
		model := result.(Model)
		if model.SelectedKeyIdx != 4 {
			t.Errorf("expected 4, got %d", model.SelectedKeyIdx)
		}
		assertPreviewLoad(t, cmd, "e")
	})
	t.Run("G end", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		seedKeys(&m, 5)
		result, cmd := m.handleKeysScreen(keyMsg('G'))
		model := result.(Model)
		if model.SelectedKeyIdx != 4 {
			t.Errorf("expected 4, got %d", model.SelectedKeyIdx)
		}
		assertPreviewLoad(t, cmd, "e")
	})
	t.Run("end empty", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		_, cmd := m.handleKeysScreen(tea.KeyPressMsg{Code: tea.KeyEnd})
		if cmd != nil {
			t.Error("expected nil cmd")
		}
	})
	t.Run("rapid j loads nothing while the cursor moves", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		seedKeys(&m, 5)
		result, cmd1 := m.handleKeysScreen(keyMsg('j'))
		m = result.(Model)
		result, cmd2 := m.handleKeysScreen(keyMsg('j'))
		m = result.(Model)
		assertPreviewLoad(t, cmd1, "b")
		assertPreviewLoad(t, cmd2, "c")
		if len(m.previewInflight) != 0 {
			t.Errorf("no fetch starts mid-move: %v", m.previewInflight)
		}
	})
}

func TestSelectKeyPreview(t *testing.T) {
	t.Run("empty keys returns nil", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		if cmd := m.selectKeyPreview(); cmd != nil {
			t.Error("expected nil cmd")
		}
	})
	t.Run("out of range returns nil", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		seedKeys(&m, 2)
		m.SelectedKeyIdx = 5
		if cmd := m.selectKeyPreview(); cmd != nil {
			t.Error("expected nil cmd")
		}
	})
	t.Run("loads only the selected key once", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		seedKeys(&m, 3)
		m.SelectedKeyIdx = 1
		if got := previewLoadKeys(t, m.selectKeyPreview()); !slices.Equal(got, []string{"b"}) {
			t.Fatalf("expected only b to load, got %v", got)
		}
		if again := m.selectKeyPreview(); again != nil {
			t.Error("expected no duplicate in-flight loads")
		}
	})
	t.Run("cache hit shows preview at once", func(t *testing.T) {
		m, mock, _ := newTestModel(t)
		seedKeys(&m, 2)
		if err := mock.Connect(types.Connection{}); err != nil {
			t.Fatalf("connect failed: %v", err)
		}
		mock.SetKey("a", types.RedisValue{Type: types.KeyTypeString, StringValue: `{"a":1}`}, types.KeyTypeString, 0)
		loaded := firstPreviewLoad(t, m.selectKeyPreview())
		if loaded.Rendered == "" {
			t.Fatal("expected preview rendered off the UI goroutine")
		}
		result, _ := m.Update(loaded)
		m = result.(Model)
		m.PreviewKey = ""
		m.selectKeyPreview()
		if m.PreviewKey != "a" || m.PreviewRendered != loaded.Rendered {
			t.Errorf("expected cached preview for a, got %q", m.PreviewKey)
		}
	})
	t.Run("full cache resets", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		seedKeys(&m, 1)
		m.selectKeyPreview()
		for i := range 3 {
			m.previewCache[strconv.Itoa(i)] = cachedPreview{}
		}
		m.previewBytes = previewCacheBytes
		result, _ := m.Update(types.KeyPreviewLoadedMsg{Key: "a", Rendered: "xy"})
		got := result.(Model)
		if len(got.previewCache) != 1 || got.previewBytes != 2 {
			t.Errorf("expected reset to 1 entry of 2 bytes, got %d entries, %d bytes", len(got.previewCache), got.previewBytes)
		}
	})
}

// previewLoadKeys runs a preview command and returns the keys it loaded.
func previewLoadKeys(t *testing.T, cmd tea.Cmd) []string {
	t.Helper()
	if cmd == nil {
		return nil
	}
	msgs := []tea.Msg{cmd()}
	if batch, ok := msgs[0].(tea.BatchMsg); ok {
		msgs = nil
		for _, c := range batch {
			if c != nil {
				msgs = append(msgs, c())
			}
		}
	}
	var keys []string
	for _, msg := range msgs {
		if p, ok := msg.(types.KeyPreviewLoadedMsg); ok {
			keys = append(keys, p.Key)
		}
	}
	slices.Sort(keys)
	return keys
}

func TestSelectKeyPreview_NoPrefetch(t *testing.T) {
	tests := []struct {
		name     string
		selected int
		cached   []string
		inflight []string
		want     []string
	}{
		{"first key loads alone", 0, nil, nil, []string{"a"}},
		{"middle key skips its neighbors", 2, nil, nil, []string{"c"}},
		{"cached selected loads nothing", 2, []string{"c"}, nil, nil},
		{"in-flight key is not requested twice", 2, nil, []string{"c"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, _, _ := newTestModel(t)
			seedKeys(&m, 5)
			m.SelectedKeyIdx = tt.selected
			m.previewCache = map[string]cachedPreview{}
			m.previewInflight = map[string]bool{}
			for _, k := range tt.cached {
				m.previewCache[k] = cachedPreview{rendered: k}
			}
			for _, k := range tt.inflight {
				m.previewInflight[k] = true
			}
			if got := previewLoadKeys(t, m.selectKeyPreview()); !slices.Equal(got, tt.want) {
				t.Errorf("expected loads %v, got %v", tt.want, got)
			}
		})
	}
}

func TestSettleKeyPreview(t *testing.T) {
	m, _, _ := newTestModel(t)
	if m.settleKeyPreview() != nil {
		t.Error("no keys settles nothing")
	}
	seedKeys(&m, 3)
	m.SelectedKeyIdx = 1
	due, ok := m.settleKeyPreview()().(types.PreviewDueMsg)
	if !ok || due.Key != "b" || len(m.previewInflight) != 0 {
		t.Fatalf("navigation waits before loading: %#v inflight=%v", due, m.previewInflight)
	}
	m.SelectedKeyIdx = 2
	if _, cmd := m.Update(due); cmd != nil {
		t.Error("a due preview for a key the cursor left loads nothing")
	}
	m.SelectedKeyIdx = 1
	result, cmd := m.Update(due)
	if got := previewLoadKeys(t, cmd); !slices.Equal(got, []string{"b"}) {
		t.Errorf("settled key loads: %v", got)
	}
	m = result.(Model)
	m.previewCache["c"] = cachedPreview{rendered: "body"}
	m.SelectedKeyIdx = 2
	if cmd := m.settleKeyPreview(); cmd != nil || m.PreviewRendered != "body" {
		t.Errorf("cached key shows at once: %q", m.PreviewRendered)
	}
}

func TestSelectKeyPreview_CacheHitType(t *testing.T) {
	tests := []struct {
		name    string
		scanned types.KeyType
		cached  types.KeyType
		want    types.KeyType
	}{
		{"applies cached type to untyped key", "", types.KeyTypeHash, types.KeyTypeHash},
		{"applies detected subtype", types.KeyTypeString, types.KeyTypeHyperLogLog, types.KeyTypeHyperLogLog},
		{"keeps scanned type when cached type is empty", types.KeyTypeString, "", types.KeyTypeString},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, _, _ := newTestModel(t)
			m.Keys = []types.RedisKey{{Key: "a", Type: tt.scanned}}
			m.previewCache = map[string]cachedPreview{"a": {value: types.RedisValue{Type: tt.cached}, rendered: "r"}}
			m.previewInflight = map[string]bool{}
			m.selectKeyPreview()
			if m.Keys[0].Type != tt.want {
				t.Errorf("expected type %q, got %q", tt.want, m.Keys[0].Type)
			}
			if m.PreviewKey != "a" || m.PreviewRendered != "r" {
				t.Errorf("expected cached preview shown, got %q %q", m.PreviewKey, m.PreviewRendered)
			}
		})
	}
}

func TestLoadPreview(t *testing.T) {
	tests := []struct {
		name         string
		connect      bool
		wantErr      bool
		wantRendered string
	}{
		{"success is rendered and versioned", true, false, "v"},
		{"error is versioned", false, true, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, mock, _ := newTestModel(t)
			if tt.connect {
				if err := mock.Connect(types.Connection{}); err != nil {
					t.Fatalf("connect failed: %v", err)
				}
			}
			mock.SetKey("a", types.RedisValue{Type: types.KeyTypeString, StringValue: "v"}, types.KeyTypeString, 0)
			m.previewInflight = map[string]bool{}
			m.previewGen = 3
			cmd := m.loadPreview("a")
			if dup := m.loadPreview("a"); dup != nil {
				t.Error("expected in-flight dedupe")
			}
			p, ok := cmd().(types.KeyPreviewLoadedMsg)
			if !ok {
				t.Fatal("expected KeyPreviewLoadedMsg")
			}
			if p.Gen != 3 || (p.Err != nil) != tt.wantErr || p.Rendered != tt.wantRendered {
				t.Errorf("expected gen 3 err %v rendered %q, got gen %d err %v rendered %q", tt.wantErr, tt.wantRendered, p.Gen, p.Err, p.Rendered)
			}
		})
	}
}

func TestDropPreview(t *testing.T) {
	m, _, _ := newTestModel(t)
	m.previewCache = map[string]cachedPreview{"a": {size: 5}, "b": {size: 3}}
	m.previewBytes = 8
	m.dropPreview("a")
	m.dropPreview("missing")
	if _, ok := m.previewCache["a"]; ok || m.previewBytes != 3 {
		t.Errorf("expected a dropped and 3 bytes left, got %v %d", m.previewCache, m.previewBytes)
	}
}

func TestResetPreviews(t *testing.T) {
	m, _, _ := newTestModel(t)
	m.previewCache = map[string]cachedPreview{"a": {size: 5}}
	m.previewInflight = map[string]bool{"b": true}
	m.previewBytes = 5
	m.resetPreviews()
	if len(m.previewCache) != 0 || len(m.previewInflight) != 0 || m.previewBytes != 0 || m.previewGen != 1 {
		t.Errorf("expected empty cache, no in-flight, 0 bytes, gen 1, got %d %d %d %d", len(m.previewCache), len(m.previewInflight), m.previewBytes, m.previewGen)
	}
}

func TestHandleKeysScreen_Actions(t *testing.T) {
	t.Run("enter opens detail", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		seedKeys(&m, 3)
		m.StatusMsg = "Connected"
		result, cmd := m.handleKeysScreen(tea.KeyPressMsg{Code: tea.KeyEnter})
		if cmd == nil {
			t.Error("expected load value cmd")
		}
		if result.(Model).StatusMsg != "" {
			t.Errorf("StatusMsg = %q, want empty after inspect", result.(Model).StatusMsg)
		}
	})
	t.Run("enter empty", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		_, cmd := m.handleKeysScreen(tea.KeyPressMsg{Code: tea.KeyEnter})
		if cmd != nil {
			t.Error("expected nil cmd")
		}
	})
	t.Run("y copies selected key name", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		seedKeys(&m, 2)
		_, cmd := m.handleKeysScreen(keyMsg('y'))
		if cmd == nil {
			t.Error("expected clipboard cmd")
		}
	})
	t.Run("y with no keys", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		_, cmd := m.handleKeysScreen(keyMsg('y'))
		if cmd != nil {
			t.Error("expected nil cmd")
		}
	})
	t.Run("a adds key", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		result, _ := m.handleKeysScreen(keyMsg('a'))
		model := result.(Model)
		if model.Screen != types.ScreenAddKey {
			t.Errorf("expected ScreenAddKey, got %v", model.Screen)
		}
	})
	t.Run("n adds key", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		result, _ := m.handleKeysScreen(keyMsg('n'))
		model := result.(Model)
		if model.Screen != types.ScreenAddKey {
			t.Errorf("expected ScreenAddKey, got %v", model.Screen)
		}
	})
	t.Run("d delete confirms", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		seedKeys(&m, 2)
		result, _ := m.handleKeysScreen(keyMsg('d'))
		model := result.(Model)
		if model.Screen != types.ScreenConfirmDelete {
			t.Errorf("expected ScreenConfirmDelete, got %v", model.Screen)
		}
	})
	t.Run("r reloads", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		_, cmd := m.handleKeysScreen(keyMsg('r'))
		if cmd == nil {
			t.Error("expected reload cmd")
		}
	})
	t.Run("l load more when cursor > 0", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		m.KeyCursor = 100
		_, cmd := m.handleKeysScreen(keyMsg('l'))
		if cmd == nil {
			t.Error("expected load cmd")
		}
	})
	t.Run("l no-op when cursor 0", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		_, cmd := m.handleKeysScreen(keyMsg('l'))
		if cmd != nil {
			t.Error("expected nil cmd")
		}
	})
	t.Run("i server info", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		_, cmd := m.handleKeysScreen(keyMsg('i'))
		if cmd == nil {
			t.Error("expected cmd")
		}
	})
	t.Run("slash focuses pattern", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		result, _ := m.handleKeysScreen(keyMsg('/'))
		model := result.(Model)
		if !model.Inputs.PatternInput.Focused() {
			t.Error("expected pattern focused")
		}
	})
	t.Run("f flushdb confirm", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		result, _ := m.handleKeysScreen(keyMsg('f'))
		model := result.(Model)
		if model.ConfirmType != "flushdb" {
			t.Errorf("expected flushdb, got %q", model.ConfirmType)
		}
	})
	t.Run("s sorts", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		seedKeys(&m, 3)
		before := m.SortBy
		_, _ = m.handleKeysScreen(keyMsg('s'))
		_ = before
	})
	t.Run("S toggles sort", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		seedKeys(&m, 3)
		before := m.SortAsc
		result, _ := m.handleKeysScreen(keyMsg('S'))
		model := result.(Model)
		if model.SortAsc == before {
			t.Error("expected SortAsc toggled")
		}
	})
	t.Run("v search values", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		result, _ := m.handleKeysScreen(keyMsg('v'))
		model := result.(Model)
		if model.Screen != types.ScreenSearchValues {
			t.Errorf("expected ScreenSearchValues, got %v", model.Screen)
		}
	})
	t.Run("e export", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		result, _ := m.handleKeysScreen(keyMsg('e'))
		model := result.(Model)
		if model.Screen != types.ScreenExport {
			t.Errorf("expected ScreenExport, got %v", model.Screen)
		}
	})
	t.Run("I import", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		result, _ := m.handleKeysScreen(keyMsg('I'))
		model := result.(Model)
		if model.Screen != types.ScreenImport {
			t.Errorf("expected ScreenImport, got %v", model.Screen)
		}
	})
	t.Run("p pubsub", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		_, cmd := m.handleKeysScreen(keyMsg('p'))
		if cmd == nil {
			t.Error("expected cmd")
		}
	})
	t.Run("L slow log", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		_, cmd := m.handleKeysScreen(keyMsg('L'))
		if cmd == nil {
			t.Error("expected cmd")
		}
	})
	t.Run("E lua", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		result, _ := m.handleKeysScreen(keyMsg('E'))
		model := result.(Model)
		if model.Screen != types.ScreenLuaScript {
			t.Errorf("expected ScreenLuaScript, got %v", model.Screen)
		}
	})
	t.Run("D switch db", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		result, _ := m.handleKeysScreen(keyMsg('D'))
		model := result.(Model)
		if model.Screen != types.ScreenSwitchDB {
			t.Errorf("expected ScreenSwitchDB, got %v", model.Screen)
		}
	})
	t.Run("O logs", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		result, _ := m.handleKeysScreen(keyMsg('O'))
		model := result.(Model)
		if model.Screen != types.ScreenLogs {
			t.Errorf("expected ScreenLogs, got %v", model.Screen)
		}
	})
	t.Run("B bulk delete", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		result, _ := m.handleKeysScreen(keyMsg('B'))
		model := result.(Model)
		if model.Screen != types.ScreenBulkDelete {
			t.Errorf("expected ScreenBulkDelete, got %v", model.Screen)
		}
	})
	t.Run("T batch ttl", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		result, _ := m.handleKeysScreen(keyMsg('T'))
		model := result.(Model)
		if model.Screen != types.ScreenBatchTTL {
			t.Errorf("expected ScreenBatchTTL, got %v", model.Screen)
		}
	})
	t.Run("F favorites with conn", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		m.CurrentConn = &types.Connection{ID: 1}
		_, cmd := m.handleKeysScreen(keyMsg('F'))
		if cmd == nil {
			t.Error("expected cmd")
		}
	})
	t.Run("F favorites nil conn", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		_, cmd := m.handleKeysScreen(keyMsg('F'))
		if cmd == nil {
			t.Error("expected cmd even without conn")
		}
	})
	t.Run("ctrl+r regex", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		result, _ := m.handleKeysScreen(tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl})
		model := result.(Model)
		if model.Screen != types.ScreenRegexSearch {
			t.Errorf("expected ScreenRegexSearch, got %v", model.Screen)
		}
	})
	t.Run("ctrl+f fuzzy", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		result, _ := m.handleKeysScreen(tea.KeyPressMsg{Code: 'f', Mod: tea.ModCtrl})
		model := result.(Model)
		if model.Screen != types.ScreenFuzzySearch {
			t.Errorf("expected ScreenFuzzySearch, got %v", model.Screen)
		}
	})
	t.Run("ctrl+l client list", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		_, cmd := m.handleKeysScreen(tea.KeyPressMsg{Code: 'l', Mod: tea.ModCtrl})
		if cmd == nil {
			t.Error("expected cmd")
		}
	})
	t.Run("m live metrics", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		_, cmd := m.handleKeysScreen(keyMsg('m'))
		if cmd == nil {
			t.Error("expected cmd")
		}
	})
	t.Run("M mem stats", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		_, cmd := m.handleKeysScreen(keyMsg('M'))
		if cmd == nil {
			t.Error("expected cmd")
		}
	})
	t.Run("C cluster info", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		_, cmd := m.handleKeysScreen(keyMsg('C'))
		if cmd == nil {
			t.Error("expected cmd")
		}
	})
	t.Run("K compare", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		result, _ := m.handleKeysScreen(keyMsg('K'))
		model := result.(Model)
		if model.Screen != types.ScreenCompareKeys {
			t.Errorf("expected ScreenCompareKeys, got %v", model.Screen)
		}
	})
	t.Run("P templates", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		_, cmd := m.handleKeysScreen(keyMsg('P'))
		if cmd == nil {
			t.Error("expected cmd")
		}
	})
	t.Run("ctrl+h recent", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		m.CurrentConn = &types.Connection{ID: 1}
		_, cmd := m.handleKeysScreen(tea.KeyPressMsg{Code: 'h', Mod: tea.ModCtrl})
		if cmd == nil {
			t.Error("expected cmd")
		}
	})
	t.Run("ctrl+h recent nil conn", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		_, _ = m.handleKeysScreen(tea.KeyPressMsg{Code: 'h', Mod: tea.ModCtrl})
	})
	t.Run("ctrl+e toggle keyspace on", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		result, cmd := m.handleKeysScreen(tea.KeyPressMsg{Code: 'e', Mod: tea.ModCtrl})
		model := result.(Model)
		if !model.KeyspaceSubActive {
			t.Error("expected KeyspaceSubActive")
		}
		if cmd == nil {
			t.Error("expected subscribe cmd")
		}
	})
	t.Run("ctrl+e toggle keyspace with sendfunc", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		fn := func(tea.Msg) {}
		m.SendFunc = &fn
		_, _ = m.handleKeysScreen(tea.KeyPressMsg{Code: 'e', Mod: tea.ModCtrl})
	})
	t.Run("ctrl+e toggle keyspace off", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		m.KeyspaceSubActive = true
		result, _ := m.handleKeysScreen(tea.KeyPressMsg{Code: 'e', Mod: tea.ModCtrl})
		model := result.(Model)
		if model.KeyspaceSubActive {
			t.Error("expected KeyspaceSubActive off")
		}
	})
	t.Run("W tree view", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		_, cmd := m.handleKeysScreen(keyMsg('W'))
		if cmd == nil {
			t.Error("expected cmd")
		}
	})
	t.Run("ctrl+g redis config", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		_, cmd := m.handleKeysScreen(tea.KeyPressMsg{Code: 'g', Mod: tea.ModCtrl})
		if cmd == nil {
			t.Error("expected cmd")
		}
	})
	t.Run("ctrl+x expiring keys", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		m.Keys = []types.RedisKey{
			{Key: "a", TTL: 30 * time.Second},
			{Key: "b", TTL: 500 * time.Second},
			{Key: "c", TTL: 0},
		}
		result, _ := m.handleKeysScreen(tea.KeyPressMsg{Code: 'x', Mod: tea.ModCtrl})
		model := result.(Model)
		if len(model.ExpiringKeys) != 1 {
			t.Errorf("expected 1 expiring, got %d", len(model.ExpiringKeys))
		}
	})
	t.Run("esc clear pattern", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		m.KeyPattern = "foo"
		_, cmd := m.handleKeysScreen(tea.KeyPressMsg{Code: tea.KeyEsc})
		if cmd == nil {
			t.Error("expected load cmd")
		}
	})
	t.Run("esc exit", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		result, _ := m.handleKeysScreen(tea.KeyPressMsg{Code: tea.KeyEsc})
		model := result.(Model)
		if model.Screen != types.ScreenConnections {
			t.Errorf("expected ScreenConnections, got %v", model.Screen)
		}
	})
}

func TestHandleKeysScreen_PatternInput(t *testing.T) {
	t.Run("enter wraps pattern", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		m.Inputs.PatternInput.Focus()
		m.Inputs.PatternInput.SetValue("user")
		result, _ := m.handleKeysScreen(tea.KeyPressMsg{Code: tea.KeyEnter})
		model := result.(Model)
		if model.KeyPattern != "*user*" {
			t.Errorf("expected *user*, got %q", model.KeyPattern)
		}
	})
	t.Run("enter keeps wildcard pattern", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		m.Inputs.PatternInput.Focus()
		m.Inputs.PatternInput.SetValue("user:*")
		result, _ := m.handleKeysScreen(tea.KeyPressMsg{Code: tea.KeyEnter})
		model := result.(Model)
		if model.KeyPattern != "user:*" {
			t.Errorf("expected user:*, got %q", model.KeyPattern)
		}
	})
	t.Run("enter empty", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		m.Inputs.PatternInput.Focus()
		_, cmd := m.handleKeysScreen(tea.KeyPressMsg{Code: tea.KeyEnter})
		if cmd == nil {
			t.Error("expected reload cmd")
		}
	})
	t.Run("esc clears", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		m.Inputs.PatternInput.Focus()
		m.Inputs.PatternInput.SetValue("foo")
		_, cmd := m.handleKeysScreen(tea.KeyPressMsg{Code: tea.KeyEsc})
		if cmd == nil {
			t.Error("expected reload cmd")
		}
	})
	t.Run("default debounces", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		m.Inputs.PatternInput.Focus()
		_, cmd := m.handleKeysScreen(keyMsg('x'))
		if cmd == nil {
			t.Error("expected debounce cmd")
		}
	})
}

func TestSortKeys(t *testing.T) {
	t.Run("name to type", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		m.Keys = []types.RedisKey{
			{Key: "b", Type: types.KeyTypeList, TTL: 2},
			{Key: "a", Type: types.KeyTypeString, TTL: 1},
		}
		m.SortBy = "name"
		m.SortAsc = true
		m.sortKeys()
		if m.SortBy != "type" {
			t.Errorf("expected SortBy=type, got %q", m.SortBy)
		}
	})
	t.Run("type to ttl", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		m.Keys = []types.RedisKey{{Key: "a", TTL: 2}, {Key: "b", TTL: 1}}
		m.SortBy = "type"
		m.sortKeys()
		if m.SortBy != "ttl" {
			t.Errorf("expected SortBy=ttl, got %q", m.SortBy)
		}
	})
	t.Run("ttl to name", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		m.Keys = []types.RedisKey{{Key: "b"}, {Key: "a"}}
		m.SortBy = "ttl"
		m.sortKeys()
		if m.SortBy != "name" {
			t.Errorf("expected SortBy=name, got %q", m.SortBy)
		}
	})
	t.Run("default to name", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		m.Keys = []types.RedisKey{{Key: "b"}, {Key: "a"}}
		m.SortBy = "unknown"
		m.sortKeys()
		if m.SortBy != "name" {
			t.Errorf("expected SortBy=name, got %q", m.SortBy)
		}
	})
	t.Run("descending", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		m.Keys = []types.RedisKey{{Key: "a"}, {Key: "b"}}
		m.SortBy = "ttl" // will become name
		m.SortAsc = false
		m.sortKeys()
		if m.Keys[0].Key != "b" {
			t.Errorf("expected b first, got %q", m.Keys[0].Key)
		}
	})
}

func TestHandleKeyDetailScreen(t *testing.T) {
	newModelWithKey := func(t *testing.T, keyType types.KeyType) (Model, *types.RedisKey) {
		m, _, _ := newTestModel(t)
		key := &types.RedisKey{Key: "foo", Type: keyType}
		m.CurrentKey = key
		m.CurrentValue = types.RedisValue{
			Type:        keyType,
			StringValue: "hello",
			JSONValue:   `{"a":1}`,
			ListValue:   []string{"a", "b"},
			SetValue:    []string{"x", "y"},
			HashValue:   map[string]string{"k": "v"},
		}
		return m, key
	}

	t.Run("d delete", func(t *testing.T) {
		m, _ := newModelWithKey(t, types.KeyTypeString)
		result, _ := m.handleKeyDetailScreen(keyMsg('d'))
		model := result.(Model)
		if model.Screen != types.ScreenConfirmDelete {
			t.Errorf("expected ScreenConfirmDelete, got %v", model.Screen)
		}
	})
	t.Run("d delete nil", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		_, _ = m.handleKeyDetailScreen(keyMsg('d'))
	})
	t.Run("t ttl editor", func(t *testing.T) {
		m, _ := newModelWithKey(t, types.KeyTypeString)
		result, _ := m.handleKeyDetailScreen(keyMsg('t'))
		model := result.(Model)
		if model.Screen != types.ScreenTTLEditor {
			t.Errorf("expected ScreenTTLEditor, got %v", model.Screen)
		}
	})
	t.Run("t ttl nil", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		_, _ = m.handleKeyDetailScreen(keyMsg('t'))
	})
	t.Run("r reload", func(t *testing.T) {
		m, _ := newModelWithKey(t, types.KeyTypeString)
		_, cmd := m.handleKeyDetailScreen(keyMsg('r'))
		if cmd == nil {
			t.Error("expected reload cmd")
		}
	})
	t.Run("r reload nil", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		_, _ = m.handleKeyDetailScreen(keyMsg('r'))
	})
	t.Run("e edit string", func(t *testing.T) {
		m, _ := newModelWithKey(t, types.KeyTypeString)
		result, _ := m.handleKeyDetailScreen(keyMsg('e'))
		model := result.(Model)
		if model.Screen != types.ScreenEditValue {
			t.Errorf("expected ScreenEditValue, got %v", model.Screen)
		}
	})
	t.Run("e edit binary string refused", func(t *testing.T) {
		m, _ := newModelWithKey(t, types.KeyTypeString)
		m.CurrentValue.StringValue = "\xac\xed\x00\x05sr\x00&com.example.Value"
		result, cmd := m.handleKeyDetailScreen(keyMsg('e'))
		model := result.(Model)
		if model.Screen == types.ScreenEditValue {
			t.Error("binary string should not open editor")
		}
		if model.VimEditor != nil {
			t.Error("expected no editor")
		}
		if cmd != nil {
			t.Error("expected no cmd")
		}
		if !strings.Contains(model.StatusMsg, "binary") {
			t.Errorf("StatusMsg = %q, want binary refusal", model.StatusMsg)
		}
	})
	t.Run("e edit json", func(t *testing.T) {
		m, _ := newModelWithKey(t, types.KeyTypeJSON)
		result, _ := m.handleKeyDetailScreen(keyMsg('e'))
		model := result.(Model)
		if model.Screen != types.ScreenEditValue {
			t.Errorf("expected ScreenEditValue, got %v", model.Screen)
		}
	})
	t.Run("e edit string with json content", func(t *testing.T) {
		m, _ := newModelWithKey(t, types.KeyTypeString)
		m.CurrentValue.StringValue = `{"a":1}`
		_, _ = m.handleKeyDetailScreen(keyMsg('e'))
	})
	t.Run("e edit non-string non-json", func(t *testing.T) {
		m, _ := newModelWithKey(t, types.KeyTypeList)
		_, _ = m.handleKeyDetailScreen(keyMsg('e'))
	})
	t.Run("a add to collection", func(t *testing.T) {
		m, _ := newModelWithKey(t, types.KeyTypeList)
		result, _ := m.handleKeyDetailScreen(keyMsg('a'))
		model := result.(Model)
		if model.Screen != types.ScreenAddToCollection {
			t.Errorf("expected ScreenAddToCollection, got %v", model.Screen)
		}
	})
	t.Run("a string no-op", func(t *testing.T) {
		m, _ := newModelWithKey(t, types.KeyTypeString)
		_, _ = m.handleKeyDetailScreen(keyMsg('a'))
	})
	t.Run("x remove from collection", func(t *testing.T) {
		m, _ := newModelWithKey(t, types.KeyTypeList)
		result, _ := m.handleKeyDetailScreen(keyMsg('x'))
		model := result.(Model)
		if model.Screen != types.ScreenRemoveFromCollection {
			t.Errorf("expected ScreenRemoveFromCollection, got %v", model.Screen)
		}
	})
	t.Run("x string no-op", func(t *testing.T) {
		m, _ := newModelWithKey(t, types.KeyTypeString)
		_, _ = m.handleKeyDetailScreen(keyMsg('x'))
	})
	t.Run("x hll no-op", func(t *testing.T) {
		m, _ := newModelWithKey(t, types.KeyTypeHyperLogLog)
		_, _ = m.handleKeyDetailScreen(keyMsg('x'))
	})
	t.Run("R rename", func(t *testing.T) {
		m, _ := newModelWithKey(t, types.KeyTypeString)
		result, _ := m.handleKeyDetailScreen(keyMsg('R'))
		model := result.(Model)
		if model.Screen != types.ScreenRenameKey {
			t.Errorf("expected ScreenRenameKey, got %v", model.Screen)
		}
	})
	t.Run("c copy", func(t *testing.T) {
		m, _ := newModelWithKey(t, types.KeyTypeString)
		result, _ := m.handleKeyDetailScreen(keyMsg('c'))
		model := result.(Model)
		if model.Screen != types.ScreenCopyKey {
			t.Errorf("expected ScreenCopyKey, got %v", model.Screen)
		}
	})
	t.Run("f favorite add", func(t *testing.T) {
		m, _ := newModelWithKey(t, types.KeyTypeString)
		m.CurrentConn = &types.Connection{ID: 1, Name: "n"}
		_, cmd := m.handleKeyDetailScreen(keyMsg('f'))
		if cmd == nil {
			t.Error("expected cmd")
		}
	})
	t.Run("f favorite remove", func(t *testing.T) {
		m, _ := newModelWithKey(t, types.KeyTypeString)
		m.CurrentConn = &types.Connection{ID: 1, Name: "n"}
		m.CurrentKey.IsFavorite = true
		_, cmd := m.handleKeyDetailScreen(keyMsg('f'))
		if cmd == nil {
			t.Error("expected cmd")
		}
	})
	t.Run("w watch start", func(t *testing.T) {
		m, _ := newModelWithKey(t, types.KeyTypeString)
		_, cmd := m.handleKeyDetailScreen(keyMsg('w'))
		if cmd == nil {
			t.Error("expected cmd")
		}
	})
	t.Run("w watch stop", func(t *testing.T) {
		m, _ := newModelWithKey(t, types.KeyTypeString)
		m.WatchActive = true
		m.WatchKey = "foo"
		result, _ := m.handleKeyDetailScreen(keyMsg('w'))
		model := result.(Model)
		if model.WatchActive {
			t.Error("expected watch stopped")
		}
	})
	t.Run("h history", func(t *testing.T) {
		m, _ := newModelWithKey(t, types.KeyTypeString)
		_, cmd := m.handleKeyDetailScreen(keyMsg('h'))
		if cmd == nil {
			t.Error("expected cmd")
		}
	})
	t.Run("y copy clipboard", func(t *testing.T) {
		m, _ := newModelWithKey(t, types.KeyTypeString)
		_, cmd := m.handleKeyDetailScreen(keyMsg('y'))
		if cmd == nil {
			t.Error("expected cmd")
		}
	})
	t.Run("y copy protobuf decoded", func(t *testing.T) {
		m, _ := newModelWithKey(t, types.KeyTypeProtobuf)
		m.CurrentValue = types.RedisValue{
			Type:         types.KeyTypeProtobuf,
			StringValue:  "raw-binary",
			DecodedValue: "1: \"decoded\"\n",
		}
		_, cmd := m.handleKeyDetailScreen(keyMsg('y'))
		if cmd == nil {
			t.Error("expected cmd")
		}
	})
	t.Run("a ignored for protobuf", func(t *testing.T) {
		m, _ := newModelWithKey(t, types.KeyTypeProtobuf)
		result, _ := m.handleKeyDetailScreen(keyMsg('a'))
		model := result.(Model)
		if model.Screen == types.ScreenAddToCollection {
			t.Error("protobuf should not open add-to-collection")
		}
	})
	t.Run("x ignored for protobuf", func(t *testing.T) {
		m, _ := newModelWithKey(t, types.KeyTypeProtobuf)
		result, _ := m.handleKeyDetailScreen(keyMsg('x'))
		model := result.(Model)
		if model.Screen == types.ScreenRemoveFromCollection {
			t.Error("protobuf should not open remove-from-collection")
		}
	})
	t.Run("J json path", func(t *testing.T) {
		m, _ := newModelWithKey(t, types.KeyTypeString)
		result, _ := m.handleKeyDetailScreen(keyMsg('J'))
		model := result.(Model)
		if model.Screen != types.ScreenJSONPath {
			t.Errorf("expected ScreenJSONPath, got %v", model.Screen)
		}
	})
	t.Run("J non-string no-op", func(t *testing.T) {
		m, _ := newModelWithKey(t, types.KeyTypeList)
		_, _ = m.handleKeyDetailScreen(keyMsg('J'))
	})
	t.Run("up cursor detail", func(t *testing.T) {
		m, _ := newModelWithKey(t, types.KeyTypeString)
		m.Height = 40
		m.Width = 120
		m.CurrentValue = types.RedisValue{Type: types.KeyTypeString, StringValue: strings.Repeat("line\n", 20)}
		m.DetailCursor = 3
		result, _ := m.handleKeyDetailScreen(tea.KeyPressMsg{Code: tea.KeyUp})
		model := result.(Model)
		if model.DetailCursor != 2 {
			t.Errorf("expected cursor 2, got %d", model.DetailCursor)
		}
	})
	t.Run("up scroll item", func(t *testing.T) {
		m, _ := newModelWithKey(t, types.KeyTypeList)
		m.SelectedItemIdx = 1
		m.DetailCursor = 0
		result, _ := m.handleKeyDetailScreen(keyMsg('k'))
		model := result.(Model)
		if model.SelectedItemIdx != 0 {
			t.Errorf("expected 0, got %d", model.SelectedItemIdx)
		}
	})
	t.Run("down cursor", func(t *testing.T) {
		m, _ := newModelWithKey(t, types.KeyTypeString)
		m.CurrentValue = types.RedisValue{Type: types.KeyTypeString, StringValue: "a\nb\nc\nd\ne"}
		m.DetailCursor = 0
		result, _ := m.handleKeyDetailScreen(keyMsg('j'))
		if result.(Model).DetailCursor != 1 {
			t.Errorf("expected cursor 1, got %d", result.(Model).DetailCursor)
		}
	})
	t.Run("down cursor clamps at end", func(t *testing.T) {
		m, _ := newModelWithKey(t, types.KeyTypeString)
		m.CurrentValue = types.RedisValue{Type: types.KeyTypeString, StringValue: "only"}
		m.DetailCursor = 0
		result, _ := m.handleKeyDetailScreen(keyMsg('j'))
		if result.(Model).DetailCursor != 0 {
			t.Errorf("expected cursor stay 0, got %d", result.(Model).DetailCursor)
		}
	})
	t.Run("pgdown clamps at end", func(t *testing.T) {
		m, _ := newModelWithKey(t, types.KeyTypeString)
		m.CurrentValue = types.RedisValue{Type: types.KeyTypeString, StringValue: "a\nb"}
		m.DetailCursor = 0
		result, _ := m.handleKeyDetailScreen(tea.KeyPressMsg{Code: tea.KeyPgDown})
		if result.(Model).DetailCursor != 1 {
			t.Errorf("expected cursor 1, got %d", result.(Model).DetailCursor)
		}
	})
	t.Run("end empty content", func(t *testing.T) {
		m, _ := newModelWithKey(t, types.KeyTypeString)
		m.CurrentValue = types.RedisValue{Type: types.KeyTypeString, StringValue: ""}
		result, _ := m.handleKeyDetailScreen(tea.KeyPressMsg{Code: tea.KeyEnd})
		if result.(Model).DetailCursor != 0 {
			t.Errorf("expected 0, got %d", result.(Model).DetailCursor)
		}
	})
	t.Run("pgup detail", func(t *testing.T) {
		m, _ := newModelWithKey(t, types.KeyTypeString)
		m.Height = 40
		m.Width = 120
		m.CurrentValue = types.RedisValue{Type: types.KeyTypeString, StringValue: strings.Repeat("line\n", 40)}
		m.DetailCursor = 20
		result, _ := m.handleKeyDetailScreen(tea.KeyPressMsg{Code: tea.KeyPgUp})
		if result.(Model).DetailCursor != 10 {
			t.Errorf("expected cursor 10, got %d", result.(Model).DetailCursor)
		}
	})
	t.Run("pgdown detail", func(t *testing.T) {
		m, _ := newModelWithKey(t, types.KeyTypeString)
		m.CurrentValue = types.RedisValue{Type: types.KeyTypeString, StringValue: strings.Repeat("line\n", 50)}
		_, _ = m.handleKeyDetailScreen(tea.KeyPressMsg{Code: tea.KeyPgDown})
	})
	t.Run("home detail", func(t *testing.T) {
		m, _ := newModelWithKey(t, types.KeyTypeString)
		m.DetailCursor = 5
		result, _ := m.handleKeyDetailScreen(tea.KeyPressMsg{Code: tea.KeyHome})
		model := result.(Model)
		if model.DetailCursor != 0 {
			t.Errorf("expected cursor 0, got %d", model.DetailCursor)
		}
	})
	t.Run("g home", func(t *testing.T) {
		m, _ := newModelWithKey(t, types.KeyTypeString)
		_, _ = m.handleKeyDetailScreen(keyMsg('g'))
	})
	t.Run("end detail", func(t *testing.T) {
		m, _ := newModelWithKey(t, types.KeyTypeString)
		_, _ = m.handleKeyDetailScreen(tea.KeyPressMsg{Code: tea.KeyEnd})
	})
	t.Run("G end", func(t *testing.T) {
		m, _ := newModelWithKey(t, types.KeyTypeString)
		_, _ = m.handleKeyDetailScreen(keyMsg('G'))
	})
	t.Run("esc exit", func(t *testing.T) {
		m, _ := newModelWithKey(t, types.KeyTypeString)
		result, _ := m.handleKeyDetailScreen(tea.KeyPressMsg{Code: tea.KeyEsc})
		model := result.(Model)
		if model.Screen != types.ScreenKeys {
			t.Errorf("expected ScreenKeys, got %v", model.Screen)
		}
		if model.CurrentKey != nil {
			t.Error("expected CurrentKey cleared")
		}
	})
	t.Run("esc drops the stale cached preview", func(t *testing.T) {
		m, _ := newModelWithKey(t, types.KeyTypeString)
		m.Keys = []types.RedisKey{*m.CurrentKey}
		m.previewCache = map[string]cachedPreview{m.CurrentKey.Key: {}}
		m.previewInflight = map[string]bool{}
		_, cmd := m.handleKeyDetailScreen(tea.KeyPressMsg{Code: tea.KeyEsc})
		if len(m.previewCache) != 0 {
			t.Error("expected cached preview dropped")
		}
		if cmd == nil {
			t.Error("expected preview reload")
		}
	})
	t.Run("repeated detail visits release the dropped bytes", func(t *testing.T) {
		m, _ := newModelWithKey(t, types.KeyTypeString)
		key := *m.CurrentKey
		m.Keys = []types.RedisKey{key}
		m.previewCache = map[string]cachedPreview{"other": {size: 10}}
		m.previewInflight = map[string]bool{}
		m.previewBytes = 10
		value := types.RedisValue{Type: types.KeyTypeString, StringValue: "value"}
		for range 5 {
			result, _ := m.Update(types.KeyPreviewLoadedMsg{Key: key.Key, Value: value})
			m = result.(Model)
			m.CurrentKey = &key
			m.Screen = types.ScreenKeyDetail
			result, _ = m.handleKeyDetailScreen(tea.KeyPressMsg{Code: tea.KeyEsc})
			m = result.(Model)
			if m.previewBytes != 10 {
				t.Fatalf("expected 10 bytes after leaving detail, got %d", m.previewBytes)
			}
		}
		if _, ok := m.previewCache["other"]; !ok {
			t.Error("expected unrelated preview kept")
		}
	})
}

func TestDetailSearch(t *testing.T) {
	press := func(t *testing.T, m Model, keys ...tea.KeyPressMsg) Model {
		t.Helper()
		for _, k := range keys {
			result, cmd := m.handleKeyDetailScreen(k)
			m = result.(Model)
			if k.Code == tea.KeyEnter && cmd != nil {
				result, _ = m.Update(cmd())
				m = result.(Model)
			}
		}
		return m
	}
	typed := func(s string) []tea.KeyPressMsg {
		var out []tea.KeyPressMsg
		for _, r := range s {
			out = append(out, keyMsg(r))
		}
		return out
	}
	newDetail := func(t *testing.T) Model {
		m, _, _ := newTestModel(t)
		m.Screen = types.ScreenKeyDetail
		m.CurrentKey = &types.RedisKey{Key: "k", Type: types.KeyTypeString}
		m.CurrentValue = types.RedisValue{Type: types.KeyTypeString}
		m.DetailRendered = "alpha\nBeta\ngamma\nbeta two"
		return m
	}
	enter := tea.KeyPressMsg{Code: tea.KeyEnter}

	t.Run("finds matches ignoring case and cycles both ways", func(t *testing.T) {
		m := press(t, newDetail(t), append(append([]tea.KeyPressMsg{keyMsg('/')}, typed("beta")...), enter)...)
		if m.DetailCursor != 1 || m.StatusMsg != `Match 1/2 for "beta"` {
			t.Fatalf("expected first match, got cursor %d status %q", m.DetailCursor, m.StatusMsg)
		}
		if m = press(t, m, keyMsg('n')); m.DetailCursor != 3 {
			t.Errorf("expected n to reach line 3, got %d", m.DetailCursor)
		}
		if m = press(t, m, keyMsg('n')); m.DetailCursor != 1 {
			t.Errorf("expected n to wrap to line 1, got %d", m.DetailCursor)
		}
		if m = press(t, m, keyMsg('N')); m.DetailCursor != 3 {
			t.Errorf("expected N to wrap back to line 3, got %d", m.DetailCursor)
		}
	})
	t.Run("enter scans off the UI goroutine and drops stale results", func(t *testing.T) {
		m := press(t, newDetail(t), append([]tea.KeyPressMsg{keyMsg('/')}, typed("beta")...)...)
		result, cmd := m.handleKeyDetailScreen(enter)
		m = result.(Model)
		if cmd == nil || m.detailHits != nil || m.DetailCursor != 0 {
			t.Fatalf("expected enter to queue a scan without hits, got cmd %v hits %v", cmd != nil, m.detailHits)
		}
		scanned := cmd()
		tests := []struct {
			name   string
			bump   bool
			cursor int
			status string
		}{
			{"stale result dropped", true, 0, ""},
			{"current result applied", false, 1, `Match 1/2 for "beta"`},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				mm := m
				if tt.bump {
					mm.detailSearchSeq++
				}
				result, _ := mm.Update(scanned)
				if got := result.(Model); got.DetailCursor != tt.cursor || got.StatusMsg != tt.status {
					t.Errorf("expected cursor %d status %q, got %d %q", tt.cursor, tt.status, got.DetailCursor, got.StatusMsg)
				}
			})
		}
	})
	t.Run("esc restores the applied query", func(t *testing.T) {
		tests := []struct {
			name, prior, want, status string
		}{
			{"after an edit", "beta", "beta", `Match 2/2 for "beta"`},
			{"with no prior search", "", "", ""},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				m := press(t, newDetail(t), append([]tea.KeyPressMsg{keyMsg('/')}, typed(tt.prior)...)...)
				if tt.prior != "" {
					result, scan := m.Update(types.DetailSearchMsg{Seq: m.detailSearchSeq})
					result, _ = result.(Model).Update(scan())
					m = result.(Model)
				}
				m = press(t, m, typed("zz")...)
				m = press(t, m, tea.KeyPressMsg{Code: tea.KeyEsc}, keyMsg('n'))
				if got := m.Inputs.DetailSearchInput.Value(); got != tt.want || m.StatusMsg != tt.status {
					t.Errorf("expected input %q status %q, got %q %q", tt.want, tt.status, got, m.StatusMsg)
				}
			})
		}
	})
	t.Run("updates live once typing pauses", func(t *testing.T) {
		m := press(t, newDetail(t), keyMsg('/'))
		m = press(t, m, typed("gam")...)
		seq := m.detailSearchSeq
		result, _ := m.Update(types.DetailSearchMsg{Seq: seq - 1})
		if result.(Model).detailMatches != nil {
			t.Fatal("expected a superseded pause ignored")
		}
		result, scan := m.Update(types.DetailSearchMsg{Seq: seq})
		m = result.(Model)
		result, _ = m.Update(scan())
		m = result.(Model)
		if m.DetailCursor != 2 || m.StatusMsg != `Match 1/1 for "gam"` || !m.Inputs.DetailSearchInput.Focused() {
			t.Fatalf("expected live jump to line 2 while typing, got cursor %d status %q", m.DetailCursor, m.StatusMsg)
		}
		if m = press(t, m, tea.KeyPressMsg{Code: tea.KeyLeft}, enter); m.DetailCursor != 2 || m.Inputs.DetailSearchInput.Focused() {
			t.Errorf("expected enter to keep the live match, got cursor %d", m.DetailCursor)
		}
	})
	t.Run("clearing the query returns to where the search began", func(t *testing.T) {
		m := press(t, newDetail(t), keyMsg('/'), keyMsg('b'))
		result, cmd := m.handleKeyDetailScreen(tea.KeyPressMsg{Code: tea.KeyBackspace})
		m = result.(Model)
		var pause tea.Msg
		for _, c := range cmd().(tea.BatchMsg) {
			if msg, ok := c().(types.DetailSearchMsg); ok {
				pause = msg
			}
		}
		result, scan := m.Update(pause)
		result, _ = result.(Model).Update(scan())
		if m = result.(Model); m.detailMatches != nil || m.DetailCursor != 0 {
			t.Errorf("expected no matches and the start cursor, got %v at %d", m.detailMatches, m.DetailCursor)
		}
	})
	t.Run("q and ? type into the query", func(t *testing.T) {
		m := newDetail(t)
		m = press(t, m, keyMsg('/'))
		result, _ := m.Update(keyMsg('q'))
		m = result.(Model)
		if m.Inputs.DetailSearchInput.Value() != "q" || m.Screen != types.ScreenKeyDetail {
			t.Errorf("expected q typed into search, got %q on %v", m.Inputs.DetailSearchInput.Value(), m.Screen)
		}
		if !strings.Contains(m.viewKeyDetail(), "q") {
			t.Error("expected search input in view")
		}
	})
	t.Run("no match and esc", func(t *testing.T) {
		m := press(t, newDetail(t), append(append([]tea.KeyPressMsg{keyMsg('/')}, typed("zzz")...), enter)...)
		if m.StatusMsg != `No matches for "zzz"` {
			t.Errorf("expected no-match status, got %q", m.StatusMsg)
		}
		m = press(t, m, keyMsg('/'), tea.KeyPressMsg{Code: tea.KeyEsc})
		if m.Inputs.DetailSearchInput.Focused() || m.Screen != types.ScreenKeyDetail {
			t.Error("expected esc to close search and stay in detail")
		}
		m.StatusMsg = ""
		if m = press(t, m, keyMsg('/'), enter, keyMsg('n')); m.StatusMsg != "" || m.detailMatches != nil {
			t.Errorf("expected an empty query to find nothing, got %q", m.StatusMsg)
		}
	})
	search := func(t *testing.T, m Model, q string) Model {
		t.Helper()
		return press(t, m, append(append([]tea.KeyPressMsg{keyMsg('/')}, typed(q)...), enter)...)
	}
	t.Run("finds text split across wrapped rows", func(t *testing.T) {
		w := detailContentWidth(detailBoxWidth(newDetail(t).Width))
		tests := []struct {
			name, line, q string
			want          int
		}{
			{"an id cut mid-word", strings.Repeat("x", w-3) + "needlehay", "needle", 1},
			{"a phrase cut at a space", strings.Repeat("y", w-8) + " two words here", "two words", 1},
			{"a hit on a continuation row", strings.Repeat("z", w) + "needle", "needle", 2},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				m := newDetail(t)
				m.DetailRendered = "first\n" + tt.line
				if rows := m.detailWrapped(); tt.want == 1 && strings.Contains(strings.Join(rows, "\n"), tt.q) {
					t.Fatalf("setup: %q is not split across rows %q", tt.q, rows)
				}
				if m = search(t, m, tt.q); m.DetailCursor != tt.want || m.StatusMsg != fmt.Sprintf("Match 1/1 for %q", tt.q) {
					t.Errorf("expected row %d, got cursor %d status %q", tt.want, m.DetailCursor, m.StatusMsg)
				}
			})
		}
	})
	resizeContent := "intro\n" + strings.Repeat("word ", 60) + "target end"
	t.Run("resizing remaps matches to the new rows", func(t *testing.T) {
		m := newDetail(t)
		m.DetailRendered = resizeContent
		m = search(t, m, "target")
		wide := m.DetailCursor
		if !strings.Contains(m.detailWrapped()[wide], "target") {
			t.Fatalf("expected the wide match on its row, got %q", m.detailWrapped()[wide])
		}
		result, _ := m.Update(tea.WindowSizeMsg{Width: 60, Height: m.Height})
		m = press(t, result.(Model), keyMsg('n'))
		if m.DetailCursor == wide || !strings.Contains(m.detailWrapped()[m.DetailCursor], "target") || m.StatusMsg != `Match 1/1 for "target"` {
			t.Errorf("expected n to land on the rewrapped match, got row %d %q", m.DetailCursor, m.detailWrapped()[m.DetailCursor])
		}
	})
	t.Run("a scan started before a resize lands on the new rows", func(t *testing.T) {
		m := newDetail(t)
		m.DetailRendered = resizeContent
		m = press(t, m, append([]tea.KeyPressMsg{keyMsg('/')}, typed("target")...)...)
		result, scan := m.Update(types.DetailSearchMsg{Seq: m.detailSearchSeq})
		result, _ = result.(Model).Update(tea.WindowSizeMsg{Width: 60, Height: m.Height})
		result, _ = result.(Model).Update(scan())
		if m = result.(Model); !strings.Contains(m.detailWrapped()[m.DetailCursor], "target") {
			t.Errorf("expected the old-width scan mapped to the new rows, got row %d %q", m.DetailCursor, m.detailWrapped()[m.DetailCursor])
		}
	})
	t.Run("reopening search drops the previous matches", func(t *testing.T) {
		m := press(t, search(t, newDetail(t), "beta"), keyMsg('/'))
		if m.detailMatches != nil || m.detailHits != nil {
			t.Fatalf("expected matches cleared with the query, got %v", m.detailMatches)
		}
		m.StatusMsg = ""
		if m = press(t, m, enter, keyMsg('n')); m.StatusMsg != "" || m.DetailCursor != 1 {
			t.Errorf("expected n to do nothing for an empty query, got cursor %d status %q", m.DetailCursor, m.StatusMsg)
		}
	})
	t.Run("a reload drops a pending scan", func(t *testing.T) {
		m := press(t, newDetail(t), append([]tea.KeyPressMsg{keyMsg('/')}, typed("gam")...)...)
		pause := types.DetailSearchMsg{Seq: m.detailSearchSeq}
		result, _ := m.Update(types.KeyValueLoadedMsg{Key: "k", Value: types.RedisValue{Type: types.KeyTypeString, StringValue: "new"}, Rendered: "new"})
		if _, cmd := result.(Model).handleDetailSearchMsg(pause); cmd != nil {
			t.Error("expected a scan queued before the reload ignored")
		}
	})
	t.Run("the view scrolls to a far match", func(t *testing.T) {
		m := newDetail(t)
		lines := make([]string, 200)
		for i := range lines {
			lines[i] = fmt.Sprintf("line %d", i)
		}
		lines[150] = "needle"
		m.DetailRendered = strings.Join(lines, "\n")
		m = search(t, m, "needle")
		if m.DetailCursor != 150 || m.DetailScroll == 0 || m.DetailCursor < m.DetailScroll || m.DetailCursor >= m.DetailScroll+detailMaxVisible(m.Height) {
			t.Errorf("expected the match scrolled into view, got cursor %d scroll %d", m.DetailCursor, m.DetailScroll)
		}
	})
	t.Run("n and N step from the cursor and wrap", func(t *testing.T) {
		tests := []struct {
			name      string
			from      int
			key       rune
			want, nth int
		}{
			{"n before the first match", 0, 'n', 1, 1},
			{"n on a match moves on", 3, 'n', 5, 3},
			{"n between matches", 4, 'n', 5, 3},
			{"n on the last match wraps", 5, 'n', 1, 1},
			{"N on a match moves back", 3, 'N', 1, 1},
			{"N between matches", 2, 'N', 1, 1},
			{"N on the first match wraps", 1, 'N', 5, 3},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				m := newDetail(t)
				m.DetailRendered = "a\nhit\nb\nHIT\nc\nhit hit"
				m = search(t, m, "hit")
				m.DetailCursor = tt.from
				if m = press(t, m, keyMsg(tt.key)); m.DetailCursor != tt.want || m.StatusMsg != fmt.Sprintf(`Match %d/3 for "hit"`, tt.nth) {
					t.Errorf("expected row %d, got cursor %d status %q", tt.want, m.DetailCursor, m.StatusMsg)
				}
			})
		}
	})
}

func TestLoadKeyValue(t *testing.T) {
	m, mock, _ := newTestModel(t)
	if err := mock.Connect(types.Connection{}); err != nil {
		t.Fatalf("connect failed: %v", err)
	}
	mock.SetKey("k", types.RedisValue{Type: types.KeyTypeString, StringValue: "hello"}, types.KeyTypeString, 0)
	if msg := m.loadKeyValue("k")().(types.KeyValueLoadedMsg); msg.Rendered != "hello" {
		t.Errorf("expected body built off the UI goroutine, got %q", msg.Rendered)
	}
	if msg := m.loadKeyValue("missing")().(types.KeyValueLoadedMsg); msg.Err == nil || msg.Rendered != "" {
		t.Errorf("expected error without a body, got %+v", msg)
	}
}

func TestCreateVimEditor(t *testing.T) {
	ed := createVimEditor("hello", 80, 24, "f.txt")
	if ed == nil {
		t.Fatal("expected non-nil editor")
	}
	if ed.Value() != "hello" {
		t.Errorf("expected content hello, got %q", ed.Value())
	}
	if ed.FileName() != "f.txt" {
		t.Errorf("expected fileName f.txt, got %q", ed.FileName())
	}
	edNoFile := createVimEditor("content", 80, 24, "")
	if edNoFile == nil {
		t.Fatal("expected non-nil editor")
	}
	if edNoFile.FileName() != "" {
		t.Errorf("expected empty fileName, got %q", edNoFile.FileName())
	}
}

func TestGetCollectionLength(t *testing.T) {
	tests := []struct {
		name     string
		value    types.RedisValue
		expected int
	}{
		{"list", types.RedisValue{Type: types.KeyTypeList, ListValue: []string{"a", "b"}}, 2},
		{"set", types.RedisValue{Type: types.KeyTypeSet, SetValue: []string{"a"}}, 1},
		{"zset", types.RedisValue{Type: types.KeyTypeZSet, ZSetValue: []types.ZSetMember{{Member: "a"}}}, 1},
		{"hash", types.RedisValue{Type: types.KeyTypeHash, HashValue: map[string]string{"k": "v"}}, 1},
		{"stream", types.RedisValue{Type: types.KeyTypeStream, StreamValue: []types.StreamEntry{{ID: "1"}}}, 1},
		{"geo", types.RedisValue{Type: types.KeyTypeGeo, GeoValue: []types.GeoMember{{Name: "a"}}}, 1},
		{"hll", types.RedisValue{Type: types.KeyTypeHyperLogLog}, 0},
		{"json", types.RedisValue{Type: types.KeyTypeJSON}, 0},
		{"bitmap", types.RedisValue{Type: types.KeyTypeBitmap}, 0},
		{"unknown", types.RedisValue{Type: "unknown"}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, _, _ := newTestModel(t)
			m.CurrentValue = tt.value
			if got := m.getCollectionLength(); got != tt.expected {
				t.Errorf("expected %d, got %d", tt.expected, got)
			}
		})
	}
}

func TestDetailPaging(t *testing.T) {
	press := func(t *testing.T, m Model, keys ...tea.KeyPressMsg) Model {
		t.Helper()
		for _, k := range keys {
			result, cmd := m.handleKeyDetailScreen(k)
			m = result.(Model)
			for cmd != nil {
				page, ok := cmd().(types.DetailPageMsg)
				if !ok {
					break
				}
				result, cmd = m.Update(page)
				m = result.(Model)
			}
		}
		return m
	}
	load := func(t *testing.T, fields int) Model {
		t.Helper()
		m, _, _ := newTestModel(t)
		v := types.RedisValue{Type: types.KeyTypeHash, HashValue: map[string]string{}}
		for i := range fields {
			v.HashValue[fmt.Sprintf("f%03d", i)] = "x"
		}
		m.CurrentKey = &types.RedisKey{Key: "h", Type: types.KeyTypeHash}
		result, _ := m.Update(types.KeyValueLoadedMsg{Key: "h", Value: v, Rendered: detailBody(v, detailPageEntries)})
		return result.(Model)
	}
	m := load(t, 130)
	if m.detailShown != detailPageEntries || m.detailTotal != 130 || m.detailContentLines() != detailPageEntries {
		t.Fatalf("first page = %d of %d, %d lines", m.detailShown, m.detailTotal, m.detailContentLines())
	}
	m = press(t, m, keyMsg('j'))
	if m.detailShown != 2*detailPageEntries {
		t.Errorf("nearing the end of a page loads the next: %d", m.detailShown)
	}
	for range 20 {
		m = press(t, m, tea.KeyPressMsg{Code: tea.KeyPgDown})
	}
	if m.detailShown != 130 || !strings.HasSuffix(m.DetailRendered, "◆ f129: x") {
		t.Errorf("paging stops at the last entry: %d", m.detailShown)
	}
	small := load(t, 3)
	if small = press(t, small, keyMsg('j')); small.detailShown != 3 {
		t.Errorf("a short value loads in one page: %d", small.detailShown)
	}
	m = load(t, 130)
	m.Height = 200
	if m = press(t, m, tea.KeyPressMsg{Code: tea.KeyEnd}); m.detailShown != 130 || m.DetailCursor != 129 {
		t.Errorf("G loads every entry: shown %d cursor %d", m.detailShown, m.DetailCursor)
	}
	m = load(t, 130)
	m.Height = 10
	m = press(t, m, keyMsg('/'), keyMsg('f'), keyMsg('1'), keyMsg('2'), keyMsg('0'))
	result, scan := m.Update(types.DetailSearchMsg{Seq: m.detailSearchSeq})
	result, _ = result.(Model).Update(scan())
	if m = result.(Model); m.detailShown != 130 || !strings.Contains(m.detailWrapped()[m.DetailCursor], "f120") {
		t.Errorf("search renders the unseen pages and lands on the match: shown %d", m.detailShown)
	}
	m = load(t, 130)
	result, cmd := m.handleKeyDetailScreen(keyMsg('j'))
	m = result.(Model)
	if cmd == nil || !m.detailPending || m.detailShown != detailPageEntries {
		t.Fatalf("a page renders off the UI goroutine: pending %v shown %d", m.detailPending, m.detailShown)
	}
	if result, again := m.handleKeyDetailScreen(keyMsg('j')); again != nil || result.(Model).detailShown != detailPageEntries {
		t.Error("no second page starts while one renders")
	}
	page := cmd().(types.DetailPageMsg)
	stale := page
	stale.Gen--
	if result, _ := m.Update(stale); !result.(Model).detailPending {
		t.Error("a page from an earlier load is dropped")
	}
	moved := page
	moved.From = 0
	if result, _ := m.Update(moved); result.(Model).detailPending || result.(Model).detailShown != detailPageEntries {
		t.Error("a page that no longer continues the body is dropped and frees the next request")
	}
	for _, from := range []int{page.From, 0} {
		result, _ = m.handleKeyDetailScreen(keyMsg('G'))
		g := result.(Model)
		if !g.detailWantAll {
			t.Fatal("G while a page renders is remembered")
		}
		late := page
		late.From = from
		result, cmd = g.Update(late)
		g = result.(Model)
		if cmd == nil {
			t.Fatalf("the remembered G renders the rest once the page lands (from %d)", from)
		}
		result, _ = g.Update(cmd())
		if g = result.(Model); g.detailShown != 130 || g.DetailCursor != g.detailLastLine() {
			t.Errorf("G after a pending page: shown %d cursor %d", g.detailShown, g.DetailCursor)
		}
	}
	m = load(t, 70)
	result, cmd = m.handleKeyDetailScreen(keyMsg('j'))
	m = result.(Model)
	result, _ = m.handleKeyDetailScreen(keyMsg('G'))
	m = result.(Model)
	result, again := m.Update(cmd())
	if m = result.(Model); again != nil || !strings.Contains(m.DetailRendered, "f069") || m.DetailCursor != m.detailLastLine() {
		t.Errorf("G while the last page renders lands on the end: shown %d cursor %d of %d", m.detailShown, m.DetailCursor, m.detailLastLine())
	}
	tv := types.RedisValue{Type: types.KeyTypeList, ListValue: []string{"a"}, Truncated: true, TotalCount: 9}
	if got := finishDetail(tv, detailBody(tv, 1)); got != "0. a\n(truncated — 9 total)" {
		t.Errorf("finish = %q", got)
	}
}
