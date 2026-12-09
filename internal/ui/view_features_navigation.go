package ui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
)

// viewFavorites lists favorite keys full screen.
func (m Model) viewFavorites() string {
	w := m.listWidth()
	rows := make([]listRow, len(m.Favorites))
	for i, fav := range m.Favorites {
		conn := fav.Connection
		if conn == "" {
			conn = fav.Label
		}
		k, c := cell(fav.Key, w-22), cell(conn, 20)
		rows[i] = listRow{plain: k + "  " + c, styled: normalStyle.Render(k) + "  " + dimStyle.Render(c)}
	}
	return m.listScreen(listView{
		title: "Favorites", info: fmt.Sprintf("%d keys", len(rows)), empty: "No favorites yet. Press 'f' on a key to add it.",
		header: fmt.Sprintf("%-*s  %s", w-22, "Key", "Connection"), rows: rows, sel: m.SelectedFavIdx,
		help: "j/k:nav  enter:view  d:remove  esc:back",
	})
}

// viewRecentKeys lists recently opened keys full screen.
func (m Model) viewRecentKeys() string {
	w := m.listWidth()
	rows := make([]listRow, len(m.RecentKeys))
	for i, recent := range m.RecentKeys {
		k, at := cell(recent.Key, w-10), recent.AccessedAt.Format("15:04:05")
		rows[i] = listRow{plain: k + "  " + at, styled: normalStyle.Render(k) + "  " + dimStyle.Render(at)}
	}
	return m.listScreen(listView{
		title: "Recent Keys", info: fmt.Sprintf("%d keys", len(rows)), empty: "No recent keys.",
		header: fmt.Sprintf("%-*s  %s", w-10, "Key", "Opened"), rows: rows, sel: m.SelectedRecentIdx,
		help: "j/k:nav  enter:view  esc:back",
	})
}

func (m Model) viewTreeView() string {
	var b strings.Builder

	b.WriteString(titleStyle.Render("Key Tree View"))
	b.WriteString("\n\n")

	if len(m.TreeNodes) == 0 {
		b.WriteString(dimStyle.Render("No keys found."))
	} else {
		for i, node := range m.TreeNodes {
			indent := strings.Repeat("  ", node.GetDepth())
			prefix := "  "
			icon := "."
			if !node.IsKey {
				if m.TreeExpanded[node.FullPath] {
					icon = "-"
				} else {
					icon = "+"
				}
			}

			line := fmt.Sprintf("%s%s %s (%d)", indent, icon, node.Name, node.ChildCount)
			if i == m.SelectedTreeIdx {
				b.WriteString(selectedStyle.Render("▶ " + line[2:]))
			} else {
				b.WriteString(normalStyle.Render(prefix + line[2:]))
			}
			b.WriteString("\n")
		}
	}

	b.WriteString("\n")
	b.WriteString(helpStyle.Render("j/k:nav  enter/space:expand  esc:back"))

	return m.renderModalWide(b.String())
}

func (m Model) viewTemplates() string {
	var b strings.Builder

	b.WriteString(titleStyle.Render("Key Templates"))
	b.WriteString("\n\n")

	if len(m.Templates) == 0 {
		b.WriteString(dimStyle.Render("No templates configured."))
	} else {
		for i, tmpl := range m.Templates {
			typePart := getTypeStyle(tmpl.KeyType).Render(string(tmpl.KeyType))

			if i == m.SelectedTemplateIdx {
				b.WriteString(selectedStyle.Render(fmt.Sprintf("▶ %-25s %-10s", tmpl.Name, tmpl.KeyType)))
			} else {
				b.WriteString(normalStyle.Render(fmt.Sprintf("  %-25s ", tmpl.Name)))
				b.WriteString(typePart)
			}
			b.WriteString("\n")
			b.WriteString(dimStyle.Render(fmt.Sprintf("    %s", tmpl.Pattern)))
			b.WriteString("\n")
		}
	}

	b.WriteString("\n")
	b.WriteString(helpStyle.Render("j/k:nav  enter:use  esc:back"))

	return m.renderModal(b.String())
}

// viewValueHistory lists saved values of the current key full screen.
func (m Model) viewValueHistory() string {
	w := m.listWidth()
	rows := make([]listRow, len(m.ValueHistory))
	for i, entry := range m.ValueHistory {
		at, v := entry.Timestamp.Format("2006-01-02 15:04:05"), truncateRunes(previewText(entry.Value.StringValue), w-21)
		rows[i] = listRow{plain: at + "  " + v, styled: dimStyle.Render(at) + "  " + normalStyle.Render(v)}
	}
	sub := ""
	if m.CurrentKey != nil {
		sub = "Key: " + truncateRunes(escapeControl(m.CurrentKey.Key), m.Width-8)
	}
	return m.listScreen(listView{
		title: "Value History", info: fmt.Sprintf("%d versions", len(rows)), sub: sub, empty: "No history available for this key.",
		header: fmt.Sprintf("%-19s  %s", "Saved", "Value"), rows: rows, sel: m.SelectedHistoryIdx,
		help: "j/k:nav  enter:restore  esc:back",
	})
}

// viewExpiringKeys lists keys close to expiry full screen, coloring the TTL by urgency.
func (m Model) viewExpiringKeys() string {
	w := m.listWidth()
	rows := make([]listRow, len(m.ExpiringKeys))
	for i, key := range m.ExpiringKeys {
		ttlStyle := normalStyle
		if key.TTL <= 10*time.Second {
			ttlStyle = errorStyle
		} else if key.TTL <= 60*time.Second {
			ttlStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
		}
		k, ttl := cell(key.Key, w-12), key.TTL.String()
		rows[i] = listRow{plain: k + "  " + ttl, styled: normalStyle.Render(k) + "  " + ttlStyle.Render(ttl)}
	}
	return m.listScreen(listView{
		title: "Expiring Keys", info: fmt.Sprintf("%d keys", len(rows)), sub: fmt.Sprintf("Keys expiring within %d seconds", m.ExpiryThreshold),
		empty: "No keys expiring soon.", header: fmt.Sprintf("%-*s  %s", w-12, "Key", "TTL"), rows: rows, sel: m.SelectedKeyIdx,
		help: "j/k:nav  enter:view  esc:back",
	})
}
