package ui

import (
	"fmt"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
)

// helpSection groups key bindings shown in the help list.
type helpSection struct {
	title    string
	bindings [][2]string
}

// helpRow is one key binding with the section it belongs to.
type helpRow struct {
	section, key, desc string
}

var helpSections = []helpSection{
	{"Global", [][2]string{
		{"q", "Quit / Go back"},
		{"?", "Show help"},
		{"j/k", "Navigate up/down"},
		{"Ctrl+U/D", "Page up/down"},
		{"g/G", "Top/Bottom"},
		{"Ctrl+Y", "Copy input text"},
	}},
	{"Connections", [][2]string{
		{"a/n", "Add connection"},
		{"e", "Edit connection"},
		{"d", "Delete connection"},
		{"r", "Refresh list"},
		{"Ctrl+T", "Test connection"},
	}},
	{"Keys", [][2]string{
		{"enter", "View key detail"},
		{"a/n", "Add key"},
		{"d", "Delete key"},
		{"r", "Refresh keys"},
		{"l", "Load more keys"},
		{"/", "Filter by pattern"},
		{"z", "Group keys by prefix (s changes separator)"},
		{"y", "Copy key name"},
		{"s/S", "Sort / Toggle direction"},
		{"v", "Search by value"},
		{"e", "Export to JSON"},
		{"I", "Import from JSON"},
		{"D", "Switch database"},
		{"i", "Server info"},
		{"f", "Flush database"},
		{"p", "Pub/Sub publish"},
		{"L", "View slow log"},
		{"E", "Execute Lua script"},
		{"O", "View application logs"},
		{"B", "Bulk delete"},
		{"T", "Batch set TTL"},
		{"F", "View favorites"},
		{"W", "Tree view"},
		{"Ctrl+R", "Regex search"},
		{"Ctrl+F", "Fuzzy search"},
		{"Ctrl+H", "Recent keys"},
		{"Ctrl+L", "Client list"},
		{"Ctrl+E", "Keyspace events"},
		{"Ctrl+X", "Expiring keys"},
		{"m", "Live metrics"},
		{"M", "Memory stats"},
		{"C", "Cluster info"},
		{"K", "Compare keys"},
		{"P", "Key templates"},
	}},
	{"Key Detail", [][2]string{
		{"/", "Search value"},
		{"n/N", "Next/previous match"},
		{"e", "Edit value (string/json)"},
		{"a", "Add to collection"},
		{"x", "Remove from collection"},
		{"R", "Rename key"},
		{"c", "Copy key"},
		{"d", "Delete key"},
		{"t", "Set TTL"},
		{"r", "Refresh"},
		{"f", "Toggle favorite"},
		{"h", "Value history"},
		{"y", "Copy to clipboard"},
		{"J", "JSON path query"},
	}},
}

// helpRows returns the bindings whose section, key, or description contain every word of query.
func helpRows(query string) []helpRow {
	words := strings.Fields(strings.ToLower(query))
	var rows []helpRow
	for _, s := range helpSections {
		for _, b := range s.bindings {
			hay := strings.ToLower(s.title + " " + b[0] + " " + b[1])
			match := true
			for _, w := range words {
				if !strings.Contains(hay, w) {
					match = false
					break
				}
			}
			if match {
				rows = append(rows, helpRow{s.title, b[0], b[1]})
			}
		}
	}
	return rows
}

// viewHelp renders the searchable command list.
func (m Model) viewHelp() string {
	width := min(72, m.Width-10)
	inner := width - 6
	rows := helpRows(m.helpQuery)
	cursor := min(m.helpCursor, max(len(rows)-1, 0))

	var lines []string
	cursorLine := 0
	section := ""
	for i, r := range rows {
		if r.section != section {
			if section != "" {
				lines = append(lines, "")
			}
			lines = append(lines, dimStyle.Render(strings.ToUpper(r.section)))
			section = r.section
		}
		if i == cursor {
			cursorLine = len(lines)
			lines = append(lines, selectedStyle.Render(padRight(fmt.Sprintf(" %-10s %s", r.key, r.desc), inner)))
			continue
		}
		lines = append(lines, " "+keyStyle.Render(fmt.Sprintf("%-10s", r.key))+" "+descStyle.Render(r.desc))
	}
	if len(rows) == 0 {
		lines = append(lines, dimStyle.Render("No commands match "+strconv.Quote(m.helpQuery)))
	}

	visible := max(m.Height-14, 5)
	start := max(min(cursorLine-visible/2, len(lines)-visible), 0)
	end := min(start+visible, len(lines))

	var b strings.Builder
	b.WriteString(lipgloss.JoinHorizontal(lipgloss.Top, titleStyle.Render("Commands"), dimStyle.Render(fmt.Sprintf("  %d of %d", len(rows), len(helpRows(""))))))
	b.WriteString("\n")
	b.WriteString(keyStyle.Render("› ") + normalStyle.Render(m.helpQuery) + dimStyle.Render("█"))
	if m.helpQuery == "" {
		b.WriteString(dimStyle.Render(" type to search"))
	}
	b.WriteString("\n")
	b.WriteString(dimStyle.Render(strings.Repeat("─", inner)))
	b.WriteString("\n")
	b.WriteString(strings.Join(lines[start:end], "\n"))
	b.WriteString("\n\n")
	b.WriteString(helpStyle.Render("↑/↓ move  backspace edit  esc clear/close"))

	modalStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("39")).
		Padding(1, 2).
		Width(width)

	return lipgloss.Place(m.Width, m.Height, lipgloss.Center, lipgloss.Center, modalStyle.Render(b.String()))
}

func (m Model) viewTestConnection() string {
	var b strings.Builder

	b.WriteString(titleStyle.Render("Test Connection"))
	b.WriteString("\n\n")

	if m.Loading {
		b.WriteString(dimStyle.Render("Testing connection..."))
	} else if m.TestConnResult != "" {
		if strings.HasPrefix(m.TestConnResult, "Failed") {
			b.WriteString(errorStyle.Render(m.TestConnResult))
		} else {
			b.WriteString(successStyle.Render(m.TestConnResult))
		}
	}

	b.WriteString("\n\n")
	b.WriteString(helpStyle.Render("esc:back"))

	return m.renderModal(b.String())
}
