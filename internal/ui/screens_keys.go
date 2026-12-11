package ui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/davidbudnick/redis-tui/internal/types"
	"github.com/davidbudnick/redis-tui/internal/ui/editor"

	tea "charm.land/bubbletea/v2"
)

func createVimEditor(content string, width, height int, fileName string) *editor.Model {
	return editor.New(content, width, height, fileName)
}

const (
	// previewSettle is how long the selection must rest on a key before its preview loads.
	previewSettle     = 60 * time.Millisecond
	previewCacheBytes = 4 << 20
	// previewFieldBytes caps how much of one hash field a preview formats.
	previewFieldBytes = 64 << 10
)

// cachedPreview is a fetched key preview with its pre-rendered body.
type cachedPreview struct {
	value    types.RedisValue
	rendered string
	size     int
}

// resetPreviews empties the preview cache and starts a new request generation so in-flight results are dropped.
func (m *Model) resetPreviews() {
	clear(m.previewCache)
	clear(m.previewInflight)
	m.previewBytes = 0
	m.previewGen++
}

// dropPreview removes one cached preview and releases its bytes.
func (m *Model) dropPreview(key string) {
	if c, ok := m.previewCache[key]; ok {
		m.previewBytes -= c.size
		delete(m.previewCache, key)
	}
}

// selectKeyPreview shows the selected key's cached preview at once, or loads it.
func (m *Model) selectKeyPreview() tea.Cmd {
	if len(m.Keys) == 0 || m.SelectedKeyIdx < 0 || m.SelectedKeyIdx >= len(m.Keys) {
		return nil
	}
	if m.previewCache == nil {
		m.previewCache = map[string]cachedPreview{}
		m.previewInflight = map[string]bool{}
	}
	key := m.Keys[m.SelectedKeyIdx].Key
	if c, ok := m.previewCache[key]; ok {
		m.PreviewKey, m.PreviewValue, m.PreviewRendered = key, c.value, c.rendered
		if c.value.Type != "" {
			m.Keys[m.SelectedKeyIdx].Type = c.value.Type
		}
		return nil
	}
	return m.loadPreview(key)
}

// settleKeyPreview is selectKeyPreview for navigation: an uncached preview loads only once the selection rests on its key.
func (m *Model) settleKeyPreview() tea.Cmd {
	if m.SelectedKeyIdx < 0 || m.SelectedKeyIdx >= len(m.Keys) {
		return nil
	}
	key := m.Keys[m.SelectedKeyIdx].Key
	if _, ok := m.previewCache[key]; ok {
		return m.selectKeyPreview()
	}
	return tea.Tick(previewSettle, func(time.Time) tea.Msg { return types.PreviewDueMsg{Key: key} })
}

// loadKeyValue fetches a key's detail value and builds its body off the UI goroutine.
func (m Model) loadKeyValue(key string) tea.Cmd {
	load := m.Cmds.LoadKeyValue(key)
	return func() tea.Msg {
		msg := load()
		if v, ok := msg.(types.KeyValueLoadedMsg); ok && v.Err == nil {
			v.Rendered = detailBody(v.Value, detailPageEntries)
			return v
		}
		return msg
	}
}

// loadPreview fetches one key preview and renders it off the UI goroutine.
func (m *Model) loadPreview(key string) tea.Cmd {
	if m.previewInflight[key] {
		return nil
	}
	m.previewInflight[key] = true
	load, height, gen := m.Cmds.LoadKeyPreview(key), m.Height, m.previewGen
	return func() tea.Msg {
		msg := load()
		if p, ok := msg.(types.KeyPreviewLoadedMsg); ok {
			p.Gen = gen
			if p.Err == nil {
				p.Rendered = renderPreview(p.Value, height)
			}
			msg = p
		}
		return msg
	}
}

func (m Model) handleKeysScreen(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if m.Inputs.PatternInput.Focused() {
		switch msg.String() {
		case "enter":
			pattern := m.Inputs.PatternInput.Value()
			if pattern != "" && !strings.ContainsAny(pattern, "*?[]") {
				pattern = "*" + pattern + "*"
			}
			m.KeyPattern = pattern
			m.Inputs.PatternInput.Blur()
			m.KeyCursor = 0
			m.Loading = true
			return m, m.Cmds.LoadKeys(m.KeyPattern, 0, m.ScanSize)
		case "esc":
			m.Inputs.PatternInput.Blur()
			m.Inputs.PatternInput.SetValue("")
			m.KeyPattern = ""
			m.KeyCursor = 0
			m.SearchSeq++
			m.Loading = true
			return m, m.Cmds.LoadKeys(m.KeyPattern, 0, m.ScanSize)
		default:
			var inputCmd tea.Cmd
			m.Inputs.PatternInput, inputCmd = m.Inputs.PatternInput.Update(msg)
			m.SearchSeq++
			seq := m.SearchSeq
			debounceCmd := tea.Tick(300*time.Millisecond, func(t time.Time) tea.Msg {
				return types.SearchDebounceMsg{Seq: seq}
			})
			return m, tea.Batch(inputCmd, debounceCmd)
		}
	}

	if m.groupView {
		var cmd tea.Cmd
		var handled bool
		if m, cmd, handled = m.handleGroupKey(msg); handled {
			return m, cmd
		}
	}

	switch msg.String() {
	case "up", "k":
		if m.SelectedKeyIdx > 0 {
			m.SelectedKeyIdx--
			return m, m.settleKeyPreview()
		}
	case "down", "j":
		if len(m.Keys) > 0 && m.SelectedKeyIdx < len(m.Keys)-1 {
			m.SelectedKeyIdx++
			return m, m.settleKeyPreview()
		}
	case "pgup", "ctrl+u":
		m.SelectedKeyIdx -= 10
		if m.SelectedKeyIdx < 0 {
			m.SelectedKeyIdx = 0
		}
		return m, m.settleKeyPreview()
	case "pgdown", "ctrl+d":
		if len(m.Keys) == 0 {
			return m, nil
		}
		m.SelectedKeyIdx += 10
		if m.SelectedKeyIdx >= len(m.Keys) {
			m.SelectedKeyIdx = len(m.Keys) - 1
		}
		return m, m.settleKeyPreview()
	case "home", "g":
		m.SelectedKeyIdx = 0
		return m, m.settleKeyPreview()
	case "z":
		m.enterGroupView()
	case "end", "G":
		if len(m.Keys) > 0 {
			m.SelectedKeyIdx = len(m.Keys) - 1
			return m, m.settleKeyPreview()
		}
	case "enter":
		if len(m.Keys) > 0 && m.SelectedKeyIdx < len(m.Keys) {
			key := m.Keys[m.SelectedKeyIdx]
			m.CurrentKey = &key
			m.Loading = true
			m.StatusMsg = ""
			m.SelectedItemIdx = 0
			return m, tea.Batch(m.loadKeyValue(key.Key), m.Cmds.GetMemoryUsage(key.Key))
		}
	case "a", "n":
		m.Screen = types.ScreenAddKey
		m.resetAddKeyInputs()
	case "d", "delete", "backspace":
		if len(m.Keys) > 0 && m.SelectedKeyIdx < len(m.Keys) {
			m.ConfirmType = "key"
			m.ConfirmData = m.Keys[m.SelectedKeyIdx]
			m.Screen = types.ScreenConfirmDelete
		}
	case "r":
		m.Loading = true
		m.KeyCursor = 0
		m.keyChanges = 0
		return m, m.Cmds.LoadKeys(m.KeyPattern, 0, m.ScanSize)
	case "l":
		if m.KeyCursor > 0 {
			m.Loading = true
			return m, m.Cmds.LoadKeys(m.KeyPattern, m.KeyCursor, m.ScanSize)
		}
	case "i":
		return m, m.Cmds.LoadServerInfo()
	case "/":
		m.Inputs.PatternInput.Focus()
	case "f":
		m.ConfirmType = "flushdb"
		m.Screen = types.ScreenConfirmDelete
	case "s":
		m.sortKeys()
	case "S":
		m.SortAsc = !m.SortAsc
		m.sortKeys()
	case "v":
		m.Inputs.SearchValueInput.SetValue("")
		m.Inputs.SearchValueInput.Focus()
		m.Screen = types.ScreenSearchValues
	case "e":
		m.Screen = types.ScreenExport
		m.Inputs.ExportInput.Focus()
	case "I":
		m.Screen = types.ScreenImport
		m.Inputs.ImportInput.Focus()
	case "p":
		m.Loading = true
		return m, m.Cmds.GetPubSubChannels("*")
	case "L":
		m.Loading = true
		return m, m.Cmds.GetSlowLog(slowLogFetch)
	case "E":
		m.Inputs.LuaScriptInput.SetValue("")
		m.Inputs.LuaScriptInput.Focus()
		m.LuaResult = ""
		m.Screen = types.ScreenLuaScript
	case "D":
		m.Inputs.DBSwitchInput.SetValue("")
		m.Inputs.DBSwitchInput.Focus()
		m.Screen = types.ScreenSwitchDB
	case "O":
		m.LogCursor = 0
		m.ShowingLogDetail = false
		m.Screen = types.ScreenLogs
	case "B":
		m.Inputs.BulkDeleteInput.SetValue("")
		m.Inputs.BulkDeleteInput.Focus()
		m.BulkDeletePreview = nil
		m.Screen = types.ScreenBulkDelete
	case "T":
		m.Inputs.BatchTTLInput.SetValue("")
		m.Inputs.BatchTTLPattern.SetValue("")
		m.Inputs.BatchTTLInput.Focus()
		m.Screen = types.ScreenBatchTTL
	case "F":
		connID := int64(0)
		if m.CurrentConn != nil {
			connID = m.CurrentConn.ID
		}
		m.Screen = types.ScreenFavorites
		return m, m.Cmds.LoadFavorites(connID)
	case "ctrl+r":
		m.Inputs.RegexSearchInput.SetValue("")
		m.Inputs.RegexSearchInput.Focus()
		m.Screen = types.ScreenRegexSearch
	case "ctrl+f":
		m.Inputs.FuzzySearchInput.SetValue("")
		m.Inputs.FuzzySearchInput.Focus()
		m.Screen = types.ScreenFuzzySearch
	case "ctrl+l":
		m.Loading = true
		return m, m.Cmds.GetClientList()
	case "m":
		m.LiveMetricsActive = true
		m.Loading = true
		return m, m.Cmds.LoadLiveMetrics()
	case "M":
		m.Loading = true
		return m, m.Cmds.GetMemoryStats()
	case "C":
		m.Loading = true
		return m, m.Cmds.GetClusterInfo()
	case "K":
		m.Inputs.CompareKey1Input.SetValue("")
		m.Inputs.CompareKey2Input.SetValue("")
		m.Inputs.CompareKey1Input.Focus()
		m.CompareFocusIdx = 0
		m.Screen = types.ScreenCompareKeys
	case "P":
		return m, m.Cmds.LoadTemplates()
	case "ctrl+h":
		connID := int64(0)
		if m.CurrentConn != nil {
			connID = m.CurrentConn.ID
		}
		m.Screen = types.ScreenRecentKeys
		return m, m.Cmds.LoadRecentKeys(connID)
	case "ctrl+e":
		m.KeyspaceSubActive = !m.KeyspaceSubActive
		if m.KeyspaceSubActive {
			var sendFunc func(tea.Msg)
			if m.SendFunc != nil {
				sendFunc = *m.SendFunc
			}
			return m, m.Cmds.SubscribeKeyspace("*", sendFunc)
		}
		m.StatusMsg = "Keyspace events disabled"
	case "W":
		m.TreeSeparator = ":"
		m.Screen = types.ScreenTreeView
		m.Loading = true
		return m, m.Cmds.LoadKeyPrefixes(m.TreeSeparator, 3)
	case "y":
		if len(m.Keys) > 0 && m.SelectedKeyIdx < len(m.Keys) {
			return m, m.Cmds.CopyToClipboard(m.Keys[m.SelectedKeyIdx].Key)
		}
	case "ctrl+g":
		m.Loading = true
		return m, m.Cmds.LoadRedisConfig("*")
	case "ctrl+x":
		var expiring []types.RedisKey
		for _, k := range m.Keys {
			if k.TTL > 0 && k.TTL.Seconds() < float64(m.ExpiryThreshold) {
				expiring = append(expiring, k)
			}
		}
		m.ExpiringKeys = expiring
		m.Screen = types.ScreenExpiringKeys
	case "esc":
		if m.KeyPattern != "" {
			m.Inputs.PatternInput.SetValue("")
			m.KeyPattern = ""
			m.KeyCursor = 0
			m.SearchSeq++
			m.Loading = true
			return m, m.Cmds.LoadKeys(m.KeyPattern, 0, m.ScanSize)
		}
		m.Screen = types.ScreenConnections
	}
	return m, nil
}

func (m *Model) sortKeys() {
	switch m.SortBy {
	case "name":
		m.SortBy = "type"
	case "type":
		m.SortBy = "ttl"
	case "ttl":
		m.SortBy = "name"
	default:
		m.SortBy = "name"
	}

	sort.Slice(m.Keys, func(i, j int) bool {
		var less bool
		switch m.SortBy {
		case "name":
			less = m.Keys[i].Key < m.Keys[j].Key
		case "type":
			less = string(m.Keys[i].Type) < string(m.Keys[j].Type)
		case "ttl":
			less = m.Keys[i].TTL < m.Keys[j].TTL
		}
		if m.SortAsc {
			return less
		}
		return !less
	})
	m.groupMemo.reset()
	m.idMemo.reset()
}

func (m Model) handleKeyDetailScreen(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if m.Inputs.DetailSearchInput.Focused() {
		switch msg.String() {
		case "enter":
			m.Inputs.DetailSearchInput.Blur()
			m.detailSearchSeq++
			if m.Inputs.DetailSearchInput.Value() != m.detailQuery {
				return m.handleDetailSearchMsg(types.DetailSearchMsg{Seq: m.detailSearchSeq})
			}
			return m, nil
		case "esc":
			m.Inputs.DetailSearchInput.Blur()
			m.Inputs.DetailSearchInput.SetValue(m.detailQuery)
			m.detailSearchSeq++
			return m, nil
		}
		before := m.Inputs.DetailSearchInput.Value()
		var cmd tea.Cmd
		m.Inputs.DetailSearchInput, cmd = m.Inputs.DetailSearchInput.Update(msg)
		if m.Inputs.DetailSearchInput.Value() == before {
			return m, cmd
		}
		pause := m.scheduleDetailSearch()
		return m, tea.Batch(cmd, pause)
	}
	switch msg.String() {
	case "/":
		m.Inputs.DetailSearchInput.SetValue("")
		m.Inputs.DetailSearchInput.Focus()
		m.detailSearchSeq++
		m.detailSearchFrom, m.detailQuery = m.DetailCursor, ""
		m.detailHits, m.detailMatches = nil, nil
	case "n":
		return m.jumpDetailMatch(1), nil
	case "N":
		return m.jumpDetailMatch(-1), nil
	case "d", "delete":
		if m.CurrentKey != nil {
			m.ConfirmType = "key"
			m.ConfirmData = *m.CurrentKey
			m.Screen = types.ScreenConfirmDelete
		}
	case "t":
		if m.CurrentKey != nil {
			m.Inputs.TTLInput.SetValue("")
			m.Inputs.TTLInput.Focus()
			m.Screen = types.ScreenTTLEditor
		}
	case "r":
		if m.CurrentKey != nil {
			m.Loading = true
			m.DetailScroll = 0
			m.DetailCursor = 0
			return m, tea.Batch(m.loadKeyValue(m.CurrentKey.Key), m.Cmds.GetMemoryUsage(m.CurrentKey.Key))
		}
	case "e":
		if m.CurrentKey != nil && (m.CurrentKey.Type == types.KeyTypeString || m.CurrentKey.Type == types.KeyTypeJSON) {
			content := m.CurrentValue.StringValue
			if m.CurrentKey.Type == types.KeyTypeString && !stringValueEditable(content) {
				m.StatusMsg = "Cannot edit binary string values"
				return m, nil
			}
			fileName := ""
			if m.CurrentKey.Type == types.KeyTypeJSON {
				content = m.CurrentValue.JSONValue
				fileName = "value.json"
			}
			if trimmed := strings.TrimSpace(content); len(trimmed) > 0 && (trimmed[0] == '{' || trimmed[0] == '[') {
				var buf bytes.Buffer
				if err := json.Indent(&buf, []byte(trimmed), "", "  "); err == nil {
					content = buf.String()
					if fileName == "" {
						fileName = "value.json"
					}
				}
			}
			m.VimEditor = createVimEditor(content, m.Width-4, m.Height-10, fileName)
			m.Screen = types.ScreenEditValue
		}
	case "a":
		if m.CurrentKey != nil && m.CurrentKey.Type != types.KeyTypeString && m.CurrentKey.Type != types.KeyTypeJSON &&
			m.CurrentKey.Type != types.KeyTypeProtobuf {
			m.resetAddCollectionInputs()
			m.Screen = types.ScreenAddToCollection
		}
	case "x":
		if m.CurrentKey != nil && m.CurrentKey.Type != types.KeyTypeString && m.CurrentKey.Type != types.KeyTypeJSON &&
			m.CurrentKey.Type != types.KeyTypeHyperLogLog && m.CurrentKey.Type != types.KeyTypeBitmap &&
			m.CurrentKey.Type != types.KeyTypeProtobuf {
			m.SelectedItemIdx = 0
			m.Screen = types.ScreenRemoveFromCollection
		}
	case "R":
		if m.CurrentKey != nil {
			m.Inputs.RenameInput.SetValue(m.CurrentKey.Key)
			m.Inputs.RenameInput.Focus()
			m.Screen = types.ScreenRenameKey
		}
	case "c":
		if m.CurrentKey != nil {
			m.Inputs.CopyInput.SetValue(m.CurrentKey.Key + "_copy")
			m.Inputs.CopyInput.Focus()
			m.Screen = types.ScreenCopyKey
		}
	case "f":
		if m.CurrentKey != nil {
			connID := int64(0)
			if m.CurrentConn != nil {
				connID = m.CurrentConn.ID
			}
			if m.CurrentKey.IsFavorite {
				return m, m.Cmds.RemoveFavorite(connID, m.CurrentKey.Key)
			}
			return m, m.Cmds.AddFavorite(connID, m.CurrentKey.Key, m.CurrentConn.Name)
		}
	case "w":
		if m.CurrentKey != nil {
			if m.WatchActive && m.WatchKey == m.CurrentKey.Key {
				m.WatchActive = false
				m.StatusMsg = "Watch stopped"
			} else {
				m.WatchActive = true
				m.WatchKey = m.CurrentKey.Key
				m.WatchValue = m.CurrentValue.StringValue
				m.WatchLastUpdate = time.Now()
				m.StatusMsg = "Watching key for changes..."
				return m, m.Cmds.WatchKeyTick()
			}
		}
	case "h":
		if m.CurrentKey != nil {
			return m, m.Cmds.LoadValueHistory(m.CurrentKey.Key)
		}
	case "y":
		if m.CurrentKey != nil {
			clip := m.CurrentValue.StringValue
			if m.CurrentKey.Type == types.KeyTypeProtobuf && m.CurrentValue.DecodedValue != "" {
				clip = m.CurrentValue.DecodedValue
			}
			return m, m.Cmds.CopyToClipboard(clip)
		}
	case "J":
		if m.CurrentKey != nil && m.CurrentKey.Type == types.KeyTypeString {
			m.Inputs.JSONPathInput.SetValue("")
			m.Inputs.JSONPathInput.Focus()
			m.Screen = types.ScreenJSONPath
		}
	case "up", "k":
		if m.DetailCursor > 0 {
			m.DetailCursor--
			m.syncDetailScroll()
		} else if m.SelectedItemIdx > 0 {
			m.SelectedItemIdx--
		}
	case "down", "j":
		if m.DetailCursor+1 < m.detailContentLines() {
			m.DetailCursor++
			m.syncDetailScroll()
			return m, m.growDetail(false)
		}
	case "pgup", "ctrl+u":
		m.DetailCursor -= 10
		if m.DetailCursor < 0 {
			m.DetailCursor = 0
		}
		m.syncDetailScroll()
	case "pgdown", "ctrl+d":
		m.DetailCursor += 10
		if last := m.detailLastLine(); m.DetailCursor > last {
			m.DetailCursor = last
		}
		m.syncDetailScroll()
		return m, m.growDetail(false)
	case "home", "g":
		m.DetailCursor = 0
		m.syncDetailScroll()
	case "end", "G":
		m.DetailCursor = m.detailLastLine()
		m.syncDetailScroll()
		return m, m.growDetail(true)
	case "esc", "backspace":
		if m.CurrentKey != nil {
			m.dropPreview(m.CurrentKey.Key)
		}
		m.Screen = types.ScreenKeys
		m.CurrentKey = nil
		m.SelectedItemIdx = 0
		m.DetailScroll = 0
		m.DetailCursor = 0
		m.WatchActive = false
		m.detailHits, m.detailMatches = nil, nil
		if m.detailWrap != nil {
			*m.detailWrap = wrapCache{}
		}
		return m, m.selectKeyPreview()
	}
	return m, nil
}

// scheduleDetailSearch supersedes any pending detail search and fires a new one once input pauses.
func (m *Model) scheduleDetailSearch() tea.Cmd {
	m.detailSearchSeq++
	seq := m.detailSearchSeq
	return tea.Tick(100*time.Millisecond, func(time.Time) tea.Msg {
		return types.DetailSearchMsg{Seq: seq}
	})
}

// handleDetailSearchMsg scans the detail body off the UI goroutine once typing pauses, then jumps to the first match.
func (m Model) handleDetailSearchMsg(msg types.DetailSearchMsg) (tea.Model, tea.Cmd) {
	if msg.Seq != m.detailSearchSeq || m.Screen != types.ScreenKeyDetail {
		return m, nil
	}
	if !msg.Scanned {
		q := m.Inputs.DetailSearchInput.Value()
		content := m.detailValueContent()
		if m.detailShown >= m.detailTotal {
			return m, func() tea.Msg {
				return types.DetailSearchMsg{Seq: msg.Seq, Query: q, Matches: findMatches(content, q), Scanned: true}
			}
		}
		value, raw, shown := m.CurrentValue, m.detailRaw, m.detailShown
		return m, func() tea.Msg {
			n, write := detailEntries(value)
			raw += renderDetailEntries(write, shown, n)
			return types.DetailSearchMsg{Seq: msg.Seq, Query: q, Matches: findMatches(finishDetail(value, raw), q), Scanned: true, Raw: raw}
		}
	}
	if msg.Raw != "" {
		m.detailRaw, m.detailShown = msg.Raw, m.detailTotal
		m.DetailRendered = finishDetail(m.CurrentValue, msg.Raw)
	}
	return m.applyDetailMatches(msg.Query, msg.Matches), nil
}

// applyDetailMatches stores the hits for q and jumps to the first one from where the search began.
func (m Model) applyDetailMatches(q string, hits []types.DetailMatch) Model {
	m.detailQuery, m.detailHits, m.detailMatchWidth = q, hits, -1
	m.DetailCursor = m.detailSearchFrom
	m.syncDetailScroll()
	m.StatusMsg = ""
	return m.jumpDetailMatch(0)
}

// jumpDetailMatch moves the cursor to the first match at or after it (dir 0), the next (1), or the previous (-1), wrapping around.
func (m Model) jumpDetailMatch(dir int) Model {
	q := m.detailQuery
	if w := m.detailLayout(); w.width != m.detailMatchWidth {
		m.detailMatches, m.detailMatchWidth = matchRows(w, m.detailHits), w.width
	}
	if len(m.detailMatches) == 0 {
		if q != "" {
			m.StatusMsg = fmt.Sprintf("No matches for %q", q)
		}
		return m
	}
	i := sort.SearchInts(m.detailMatches, m.DetailCursor+max(dir, 0))
	if dir < 0 {
		i = sort.SearchInts(m.detailMatches, m.DetailCursor) - 1
	}
	i = (i + len(m.detailMatches)) % len(m.detailMatches)
	m.DetailCursor = m.detailMatches[i]
	m.syncDetailScroll()
	m.StatusMsg = fmt.Sprintf("Match %d/%d for %q", i+1, len(m.detailMatches), q)
	return m
}

// growDetail renders the next page of collection entries off the UI goroutine once the cursor nears the end of what is shown,
// or every remaining entry when all is set.
func (m *Model) growDetail(all bool) tea.Cmd {
	if m.detailPending {
		m.detailWantAll = m.detailWantAll || all
		return nil
	}
	if m.detailShown >= m.detailTotal || !all && m.DetailCursor+2*detailMaxVisible(m.Height) < m.detailContentLines() {
		return nil
	}
	m.detailPending = true
	value, from, gen := m.CurrentValue, m.detailShown, m.detailGen
	to := min(from+detailPageEntries, m.detailTotal)
	if all {
		to = m.detailTotal
	}
	return func() tea.Msg {
		_, write := detailEntries(value)
		return types.DetailPageMsg{Gen: gen, From: from, To: to, Raw: renderDetailEntries(write, from, to), All: all}
	}
}

// handleDetailPageMsg appends a rendered page when it continues the current detail body, then keeps paging if the cursor is still near the end.
func (m Model) handleDetailPageMsg(msg types.DetailPageMsg) (tea.Model, tea.Cmd) {
	if msg.Gen != m.detailGen {
		return m, nil
	}
	m.detailPending = false
	if m.detailWantAll {
		m.detailWantAll = false
		if msg.From == m.detailShown {
			m.detailRaw += msg.Raw
			m.detailShown = msg.To
		}
		if cmd := m.growDetail(true); cmd != nil {
			return m, cmd
		}
		m.DetailRendered = finishDetail(m.CurrentValue, m.detailRaw)
		m.DetailCursor = m.detailLastLine()
		m.syncDetailScroll()
		return m, nil
	}
	if msg.From != m.detailShown {
		return m, nil
	}
	m.detailRaw += msg.Raw
	m.detailShown = msg.To
	m.DetailRendered = finishDetail(m.CurrentValue, m.detailRaw)
	if msg.All {
		m.DetailCursor = m.detailLastLine()
	}
	m.syncDetailScroll()
	return m, m.growDetail(false)
}

// syncDetailScroll keeps DetailScroll aligned so DetailCursor stays visible.
func (m *Model) syncDetailScroll() {
	m.DetailCursor, m.DetailScroll = ensureDetailCursorVisible(
		m.DetailCursor,
		m.DetailScroll,
		m.detailContentLines(),
		detailMaxVisible(m.Height),
	)
}

func (m Model) getCollectionLength() int {
	switch m.CurrentValue.Type {
	case types.KeyTypeList:
		return len(m.CurrentValue.ListValue)
	case types.KeyTypeSet:
		return len(m.CurrentValue.SetValue)
	case types.KeyTypeZSet:
		return len(m.CurrentValue.ZSetValue)
	case types.KeyTypeHash:
		return len(m.CurrentValue.HashValue)
	case types.KeyTypeStream:
		return len(m.CurrentValue.StreamValue)
	case types.KeyTypeGeo:
		return len(m.CurrentValue.GeoValue)
	case types.KeyTypeHyperLogLog, types.KeyTypeJSON, types.KeyTypeBitmap, types.KeyTypeProtobuf:
		return 0
	default:
		return 0
	}
}
