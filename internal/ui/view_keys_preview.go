package ui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/davidbudnick/redis-tui/internal/types"
)

func (m Model) buildPreviewPanel(width int) string {
	var b strings.Builder

	// Check if we have keys
	if len(m.Keys) == 0 || m.SelectedKeyIdx >= len(m.Keys) {
		b.WriteString(dimStyle.Render("No key selected"))
		return b.String()
	}

	selectedKey := m.Keys[m.SelectedKeyIdx]

	typeLabel := getTypeStyleBold(selectedKey.Type).Render(string(selectedKey.Type))
	keyName := truncateRunes(escapeControl(selectedKey.Key), max(width-2-lipgloss.Width(typeLabel), 8))
	b.WriteString(bottomBar(width, keyNameStyle.Render(keyName), "", typeLabel))
	b.WriteString("\n")

	ttl := dimStyle.Render("No expiry")
	if selectedKey.TTL > 0 {
		seconds := int(selectedKey.TTL.Seconds() + 0.5)
		ttlStyle := ttlGreenStyle
		ttlStr := humanSeconds(seconds)
		if seconds <= 10 {
			ttlStyle = errorStyle
			ttlStr = "⚠ " + ttlStr
		} else if seconds <= 60 {
			ttlStyle = ttlWarningStyle
		}
		ttl = ttlStyle.Render(ttlStr)
	}
	meta := []string{dimStyle.Render("TTL ") + ttl}
	if m.PreviewKey == selectedKey.Key {
		switch m.PreviewValue.Type {
		case types.KeyTypeHash:
			meta = append(meta, dimStyle.Render(fmt.Sprintf("%d fields", len(m.PreviewValue.HashValue))))
		case types.KeyTypeProtobuf:
			meta = append(meta, dimStyle.Render(protobufMeta(m.PreviewValue)))
			if root, _ := splitRootValues(m.PreviewValue.DecodedValue); len(root) > 0 {
				meta = append(meta, dimStyle.Render("root ")+normalStyle.Render(strings.Join(root, ", ")))
			}
		}
	}
	b.WriteString(lipgloss.NewStyle().MaxWidth(width).Render(strings.Join(meta, dimStyle.Render("  ·  "))))
	b.WriteString("\n\n")
	b.WriteString(dimStyle.Render(strings.Repeat("─", width)))
	b.WriteString("\n")

	// Check if preview is loaded
	if m.PreviewKey != selectedKey.Key {
		b.WriteString(dimStyle.Render("Loading..."))
		return b.String()
	}

	// Render value based on type
	maxLines := m.Height - 6
	if maxLines < 5 {
		maxLines = 5
	}

	valueContent := m.formatPreviewValue(width, maxLines)
	b.WriteString(valueContent)

	if m.PreviewValue.Truncated {
		b.WriteString("\n")
		b.WriteString(dimStyle.Render(fmt.Sprintf("(preview — %d total)", m.PreviewValue.TotalCount)))
	}

	return b.String()
}

// previewFormatted returns the pre-rendered preview content when cached.
func (m Model) previewFormatted(raw string) string {
	if m.PreviewRendered != "" {
		return m.PreviewRendered
	}
	return formatPossibleJSON(raw)
}

func (m Model) formatPreviewValue(maxWidth, maxLines int) string {
	if maxWidth < 15 {
		return dimStyle.Render("(too narrow)")
	}
	var lines []string

	switch m.PreviewValue.Type {
	case types.KeyTypeString:
		formatted := m.previewFormatted(m.PreviewValue.StringValue)

		// Split into lines and limit
		valueLines := strings.Split(formatted, "\n")
		for i, line := range valueLines {
			if i >= maxLines {
				lines = append(lines, dimStyle.Render(fmt.Sprintf("... (%d more lines)", len(valueLines)-i)))
				break
			}
			if len(line) > maxWidth {
				line = line[:maxWidth-3] + "..."
			}
			lines = append(lines, normalStyle.Render(line))
		}

	case types.KeyTypeList:
		if len(m.PreviewValue.ListValue) == 0 {
			return dimStyle.Render("(empty list)")
		}
		lines = append(lines, dimStyle.Render(fmt.Sprintf("Length: %d", len(m.PreviewValue.ListValue))))
		lines = append(lines, "")

		for i, v := range m.PreviewValue.ListValue {
			if i >= maxLines-2 {
				lines = append(lines, dimStyle.Render(fmt.Sprintf("... and %d more items", len(m.PreviewValue.ListValue)-i)))
				break
			}
			val := previewText(v)
			if len(val) > maxWidth-8 {
				val = val[:maxWidth-11] + "..."
			}
			idx := dimStyle.Render(fmt.Sprintf("[%d]", i))
			lines = append(lines, fmt.Sprintf("%s %s", idx, normalStyle.Render(val)))
		}

	case types.KeyTypeSet:
		if len(m.PreviewValue.SetValue) == 0 {
			return dimStyle.Render("(empty set)")
		}
		lines = append(lines, dimStyle.Render(fmt.Sprintf("Members: %d", len(m.PreviewValue.SetValue))))
		lines = append(lines, "")

		for i, v := range m.PreviewValue.SetValue {
			if i >= maxLines-2 {
				lines = append(lines, dimStyle.Render(fmt.Sprintf("... and %d more", len(m.PreviewValue.SetValue)-i)))
				break
			}
			val := previewText(v)
			if len(val) > maxWidth-4 {
				val = val[:maxWidth-7] + "..."
			}
			lines = append(lines, normalStyle.Render("• "+val))
		}

	case types.KeyTypeZSet:
		if len(m.PreviewValue.ZSetValue) == 0 {
			return dimStyle.Render("(empty sorted set)")
		}
		lines = append(lines, dimStyle.Render(fmt.Sprintf("Members: %d", len(m.PreviewValue.ZSetValue))))
		lines = append(lines, "")

		for i, v := range m.PreviewValue.ZSetValue {
			if i >= maxLines-2 {
				lines = append(lines, dimStyle.Render(fmt.Sprintf("... and %d more", len(m.PreviewValue.ZSetValue)-i)))
				break
			}
			member := previewText(v.Member)
			if len(member) > maxWidth-12 {
				member = member[:maxWidth-15] + "..."
			}
			score := zsetScoreStyle.Render(fmt.Sprintf("%.1f", v.Score))
			lines = append(lines, fmt.Sprintf("%s → %s", score, normalStyle.Render(member)))
		}

	case types.KeyTypeHash:
		if len(m.PreviewValue.HashValue) == 0 {
			return dimStyle.Render("(empty hash)")
		}

		body := m.PreviewRendered
		if body == "" {
			body = buildDetailValueContent(m.PreviewValue)
		}
		lines = previewBlock(body, maxWidth, maxLines)

	case types.KeyTypeStream:
		if len(m.PreviewValue.StreamValue) == 0 {
			return dimStyle.Render("(empty stream)")
		}
		lines = append(lines, dimStyle.Render(fmt.Sprintf("Entries: %d", len(m.PreviewValue.StreamValue))))
		lines = append(lines, "")

		for i, entry := range m.PreviewValue.StreamValue {
			if i >= maxLines-2 {
				lines = append(lines, dimStyle.Render(fmt.Sprintf("... and %d more", len(m.PreviewValue.StreamValue)-i)))
				break
			}

			// Format entry ID
			idStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("5"))

			// Format fields
			var fields []string
			for k, v := range entry.Fields {
				fields = append(fields, fmt.Sprintf("%s=%v", k, v))
			}
			fieldStr := escapeControl(strings.Join(fields, ", "))
			if len(fieldStr) > maxWidth-20 {
				fieldStr = fieldStr[:maxWidth-23] + "..."
			}

			lines = append(lines, fmt.Sprintf("%s %s", idStyle.Render(entry.ID), dimStyle.Render(fieldStr)))
		}

	case types.KeyTypeJSON:
		formatted := m.previewFormatted(m.PreviewValue.JSONValue)

		valueLines := strings.Split(formatted, "\n")
		for i, line := range valueLines {
			if i >= maxLines {
				lines = append(lines, dimStyle.Render(fmt.Sprintf("... (%d more lines)", len(valueLines)-i)))
				break
			}
			if len(line) > maxWidth {
				line = line[:maxWidth-3] + "..."
			}
			lines = append(lines, normalStyle.Render(line))
		}

	case types.KeyTypeHyperLogLog:
		lines = append(lines, normalStyle.Render(fmt.Sprintf("Estimated cardinality: %d", m.PreviewValue.HLLCount)))

	case types.KeyTypeProtobuf:
		if m.PreviewValue.DecodedValue == "" {
			lines = append(lines, dimStyle.Render("(unable to decode)"))
			break
		}
		_, body := splitRootValues(m.PreviewValue.DecodedValue)
		lines = previewBlock(body, maxWidth, maxLines)

	case types.KeyTypeBitmap:
		lines = append(lines, dimStyle.Render(fmt.Sprintf("Bit count: %d", m.PreviewValue.BitCount)))
		lines = append(lines, "")
		if len(m.PreviewValue.BitPositions) > 0 {
			lines = append(lines, keyStyle.Render("Set positions:"))
			for i, pos := range m.PreviewValue.BitPositions {
				if i >= maxLines-4 {
					lines = append(lines, dimStyle.Render(fmt.Sprintf("... and %d more", len(m.PreviewValue.BitPositions)-i)))
					break
				}
				lines = append(lines, normalStyle.Render(fmt.Sprintf("  bit %d = 1", pos)))
			}
		} else {
			lines = append(lines, dimStyle.Render("(all bits are 0)"))
		}

	case types.KeyTypeGeo:
		if len(m.PreviewValue.GeoValue) == 0 {
			return dimStyle.Render("(empty geo set)")
		}
		lines = append(lines, dimStyle.Render(fmt.Sprintf("Members: %d", len(m.PreviewValue.GeoValue))))
		lines = append(lines, "")

		for i, g := range m.PreviewValue.GeoValue {
			if i >= maxLines-2 {
				lines = append(lines, dimStyle.Render(fmt.Sprintf("... and %d more", len(m.PreviewValue.GeoValue)-i)))
				break
			}
			name := escapeControl(g.Name)
			if len(name) > maxWidth-25 {
				name = name[:maxWidth-28] + "..."
			}
			lines = append(lines, fmt.Sprintf("%s  %s",
				normalStyle.Render(name),
				dimStyle.Render(fmt.Sprintf("(%.4f, %.4f)", g.Longitude, g.Latitude))))
		}

	default:
		return dimStyle.Render("(unknown type)")
	}

	return strings.Join(lines, "\n")
}

// previewBlock truncates and colors decoded lines to fit the preview, ending with a count of what was cut.
func previewBlock(body string, width, maxLines int) []string {
	src := strings.Split(strings.TrimRight(body, "\n"), "\n")
	lines := make([]string, 0, min(len(src), maxLines))
	for i, line := range src {
		if i >= maxLines-1 && len(src) > maxLines {
			return append(lines, dimStyle.Render(fmt.Sprintf("… %d more lines", len(src)-i)))
		}
		lines = append(lines, colorizeProtobufLine(truncateRunes(line, width)))
	}
	return lines
}
