package ui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/davidbudnick/redis-tui/internal/decode"
	"github.com/davidbudnick/redis-tui/internal/types"
)

func (m Model) viewConfirmDelete() string {
	var b strings.Builder

	warningStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("1")).Bold(true)

	b.WriteString(warningStyle.Render("Confirm Delete"))
	b.WriteString("\n\n")

	switch m.ConfirmType {
	case "connection":
		if conn, ok := m.ConfirmData.(types.Connection); ok {
			b.WriteString(normalStyle.Render(fmt.Sprintf("Delete connection '%s'?", conn.Name)))
		}
	case "key":
		if key, ok := m.ConfirmData.(types.RedisKey); ok {
			b.WriteString(normalStyle.Render(fmt.Sprintf("Delete key '%s'?", key.Key)))
		}
	case "flushdb":
		b.WriteString(warningStyle.Render("FLUSH entire database?"))
		b.WriteString("\n")
		b.WriteString(warningStyle.Render("This will delete ALL keys!"))
	}

	b.WriteString("\n\n")
	b.WriteString(helpStyle.Render("[y] confirm  [n/esc] cancel"))

	borderColor := lipgloss.Color("1")
	modalStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(borderColor).
		Padding(1, 2).
		Width(50)

	return lipgloss.Place(m.Width, m.Height, lipgloss.Center, lipgloss.Center, modalStyle.Render(b.String()))
}

func (m Model) viewServerInfo() string {
	var b strings.Builder

	b.WriteString(titleStyle.Render("Server Info"))
	b.WriteString("\n\n")

	info := []struct {
		label string
		value string
	}{
		{"Version", m.ServerInfo.Version},
		{"Mode", m.ServerInfo.Mode},
		{"OS", m.ServerInfo.OS},
		{"Memory", m.ServerInfo.UsedMemory},
		{"Clients", m.ServerInfo.Clients},
		{"Keys", m.ServerInfo.TotalKeys},
		{"Uptime", m.ServerInfo.Uptime},
	}

	for _, item := range info {
		if item.value != "" {
			b.WriteString(keyStyle.Render(fmt.Sprintf("%-12s", item.label+":")))
			b.WriteString(normalStyle.Render(item.value))
			b.WriteString("\n")
		}
	}

	b.WriteString("\n")
	b.WriteString(helpStyle.Render("r:refresh  esc:back"))

	modalWidth := 50
	if m.Width-10 < 50 {
		modalWidth = m.Width - 10
	}
	modalStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("39")).
		Padding(1, 2).
		Width(modalWidth)

	return lipgloss.Place(m.Width, m.Height, lipgloss.Center, lipgloss.Center, modalStyle.Render(b.String()))
}

// viewPubSubChannels lists active pub/sub channels full screen.
func (m Model) viewPubSubChannels() string {
	w := m.listWidth()
	rows := make([]listRow, len(m.PubSubChannels))
	for i, ch := range m.PubSubChannels {
		name, subs := cell(ch.Name, w-14), fmt.Sprintf("%12d", ch.Subscribers)
		rows[i] = listRow{plain: name + "  " + subs, styled: normalStyle.Render(name) + "  " + dimStyle.Render(subs)}
	}
	return m.listScreen(listView{
		title: "Pub/Sub Channels", info: fmt.Sprintf("%d channels", len(rows)), empty: "No active channels found.",
		header: fmt.Sprintf("%-*s  %12s", w-14, "Channel", "Subscribers"), rows: rows, sel: m.SelectedChannelIdx,
		help: "r:refresh  p:publish  esc:back",
	})
}

func (m Model) viewPubSub() string {
	var b strings.Builder

	b.WriteString(titleStyle.Render("Publish Message"))
	b.WriteString("\n\n")

	b.WriteString(keyStyle.Render("Channel:"))
	b.WriteString("\n")
	b.WriteString(m.PubSubInput[0].View())
	b.WriteString("\n\n")

	b.WriteString(keyStyle.Render("Message:"))
	b.WriteString("\n")
	b.WriteString(m.PubSubInput[1].View())
	b.WriteString("\n\n")

	b.WriteString(helpStyle.Render("tab:next  enter:publish  esc:cancel"))

	return m.renderModal(b.String())
}

// viewRedisConfig lists config parameters full screen, editing the selected one inline.
func (m Model) viewRedisConfig() string {
	w := m.listWidth()
	rows := make([]listRow, len(m.RedisConfigParams))
	for i, p := range m.RedisConfigParams {
		name, val := cell(p.Name, 32), truncateRunes(escapeControl(p.Value), w-34)
		rows[i] = listRow{plain: name + "  " + val, styled: hashFieldStyle.Render(name) + "  " + normalStyle.Render(val)}
	}
	v := listView{
		title: "Redis Config", info: fmt.Sprintf("%d parameters", len(rows)), empty: "No config parameters found.",
		header: fmt.Sprintf("%-32s  %s", "Parameter", "Value"), rows: rows, sel: m.SelectedConfigIdx,
		help: "e:edit  r:refresh  esc:back",
	}
	if m.EditingConfigParam != "" && m.SelectedConfigIdx < len(rows) {
		rows[m.SelectedConfigIdx].plain = cell(m.RedisConfigParams[m.SelectedConfigIdx].Name, 32) + "  "
		edit := m.Inputs.ConfigEditInput
		edit.SetWidth(max(w-36, 1))
		edit.SetValue(edit.Value())
		v.edit, v.help = edit.View(), "enter:save  esc:cancel"
	}
	return m.listScreen(v)
}

func (m Model) viewSwitchDB() string {
	var b strings.Builder

	b.WriteString(titleStyle.Render("Switch Database"))
	b.WriteString("\n\n")

	if m.CurrentConn != nil {
		b.WriteString(keyStyle.Render("Current: "))
		b.WriteString(normalStyle.Render(fmt.Sprintf("db%d", m.CurrentConn.DB)))
		b.WriteString("\n\n")
	}

	b.WriteString(keyStyle.Render("New Database (0-15):"))
	b.WriteString("\n")
	b.WriteString(m.Inputs.DBSwitchInput.View())
	b.WriteString("\n\n")

	b.WriteString(helpStyle.Render("enter:switch  esc:cancel"))

	return m.renderModal(b.String())
}

// slowLogTop is the screen row of the first slow log entry.
const slowLogTop = 4

// slowLogVisible is how many slow log rows fit on screen.
func slowLogVisible(height int) int {
	return max(height-slowLogTop-2, 1)
}

// viewSlowLog renders the slow log full screen as a scrollable table with one row per entry.
func (m Model) viewSlowLog() string {
	if m.slowLogDetail && m.slowLogCursor < len(m.SlowLogEntries) {
		return m.viewSlowLogEntry(m.SlowLogEntries[m.slowLogCursor])
	}
	w := m.listWidth()
	rows := make([]listRow, len(m.SlowLogEntries))
	for i, e := range m.SlowLogEntries {
		id, dur, at := cell(fmt.Sprintf("#%d", e.ID), 6), fmt.Sprintf("%9s", e.Duration), e.Timestamp.Format("15:04:05")
		plain, styled := slowLogCommand(slowLogArgs(e), w-29)
		rows[i] = listRow{
			plain:  fmt.Sprintf("%s  %s  %s  %s", id, dur, at, plain),
			styled: keyStyle.Render(id) + "  " + dimStyle.Render(dur) + "  " + dimStyle.Render(at) + "  " + styled,
		}
	}
	return m.listScreen(listView{
		title: "Slow Log", info: fmt.Sprintf("%d entries", len(rows)), empty: "No slow log entries found.",
		header: fmt.Sprintf("%-6s  %9s  %-8s  %s", "ID", "Duration", "Time", "Command"),
		rows:   rows, sel: m.slowLogCursor, help: "j/k:nav  enter/click:view  r:refresh  esc:back",
	})
}

// viewSlowLogEntry shows one slow log entry full screen, one argument per line.
func (m Model) viewSlowLogEntry(e types.SlowLogEntry) string {
	width := m.Width - 2
	meta := []string{"took " + e.Duration.String(), e.Timestamp.Format("2006-01-02 15:04:05")}
	if e.ClientAddr != "" {
		meta = append(meta, e.ClientAddr)
	}
	if e.ClientName != "" {
		meta = append(meta, e.ClientName)
	}
	lines := []string{
		bottomBar(width, keyNameStyle.Render(fmt.Sprintf("Slow Log #%d", e.ID)), "", dimStyle.Render(fmt.Sprintf("%d of %d", m.slowLogCursor+1, len(m.SlowLogEntries)))),
		dimStyle.Render(strings.Join(meta, "  ·  ")),
		dimStyle.Render(strings.Repeat("─", width)),
	}
	body := slowLogEntryBody(e, width)
	visible, topHint, bottomHint, _ := scrollValueLines(body, m.slowLogDetailScroll, max(m.Height-len(lines)-1, 1))
	if topHint != "" {
		lines = append(lines, topHint)
	}
	lines = append(lines, visible...)
	if bottomHint != "" {
		lines = append(lines, bottomHint)
	}
	return m.fullScreen(lines, bottomBar(width, "", helpStyle.Render("j/k:scroll  enter/esc/click:back"), m.getStatusBar()))
}

// slowLogEntryBody lays out one slow log entry's command and arguments for the entry detail view.
func slowLogEntryBody(e types.SlowLogEntry, width int) []string {
	args := slowLogArgs(e)
	var body []string
	if len(args) > 0 {
		verb := strings.ToUpper(args[0])
		head := slowLogVerbStyle(verb).Render(verb)
		if len(args) > 1 && slowLogPairs(verb) != 1 {
			key, _ := slowLogArg(args[1])
			head += "  " + keyNameStyle.Render(truncateRunes(key, width-lipgloss.Width(head)-2))
		}
		body = append(append(body, head, ""), slowLogBody(args, width)...)
	}
	return body
}

// slowLogArgs returns an entry's arguments, splitting the joined command when Redis gave none.
func slowLogArgs(e types.SlowLogEntry) []string {
	if len(e.Args) > 0 {
		return e.Args
	}
	return strings.Fields(e.Command)
}

// slowArgKind tells how a slow log argument should be colored.
type slowArgKind int

const (
	slowArgText slowArgKind = iota
	slowArgBinary
	slowArgNote
)

// slowLogArg renders one argument as readable text, summarizing binary payloads and Redis's truncation notes.
func slowLogArg(a string) (string, slowArgKind) {
	if strings.HasPrefix(a, "... (") && strings.HasSuffix(a, " more arguments)") {
		return strings.TrimPrefix(a, "... "), slowArgNote
	}
	size, more := len(a), ""
	if i := strings.LastIndex(a, "... ("); i >= 0 && strings.HasSuffix(a, " more bytes)") {
		var n int
		if _, err := fmt.Sscanf(a[i:], "... (%d more bytes)", &n); err == nil {
			a, size, more = a[:i], i+n, fmt.Sprintf(" (+%d B)", n)
		}
	}
	if escapeControl(a) != a {
		label := "binary"
		if strings.HasPrefix(a, "\x1f\x8b") {
			label = "gzip"
		}
		return fmt.Sprintf("‹%s %s›", label, formatBytes(int64(size))), slowArgBinary
	}
	if more != "" {
		return a + "…" + more, slowArgText
	}
	return a, slowArgText
}

// slowLogArgStyle colors an argument: IDs like key detail, binary summaries and notes dim.
func slowLogArgStyle(text string, kind slowArgKind) lipgloss.Style {
	switch {
	case kind != slowArgText:
		return metaDimStyle
	case decode.IsID(text):
		return idStyle
	}
	return normalStyle
}

// slowLogVerbs groups commands so each kind gets its own color.
var slowLogVerbs = map[string]string{
	"GET": "read", "MGET": "read", "HGET": "read", "HMGET": "read", "HGETALL": "read", "HKEYS": "read", "HVALS": "read",
	"HSCAN": "read", "SCAN": "read", "SSCAN": "read", "ZSCAN": "read", "KEYS": "read", "EXISTS": "read", "TYPE": "read",
	"TTL": "read", "PTTL": "read", "STRLEN": "read", "GETRANGE": "read", "LRANGE": "read", "LINDEX": "read", "LLEN": "read",
	"SMEMBERS": "read", "SCARD": "read", "ZRANGE": "read", "ZRANGEBYSCORE": "read", "ZREVRANGE": "read", "ZCARD": "read",
	"XRANGE": "read", "XREVRANGE": "read", "XREAD": "read", "JSON.GET": "read", "DUMP": "read", "MEMORY": "read",
	"SET": "write", "SETEX": "write", "SETNX": "write", "MSET": "write", "HSET": "write", "HMSET": "write", "HSETNX": "write",
	"LPUSH": "write", "RPUSH": "write", "LSET": "write", "SADD": "write", "ZADD": "write", "XADD": "write", "INCR": "write",
	"INCRBY": "write", "DECR": "write", "APPEND": "write", "EXPIRE": "write", "PEXPIRE": "write", "RENAME": "write",
	"RESTORE": "write", "JSON.SET": "write", "PERSIST": "write", "COPY": "write",
	"DEL": "delete", "UNLINK": "delete", "HDEL": "delete", "SREM": "delete", "ZREM": "delete", "LREM": "delete",
	"LPOP": "delete", "RPOP": "delete", "XDEL": "delete", "FLUSHALL": "delete", "FLUSHDB": "delete", "GETDEL": "delete",
}

// slowLogVerbStyles colors reads green, writes yellow, deletes red, and everything else purple.
var slowLogVerbStyles = map[string]lipgloss.Style{
	"read":   lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("42")),
	"write":  lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("214")),
	"delete": lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("203")),
	"":       lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("141")),
}

// slowLogVerbStyle returns the color for a command name.
func slowLogVerbStyle(verb string) lipgloss.Style {
	return slowLogVerbStyles[slowLogVerbs[verb]]
}

// slowLogExtra counts the arguments after the key, including those Redis left out of the log.
func slowLogExtra(args []string) int {
	n := max(len(args)-2, 0)
	if n > 0 {
		var more int
		if _, err := fmt.Sscanf(args[len(args)-1], "... (%d more arguments)", &more); err == nil {
			n += more - 1
		}
	}
	return n
}

// slowLogCommand renders a command as its name, key, and a count of the remaining arguments, within width.
func slowLogCommand(args []string, width int) (string, string) {
	if len(args) == 0 {
		return "", ""
	}
	verb := strings.ToUpper(args[0])
	plain, styled := verb, slowLogVerbStyle(verb).Render(verb)
	extra := ""
	if n := slowLogExtra(args); n > 0 {
		extra = fmt.Sprintf("  +%d args", n)
	}
	if len(args) > 1 {
		key, kind := slowLogArg(args[1])
		key = truncateRunes(key, width-len([]rune(verb))-1-len(extra))
		style := hashFieldStyle
		if kind != slowArgText {
			style = metaDimStyle
		}
		plain += " " + key
		styled += " " + style.Render(key)
	}
	return truncateRunes(plain+extra, width), styled + dimStyle.Render(extra)
}

// slowLogPairs reports where field/value pairs start for commands that take them, or -1.
func slowLogPairs(verb string) int {
	switch verb {
	case "HSET", "HMSET", "HSETNX":
		return 2
	case "MSET", "MSETNX":
		return 1
	}
	return -1
}

// slowLogBody lays out the arguments after the command: field → value pairs where the command takes them, else one per line.
func slowLogBody(args []string, width int) []string {
	verb := strings.ToUpper(args[0])
	start := slowLogPairs(verb)
	var body []string
	if start < 0 {
		start = min(2, len(args))
		for i, a := range args[start:] {
			text, kind := slowLogArg(a)
			idx := fmt.Sprintf("%3d  ", i+1)
			for j, l := range wrapPlainLines([]string{text}, width-len(idx)) {
				if j > 0 {
					idx = strings.Repeat(" ", len(idx))
				}
				body = append(body, dimStyle.Render(idx)+slowLogArgStyle(text, kind).Render(l))
			}
		}
		return body
	}
	rest := args[start:]
	fw := 0
	for i := 0; i < len(rest); i += 2 {
		f, _ := slowLogArg(rest[i])
		fw = max(fw, len([]rune(f)))
	}
	fw = min(fw, width/2)
	for i := 0; i < len(rest); i += 2 {
		f, fk := slowLogArg(rest[i])
		if fk == slowArgNote || i+1 == len(rest) {
			body = append(body, slowLogArgStyle(f, fk).Render(truncateRunes(f, width)))
			continue
		}
		v, vk := slowLogArg(rest[i+1])
		if vk == slowArgNote {
			body = append(body, hashFieldStyle.Render(truncateRunes(f, width)), metaDimStyle.Render(v))
			break
		}
		field := padRight(truncateRunes(f, fw), fw)
		for j, l := range wrapPlainLines([]string{v}, width-fw-5) {
			lead := hashFieldStyle.Render(field) + dimStyle.Render("  →  ")
			if j > 0 {
				lead = strings.Repeat(" ", fw+5)
			}
			body = append(body, lead+slowLogArgStyle(v, vk).Render(l))
		}
	}
	return body
}

func (m Model) viewLuaScript() string {
	var b strings.Builder

	b.WriteString(titleStyle.Render("Execute Lua Script"))
	b.WriteString("\n\n")

	b.WriteString(keyStyle.Render("Script:"))
	b.WriteString("\n")
	b.WriteString(m.Inputs.LuaScriptInput.View())
	b.WriteString("\n\n")

	if m.LuaResult != "" {
		b.WriteString(keyStyle.Render("Result: "))
		b.WriteString(normalStyle.Render(m.LuaResult))
		b.WriteString("\n\n")
	}

	b.WriteString(helpStyle.Render("enter:execute  esc:back"))

	return m.renderModal(b.String())
}
