package ui

import (
	"encoding/json"
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
)

// viewLogs lists application log entries full screen.
func (m Model) viewLogs() string {
	var logs []string
	if m.Logs != nil {
		logs = m.Logs.GetLogs()
	}
	if m.ShowingLogDetail && m.LogCursor < len(logs) {
		return m.viewLogDetail(logs[m.LogCursor])
	}
	w := m.listWidth()
	rows := make([]listRow, len(logs))
	for i, line := range logs {
		e := parseLogEntry(line)
		levelStyle := dimStyle
		switch e.Level {
		case "ERROR":
			levelStyle = errorStyle
		case "WARN":
			levelStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
		case "INFO":
			levelStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("4"))
		}
		at, lvl, msg := cell(e.Time, 10), cell(e.Level, 6), truncateRunes(escapeControl(e.Msg), w-20)
		rows[i] = listRow{plain: at + "  " + lvl + "  " + msg, styled: dimStyle.Render(at) + "  " + levelStyle.Render(lvl) + "  " + normalStyle.Render(msg)}
	}
	return m.listScreen(listView{
		title: "Application Logs", info: fmt.Sprintf("%d entries", len(rows)), empty: "No logs yet. Logs will appear as you use the app.",
		header: fmt.Sprintf("%-10s  %-6s  %s", "Time", "Level", "Message"), rows: rows, sel: m.LogCursor,
		help: "j/k:navigate  enter:details  esc:close",
	})
}

func (m Model) viewLogDetail(logLine string) string {
	var b strings.Builder

	b.WriteString(titleStyle.Render("Log Entry Details"))
	b.WriteString("\n\n")

	var data map[string]any
	if err := json.Unmarshal([]byte(logLine), &data); err != nil {
		b.WriteString(normalStyle.Render(logLine))
	} else {
		// Re-marshaling Unmarshal'd data can't fail — it only contains JSON-compatible types.
		prettyJSON, _ := json.MarshalIndent(data, "", "  ")
		b.WriteString(normalStyle.Render(string(prettyJSON)))
	}

	b.WriteString("\n\n")
	b.WriteString(helpStyle.Render("enter/esc:back"))

	return m.renderModalWide(b.String())
}
