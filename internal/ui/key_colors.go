package ui

import (
	"hash/fnv"
	"slices"
	"strings"
	"unicode/utf8"

	"charm.land/lipgloss/v2"
)

// segmentPalette is the rainbow of 256-color codes key segments take: red, orange, yellow, green, teal, blue, violet, magenta.
var segmentPalette = []string{"203", "208", "220", "113", "44", "75", "141", "207"}

// idColor is the one palette color every id segment shares.
var idColor = segmentPalette[1]

// nameColors are the palette colors left for named segments, hashed by segment text.
var nameColors = slices.Delete(slices.Clone(segmentPalette), 1, 2)

// keySep returns the grouping separator, else the one pinned from the first loaded keys, else one detected now.
func (m Model) keySep() string {
	if m.groupSep != "" {
		return m.groupSep
	}
	if m.colorSep != "" {
		return m.colorSep
	}
	return detectSeparator(m.Keys)
}

// pinKeySep fixes the coloring separator from the loaded keys the first time any arrive.
func (m *Model) pinKeySep() {
	if m.colorSep == "" && len(m.Keys) > 0 {
		m.colorSep = detectSeparator(m.Keys)
	}
}

// segmentColor returns the shared id color for id segments and a palette color hashed from the text for names.
func segmentColor(seg string) string {
	if idPlaceholder(seg) != "" {
		return idColor
	}
	h := fnv.New64a()
	_, _ = h.Write([]byte(seg))
	return nameColors[h.Sum64()%uint64(len(nameColors))]
}

// paintKey colors each segment of cut, the shown prefix of name, by its name segment or by color when set, or underlines it on the selected row.
func paintKey(base lipgloss.Style, name, cut, sep, color string, selected bool) string {
	if selected {
		return selectedStyle.Underline(true).Render(cut)
	}
	full := strings.Split(name, sep)
	var b strings.Builder
	for j, seg := range strings.Split(cut, sep) {
		if j > 0 {
			b.WriteString(normalStyle.Render(sep))
		}
		c := color
		if c == "" {
			c = segmentColor(full[j])
		}
		b.WriteString(base.Foreground(lipgloss.Color(c)).Render(seg))
	}
	return b.String()
}

// flatKeyCell renders key i of m.Keys cut to width bytes and padded to width runes, each segment colored by its name.
func (m Model) flatKeyCell(sep string, i, width int, selected bool) string {
	name := escapeControl(m.Keys[i].Key)
	cut, ell := name, ""
	if len(name) > width {
		cut, ell = name[:width-3], "..."
	}
	pad := strings.Repeat(" ", max(width-utf8.RuneCountInString(cut+ell), 0))
	cell := paintKey(normalStyle, name, cut, sep, "", selected)
	if selected {
		return cell + selectedStyle.Render(ell+pad)
	}
	return cell + normalStyle.Render(ell) + pad
}
