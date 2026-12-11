package ui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"charm.land/lipgloss/v2"
	"github.com/davidbudnick/redis-tui/internal/decode"
	"github.com/davidbudnick/redis-tui/internal/types"
)

var (
	titleStyle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("39")).MarginBottom(1)
	headerStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("15"))
	normalStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("15"))
	// selectedStyle: bold dark text on accent cyan/blue band for the active detail line.
	selectedStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("16")).Background(lipgloss.Color("39"))
	keyStyle      = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("6"))
	descStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("15"))
	errorStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
	successStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	dimStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	idStyle       = lipgloss.NewStyle().Foreground(lipgloss.Color("110"))
	keyNameStyle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("39"))
	helpStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("246"))
	// metaDimStyle is brighter than dimStyle for Format/Size headers and scroll hints.
	metaDimStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("250"))

	// Pre-allocated type-color styles to avoid per-frame allocations
	typeStyleMap = map[types.KeyType]lipgloss.Style{
		types.KeyTypeString:      lipgloss.NewStyle().Foreground(lipgloss.Color("2")),
		types.KeyTypeList:        lipgloss.NewStyle().Foreground(lipgloss.Color("3")),
		types.KeyTypeSet:         lipgloss.NewStyle().Foreground(lipgloss.Color("4")),
		types.KeyTypeZSet:        lipgloss.NewStyle().Foreground(lipgloss.Color("5")),
		types.KeyTypeHash:        lipgloss.NewStyle().Foreground(lipgloss.Color("6")),
		types.KeyTypeStream:      lipgloss.NewStyle().Foreground(lipgloss.Color("13")),
		types.KeyTypeJSON:        lipgloss.NewStyle().Foreground(lipgloss.Color("208")),
		types.KeyTypeHyperLogLog: lipgloss.NewStyle().Foreground(lipgloss.Color("9")),
		types.KeyTypeBitmap:      lipgloss.NewStyle().Foreground(lipgloss.Color("12")),
		types.KeyTypeGeo:         lipgloss.NewStyle().Foreground(lipgloss.Color("10")),
		types.KeyTypeProtobuf:    lipgloss.NewStyle().Foreground(lipgloss.Color("141")),
	}
	typeStyleBoldMap = map[types.KeyType]lipgloss.Style{
		types.KeyTypeString:      lipgloss.NewStyle().Foreground(lipgloss.Color("2")).Bold(true),
		types.KeyTypeList:        lipgloss.NewStyle().Foreground(lipgloss.Color("3")).Bold(true),
		types.KeyTypeSet:         lipgloss.NewStyle().Foreground(lipgloss.Color("4")).Bold(true),
		types.KeyTypeZSet:        lipgloss.NewStyle().Foreground(lipgloss.Color("5")).Bold(true),
		types.KeyTypeHash:        lipgloss.NewStyle().Foreground(lipgloss.Color("6")).Bold(true),
		types.KeyTypeStream:      lipgloss.NewStyle().Foreground(lipgloss.Color("13")).Bold(true),
		types.KeyTypeJSON:        lipgloss.NewStyle().Foreground(lipgloss.Color("208")).Bold(true),
		types.KeyTypeHyperLogLog: lipgloss.NewStyle().Foreground(lipgloss.Color("9")).Bold(true),
		types.KeyTypeBitmap:      lipgloss.NewStyle().Foreground(lipgloss.Color("12")).Bold(true),
		types.KeyTypeGeo:         lipgloss.NewStyle().Foreground(lipgloss.Color("10")).Bold(true),
		types.KeyTypeProtobuf:    lipgloss.NewStyle().Foreground(lipgloss.Color("141")).Bold(true),
	}
	defaultTypeStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("15"))
	defaultTypeStyleBold = lipgloss.NewStyle().Foreground(lipgloss.Color("15")).Bold(true)

	// Pre-allocated TTL warning styles
	ttlCriticalStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("1")).Bold(true)
	ttlWarningStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
	ttlGreenStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))

	// Pre-allocated hash field name style (for preview panel)
	hashFieldStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("6"))

	// Pre-allocated zset score style (for preview panel)
	zsetScoreStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
)

func getTypeStyle(keyType types.KeyType) lipgloss.Style {
	if s, ok := typeStyleMap[keyType]; ok {
		return s
	}
	return defaultTypeStyle
}

func getTypeStyleBold(keyType types.KeyType) lipgloss.Style {
	if s, ok := typeStyleBoldMap[keyType]; ok {
		return s
	}
	return defaultTypeStyleBold
}

func formatBytes(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(bytes)/float64(div), "KMGTPE"[exp])
}

// sanitizeBinaryString checks if a string contains binary/non-printable data
// and returns a safe representation for terminal display
func sanitizeBinaryString(s string) (string, bool) {
	// Check for common binary data signatures
	if strings.HasPrefix(s, "HYLL") { // HyperLogLog
		return fmt.Sprintf("(HyperLogLog data, %d bytes)", len(s)), true
	}

	// Count non-printable characters
	nonPrintable := 0
	runeCount := 0
	for _, r := range s {
		runeCount++
		if r < 32 && r != '\n' && r != '\r' && r != '\t' {
			nonPrintable++
		}
		if r > 126 && r < 160 {
			nonPrintable++
		}
	}

	// Invalid UTF-8 or a high control-character ratio indicates binary data.
	if runeCount > 0 && (!utf8.ValidString(s) || float64(nonPrintable)/float64(runeCount) > 0.1) {
		const excerptBytes = 96
		limit := min(len(s), excerptBytes)
		var excerpt strings.Builder
		for _, b := range []byte(s[:limit]) {
			if b >= 0x20 && b <= 0x7e && b != '\\' {
				excerpt.WriteByte(b)
				continue
			}
			switch b {
			case '\n':
				excerpt.WriteString(`\n`)
			case '\r':
				excerpt.WriteString(`\r`)
			case '\t':
				excerpt.WriteString(`\t`)
			case '\\':
				excerpt.WriteString(`\\`)
			default:
				fmt.Fprintf(&excerpt, "\\x%02x", b)
			}
		}
		if limit < len(s) {
			excerpt.WriteString("...")
		}
		return fmt.Sprintf("(binary data, %d bytes)\nPreview: %s", len(s), excerpt.String()), true
	}

	// Replace any remaining problematic characters
	var result strings.Builder
	for _, r := range s {
		if r < 32 && r != '\n' && r != '\r' && r != '\t' {
			fmt.Fprintf(&result, "\\x%02x", r)
		} else if r > 126 && r < 160 {
			fmt.Fprintf(&result, "\\x%02x", r)
		} else {
			result.WriteRune(r)
		}
	}

	return result.String(), false
}

// escapeControl renders s on one line, escaping control characters and invalid UTF-8 bytes.
func escapeControl(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == utf8.RuneError && size == 1:
			fmt.Fprintf(&b, "\\x%02x", s[i])
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20 || (r >= 0x7f && r < 0xa0):
			fmt.Fprintf(&b, "\\x%02x", r)
		default:
			b.WriteRune(r)
		}
		i += size
	}
	return b.String()
}

// previewText renders a collection value on one line, decoding gzip payloads when possible.
func previewText(s string) string {
	if summary, ok := decode.Summary([]byte(s)); ok {
		return escapeControl(summary)
	}
	return escapeControl(s)
}

// stringValueEditable reports whether a Redis string is safe to open in the text editor.
func stringValueEditable(s string) bool {
	return utf8.ValidString(s)
}

func formatPossibleJSON(s string) string {
	return formatValue(s, decode.Gzip)
}

// formatPreviewJSON formats a value like formatPossibleJSON with the capped preview gzip decode.
func formatPreviewJSON(s string) string {
	return formatValue(s, decode.GzipPreview)
}

// formatValue pretty-prints gzip, binary, or JSON text, inflating gzip with gunzip.
func formatValue(s string, gunzip func([]byte) (decode.Result, bool)) string {
	s = strings.TrimSpace(s)
	if len(s) == 0 {
		return s
	}

	if res, ok := gunzip([]byte(s)); ok {
		body := res.Text
		if strings.HasSuffix(res.Format, "+text") {
			body = formatValue(body, gunzip)
		}
		return fmt.Sprintf("(%s, %s → %s)\n%s", res.Format, formatBytes(int64(res.RawSize)), formatBytes(int64(res.DecodedSize)), body)
	}

	// First, check if this is binary data
	sanitized, isBinary := sanitizeBinaryString(s)
	if isBinary {
		return sanitized
	}
	s = sanitized

	// Check if it looks like JSON (starts with { or [)
	if len(s) > 0 && (s[0] == '{' || s[0] == '[') {
		var prettyJSON bytes.Buffer
		if err := json.Indent(&prettyJSON, expandNestedJSON([]byte(s)), "", "  "); err == nil {
			return colorizeJSON(prettyJSON.String())
		}
	}
	return s
}

// indentJSONText expands and indents s when it holds a JSON object or array, and returns s unchanged otherwise.
func indentJSONText(s string) string {
	body := strings.TrimSpace(s)
	if len(body) == 0 || (body[0] != '{' && body[0] != '[') {
		return s
	}
	var pretty bytes.Buffer
	if json.Indent(&pretty, expandNestedJSON([]byte(body)), "", "  ") != nil {
		return s
	}
	return pretty.String()
}

// expandNestedJSON inlines string values that hold a JSON object or array, keeping key order.
func expandNestedJSON(raw []byte) []byte {
	var out *bytes.Buffer
	last := 0
	for i := 0; i < len(raw); i++ {
		if raw[i] != '"' {
			continue
		}
		end := i + 1
		for end < len(raw) && raw[end] != '"' {
			if raw[end] == '\\' {
				end++
			}
			end++
		}
		if end >= len(raw) {
			break
		}
		if nested, ok := nestedJSON(raw[i:end+1], raw[end+1:]); ok {
			if out == nil {
				out = &bytes.Buffer{}
			}
			out.Write(raw[last:i])
			out.Write(expandNestedJSON(nested))
			last = end + 1
		}
		i = end
	}
	if out == nil {
		return raw
	}
	out.Write(raw[last:])
	return out.Bytes()
}

// nestedJSON decodes a string value token and returns its trimmed body when it holds a JSON object or array.
func nestedJSON(tok, rest []byte) ([]byte, bool) {
	if bytes.IndexAny(tok, "{[") < 0 && !bytes.Contains(tok, []byte(`\u`)) {
		return nil, false
	}
	if rest = bytes.TrimLeft(rest, " \t\r\n"); len(rest) > 0 && rest[0] == ':' {
		return nil, false
	}
	var s string
	if json.Unmarshal(tok, &s) != nil {
		return nil, false
	}
	body := []byte(strings.TrimSpace(s))
	if len(body) == 0 || (body[0] != '{' && body[0] != '[') || !json.Valid(body) {
		return nil, false
	}
	return body, true
}

// jq-style JSON highlight styles, allocated once instead of per call.
var (
	jsonKeyStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("39")) // Blue for keys
	jsonStringStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("34")) // Green for string values
	jsonNumberStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("33")) // Yellow for numbers
	jsonBoolStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("35")) // Magenta for booleans
	jsonNullStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("90")) // Gray for null
	jsonBracketStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("15")) // White for brackets
)

// Aliases used by protobuf highlighting and other callers.
var (
	stringValueStyle = jsonStringStyle
	boolStyle        = jsonBoolStyle
	bracketStyle     = jsonBracketStyle
)

// colorizeJSON adds jq-style syntax highlighting to JSON. It runs in a single
// forward pass, tracking object/array nesting with a stack so deciding
// key-vs-value context is O(1) per string token.
func colorizeJSON(s string) string {
	var result strings.Builder
	afterColon := false
	// nesting stack: '{' for objects, '[' for arrays
	var stack []byte

	inArray := func() bool {
		return len(stack) > 0 && stack[len(stack)-1] == '['
	}

	i := 0
	for i < len(s) {
		c := s[i]

		if c == '"' {
			end := findStringEnd(s, i+1)
			if end > i {
				str := s[i : end+1]
				if !afterColon && !inArray() {
					result.WriteString(jsonKeyStyle.Render(str))
				} else {
					result.WriteString(jsonStringStyle.Render(str))
				}
				afterColon = false
				i = end + 1
				continue
			}
			// Unterminated string: keep the quote and fall through to
			// plain-byte handling for the remainder.
			result.WriteByte(c)
			i++
			continue
		}

		switch {
		case c == ':':
			result.WriteByte(c)
			afterColon = true
			i++
		case c == ',' || c == '\n':
			result.WriteByte(c)
			afterColon = false
			i++
		case c == '{' || c == '[':
			result.WriteString(jsonBracketStyle.Render(string(c)))
			stack = append(stack, c)
			afterColon = false
			i++
		case c == '}' || c == ']':
			result.WriteString(jsonBracketStyle.Render(string(c)))
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			i++
		case (c >= '0' && c <= '9') || c == '-':
			end := i
			for end < len(s) && (s[end] >= '0' && s[end] <= '9' || s[end] == '.' || s[end] == '-' || s[end] == 'e' || s[end] == 'E' || s[end] == '+') {
				end++
			}
			result.WriteString(jsonNumberStyle.Render(s[i:end]))
			i = end
			afterColon = false
		case strings.HasPrefix(s[i:], "true"):
			result.WriteString(jsonBoolStyle.Render("true"))
			i += 4
			afterColon = false
		case strings.HasPrefix(s[i:], "false"):
			result.WriteString(jsonBoolStyle.Render("false"))
			i += 5
			afterColon = false
		case strings.HasPrefix(s[i:], "null"):
			result.WriteString(jsonNullStyle.Render("null"))
			i += 4
			afterColon = false
		default:
			result.WriteByte(c)
			i++
		}
	}

	return result.String()
}

// findStringEnd finds the closing quote of a JSON string
func findStringEnd(s string, start int) int {
	for i := start; i < len(s); i++ {
		if s[i] == '\\' {
			i++
			continue
		}
		if s[i] == '"' {
			return i
		}
	}
	return -1
}

// colorizeProtobuf highlights schema-less protobuf text (field numbers, strings, numbers, braces).
func colorizeProtobuf(s string) string {
	if s == "" {
		return s
	}
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = colorizeProtobufLine(line)
	}
	return strings.Join(lines, "\n")
}

// isTypeName reports whether s looks like a CamelCase class name such as BookDto.
func isTypeName(s string) bool {
	if s[0] < 'A' || s[0] > 'Z' || strings.ContainsAny(s, " :") {
		return false
	}
	for i := 1; i < len(s); i++ {
		if s[i] >= 'A' && s[i] <= 'Z' && s[i-1] >= 'a' && s[i-1] <= 'z' {
			return true
		}
	}
	return false
}

// colorizeProtobufLine highlights a single protobuf decode_raw line.
func colorizeProtobufLine(line string) string {
	indentLen := 0
	for indentLen < len(line) && line[indentLen] == ' ' {
		indentLen++
	}
	indent := line[:indentLen]
	rest := line[indentLen:]
	if rest == "" {
		return line
	}

	switch {
	case strings.HasPrefix(rest, "Format:"), strings.HasPrefix(rest, "Size:"):
		return metaDimStyle.Render(line)
	case strings.HasPrefix(rest, "…"), strings.HasPrefix(rest, "↑"), strings.HasPrefix(rest, "↓"):
		return metaDimStyle.Render(line)
	case strings.HasPrefix(rest, "("):
		return metaDimStyle.Render(line)
	case rest == "{" || rest == "}":
		return indent + bracketStyle.Render(rest)
	case strings.HasPrefix(rest, "◆ "):
		name, tail, _ := strings.Cut(strings.TrimPrefix(rest, "◆ "), "  ")
		if tail != "" {
			tail = "  " + metaDimStyle.Render(tail)
		}
		return indent + dimStyle.Render("◆ ") + hashFieldStyle.Render(name) + tail
	case indentLen <= 2 && isTypeName(rest):
		return indent + keyStyle.Render(rest)
	case decode.IsID(strings.TrimSuffix(rest, "…")):
		return indent + idStyle.Render(rest)
	}

	colon := strings.IndexByte(rest, ':')
	if colon <= 0 {
		return line
	}
	numPart := rest[:colon]
	for _, c := range numPart {
		if c < '0' || c > '9' {
			return line
		}
	}

	valPart := ""
	if colon+1 < len(rest) {
		if rest[colon+1] == ' ' {
			valPart = rest[colon+2:]
		} else {
			valPart = rest[colon+1:]
		}
	}

	var b strings.Builder
	b.WriteString(indent)
	b.WriteString(jsonKeyStyle.Render(numPart))
	b.WriteString(": ")
	switch {
	case valPart == "{" || valPart == "}":
		b.WriteString(bracketStyle.Render(valPart))
	case strings.HasPrefix(valPart, `"`):
		b.WriteString(stringValueStyle.Render(valPart))
	case strings.HasPrefix(valPart, "<"):
		b.WriteString(metaDimStyle.Render(valPart))
	case valPart != "":
		b.WriteString(jsonNumberStyle.Render(valPart))
	}
	return b.String()
}

// padRight pads plain text to width with trailing spaces (for full-width selection bands).
func padRight(s string, width int) string {
	n := len([]rune(s))
	if n >= width {
		return s
	}
	return s + strings.Repeat(" ", width-n)
}

// truncateRunes truncates plain text to at most width runes.
func truncateRunes(s string, width int) string {
	if width <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= width {
		return s
	}
	if width <= 1 {
		return string(runes[:width])
	}
	return string(runes[:width-1]) + "…"
}

// wrapPlainLines hard-wraps lines to width so scroll counts match the rendered box.
func wrapPlainLines(lines []string, width int) []string {
	out, _, _ := wrapPlainRows(lines, width)
	return out
}

// wrapPlainRows wraps like wrapPlainLines and also returns each line's first row and each row's rune offset in its line.
func wrapPlainRows(lines []string, width int) ([]string, []int, []int) {
	if width < 8 {
		width = 8
	}
	out := make([]string, 0, len(lines))
	first := make([]int, 0, len(lines))
	starts := make([]int, 0, len(lines))
	for _, line := range lines {
		first, starts = append(first, len(out)), append(starts, 0)
		if utf8.RuneCountInString(line) <= width {
			out = append(out, line)
			continue
		}
		n := min(len(line)-len(strings.TrimLeft(line, " ")), width/2)
		indent, rest, pos := line[:n], []rune(line[n:]), n
		for n+len(rest) > width {
			take := width - n
			if sp := lastSpace(rest[:take]); sp > 0 {
				take = sp + 1
			}
			out = append(out, strings.TrimRight(indent+string(rest[:take]), " "))
			rest, pos = rest[take:], pos+take
			starts = append(starts, pos)
		}
		out = append(out, indent+string(rest))
	}
	return out, first, starts
}

// findMatches returns each case-insensitive hit of q in the unwrapped body, ignoring ANSI styling.
func findMatches(content, q string) []types.DetailMatch {
	if q == "" {
		return nil
	}
	needle := strings.Map(unicode.ToLower, q)
	step := utf8.RuneCountInString(needle)
	var out []types.DetailMatch
	for i, line := range strings.Split(content, "\n") {
		plain, at := stripStyle(line)
		hay := strings.Map(unicode.ToLower, plain)
		from, runes := 0, 0
		for j := strings.Index(hay, needle); j >= 0; j = strings.Index(hay[from:], needle) {
			runes += utf8.RuneCountInString(hay[from : from+j])
			off := runes
			if at != nil {
				off = at[runes]
			}
			out = append(out, types.DetailMatch{Line: i, Offset: off})
			from, runes = from+j+len(needle), runes+step
		}
	}
	return out
}

// stripStyle drops ANSI CSI sequences from s and maps each kept rune to its rune index in s; the map is nil when s has none.
func stripStyle(s string) (string, []int) {
	if !strings.Contains(s, "\x1b[") {
		return s, nil
	}
	rs := []rune(s)
	var b strings.Builder
	at := make([]int, 0, len(rs))
	for i := 0; i < len(rs); i++ {
		if rs[i] == '\x1b' && i+1 < len(rs) && rs[i+1] == '[' {
			for i += 2; i < len(rs) && (rs[i] < 0x40 || rs[i] > 0x7e); i++ {
			}
			continue
		}
		b.WriteRune(rs[i])
		at = append(at, i)
	}
	return b.String(), at
}

// lastSpace returns the index of the last space rune in r, or -1.
func lastSpace(r []rune) int {
	for i := len(r) - 1; i >= 0; i-- {
		if r[i] == ' ' {
			return i
		}
	}
	return -1
}

// detailBoxWidth is the centered detail value box width for the current terminal size.
func detailBoxWidth(width int) int {
	boxWidth := width * 3 / 5
	boxWidth = max(boxWidth, 50)
	boxWidth = min(boxWidth, width-6)
	return boxWidth
}

// detailContentWidth is the usable text width inside the value box (excludes padding).
func detailContentWidth(boxWidth int) int {
	w := boxWidth - 6 // border plus Padding(1, 2) left+right
	if w < 20 {
		return 20
	}
	return w
}

// detailChromeLines is vertical space used by title, meta, borders, padding, and help.
const detailChromeLines = 11

// humanSeconds renders a duration as its two largest units, such as "6d 23h" or "4m 10s".
func humanSeconds(s int) string {
	d, h, m := s/86400, s%86400/3600, s%3600/60
	switch {
	case d > 0:
		return fmt.Sprintf("%dd %dh", d, h)
	case h > 0:
		return fmt.Sprintf("%dh %dm", h, m)
	case m > 0:
		return fmt.Sprintf("%dm %ds", m, s%60)
	}
	return fmt.Sprintf("%ds", s)
}

// detailMaxVisible returns how many content lines fit in the value box.
func detailMaxVisible(height int) int {
	maxVisible := height - detailChromeLines
	if maxVisible < 5 {
		return 5
	}
	return maxVisible
}

// scrollValueLines windows lines into maxVisible slots, reserving space for scroll hints.
func scrollValueLines(valueLines []string, scroll, maxVisible int) (visible []string, topHint, bottomHint string, clampedScroll int) {
	if maxVisible < 1 {
		maxVisible = 1
	}
	clampedScroll = max(scroll, 0)
	total := len(valueLines)
	if total <= maxVisible {
		return valueLines, "", "", 0
	}

	// Content rows available after reserving hint rows inside the box.
	// While not at EOF we always reserve 1 for "↓ more"; when scrolled, also 1 for "↑ more".
	contentRows := func(scrolled bool) int {
		n := maxVisible - 1
		if scrolled {
			n--
		}
		return max(n, 1)
	}

	avail := contentRows(clampedScroll > 0)
	maxScroll := total - avail
	clampedScroll = min(clampedScroll, maxScroll)
	avail = contentRows(clampedScroll > 0)
	end := min(clampedScroll+avail, total)

	// At EOF drop the bottom hint and fill with content.
	if end >= total {
		rows := maxVisible
		if clampedScroll > 0 {
			rows--
		}
		end = min(clampedScroll+max(rows, 1), total)
	}

	visible = valueLines[clampedScroll:end]
	if clampedScroll > 0 {
		topHint = metaDimStyle.Render(fmt.Sprintf("↑ %d more lines above", clampedScroll))
	}
	if end < total {
		bottomHint = metaDimStyle.Render(fmt.Sprintf("↓ %d more lines below", total-end))
	}
	return visible, topHint, bottomHint, clampedScroll
}

// ensureDetailCursorVisible adjusts DetailScroll so DetailCursor stays in the viewport.
func ensureDetailCursorVisible(cursor, scroll, total, maxVisible int) (int, int) {
	if total <= 0 {
		return 0, 0
	}
	if cursor < 0 {
		cursor = 0
	}
	if cursor >= total {
		cursor = total - 1
	}
	// Worst-case content rows when both scroll hints are shown.
	window := maxVisible - 2
	if window < 1 {
		window = 1
	}
	if cursor < scroll {
		scroll = cursor
	}
	if cursor >= scroll+window {
		scroll = cursor - window + 1
	}
	if scroll < 0 {
		scroll = 0
	}
	return cursor, scroll
}

// fullScreen pads lines to the terminal height with a footer on the last row, indented by one column.
func (m Model) fullScreen(lines []string, footer string) string {
	for len(lines) < m.Height-1 {
		lines = append(lines, "")
	}
	lines = append(lines[:m.Height-1], footer)
	for i, l := range lines {
		lines[i] = " " + l + strings.Repeat(" ", max(m.Width-1-lipgloss.Width(l), 0))
	}
	return strings.Join(lines, "\n")
}

// listRow is one row of a full-screen list: plain text for the selection band and its colored form.
type listRow struct {
	plain, styled string
}

// listView describes a full-screen list: title bar, optional subtitle, column header, rows, and footer help.
type listView struct {
	title, info, sub, header, empty, help string
	rows                                  []listRow
	sel                                   int
	tail                                  bool
	edit                                  string
}

// listWidth is the room for a list row after the selection marker.
func (m Model) listWidth() int {
	return max(m.Width-4, 20)
}

// cell escapes, truncates, and pads s to exactly w columns.
func cell(s string, w int) string {
	return padRight(truncateRunes(escapeControl(s), w), w)
}

// listScreen renders a full-screen list that scrolls to keep the selected row in view.
func (m Model) listScreen(v listView) string {
	width := m.Width - 2
	lines := []string{bottomBar(width, keyNameStyle.Render(v.title), "", dimStyle.Render(v.info)), dimStyle.Render(v.sub)}
	n := len(v.rows)
	if n == 0 {
		lines = append(lines, dimStyle.Render(v.empty))
		return m.fullScreen(lines, bottomBar(width, "", helpStyle.Render(v.help), m.getStatusBar()))
	}
	lines = append(lines, headerStyle.Render("  "+v.header), dimStyle.Render(strings.Repeat("─", width)))
	sel := v.sel
	if v.tail {
		sel = n - 1
	}
	sel, start, end := windowRange(sel, n, slowLogVisible(m.Height))
	for i := start; i < end; i++ {
		r := v.rows[i]
		switch {
		case v.tail || i != sel:
			lines = append(lines, "  "+r.styled)
		case v.edit != "":
			lines = append(lines, selectedStyle.Render("▶ "+r.plain)+v.edit)
		default:
			lines = append(lines, selectedStyle.Render(padRight("▶ "+r.plain, width)))
		}
	}
	pos := fmt.Sprintf("%d of %d", sel+1, n)
	if v.tail {
		pos = fmt.Sprintf("%d-%d of %d", start+1, end, n)
	}
	return m.fullScreen(lines, bottomBar(width, dimStyle.Render(pos), helpStyle.Render(v.help), m.getStatusBar()))
}

func (m Model) renderModal(content string) string {
	modalWidth := min(60, m.Width-10)
	modalStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("39")).
		Padding(1, 2).
		Width(modalWidth)

	return lipgloss.Place(m.Width, m.Height, lipgloss.Center, lipgloss.Center, modalStyle.Render(content))
}

func (m Model) renderModalWide(content string) string {
	modalWidth := min(90, m.Width-10)
	modalStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("39")).
		Padding(1, 2).
		Width(modalWidth)

	return lipgloss.Place(m.Width, m.Height, lipgloss.Center, lipgloss.Center, modalStyle.Render(content))
}

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-3] + "..."
}

type logEntry struct {
	Time  string
	Level string
	Msg   string
}

func parseLogEntry(logLine string) logEntry {
	entry := logEntry{}

	var data map[string]any
	if err := json.Unmarshal([]byte(logLine), &data); err != nil {
		entry.Msg = logLine
		return entry
	}

	if t, ok := data["time"].(string); ok {
		if parsed, err := time.Parse(time.RFC3339Nano, t); err == nil {
			entry.Time = parsed.Format("15:04:05")
		} else {
			entry.Time = t
		}
	}
	if l, ok := data["level"].(string); ok {
		entry.Level = strings.ToUpper(l)
	}
	if m, ok := data["msg"].(string); ok {
		entry.Msg = m
	}

	return entry
}
