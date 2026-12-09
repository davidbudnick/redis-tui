package ui

import (
	"strconv"

	"github.com/davidbudnick/redis-tui/internal/types"

	tea "charm.land/bubbletea/v2"
)

func (m Model) handleHelpScreen(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "enter", "?":
		if msg.String() == "esc" && m.helpQuery != "" {
			m.helpQuery, m.helpCursor = "", 0
			return m, nil
		}
		if m.CurrentConn != nil {
			m.Screen = types.ScreenKeys
		} else {
			m.Screen = types.ScreenConnections
		}
	case "up", "ctrl+p":
		m.helpCursor = max(m.helpCursor-1, 0)
	case "down", "ctrl+n":
		m.helpCursor = min(m.helpCursor+1, max(len(helpRows(m.helpQuery))-1, 0))
	case "backspace":
		if r := []rune(m.helpQuery); len(r) > 0 {
			m.helpQuery, m.helpCursor = string(r[:len(r)-1]), 0
		}
	default:
		if msg.Text != "" {
			m.helpQuery, m.helpCursor = m.helpQuery+msg.Text, 0
		}
	}
	return m, nil
}

func (m Model) handleServerInfoScreen(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "enter":
		m.Screen = types.ScreenKeys
	case "r":
		m.Loading = true
		return m, m.Cmds.LoadServerInfo()
	}
	return m, nil
}

func (m Model) handlePubSubScreen(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "tab":
		m.PubSubInput[m.PubSubFocusIdx].Blur()
		m.PubSubFocusIdx = (m.PubSubFocusIdx + 1) % len(m.PubSubInput)
		m.PubSubInput[m.PubSubFocusIdx].Focus()
	case "enter":
		if m.PubSubInput[0].Value() != "" && m.PubSubInput[1].Value() != "" {
			m.Loading = true
			return m, m.Cmds.PublishMessage(m.PubSubInput[0].Value(), m.PubSubInput[1].Value())
		}
	case "esc":
		m.Screen = types.ScreenPubSubChannels
		m.resetPubSubInputs()
	default:
		var cmds []tea.Cmd
		for i := range m.PubSubInput {
			var inputCmd tea.Cmd
			m.PubSubInput[i], inputCmd = m.PubSubInput[i].Update(msg)
			cmds = append(cmds, inputCmd)
		}
		return m, tea.Batch(cmds...)
	}
	return m, nil
}

func (m Model) handlePublishMessageScreen(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	return m.handlePubSubScreen(msg)
}

func (m Model) handleSwitchDBScreen(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "enter":
		dbNum, err := strconv.Atoi(m.Inputs.DBSwitchInput.Value())
		if err == nil && dbNum >= 0 && dbNum <= 15 {
			m.Loading = true
			return m, m.Cmds.SwitchDB(dbNum)
		} else {
			m.StatusMsg = "Invalid database number (0-15)"
		}
	case "esc":
		m.Screen = types.ScreenKeys
		m.Inputs.DBSwitchInput.Blur()
	default:
		var inputCmd tea.Cmd
		m.Inputs.DBSwitchInput, inputCmd = m.Inputs.DBSwitchInput.Update(msg)
		return m, inputCmd
	}
	return m, nil
}

func (m Model) handleExportScreen(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "enter":
		if m.Inputs.ExportInput.Value() != "" {
			m.Loading = true
			pattern := m.KeyPattern
			if pattern == "" {
				pattern = "*"
			}
			return m, m.Cmds.ExportKeys(pattern, m.Inputs.ExportInput.Value())
		}
	case "esc":
		m.Screen = types.ScreenKeys
		m.Inputs.ExportInput.Blur()
	default:
		var inputCmd tea.Cmd
		m.Inputs.ExportInput, inputCmd = m.Inputs.ExportInput.Update(msg)
		return m, inputCmd
	}
	return m, nil
}

func (m Model) handleImportScreen(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "enter":
		if m.Inputs.ImportInput.Value() != "" {
			m.Loading = true
			return m, m.Cmds.ImportKeys(m.Inputs.ImportInput.Value())
		}
	case "esc":
		m.Screen = types.ScreenKeys
		m.Inputs.ImportInput.Blur()
	default:
		var inputCmd tea.Cmd
		m.Inputs.ImportInput, inputCmd = m.Inputs.ImportInput.Update(msg)
		return m, inputCmd
	}
	return m, nil
}

// slowLogFetch is how many slow log entries the slow log screen loads.
const slowLogFetch = 128

// handleSlowLogScreen moves the slow log selection, opens an entry, refreshes, or exits.
func (m Model) handleSlowLogScreen(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if m.slowLogDetail {
		switch k := msg.String(); k {
		case "esc", "enter", "q":
			m.slowLogDetail, m.slowLogDetailScroll = false, 0
		case "up", "k":
			m = m.scrollSlowLogDetail(-1)
		case "down", "j":
			m = m.scrollSlowLogDetail(1)
		case "pgup", "ctrl+u":
			m = m.scrollSlowLogDetail(-m.slowLogDetailRoom())
		case "pgdown", "ctrl+d":
			m = m.scrollSlowLogDetail(m.slowLogDetailRoom())
		case "home", "g":
			m.slowLogDetailScroll = 0
		case "end", "G":
			m = m.scrollSlowLogDetail(1 << 30)
		}
		return m, nil
	}
	last := max(len(m.SlowLogEntries)-1, 0)
	page := slowLogVisible(m.Height)
	switch msg.String() {
	case "esc", "q":
		m.Screen = types.ScreenKeys
	case "enter":
		m.slowLogDetail = len(m.SlowLogEntries) > 0
	case "up", "k":
		m.slowLogCursor = max(m.slowLogCursor-1, 0)
	case "down", "j":
		m.slowLogCursor = min(m.slowLogCursor+1, last)
	case "pgup":
		m.slowLogCursor = max(m.slowLogCursor-page, 0)
	case "pgdown":
		m.slowLogCursor = min(m.slowLogCursor+page, last)
	case "home", "g":
		m.slowLogCursor = 0
	case "end", "G":
		m.slowLogCursor = last
	case "r":
		m.Loading = true
		return m, m.Cmds.GetSlowLog(slowLogFetch)
	}
	return m, nil
}

func (m Model) handleLuaScriptScreen(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "enter":
		if m.Inputs.LuaScriptInput.Value() != "" {
			m.Loading = true
			return m, m.Cmds.EvalLuaScript(m.Inputs.LuaScriptInput.Value(), []string{})
		}
	case "esc":
		m.Screen = types.ScreenKeys
		m.Inputs.LuaScriptInput.Blur()
	default:
		var inputCmd tea.Cmd
		m.Inputs.LuaScriptInput, inputCmd = m.Inputs.LuaScriptInput.Update(msg)
		return m, inputCmd
	}
	return m, nil
}

func (m Model) handleLogsScreen(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if m.ShowingLogDetail {
		switch msg.String() {
		case "esc", "enter":
			m.ShowingLogDetail = false
		}
		return m, nil
	}

	logCount := 0
	if m.Logs != nil {
		logCount = m.Logs.Len()
	}

	switch msg.String() {
	case "esc":
		m.Screen = types.ScreenKeys
	case "up", "k":
		if m.LogCursor > 0 {
			m.LogCursor--
		}
	case "down", "j":
		if m.LogCursor < logCount-1 {
			m.LogCursor++
		}
	case "enter":
		if logCount > 0 {
			m.ShowingLogDetail = true
		}
	case "g":
		m.LogCursor = 0
	case "G":
		if logCount > 0 {
			m.LogCursor = logCount - 1
		}
	}
	return m, nil
}

func (m Model) handleClientListScreen(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "up", "k":
		if m.SelectedClientIdx > 0 {
			m.SelectedClientIdx--
		}
	case "down", "j":
		if m.SelectedClientIdx < len(m.ClientList)-1 {
			m.SelectedClientIdx++
		}
	case "r":
		m.Loading = true
		return m, m.Cmds.GetClientList()
	case "esc":
		m.Screen = types.ScreenKeys
	}
	return m, nil
}

func (m Model) handleMemoryStatsScreen(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "r":
		m.Loading = true
		return m, m.Cmds.GetMemoryStats()
	case "esc":
		m.Screen = types.ScreenKeys
	}
	return m, nil
}

func (m Model) handleClusterInfoScreen(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "up", "k":
		if m.SelectedNodeIdx > 0 {
			m.SelectedNodeIdx--
		}
	case "down", "j":
		if m.SelectedNodeIdx < len(m.ClusterNodes)-1 {
			m.SelectedNodeIdx++
		}
	case "r":
		m.Loading = true
		return m, m.Cmds.GetClusterInfo()
	case "esc":
		m.Screen = types.ScreenKeys
	}
	return m, nil
}

func (m Model) handlePubSubChannelsScreen(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "up", "k":
		if m.SelectedChannelIdx > 0 {
			m.SelectedChannelIdx--
		}
	case "down", "j":
		if m.SelectedChannelIdx < len(m.PubSubChannels)-1 {
			m.SelectedChannelIdx++
		}
	case "r":
		m.Loading = true
		return m, m.Cmds.GetPubSubChannels("*")
	case "p":
		m.Screen = types.ScreenPubSub
		m.resetPubSubInputs()
	case "esc":
		m.Screen = types.ScreenKeys
	}
	return m, nil
}

func (m Model) handleRedisConfigScreen(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if m.EditingConfigParam != "" {
		switch msg.String() {
		case "enter":
			m.Loading = true
			param := m.EditingConfigParam
			value := m.Inputs.ConfigEditInput.Value()
			m.EditingConfigParam = ""
			m.Inputs.ConfigEditInput.Blur()
			return m, m.Cmds.SetRedisConfig(param, value)
		case "esc":
			m.EditingConfigParam = ""
			m.Inputs.ConfigEditInput.Blur()
		default:
			var inputCmd tea.Cmd
			m.Inputs.ConfigEditInput, inputCmd = m.Inputs.ConfigEditInput.Update(msg)
			return m, inputCmd
		}
		return m, nil
	}

	switch msg.String() {
	case "up", "k":
		if m.SelectedConfigIdx > 0 {
			m.SelectedConfigIdx--
		}
	case "down", "j":
		if m.SelectedConfigIdx < len(m.RedisConfigParams)-1 {
			m.SelectedConfigIdx++
		}
	case "e", "enter":
		if len(m.RedisConfigParams) > 0 && m.SelectedConfigIdx < len(m.RedisConfigParams) {
			param := m.RedisConfigParams[m.SelectedConfigIdx]
			m.EditingConfigParam = param.Name
			m.Inputs.ConfigEditInput.SetValue(param.Value)
			m.Inputs.ConfigEditInput.Focus()
		}
	case "r":
		m.Loading = true
		return m, m.Cmds.LoadRedisConfig("*")
	case "esc":
		m.Screen = types.ScreenKeys
	}
	return m, nil
}

func (m Model) handleLiveMetricsScreen(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "c":
		if m.LiveMetrics != nil {
			m.LiveMetrics.DataPoints = nil
		}
	case "q", "esc":
		m.LiveMetricsActive = false
		m.Screen = types.ScreenKeys
	}
	return m, nil
}

// handleSlowLogMouse selects and opens a clicked slow log row, closes an open entry, or scrolls with the wheel.
func (m Model) handleSlowLogMouse(msg tea.Msg) (tea.Model, tea.Cmd) {
	last := max(len(m.SlowLogEntries)-1, 0)
	switch msg := msg.(type) {
	case tea.MouseClickMsg:
		if msg.Button != tea.MouseLeft {
			return m, nil
		}
		if m.slowLogDetail {
			m.slowLogDetail, m.slowLogDetailScroll = false, 0
			return m, nil
		}
		_, start, end := windowRange(m.slowLogCursor, len(m.SlowLogEntries), slowLogVisible(m.Height))
		if row := start + msg.Y - slowLogTop; msg.Y >= slowLogTop && row < end {
			m.slowLogCursor = row
			m.slowLogDetail = true
		}
	case tea.MouseWheelMsg:
		if m.slowLogDetail {
			switch msg.Button {
			case tea.MouseWheelUp:
				m = m.scrollSlowLogDetail(-1)
			case tea.MouseWheelDown:
				m = m.scrollSlowLogDetail(1)
			}
			return m, nil
		}
		switch msg.Button {
		case tea.MouseWheelUp:
			m.slowLogCursor = max(m.slowLogCursor-1, 0)
		case tea.MouseWheelDown:
			m.slowLogCursor = min(m.slowLogCursor+1, last)
		}
	}
	return m, nil
}

// slowLogDetailRoom is how many body rows the slow log entry detail shows.
func (m Model) slowLogDetailRoom() int {
	return max(m.Height-4, 1)
}

// scrollSlowLogDetail moves the slow log entry detail by delta lines, clamped to the entry body.
func (m Model) scrollSlowLogDetail(delta int) Model {
	if m.slowLogCursor >= len(m.SlowLogEntries) {
		return m
	}
	body := slowLogEntryBody(m.SlowLogEntries[m.slowLogCursor], m.Width-2)
	_, _, _, m.slowLogDetailScroll = scrollValueLines(body, m.slowLogDetailScroll+delta, m.slowLogDetailRoom())
	return m
}
