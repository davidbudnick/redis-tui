package ui

import (
	"encoding/hex"
	"errors"
	"maps"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/davidbudnick/redis-tui/internal/types"
	"google.golang.org/protobuf/encoding/protowire"
)

func TestHandleKeysLoadedMsg(t *testing.T) {
	t.Run("success cursor zero replaces keys", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		m.Keys = []types.RedisKey{{Key: "old"}}
		m.KeyCursor = 0
		msg := types.KeysLoadedMsg{Keys: []types.RedisKey{{Key: "a"}, {Key: "b"}}, Cursor: 100, TotalKeys: 2}
		result, cmd := m.handleKeysLoadedMsg(msg)
		model := result.(Model)
		if len(model.Keys) != 2 {
			t.Errorf("expected 2 keys, got %d", len(model.Keys))
		}
		if model.SelectedKeyIdx != 0 {
			t.Errorf("expected SelectedKeyIdx=0, got %d", model.SelectedKeyIdx)
		}
		if cmd == nil {
			t.Error("expected preview cmd")
		}
	})
	t.Run("success cursor non-zero appends", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		m.Keys = []types.RedisKey{{Key: "existing"}}
		m.KeyCursor = 50
		msg := types.KeysLoadedMsg{Keys: []types.RedisKey{{Key: "new"}}, Cursor: 0}
		result, _ := m.handleKeysLoadedMsg(msg)
		model := result.(Model)
		if len(model.Keys) != 2 {
			t.Errorf("expected 2 keys, got %d", len(model.Keys))
		}
	})
	t.Run("success empty keys", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		msg := types.KeysLoadedMsg{Keys: []types.RedisKey{}}
		_, cmd := m.handleKeysLoadedMsg(msg)
		if cmd != nil {
			t.Error("expected nil cmd for empty keys")
		}
	})
	t.Run("error", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		msg := types.KeysLoadedMsg{Err: errors.New("boom")}
		result, _ := m.handleKeysLoadedMsg(msg)
		model := result.(Model)
		if !strings.HasPrefix(model.StatusMsg, "Error:") {
			t.Errorf("expected error status, got %q", model.StatusMsg)
		}
	})
}

func TestHandleKeyValueLoadedMsg(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		m.CurrentKey = &types.RedisKey{Key: "foo", Type: types.KeyTypeString}
		msg := types.KeyValueLoadedMsg{Key: "foo", Value: types.RedisValue{Type: types.KeyTypeString, StringValue: "bar"}}
		result, _ := m.handleKeyValueLoadedMsg(msg)
		model := result.(Model)
		if model.Screen != types.ScreenKeyDetail {
			t.Errorf("expected ScreenKeyDetail, got %v", model.Screen)
		}
		if model.CurrentValue.StringValue != "bar" {
			t.Errorf("expected value set, got %q", model.CurrentValue.StringValue)
		}
	})
	t.Run("type resolution updates current key type", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		m.CurrentKey = &types.RedisKey{Key: "foo", Type: types.KeyTypeString}
		msg := types.KeyValueLoadedMsg{Key: "foo", Value: types.RedisValue{Type: types.KeyTypeHyperLogLog}}
		result, _ := m.handleKeyValueLoadedMsg(msg)
		model := result.(Model)
		if model.CurrentKey.Type != types.KeyTypeHyperLogLog {
			t.Errorf("expected type updated, got %v", model.CurrentKey.Type)
		}
	})
	t.Run("error", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		msg := types.KeyValueLoadedMsg{Err: errors.New("boom")}
		result, _ := m.handleKeyValueLoadedMsg(msg)
		model := result.(Model)
		if !strings.HasPrefix(model.StatusMsg, "Error:") {
			t.Errorf("expected error status, got %q", model.StatusMsg)
		}
	})
}

func TestHandleKeyPreviewLoadedMsg(t *testing.T) {
	t.Run("success matching key", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		m.Keys = []types.RedisKey{{Key: "foo", Type: types.KeyTypeString}}
		m.SelectedKeyIdx = 0
		msg := types.KeyPreviewLoadedMsg{Key: "foo", Value: types.RedisValue{Type: types.KeyTypeString, StringValue: "v"}}
		result, _ := m.handleKeyPreviewLoadedMsg(msg)
		model := result.(Model)
		if model.PreviewKey != "foo" {
			t.Errorf("expected PreviewKey=foo, got %q", model.PreviewKey)
		}
	})
	t.Run("type resolution for preview", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		m.Keys = []types.RedisKey{{Key: "foo", Type: types.KeyTypeString}}
		m.SelectedKeyIdx = 0
		msg := types.KeyPreviewLoadedMsg{Key: "foo", Value: types.RedisValue{Type: types.KeyTypeHyperLogLog}}
		result, _ := m.handleKeyPreviewLoadedMsg(msg)
		model := result.(Model)
		if model.Keys[0].Type != types.KeyTypeHyperLogLog {
			t.Errorf("expected type updated, got %v", model.Keys[0].Type)
		}
	})
	t.Run("error sets status for selected key", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		m.Keys = []types.RedisKey{{Key: "foo"}}
		m.SelectedKeyIdx = 0
		m.PreviewKey = "foo"
		m.PreviewValue = types.RedisValue{StringValue: "stale"}
		m.PreviewRendered = "stale"
		msg := types.KeyPreviewLoadedMsg{Key: "foo", Err: errors.New("boom")}
		result, _ := m.handleKeyPreviewLoadedMsg(msg)
		model := result.(Model)
		if !strings.HasPrefix(model.StatusMsg, "Error:") {
			t.Errorf("expected error status, got %q", model.StatusMsg)
		}
		if model.PreviewKey != "" {
			t.Errorf("expected cleared PreviewKey, got %q", model.PreviewKey)
		}
		if model.PreviewRendered != "" {
			t.Errorf("expected cleared PreviewRendered, got %q", model.PreviewRendered)
		}
	})
	t.Run("error ignored for unselected key", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		m.Keys = []types.RedisKey{{Key: "foo"}}
		m.SelectedKeyIdx = 0
		m.PreviewKey = "foo"
		msg := types.KeyPreviewLoadedMsg{Key: "bar", Err: errors.New("boom")}
		result, _ := m.handleKeyPreviewLoadedMsg(msg)
		model := result.(Model)
		if model.StatusMsg != "" {
			t.Errorf("expected empty status, got %q", model.StatusMsg)
		}
		if model.PreviewKey != "foo" {
			t.Errorf("expected preview retained, got %q", model.PreviewKey)
		}
	})
	t.Run("key mismatch ignored", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		m.Keys = []types.RedisKey{{Key: "foo"}}
		m.SelectedKeyIdx = 0
		msg := types.KeyPreviewLoadedMsg{Key: "bar", Value: types.RedisValue{StringValue: "v"}}
		result, _ := m.handleKeyPreviewLoadedMsg(msg)
		model := result.(Model)
		if model.PreviewKey != "" {
			t.Errorf("expected no preview update, got %q", model.PreviewKey)
		}
	})
}

func TestHashPreview(t *testing.T) {
	v := types.RedisValue{Type: types.KeyTypeHash, HashValue: map[string]string{}}
	for i := range 10 {
		v.HashValue[strconv.Itoa(i)] = "a\nb\nc"
	}
	got := strings.Split(hashPreview(v, 6), "\n")
	if len(got) != 6 || got[0] != "◆ 0:" || got[5] != "… 8 more fields" {
		t.Errorf("expected 5 lines of fields 0-1 then a count of 8, got %q", got)
	}
	if all := hashPreview(v, 100); strings.Contains(all, "more fields") || strings.Count(all, "◆") != 10 {
		t.Errorf("expected every field when lines suffice, got %q", all)
	}
}

func TestPreviewSize(t *testing.T) {
	tests := []struct {
		name     string
		v        types.RedisValue
		rendered string
		want     int
	}{
		{"empty", types.RedisValue{}, "", 0},
		{"rendered", types.RedisValue{}, "xyz", 3},
		{"string", types.RedisValue{StringValue: "ab"}, "", 2},
		{"json", types.RedisValue{JSONValue: "{}"}, "", 2},
		{"decoded", types.RedisValue{DecodedValue: "abc"}, "", 3},
		{"hash", types.RedisValue{HashValue: map[string]string{"k": "vv", "kk": "v"}}, "", 6},
		{"list", types.RedisValue{ListValue: []string{"abc", "d"}}, "", 4},
		{"set", types.RedisValue{SetValue: []string{"ab", "c"}}, "", 3},
		{"zset", types.RedisValue{ZSetValue: []types.ZSetMember{{Member: "ee", Score: 1}}}, "", 2},
		{"stream", types.RedisValue{StreamValue: []types.StreamEntry{{ID: "1-0", Fields: map[string]any{"f": "vvv", "n": 12}}, {ID: "2-0"}}}, "", 3 + 1 + 3 + 1 + 2 + 3},
		{"mixed", types.RedisValue{
			StringValue: "ab",
			HashValue:   map[string]string{"k": "vv"},
			ListValue:   []string{"abc"},
			SetValue:    []string{"d"},
			ZSetValue:   []types.ZSetMember{{Member: "ee"}},
		}, "xyz", 3 + 2 + 3 + 3 + 1 + 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := previewSize(tt.v, tt.rendered); got != tt.want {
				t.Errorf("expected %d bytes, got %d", tt.want, got)
			}
		})
	}
}

func TestHandleKeyPreviewLoadedMsg_Cache(t *testing.T) {
	big := strings.Repeat("x", previewCacheBytes+1)
	tests := []struct {
		name         string
		seed         map[string]cachedPreview
		seedBytes    int
		gen          int
		msg          types.KeyPreviewLoadedMsg
		wantKeys     []string
		wantBytes    int
		wantInflight bool
		wantPreview  string
	}{
		{"stores miss", nil, 0, 0, types.KeyPreviewLoadedMsg{Key: "a", Rendered: "xy"}, []string{"a"}, 2, false, "a"},
		{"keeps others under budget", map[string]cachedPreview{"b": {size: 3}}, 3, 0, types.KeyPreviewLoadedMsg{Key: "a", Rendered: "xy"}, []string{"a", "b"}, 5, false, "a"},
		{"replaces same key without double counting", map[string]cachedPreview{"a": {size: 5}}, 5, 0, types.KeyPreviewLoadedMsg{Key: "a", Rendered: "xy"}, []string{"a"}, 2, false, "a"},
		{"evicts all when full", map[string]cachedPreview{"b": {size: previewCacheBytes - 1}}, previewCacheBytes - 1, 0, types.KeyPreviewLoadedMsg{Key: "a", Rendered: "xy"}, []string{"a"}, 2, false, "a"},
		{"skips entry larger than budget", map[string]cachedPreview{"b": {size: 3}}, 3, 0, types.KeyPreviewLoadedMsg{Key: "a", Value: types.RedisValue{Type: types.KeyTypeList, ListValue: []string{big}}}, []string{"b"}, 3, false, "a"},
		{"skips errors", map[string]cachedPreview{"b": {size: 3}}, 3, 0, types.KeyPreviewLoadedMsg{Key: "a", Err: errors.New("boom")}, []string{"b"}, 3, false, ""},
		{"rejects stale generation", map[string]cachedPreview{"b": {size: 3}}, 3, 1, types.KeyPreviewLoadedMsg{Key: "a", Rendered: "xy"}, []string{"b"}, 3, true, ""},
		{"accepts current generation", nil, 0, 2, types.KeyPreviewLoadedMsg{Key: "a", Rendered: "xy", Gen: 2}, []string{"a"}, 2, false, "a"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, _, _ := newTestModel(t)
			m.Keys = []types.RedisKey{{Key: "a"}}
			m.previewCache = map[string]cachedPreview{}
			maps.Copy(m.previewCache, tt.seed)
			m.previewInflight = map[string]bool{"a": true}
			m.previewBytes = tt.seedBytes
			m.previewGen = tt.gen
			result, _ := m.handleKeyPreviewLoadedMsg(tt.msg)
			got := result.(Model)
			if keys := slices.Sorted(maps.Keys(got.previewCache)); !slices.Equal(keys, tt.wantKeys) {
				t.Errorf("expected cached keys %v, got %v", tt.wantKeys, keys)
			}
			if got.previewBytes != tt.wantBytes {
				t.Errorf("expected %d bytes, got %d", tt.wantBytes, got.previewBytes)
			}
			if got.previewInflight["a"] != tt.wantInflight {
				t.Errorf("expected in-flight %v, got %v", tt.wantInflight, got.previewInflight["a"])
			}
			if got.PreviewKey != tt.wantPreview {
				t.Errorf("expected PreviewKey %q, got %q", tt.wantPreview, got.PreviewKey)
			}
		})
	}
}

func TestHandleKeysLoadedMsg_ReloadRejectsStalePreview(t *testing.T) {
	m, mock, _ := newTestModel(t)
	if err := mock.Connect(types.Connection{}); err != nil {
		t.Fatalf("connect failed: %v", err)
	}
	mock.SetKey("a", types.RedisValue{Type: types.KeyTypeString, StringValue: "old"}, types.KeyTypeString, 0)
	m.Keys = []types.RedisKey{{Key: "a"}}
	stale := firstPreviewLoad(t, m.selectKeyPreview())
	mock.SetKey("a", types.RedisValue{Type: types.KeyTypeString, StringValue: "new"}, types.KeyTypeString, 0)
	result, cmd := m.handleKeysLoadedMsg(types.KeysLoadedMsg{Keys: []types.RedisKey{{Key: "a"}}})
	m = result.(Model)
	if m.previewGen != 1 || !m.previewInflight["a"] {
		t.Fatalf("expected generation 1 with a fresh request, got gen %d inflight %v", m.previewGen, m.previewInflight)
	}
	fresh := firstPreviewLoad(t, cmd)
	result, _ = m.Update(stale)
	m = result.(Model)
	if len(m.previewCache) != 0 || m.PreviewKey != "" {
		t.Fatalf("expected stale result rejected, got cache %v preview %q", m.previewCache, m.PreviewKey)
	}
	result, _ = m.Update(fresh)
	m = result.(Model)
	if m.PreviewValue.StringValue != "new" || m.previewCache["a"].value.StringValue != "new" {
		t.Errorf("expected refreshed value, got %q", m.PreviewValue.StringValue)
	}
}

func TestHandleKeyDeletedMsg(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		m.Keys = []types.RedisKey{{Key: "a"}, {Key: "b"}, {Key: "c"}}
		m.SelectedKeyIdx = 2
		m.CurrentKey = &types.RedisKey{Key: "c"}
		msg := types.KeyDeletedMsg{Key: "c"}
		result, _ := m.handleKeyDeletedMsg(msg)
		model := result.(Model)
		if len(model.Keys) != 2 {
			t.Errorf("expected 2 keys, got %d", len(model.Keys))
		}
		if model.SelectedKeyIdx != 1 {
			t.Errorf("expected SelectedKeyIdx=1, got %d", model.SelectedKeyIdx)
		}
		if model.CurrentKey != nil {
			t.Error("expected CurrentKey cleared")
		}
	})
	t.Run("error", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		msg := types.KeyDeletedMsg{Key: "c", Err: errors.New("boom")}
		result, _ := m.handleKeyDeletedMsg(msg)
		model := result.(Model)
		if !strings.HasPrefix(model.StatusMsg, "Error:") {
			t.Errorf("expected error status, got %q", model.StatusMsg)
		}
	})
}

func TestHandleKeySetMsg(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		m.Screen = types.ScreenAddKey
		msg := types.KeySetMsg{Key: "foo"}
		result, cmd := m.handleKeySetMsg(msg)
		model := result.(Model)
		if model.Screen != types.ScreenKeys {
			t.Errorf("expected ScreenKeys, got %v", model.Screen)
		}
		if cmd == nil {
			t.Error("expected load keys cmd")
		}
	})
	t.Run("error", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		msg := types.KeySetMsg{Err: errors.New("boom")}
		result, cmd := m.handleKeySetMsg(msg)
		model := result.(Model)
		if !strings.HasPrefix(model.StatusMsg, "Error:") {
			t.Errorf("expected error status, got %q", model.StatusMsg)
		}
		if cmd != nil {
			t.Error("expected nil cmd on error")
		}
	})
}

func TestHandleKeyRenamedMsg(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		m.Keys = []types.RedisKey{{Key: "old"}}
		m.CurrentKey = &types.RedisKey{Key: "old"}
		msg := types.KeyRenamedMsg{OldKey: "old", NewKey: "new"}
		result, _ := m.handleKeyRenamedMsg(msg)
		model := result.(Model)
		if model.CurrentKey.Key != "new" {
			t.Errorf("expected renamed, got %q", model.CurrentKey.Key)
		}
		if model.Keys[0].Key != "new" {
			t.Errorf("expected keys renamed, got %q", model.Keys[0].Key)
		}
	})
	t.Run("error", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		msg := types.KeyRenamedMsg{Err: errors.New("boom")}
		result, _ := m.handleKeyRenamedMsg(msg)
		model := result.(Model)
		if !strings.HasPrefix(model.StatusMsg, "Error:") {
			t.Errorf("expected error status, got %q", model.StatusMsg)
		}
	})
}

func TestHandleKeyCopiedMsg(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		msg := types.KeyCopiedMsg{SourceKey: "a", DestKey: "b"}
		result, cmd := m.handleKeyCopiedMsg(msg)
		model := result.(Model)
		if !strings.Contains(model.StatusMsg, "b") {
			t.Errorf("unexpected status: %q", model.StatusMsg)
		}
		if cmd == nil {
			t.Error("expected load keys cmd")
		}
	})
	t.Run("error", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		msg := types.KeyCopiedMsg{Err: errors.New("boom")}
		result, _ := m.handleKeyCopiedMsg(msg)
		model := result.(Model)
		if !strings.HasPrefix(model.StatusMsg, "Error:") {
			t.Errorf("expected error status, got %q", model.StatusMsg)
		}
	})
}

func TestHandleValueEditedMsg(t *testing.T) {
	t.Run("success with current key", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		m.CurrentKey = &types.RedisKey{Key: "foo"}
		msg := types.ValueEditedMsg{Key: "foo"}
		_, cmd := m.handleValueEditedMsg(msg)
		if cmd == nil {
			t.Error("expected reload cmd")
		}
	})
	t.Run("success without current key", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		msg := types.ValueEditedMsg{}
		_, cmd := m.handleValueEditedMsg(msg)
		if cmd != nil {
			t.Error("expected nil cmd without current key")
		}
	})
	t.Run("error", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		msg := types.ValueEditedMsg{Err: errors.New("boom")}
		result, _ := m.handleValueEditedMsg(msg)
		model := result.(Model)
		if !strings.HasPrefix(model.StatusMsg, "Error:") {
			t.Errorf("expected error status, got %q", model.StatusMsg)
		}
	})
}

func TestHandleItemAddedToCollectionMsg(t *testing.T) {
	t.Run("success with current key", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		m.CurrentKey = &types.RedisKey{Key: "foo"}
		msg := types.ItemAddedToCollectionMsg{Key: "foo"}
		_, cmd := m.handleItemAddedToCollectionMsg(msg)
		if cmd == nil {
			t.Error("expected reload cmd")
		}
	})
	t.Run("success without current key", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		msg := types.ItemAddedToCollectionMsg{}
		_, cmd := m.handleItemAddedToCollectionMsg(msg)
		if cmd != nil {
			t.Error("expected nil cmd")
		}
	})
	t.Run("error", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		msg := types.ItemAddedToCollectionMsg{Err: errors.New("boom")}
		result, _ := m.handleItemAddedToCollectionMsg(msg)
		model := result.(Model)
		if !strings.HasPrefix(model.StatusMsg, "Error:") {
			t.Errorf("expected error status, got %q", model.StatusMsg)
		}
	})
}

func TestHandleItemRemovedFromCollectionMsg(t *testing.T) {
	t.Run("success with current key", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		m.CurrentKey = &types.RedisKey{Key: "foo"}
		msg := types.ItemRemovedFromCollectionMsg{Key: "foo"}
		_, cmd := m.handleItemRemovedFromCollectionMsg(msg)
		if cmd == nil {
			t.Error("expected reload cmd")
		}
	})
	t.Run("success without current key", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		msg := types.ItemRemovedFromCollectionMsg{}
		_, cmd := m.handleItemRemovedFromCollectionMsg(msg)
		if cmd != nil {
			t.Error("expected nil cmd")
		}
	})
	t.Run("error", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		msg := types.ItemRemovedFromCollectionMsg{Err: errors.New("boom")}
		result, _ := m.handleItemRemovedFromCollectionMsg(msg)
		model := result.(Model)
		if !strings.HasPrefix(model.StatusMsg, "Error:") {
			t.Errorf("expected error status, got %q", model.StatusMsg)
		}
	})
}

func TestHandleTTLSetMsg(t *testing.T) {
	t.Run("success with current key", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		m.CurrentKey = &types.RedisKey{Key: "foo"}
		m.Keys = []types.RedisKey{{Key: "foo"}, {Key: "bar"}}
		msg := types.TTLSetMsg{Key: "foo", TTL: 30 * time.Second}
		result, _ := m.handleTTLSetMsg(msg)
		model := result.(Model)
		if model.CurrentKey.TTL != 30*time.Second {
			t.Errorf("expected TTL updated, got %v", model.CurrentKey.TTL)
		}
		if model.Keys[0].TTL != 30*time.Second {
			t.Errorf("expected list TTL updated, got %v", model.Keys[0].TTL)
		}
	})
	t.Run("success without current key", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		msg := types.TTLSetMsg{Key: "foo"}
		_, _ = m.handleTTLSetMsg(msg)
	})
	t.Run("error", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		msg := types.TTLSetMsg{Err: errors.New("boom")}
		result, _ := m.handleTTLSetMsg(msg)
		model := result.(Model)
		if !strings.HasPrefix(model.StatusMsg, "Error:") {
			t.Errorf("expected error status, got %q", model.StatusMsg)
		}
	})
}

func TestHandleBatchTTLSetMsg(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		msg := types.BatchTTLSetMsg{Count: 5}
		_, cmd := m.handleBatchTTLSetMsg(msg)
		if cmd == nil {
			t.Error("expected load keys cmd")
		}
	})
	t.Run("error", func(t *testing.T) {
		m, _, _ := newTestModel(t)
		msg := types.BatchTTLSetMsg{Err: errors.New("boom")}
		result, _ := m.handleBatchTTLSetMsg(msg)
		model := result.(Model)
		if !strings.HasPrefix(model.StatusMsg, "Batch TTL error:") {
			t.Errorf("expected error status, got %q", model.StatusMsg)
		}
	})
}

func TestHandleKeyPreviewLoadedMsg_CachedTypes(t *testing.T) {
	m, _, _ := newTestModel(t)
	m.Keys = []types.RedisKey{{Key: "s", Type: types.KeyTypeString}}
	m.SelectedKeyIdx = 0
	msg := types.KeyPreviewLoadedMsg{Key: "s", Value: types.RedisValue{Type: types.KeyTypeString, StringValue: `{"a":1}`}}
	got, _ := m.handleKeyPreviewLoadedMsg(msg)
	model := got.(Model)
	if model.PreviewRendered == "" {
		t.Error("expected PreviewRendered for string JSON")
	}
	msg = types.KeyPreviewLoadedMsg{Key: "s", Value: types.RedisValue{Type: types.KeyTypeJSON, JSONValue: `{"b":2}`}}
	got, _ = model.handleKeyPreviewLoadedMsg(msg)
	model = got.(Model)
	if model.PreviewRendered == "" {
		t.Error("expected PreviewRendered for JSON")
	}
	msg = types.KeyPreviewLoadedMsg{Key: "s", Value: types.RedisValue{Type: types.KeyTypeProtobuf, DecodedValue: "1: 1\n", DecodedFormat: "protobuf"}}
	got, _ = model.handleKeyPreviewLoadedMsg(msg)
	model = got.(Model)
	if model.PreviewRendered == "" || !strings.Contains(model.PreviewRendered, "protobuf") {
		t.Errorf("expected protobuf preview render, got %q", model.PreviewRendered)
	}
	msg = types.KeyPreviewLoadedMsg{Key: "s", Value: types.RedisValue{Type: types.KeyTypeHash, HashValue: map[string]string{"f": "v"}}}
	got, _ = model.handleKeyPreviewLoadedMsg(msg)
	model = got.(Model)
	if model.PreviewRendered != "◆ f: v" {
		t.Errorf("expected hash preview to match detail, got %q", model.PreviewRendered)
	}
}

func TestHashPreview_CapsWithinField(t *testing.T) {
	tall := strings.Repeat("row\n", 50) + "last-row"
	tests := []struct {
		name     string
		value    string
		lines    int
		wantLen  int
		lastLine string
		lacks    string
	}{
		{"one tall field is cut to the line limit", tall, 6, 6, "… truncated", "last-row"},
		{"one gzip field is cut to the line limit", gzipString(t, tall), 6, 6, "… truncated", "last-row"},
		{"a large gzip field decodes only the preview cap", gzipString(t, strings.Repeat("word ", 40000)+"tail"), 3, 3, "  … truncated", "tail"},
		{"a field that fits is kept whole", "a\nb", 6, 3, "b", "truncated"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := hashPreview(types.RedisValue{Type: types.KeyTypeHash, HashValue: map[string]string{"f": tt.value}}, tt.lines)
			rows := strings.Split(got, "\n")
			if len(rows) != tt.wantLen || rows[len(rows)-1] != tt.lastLine || strings.Contains(got, tt.lacks) {
				t.Errorf("got %d rows ending %q", len(rows), rows[len(rows)-1])
			}
			if len(got) > previewFieldBytes+4096 {
				t.Errorf("preview is %d bytes", len(got))
			}
		})
	}
}

func TestHashPreview_ClipsLargeFieldBytes(t *testing.T) {
	got := hashPreview(types.RedisValue{Type: types.KeyTypeHash, HashValue: map[string]string{"f": strings.Repeat("x", previewFieldBytes*4) + "tail"}}, 6)
	if strings.Contains(got, "tail") || len(got) > previewFieldBytes+16 {
		t.Errorf("expected the field clipped to %d bytes, got %d", previewFieldBytes, len(got))
	}
}

func TestHashPreview_LargeFields(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 7))
	noise := make([]byte, 150<<10)
	for i := range noise {
		noise[i] = byte(r.Uint32())
	}
	text := hex.EncodeToString(noise)
	pb := protowire.AppendVarint(protowire.AppendTag(nil, 1, protowire.VarintType), 150)
	pb = protowire.AppendString(protowire.AppendTag(pb, 2, protowire.BytesType), text)
	gzText, gzPB := gzipString(t, text+"tail"), gzipString(t, string(pb))
	tests := []struct {
		name  string
		value string
		has   []string
		lacks string
		max   int
	}{
		{"gzip text over the field cap still decodes", gzText, []string{"(gzip+text, " + formatBytes(int64(len(gzText))) + " → ", text[:200], "… truncated"}, "tail", 2*previewFieldBytes + 64},
		{"gzip protobuf over the field cap still decodes", gzPB, []string{"(gzip+protobuf, " + formatBytes(int64(len(gzPB))) + " → ", "1: 150", `2: "` + text[:200]}, "\\x", 2*previewFieldBytes + 64},
		{"large plain text is clipped before formatting", text + "tail", []string{text[:200]}, "tail", previewFieldBytes + 16},
		{"large plain json is clipped before formatting", `{"a":"` + text + `"}`, []string{`{"a":"` + text[:200]}, `"a": `, previewFieldBytes + 16},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if len(tt.value) <= previewFieldBytes {
				t.Fatalf("field is only %d bytes", len(tt.value))
			}
			got := hashPreview(types.RedisValue{Type: types.KeyTypeHash, HashValue: map[string]string{"f": tt.value}}, 6)
			for _, want := range tt.has {
				if !strings.Contains(got, want) {
					t.Errorf("preview lacks %q: %.200q", want, got)
				}
			}
			if strings.Contains(got, tt.lacks) || len(got) > tt.max {
				t.Errorf("preview has %q or is %d bytes", tt.lacks, len(got))
			}
		})
	}
}

func TestClipUTF8(t *testing.T) {
	tests := []struct {
		name, in string
		n        int
		want     string
	}{
		{"short strings are kept", "abc", 5, "abc"},
		{"exact length is kept", "abc", 3, "abc"},
		{"ascii is cut at n", "abcdef", 4, "abcd"},
		{"never splits a rune", "aé", 2, "a"},
		{"a leading rune can clip to empty", "é", 1, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := clipUTF8(tt.in, tt.n); got != tt.want {
				t.Errorf("clipUTF8(%q, %d) = %q, want %q", tt.in, tt.n, got, tt.want)
			}
		})
	}
}

func TestRenderPreview_CapsGzip(t *testing.T) {
	big := gzipString(t, strings.Repeat("word ", 40000)+"tail")
	for _, v := range []types.RedisValue{
		{Type: types.KeyTypeString, StringValue: big},
		{Type: types.KeyTypeJSON, JSONValue: big},
	} {
		if got := renderPreview(v, 40); strings.Contains(got, "tail") || !strings.Contains(got, "… truncated") {
			t.Errorf("%s preview decoded the whole body: %d bytes", v.Type, len(got))
		}
	}
}
