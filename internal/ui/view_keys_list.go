package ui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/davidbudnick/redis-tui/internal/types"
)

func (m Model) viewKeys() string {
	// Calculate panel widths - left panel for keys, right panel for preview
	totalWidth := m.Width
	if totalWidth < 100 {
		// If terminal is too narrow, just show keys list without preview
		return m.viewKeysListOnly()
	}

	// Left panel gets 60%, right panel gets 40%
	leftWidth := (totalWidth * 60) / 100
	rightWidth := totalWidth - leftWidth - 1

	// Build left panel (keys list)
	leftContent := m.buildKeysListPanel(leftWidth - 2)

	// Build right panel (preview)
	rightContent := m.buildPreviewPanel(rightWidth - 3)

	// Create border styles
	leftPanelStyle := lipgloss.NewStyle().
		Width(leftWidth).
		Height(m.Height-1).
		MaxHeight(m.Height-1).
		Padding(0, 1)

	rightPanelStyle := lipgloss.NewStyle().
		Width(rightWidth).
		Height(m.Height-1).
		MaxHeight(m.Height-1).
		Padding(0, 1).
		Border(lipgloss.NormalBorder(), false, false, false, true).
		BorderForeground(lipgloss.Color("240"))

	leftPanel := leftPanelStyle.Render(leftContent)
	rightPanel := rightPanelStyle.Render(rightContent)

	// Join panels horizontally
	content := lipgloss.JoinHorizontal(lipgloss.Top, leftPanel, rightPanel)

	pageInfo := dimStyle.Render(m.keysPageInfo())
	status := m.getStatusBar()
	help := "j/k:nav  enter:view  z:group  a:add  d:del  /:filter  r:refresh  l:more  O:logs  q:back"
	if m.groupView {
		help = "j/k:nav  enter:open/fold  ←/→:fold  s:separator  z:list  /:filter  r:refresh  l:more  q:back"
	}
	helpText := helpStyle.Render(help)
	if lipgloss.Width(pageInfo)+lipgloss.Width(helpText)+statusReserve > m.Width-2 {
		helpText = helpStyle.Render("?:commands")
	}

	return content + "\n " + bottomBar(m.Width-2, pageInfo, helpText, status) + " "
}

// statusReserve keeps room for status messages so the help text never flips between forms.
const statusReserve = 24

// bottomBar lays out left, centered, and right-aligned segments on one line, clipping the right one to fit.
func bottomBar(width int, left, center, right string) string {
	lw, cw := lipgloss.Width(left), lipgloss.Width(center)
	lpad := max((width-cw)/2-lw, 1)
	room := max(width-lw-lpad-cw-1, 0)
	right = lipgloss.NewStyle().MaxWidth(room).Render(right)
	rpad := max(width-lw-lpad-cw-lipgloss.Width(right), 0)
	return left + strings.Repeat(" ", lpad) + center + strings.Repeat(" ", rpad) + right
}

func (m Model) viewKeysListOnly() string {
	var b strings.Builder

	connInfo := ""
	if m.CurrentConn != nil {
		if m.CurrentConn.UseCluster {
			nodeCount := len(m.ClusterNodes)
			connInfo = fmt.Sprintf(" - %s (%s:%d) cluster (%d nodes)",
				m.CurrentConn.Name, m.CurrentConn.Host, m.CurrentConn.Port, nodeCount)
		} else {
			connInfo = fmt.Sprintf(" - %s (%s:%d/db%d)", m.CurrentConn.Name, m.CurrentConn.Host, m.CurrentConn.Port, m.CurrentConn.DB)
		}
	}

	titleText := "Keys" + connInfo
	if m.TotalKeys > 0 {
		titleText += fmt.Sprintf("  [Total: %d]", m.TotalKeys)
	}
	b.WriteString(titleStyle.Render(titleText))
	b.WriteString("\n\n")

	b.WriteString(keyStyle.Render("Filter: "))
	if m.Inputs.PatternInput.Focused() {
		b.WriteString(m.Inputs.PatternInput.View())
	} else {
		pattern := m.KeyPattern
		if pattern == "" {
			pattern = "*"
		}
		b.WriteString(normalStyle.Render(pattern))
	}
	b.WriteString("\n\n")

	if len(m.Keys) == 0 {
		b.WriteString(dimStyle.Render("No keys found."))
		b.WriteString("\n")
		b.WriteString(dimStyle.Render("Press 'a' to add one."))
	} else {
		header := fmt.Sprintf("  %-40s %-12s %-15s", "Key", "Type", "TTL")
		b.WriteString(headerStyle.Render(header))
		b.WriteString("\n")
		b.WriteString(dimStyle.Render(strings.Repeat("─", 70)))
		b.WriteString("\n")

		maxVisible := max(m.Height-15, 5)

		if m.groupView {
			b.WriteString(m.buildGroupRows(40, 12, maxVisible))
			if m.KeyCursor > 0 {
				b.WriteString(dimStyle.Render(" [l:load more]"))
			}
		} else {

			// Ensure selected index is within bounds
			selectedIdx := m.SelectedKeyIdx
			if selectedIdx >= len(m.Keys) {
				selectedIdx = len(m.Keys) - 1
			}
			if selectedIdx < 0 {
				selectedIdx = 0
			}

			startIdx := 0
			if selectedIdx >= maxVisible {
				startIdx = selectedIdx - maxVisible + 1
			}
			endIdx := startIdx + maxVisible
			if endIdx > len(m.Keys) {
				endIdx = len(m.Keys)
				// Adjust startIdx to show more items when at end of list
				if endIdx-startIdx < maxVisible {
					startIdx = endIdx - maxVisible
					if startIdx < 0 {
						startIdx = 0
					}
				}
			}

			spans, slots := m.keyColors()
			for i := startIdx; i < endIdx; i++ {
				key := m.Keys[i]
				keyName := escapeControl(key.Key)
				if len(keyName) > 40 {
					keyName = keyName[:37] + "..."
				}

				ttlStr := "∞"
				var ttlStyleLocal lipgloss.Style
				if key.TTL > 0 {
					seconds := int(key.TTL.Seconds() + 0.5)
					ttlStr = fmt.Sprintf("%ds", seconds)
					if seconds <= 10 {
						ttlStyleLocal = ttlCriticalStyle
					} else if seconds <= 60 {
						ttlStyleLocal = ttlWarningStyle
					} else {
						ttlStyleLocal = normalStyle
					}
				} else if key.TTL == -2 {
					ttlStr = "expired"
					ttlStyleLocal = errorStyle
				} else {
					ttlStyleLocal = dimStyle
				}

				typePart := getTypeStyle(key.Type).Render(fmt.Sprintf("%-12s", key.Type))
				ttlPart := ttlStyleLocal.Render(fmt.Sprintf("%-15s", ttlStr))

				line := fmt.Sprintf("%-40s %s %s", keyName, typePart, ttlPart)
				if cell, ok := flatKeyCell(key.Key, spans[i], slots[i], 40, i == selectedIdx); ok && i == selectedIdx {
					b.WriteString(selectedStyle.Render("▶ ") + cell + selectedStyle.Render(fmt.Sprintf(" %-12s %-15s", key.Type, ttlStr)))
				} else if ok {
					b.WriteString(normalStyle.Render("  ") + cell + " " + typePart + " " + ttlPart)
				} else if i == selectedIdx {
					b.WriteString(selectedStyle.Render("▶ " + fmt.Sprintf("%-40s %-12s %-15s", keyName, key.Type, ttlStr)))
				} else {
					b.WriteString(normalStyle.Render("  ") + line)
				}
				b.WriteString("\n")
			}

			if len(m.Keys) > maxVisible {
				b.WriteString(dimStyle.Render(fmt.Sprintf("\nShowing %d-%d of %d", startIdx+1, endIdx, len(m.Keys))))
			}
			if m.KeyCursor > 0 {
				b.WriteString(dimStyle.Render(" [l:load more]"))
			}
		}

	}

	b.WriteString("\n\n")
	b.WriteString(helpStyle.Render("j/k:nav  enter:view  a:add  d:del  /:filter  O:logs  i:info  q:back"))

	return b.String()
}

// keysWindow returns the clamped selection and the visible key range for the split view.
func (m Model) keysWindow() (selectedIdx, startIdx, endIdx int) {
	return windowRange(m.SelectedKeyIdx, len(m.Keys), max(m.Height-5, 5))
}

// windowRange clamps sel to n rows and returns the maxVisible-row range that keeps it on screen.
func windowRange(sel, n, maxVisible int) (selectedIdx, startIdx, endIdx int) {
	selectedIdx = min(max(sel, 0), max(n-1, 0))
	startIdx = max(selectedIdx-maxVisible+1, 0)
	endIdx = min(startIdx+maxVisible, n)
	startIdx = max(min(startIdx, endIdx-maxVisible), 0)
	return selectedIdx, startIdx, endIdx
}

// keysPageInfo describes the visible key range, or is empty when every key fits.
func (m Model) keysPageInfo() string {
	if m.groupView {
		info := fmt.Sprintf("grouped by %q", m.groupSep)
		if m.KeyCursor > 0 {
			info += " • l:more"
		}
		return info
	}
	_, startIdx, endIdx := m.keysWindow()
	if endIdx-startIdx >= len(m.Keys) && m.KeyCursor == 0 {
		return ""
	}
	info := fmt.Sprintf("%d-%d of %d", startIdx+1, endIdx, len(m.Keys))
	if m.KeyCursor > 0 {
		info += " • l:more"
	}
	return info
}

func (m Model) buildKeysListPanel(width int) string {
	var b strings.Builder

	// Title with connection info
	connInfo := ""
	if m.CurrentConn != nil {
		if m.CurrentConn.UseCluster {
			nodeCount := len(m.ClusterNodes)
			connInfo = fmt.Sprintf(" - %s cluster (%d nodes)", m.CurrentConn.Name, nodeCount)
		} else {
			connInfo = fmt.Sprintf(" - %s", m.CurrentConn.Name)
		}
	}
	titleText := "Keys" + connInfo
	if m.TotalKeys > 0 {
		titleText += fmt.Sprintf(" [%d]", m.TotalKeys)
	}
	title := titleStyle.MarginBottom(0).Render(titleText)
	if m.keyChanges > 0 {
		title += dimStyle.Render(fmt.Sprintf("  %d changed · r:refresh", m.keyChanges))
	}
	if m.UpdateAvailable != "" {
		title += dimStyle.Render("  ↑ " + m.UpdateAvailable)
	}

	filter := keyStyle.Render("Filter: ")
	if m.Inputs.PatternInput.Focused() {
		filter += m.Inputs.PatternInput.View()
	} else {
		pattern := m.KeyPattern
		if pattern == "" {
			pattern = "*"
		}
		filter += normalStyle.Render(pattern)
	}
	b.WriteString(bottomBar(width, title, "", filter))
	b.WriteString("\n\n")

	if len(m.Keys) == 0 {
		b.WriteString(dimStyle.Render("No keys found."))
		b.WriteString("\n")
		b.WriteString(dimStyle.Render("Press 'a' to add one."))
		return b.String()
	}

	// Calculate column widths
	typeWidth := 12
	ttlWidth := 6
	keyWidth := width - typeWidth - ttlWidth - 6 // 6 for spacing and cursor
	if keyWidth < 20 {
		keyWidth = 20
	}

	// Header
	header := fmt.Sprintf("  %-*s  %-*s  %s", keyWidth, "Key", typeWidth, "Type", "TTL")
	b.WriteString(headerStyle.Render(header))
	b.WriteString("\n")
	b.WriteString(dimStyle.Render(strings.Repeat("─", width)))
	b.WriteString("\n")

	if m.groupView {
		b.WriteString(m.buildGroupRows(keyWidth, typeWidth, max(m.Height-5, 5)))
		return b.String()
	}

	selectedIdx, startIdx, endIdx := m.keysWindow()

	spans, slots := m.keyColors()

	// Render keys
	for i := startIdx; i < endIdx; i++ {
		key := m.Keys[i]

		// Truncate key name if needed
		keyName := escapeControl(key.Key)
		if len(keyName) > keyWidth {
			keyName = keyName[:keyWidth-3] + "..."
		}

		ttlStr := shortTTL(key)

		if i == selectedIdx {
			// Selected row - highlight entire row
			typeStyled := getTypeStyleBold(key.Type).Render(fmt.Sprintf("%-*s", typeWidth, key.Type))

			cursor := selectedStyle.Render("▶ ")
			keyPart := selectedStyle.Render(fmt.Sprintf("%-*s", keyWidth, keyName))
			if cell, ok := flatKeyCell(key.Key, spans[i], slots[i], keyWidth, true); ok {
				keyPart = cell
			}

			b.WriteString(cursor)
			b.WriteString(keyPart)
			b.WriteString("  ")
			b.WriteString(typeStyled)
			b.WriteString("  ")
			b.WriteString(normalStyle.Render(ttlStr))
		} else {
			// Normal row
			typeStyled := getTypeStyle(key.Type).Render(fmt.Sprintf("%-*s", typeWidth, key.Type))

			b.WriteString("  ")
			keyPart := normalStyle.Render(fmt.Sprintf("%-*s", keyWidth, keyName))
			if cell, ok := flatKeyCell(key.Key, spans[i], slots[i], keyWidth, false); ok {
				keyPart = cell
			}
			b.WriteString(keyPart)
			b.WriteString("  ")
			b.WriteString(typeStyled)
			b.WriteString("  ")
			b.WriteString(dimStyle.Render(ttlStr))
		}
		b.WriteString("\n")
	}

	return b.String()
}

// shortTTL formats a key's TTL for the list column.
func shortTTL(key types.RedisKey) string {
	if key.TTL > 0 {
		seconds := int(key.TTL.Seconds() + 0.5)
		if seconds < 60 {
			return fmt.Sprintf("%ds", seconds)
		} else if seconds < 3600 {
			return fmt.Sprintf("%dm", seconds/60)
		}
		return fmt.Sprintf("%dh", seconds/3600)
	} else if key.TTL == -2 {
		return "exp"
	}
	return "∞"
}
