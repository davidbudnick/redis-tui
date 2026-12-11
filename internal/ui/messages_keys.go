package ui

import (
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/davidbudnick/redis-tui/internal/types"

	tea "charm.land/bubbletea/v2"
)

// Key message handlers

func (m Model) handleKeysLoadedMsg(msg types.KeysLoadedMsg) (tea.Model, tea.Cmd) {
	m.Loading = false
	if msg.Err != nil {
		slog.Error("Failed to load keys", "error", msg.Err)
		m.StatusMsg = "Error: " + msg.Err.Error()
	} else {
		if m.KeyCursor == 0 {
			m.Keys = msg.Keys
			m.keysGen++
			m.SelectedKeyIdx = 0
			m.resetPreviews()
		} else {
			m.Keys = appendNewKeys(m.Keys, msg.Keys)
		}
		m.KeyCursor = msg.Cursor
		m.TotalKeys = msg.TotalKeys
		return m, m.selectKeyPreview()
	}
	return m, nil
}

// handleGroupKeysLoadedMsg merges the keys of an opened group into the loaded list.
func (m Model) handleGroupKeysLoadedMsg(msg types.GroupKeysLoadedMsg) (tea.Model, tea.Cmd) {
	if msg.Gen != m.keysGen {
		return m, nil
	}
	if msg.Err != nil {
		slog.Error("Failed to load group keys", "pattern", msg.Pattern, "error", msg.Err)
		m.StatusMsg = "Error: " + msg.Err.Error()
		return m, nil
	}
	m.Keys = appendNewKeys(m.Keys, msg.Keys)
	if msg.More {
		m.StatusMsg = fmt.Sprintf("Loaded the first %d keys matching %q", len(msg.Keys), msg.Pattern)
	}
	return m, nil
}

// appendNewKeys appends the keys from add that keys does not already hold.
func appendNewKeys(keys, add []types.RedisKey) []types.RedisKey {
	seen := make(map[string]bool, len(keys))
	for _, k := range keys {
		seen[k.Key] = true
	}
	for _, k := range add {
		if !seen[k.Key] {
			seen[k.Key] = true
			keys = append(keys, k)
		}
	}
	return keys
}

func (m Model) handleKeyValueLoadedMsg(msg types.KeyValueLoadedMsg) (tea.Model, tea.Cmd) {
	m.Loading = false
	if msg.Err != nil {
		slog.Error("Failed to load key value", "key", msg.Key, "error", msg.Err)
		m.StatusMsg = "Error: " + msg.Err.Error()
	} else {
		m.CurrentValue = msg.Value
		m.detailHits, m.detailMatches = nil, nil
		m.detailSearchSeq++
		raw := msg.Rendered
		if raw == "" {
			raw = detailBody(msg.Value, detailPageEntries)
		}
		m.detailTotal, _ = detailEntries(msg.Value)
		m.detailRaw, m.detailShown = raw, min(m.detailTotal, detailPageEntries)
		m.detailGen++
		m.detailPending, m.detailWantAll = false, false
		m.DetailRendered = finishDetail(msg.Value, raw)
		m.DetailScroll = 0
		m.DetailCursor = 0
		// On-demand type resolution: fill in type if it was not fetched during scan,
		// or update when GetValue detected a subtype (e.g. string→hyperloglog)
		if m.CurrentKey != nil && msg.Value.Type != "" && m.CurrentKey.Type != msg.Value.Type {
			m.CurrentKey.Type = msg.Value.Type
		}
		m.Screen = types.ScreenKeyDetail
	}
	return m, nil
}

// handlePreviewDueMsg loads the preview for Key when the selection still rests on it.
func (m Model) handlePreviewDueMsg(msg types.PreviewDueMsg) (tea.Model, tea.Cmd) {
	if m.SelectedKeyIdx < 0 || m.SelectedKeyIdx >= len(m.Keys) || m.Keys[m.SelectedKeyIdx].Key != msg.Key {
		return m, nil
	}
	return m, m.selectKeyPreview()
}

func (m Model) handleKeyPreviewLoadedMsg(msg types.KeyPreviewLoadedMsg) (tea.Model, tea.Cmd) {
	if msg.Gen != m.previewGen {
		return m, nil
	}
	delete(m.previewInflight, msg.Key)
	if msg.Err == nil && msg.Rendered == "" {
		msg.Rendered = renderPreview(msg.Value, m.Height)
	}
	if size := previewSize(msg.Value, msg.Rendered); msg.Err == nil && m.previewCache != nil && size <= previewCacheBytes {
		m.dropPreview(msg.Key)
		if m.previewBytes+size > previewCacheBytes {
			clear(m.previewCache)
			m.previewBytes = 0
		}
		m.previewCache[msg.Key] = cachedPreview{value: msg.Value, rendered: msg.Rendered, size: size}
		m.previewBytes += size
	}
	if msg.Err != nil {
		slog.Error("Failed to load key preview", "key", msg.Key, "error", msg.Err)
		if len(m.Keys) > 0 && m.SelectedKeyIdx < len(m.Keys) && m.Keys[m.SelectedKeyIdx].Key == msg.Key {
			m.StatusMsg = "Error: " + msg.Err.Error()
			m.PreviewKey = ""
			m.PreviewValue = types.RedisValue{}
			m.PreviewRendered = ""
		}
		return m, nil
	}
	if len(m.Keys) > 0 && m.SelectedKeyIdx < len(m.Keys) && m.Keys[m.SelectedKeyIdx].Key == msg.Key {
		m.PreviewKey = msg.Key
		m.PreviewValue = msg.Value
		m.PreviewRendered = msg.Rendered
		if msg.Value.Type != "" && m.Keys[m.SelectedKeyIdx].Type != msg.Value.Type {
			m.Keys[m.SelectedKeyIdx].Type = msg.Value.Type
		}
	}
	return m, nil
}

// renderPreview pre-renders a preview body for the keys panel, building only the lines a screen of the given height shows.
func renderPreview(v types.RedisValue, height int) string {
	switch v.Type {
	case types.KeyTypeString:
		return formatPreviewJSON(v.StringValue)
	case types.KeyTypeJSON:
		return formatPreviewJSON(v.JSONValue)
	case types.KeyTypeProtobuf:
		return formatProtobufValue(v)
	case types.KeyTypeHash:
		return hashPreview(v, max(height-6, 5))
	}
	return ""
}

// previewSize approximates the bytes a cached preview holds.
func previewSize(v types.RedisValue, rendered string) int {
	n := len(rendered) + len(v.StringValue) + len(v.JSONValue) + len(v.DecodedValue)
	for k, x := range v.HashValue {
		n += len(k) + len(x)
	}
	for _, x := range slices.Concat(v.ListValue, v.SetValue) {
		n += len(x)
	}
	for _, z := range v.ZSetValue {
		n += len(z.Member)
	}
	for _, e := range v.StreamValue {
		n += len(e.ID)
		for f, x := range e.Fields {
			n += len(f) + len(fmt.Sprint(x))
		}
	}
	return n
}

// hashPreview renders sorted hash fields until lines are filled, then counts the fields left out.
func hashPreview(v types.RedisValue, lines int) string {
	keys := slices.Sorted(maps.Keys(v.HashValue))
	var out []string
	for i, k := range keys {
		if len(out) >= lines-1 {
			return strings.Join(append(out[:lines-1], fmt.Sprintf("… %d more fields", len(keys)-i)), "\n")
		}
		var field strings.Builder
		writeHashField(&field, k, previewField(v.HashValue[k]))
		out = append(out, strings.Split(strings.TrimRight(field.String(), "\n"), "\n")...)
	}
	if len(out) > lines {
		out = append(out[:lines-1], "… truncated")
	}
	return strings.Join(out, "\n")
}

// previewField formats one hash field, clipping plain text before formatting and decoded output after.
func previewField(s string) string {
	if !strings.HasPrefix(s, "\x1f\x8b") && utf8.ValidString(s) {
		return formatPreviewJSON(clipUTF8(s, previewFieldBytes))
	}
	return clipUTF8(formatPreviewJSON(s), 2*previewFieldBytes)
}

// clipUTF8 cuts s to at most n bytes without splitting a rune.
func clipUTF8(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

func (m Model) handleKeyDeletedMsg(msg types.KeyDeletedMsg) (tea.Model, tea.Cmd) {
	m.Loading = false
	if msg.Err == nil {
		for i, k := range m.Keys {
			if k.Key == msg.Key {
				m.Keys = append(m.Keys[:i], m.Keys[i+1:]...)
				break
			}
		}
		if m.SelectedKeyIdx >= len(m.Keys) && m.SelectedKeyIdx > 0 {
			m.SelectedKeyIdx--
		}
		m.CurrentKey = nil
		m.StatusMsg = "Key deleted"
		m.Screen = types.ScreenKeys
	} else {
		slog.Error("Failed to delete key", "key", msg.Key, "error", msg.Err)
		m.StatusMsg = "Error: " + msg.Err.Error()
	}
	return m, nil
}

func (m Model) handleKeySetMsg(msg types.KeySetMsg) (tea.Model, tea.Cmd) {
	m.Loading = false
	if msg.Err != nil {
		slog.Error("Failed to set key", "key", msg.Key, "error", msg.Err)
		m.StatusMsg = "Error: " + msg.Err.Error()
		return m, nil
	}
	m.StatusMsg = "Key saved"
	m.Screen = types.ScreenKeys
	m.resetAddKeyInputs()
	return m, m.Cmds.LoadKeys(m.KeyPattern, 0, m.ScanSize)
}

func (m Model) handleKeyRenamedMsg(msg types.KeyRenamedMsg) (tea.Model, tea.Cmd) {
	m.Loading = false
	if msg.Err != nil {
		m.StatusMsg = "Error: " + msg.Err.Error()
	} else {
		m.StatusMsg = "Key renamed to " + msg.NewKey
		if m.CurrentKey != nil {
			m.CurrentKey.Key = msg.NewKey
			for i, k := range m.Keys {
				if k.Key == msg.OldKey {
					m.Keys[i].Key = msg.NewKey
					m.groupMemo.reset()
					m.idMemo.reset()
					break
				}
			}
		}
		m.Screen = types.ScreenKeyDetail
	}
	return m, nil
}

func (m Model) handleKeyCopiedMsg(msg types.KeyCopiedMsg) (tea.Model, tea.Cmd) {
	m.Loading = false
	if msg.Err != nil {
		m.StatusMsg = "Error: " + msg.Err.Error()
		return m, nil
	}
	m.StatusMsg = "Key copied to " + msg.DestKey
	m.Screen = types.ScreenKeyDetail
	m.KeyCursor = 0
	return m, m.Cmds.LoadKeys(m.KeyPattern, 0, m.ScanSize)
}

// Value message handlers

func (m Model) handleValueEditedMsg(msg types.ValueEditedMsg) (tea.Model, tea.Cmd) {
	m.Loading = false
	if msg.Err != nil {
		m.StatusMsg = "Error: " + msg.Err.Error()
		return m, nil
	}
	m.StatusMsg = "Value updated"
	m.Screen = types.ScreenKeyDetail
	if m.CurrentKey != nil {
		return m, m.loadKeyValue(m.CurrentKey.Key)
	}
	return m, nil
}

func (m Model) handleItemAddedToCollectionMsg(msg types.ItemAddedToCollectionMsg) (tea.Model, tea.Cmd) {
	m.Loading = false
	if msg.Err != nil {
		m.StatusMsg = "Error: " + msg.Err.Error()
		return m, nil
	}
	m.StatusMsg = "Item added"
	m.Screen = types.ScreenKeyDetail
	m.resetAddCollectionInputs()
	if m.CurrentKey != nil {
		return m, m.loadKeyValue(m.CurrentKey.Key)
	}
	return m, nil
}

func (m Model) handleItemRemovedFromCollectionMsg(msg types.ItemRemovedFromCollectionMsg) (tea.Model, tea.Cmd) {
	m.Loading = false
	if msg.Err != nil {
		m.StatusMsg = "Error: " + msg.Err.Error()
		return m, nil
	}
	m.StatusMsg = "Item removed"
	if m.CurrentKey != nil {
		return m, m.loadKeyValue(m.CurrentKey.Key)
	}
	return m, nil
}

// TTL message handlers

func (m Model) handleTTLSetMsg(msg types.TTLSetMsg) (tea.Model, tea.Cmd) {
	m.Loading = false
	if msg.Err != nil {
		m.StatusMsg = "Error: " + msg.Err.Error()
		return m, nil
	}
	m.StatusMsg = "TTL updated"
	if m.CurrentKey != nil {
		m.CurrentKey.TTL = msg.TTL
		for i, k := range m.Keys {
			if k.Key == m.CurrentKey.Key {
				m.Keys[i].TTL = msg.TTL
				break
			}
		}
	}
	m.Screen = types.ScreenKeyDetail
	return m, nil
}

func (m Model) handleBatchTTLSetMsg(msg types.BatchTTLSetMsg) (tea.Model, tea.Cmd) {
	m.Loading = false
	if msg.Err != nil {
		m.StatusMsg = "Batch TTL error: " + msg.Err.Error()
		return m, nil
	}
	m.StatusMsg = "Set TTL on " + strconv.Itoa(msg.Count) + " keys"
	m.Screen = types.ScreenKeys
	m.KeyCursor = 0
	return m, m.Cmds.LoadKeys(m.KeyPattern, 0, m.ScanSize)
}
