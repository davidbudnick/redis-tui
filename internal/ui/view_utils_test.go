package ui

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"strings"
	"testing"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/davidbudnick/redis-tui/internal/decode"
	"github.com/davidbudnick/redis-tui/internal/types"
)

func TestFormatBytes(t *testing.T) {
	tests := []struct {
		name     string
		bytes    int64
		expected string
	}{
		{"zero bytes", 0, "0 B"},
		{"small bytes", 500, "500 B"},
		{"exactly 1 KB", 1024, "1.0 KB"},
		{"1.5 KB", 1536, "1.5 KB"},
		{"exactly 1 MB", 1024 * 1024, "1.0 MB"},
		{"exactly 1 GB", 1024 * 1024 * 1024, "1.0 GB"},
		{"1023 bytes", 1023, "1023 B"},
		{"large MB", 5 * 1024 * 1024, "5.0 MB"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := formatBytes(tt.bytes)
			if got != tt.expected {
				t.Errorf("formatBytes(%d) = %q, want %q", tt.bytes, got, tt.expected)
			}
		})
	}
}

func TestSanitizeBinaryString(t *testing.T) {
	tests := []struct {
		name           string
		input          string
		expectedBinary bool
		checkContains  string // substring the result should contain
	}{
		{"plain ASCII", "hello world", false, "hello world"},
		{"empty string", "", false, ""},
		{"HyperLogLog prefix", "HYLL\x00\x01\x02data", true, "HyperLogLog"},
		{"tabs and newlines preserved", "line1\nline2\ttab", false, "line1\nline2\ttab"},
		{"high non-printable ratio", string([]byte{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x10, 0x11}), true, "binary data"},
		{"java serialization excerpt", "\xac\xed\x00\x05sr\x00&com.garmin.engq.model.AdminSettingsDTO", true, `Preview: \xac\xed\x00\x05sr\x00&com.garmin`},
		{"low non-printable below threshold", "abcdefghijklmnopqrst\x01", false, "\\x01"},
		{"low non-printable above threshold", "abc\x01def", true, "binary data"},
		{"multibyte text uses rune ratio", "界界界界界\x01", true, "binary data"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, isBinary := sanitizeBinaryString(tt.input)
			if isBinary != tt.expectedBinary {
				t.Errorf("sanitizeBinaryString(%q) isBinary = %v, want %v", tt.input, isBinary, tt.expectedBinary)
			}
			if tt.checkContains != "" && !strings.Contains(result, tt.checkContains) {
				t.Errorf("sanitizeBinaryString(%q) = %q, want to contain %q", tt.input, result, tt.checkContains)
			}
		})
	}
}

func TestSanitizeBinaryStringExcerpt(t *testing.T) {
	input := "\xac\xed\x00\x05\x1b[31m\\\n\r\t" + strings.Repeat("a", 100)
	result, isBinary := sanitizeBinaryString(input)
	if !isBinary {
		t.Fatal("expected binary data")
	}
	if !strings.Contains(result, "(binary data, 113 bytes)\nPreview: \\xac\\xed\\x00\\x05\\x1b[31m\\\\\\n\\r\\t") {
		t.Errorf("unexpected binary summary: %q", result)
	}
	if !strings.HasSuffix(result, "...") {
		t.Errorf("expected truncated excerpt, got %q", result)
	}
	if strings.ContainsRune(result, '\x1b') {
		t.Errorf("result contains a terminal escape byte: %q", result)
	}
}

func TestEscapeControl(t *testing.T) {
	got := escapeControl("a\nb\r\t\x1b[2J\x7f\xc2\x85\xff日")
	want := `a\nb\r\t\x1b[2J\x7f\x85\xff日`
	if got != want {
		t.Errorf("escapeControl = %q, want %q", got, want)
	}
}

func TestPreviewHashEscapesBinary(t *testing.T) {
	m := Model{}
	m.PreviewValue = types.RedisValue{Type: types.KeyTypeHash, HashValue: map[string]string{"f\n": "x\ny\x1b\xff"}}
	out := m.formatPreviewValue(80, 20)
	if strings.Contains(out, "\xff") || strings.Contains(out, "y\x1b") {
		t.Fatalf("preview leaked control bytes: %q", out)
	}
	if !strings.Contains(out, `x\ny\x1b\xff`) {
		t.Errorf("preview = %q, want escaped value", out)
	}
}

func TestGzipValueRendering(t *testing.T) {
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	if _, err := w.Write([]byte("\x01Widget\xf3\x00")); err != nil {
		t.Fatalf("gzip write failed: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("gzip close failed: %v", err)
	}
	if got := previewText(buf.String()); got != "Widgets" {
		t.Errorf("previewText = %q", got)
	}
	if got := formatPossibleJSON(buf.String()); !strings.HasPrefix(got, "(gzip+binary,") || !strings.HasSuffix(got, "\nWidgets") {
		t.Errorf("formatPossibleJSON = %q", got)
	}
	detail := buildDetailValueContent(types.RedisValue{Type: types.KeyTypeHash, HashValue: map[string]string{"f": buf.String()}})
	if !strings.HasPrefix(detail, "◆ f  (gzip+binary,") || !strings.Contains(detail, "\n  Widgets") {
		t.Errorf("hash detail should put the gzip tag on the field line: %q", detail)
	}
	var text bytes.Buffer
	w = gzip.NewWriter(&text)
	if _, err := w.Write([]byte(`{"a":1}`)); err != nil {
		t.Fatalf("gzip write failed: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("gzip close failed: %v", err)
	}
	if got := formatPossibleJSON(text.String()); !strings.HasPrefix(got, "(gzip+text,") || !strings.Contains(got, `"a"`) {
		t.Errorf("gzip text = %q", got)
	}
}

func TestStringValueEditable(t *testing.T) {
	if !stringValueEditable("hello") {
		t.Error("valid utf-8 should be editable")
	}
	if !stringValueEditable("") {
		t.Error("empty string should be editable")
	}
	if stringValueEditable("\xac\xed\x00\x05sr\x00&com.example.Value") {
		t.Error("java serialization should not be editable")
	}
	if stringValueEditable(string([]byte{0xff})) {
		t.Error("invalid utf-8 should not be editable")
	}
}

func TestTruncate(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		maxLen   int
		expected string
	}{
		{"shorter than max", "hello", 10, "hello"},
		{"equal to max", "hello", 5, "hello"},
		{"longer than max", "hello world", 8, "hello..."},
		{"exactly at boundary", "abcdef", 6, "abcdef"},
		{"min truncation", "abcdefgh", 4, "a..."},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := truncate(tt.input, tt.maxLen)
			if got != tt.expected {
				t.Errorf("truncate(%q, %d) = %q, want %q", tt.input, tt.maxLen, got, tt.expected)
			}
		})
	}
}

func TestColorizeProtobuf(t *testing.T) {
	if colorizeProtobuf("") != "" {
		t.Error("empty should stay empty")
	}
	in := "Format: s2+protobuf\nSize: 1 KB\n\n1: \"menu\"\n2: 7\n3: {\n  1: \"cat\"\n  4: 0xab\n  5: <3 bytes>\n}\n… truncated\n(unable to decode)\nnot-a-field\n"
	out := colorizeProtobuf(in)
	if !strings.Contains(out, "menu") || !strings.Contains(out, "Format:") {
		t.Errorf("colorize lost content: %q", out)
	}
	// field line with no space after colon
	if got := colorizeProtobufLine("1:\"x\""); !strings.Contains(got, "x") {
		t.Errorf("no-space colon: %q", got)
	}
	if got := colorizeProtobufLine("  }"); !strings.Contains(got, "}") {
		t.Errorf("brace: %q", got)
	}
	if got := colorizeProtobufLine("↑ 3 more"); !strings.Contains(got, "↑") {
		t.Errorf("hint: %q", got)
	}
	if got := colorizeProtobufLine("OrderLineItemDto"); got != keyStyle.Render("OrderLineItemDto") {
		t.Errorf("object header: %q", got)
	}
	if got := colorizeProtobufLine("  45321432-3a48"); got != "  "+idStyle.Render("45321432-3a48") {
		t.Errorf("id line: %q", got)
	}
	if got := colorizeProtobufLine("12"); got != "12" {
		t.Errorf("non-field passthrough: %q", got)
	}
	if got := colorizeProtobufLine("ab: 1"); got != "ab: 1" {
		t.Errorf("non-numeric field: %q", got)
	}
	if got := colorizeProtobufLine(""); got != "" {
		t.Errorf("empty line: %q", got)
	}
	if got := colorizeProtobufLine("1: "); !strings.Contains(got, "1") {
		t.Errorf("empty value: %q", got)
	}
}

func TestWrapPlainLines(t *testing.T) {
	got := wrapPlainLines([]string{"", "hello-world-extra"}, 8)
	if len(got) < 3 {
		t.Fatalf("expected wraps, got %v", got)
	}
	if got[0] != "" || got[1] != "hello-wo" {
		t.Errorf("unexpected wrap: %v", got)
	}
	// width below floor clamps to 8
	got = wrapPlainLines([]string{"abcdefghij"}, 2)
	if len(got) != 2 || got[0] != "abcdefgh" {
		t.Errorf("narrow clamp wrap got=%v", got)
	}
	got = wrapPlainLines([]string{"  two sausage links – all pork"}, 16)
	if want := []string{"  two sausage", "  links – all", "  pork"}; strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("word wrap with indent got=%q", got)
	}
}

func TestDetailLayoutHelpers(t *testing.T) {
	if w := detailBoxWidth(200); w < 50 || w > 194 {
		t.Errorf("detailBoxWidth(200)=%d", w)
	}
	if w := detailContentWidth(40); w != 34 {
		t.Errorf("content width=%d", w)
	}
	if w := detailContentWidth(10); w != 20 {
		t.Errorf("min content width=%d", w)
	}
	if n := detailMaxVisible(10); n != 5 {
		t.Errorf("min visible=%d", n)
	}
	if n := detailMaxVisible(40); n != 29 {
		t.Errorf("visible=%d", n)
	}
}

func TestHumanSeconds(t *testing.T) {
	for s, want := range map[int]string{604434: "6d 23h", 7300: "2h 1m", 250: "4m 10s", 9: "9s"} {
		if got := humanSeconds(s); got != want {
			t.Errorf("humanSeconds(%d) = %q, want %q", s, got, want)
		}
	}
}

func TestViewKeyDetailFitsHeight(t *testing.T) {
	m, _, _ := newTestModel(t)
	m.Width, m.Height = 160, 40
	m.Screen = types.ScreenKeyDetail
	m.CurrentKey = &types.RedisKey{Key: "k", Type: types.KeyTypeString, TTL: 604434 * time.Second}
	m.CurrentValue = types.RedisValue{Type: types.KeyTypeString, StringValue: strings.Repeat("line\n", 200)}
	m.DetailRendered = buildDetailValueContent(m.CurrentValue)
	m.MemoryUsage = 10342
	out := m.render()
	if n := len(strings.Split(out, "\n")); n != m.Height {
		t.Errorf("render height = %d, want %d", n, m.Height)
	}
	if !strings.Contains(out, "6d 23h") || !strings.Contains(out, "10.1 KB") {
		t.Errorf("meta line missing TTL or memory:\n%s", out)
	}
}

func TestPadRightTruncateRunes(t *testing.T) {
	if got := padRight("ab", 5); got != "ab   " {
		t.Errorf("padRight = %q", got)
	}
	if got := padRight("abcdef", 3); got != "abcdef" {
		t.Errorf("padRight no-op = %q", got)
	}
	if got := truncateRunes("hello", 3); got != "he…" {
		t.Errorf("truncateRunes = %q", got)
	}
	if got := truncateRunes("hi", 5); got != "hi" {
		t.Errorf("truncate short = %q", got)
	}
	if got := truncateRunes("hello", 0); got != "" {
		t.Errorf("truncate 0 = %q", got)
	}
	if got := truncateRunes("hello", 1); got != "h" {
		t.Errorf("truncate 1 = %q", got)
	}
}

func TestEnsureDetailCursorVisible(t *testing.T) {
	c, s := ensureDetailCursorVisible(0, 0, 0, 10)
	if c != 0 || s != 0 {
		t.Errorf("empty: %d %d", c, s)
	}
	c, s = ensureDetailCursorVisible(-1, 0, 10, 5)
	if c != 0 {
		t.Errorf("neg cursor: %d", c)
	}
	c, s = ensureDetailCursorVisible(99, 0, 10, 5)
	if c != 9 {
		t.Errorf("clamp high: %d", c)
	}
	c, s = ensureDetailCursorVisible(2, 5, 20, 5)
	if s != 2 {
		t.Errorf("scroll up to cursor: s=%d", s)
	}
	c, s = ensureDetailCursorVisible(15, 0, 20, 5)
	if s != 13 {
		t.Errorf("scroll down to cursor: s=%d want 13", s)
	}
	// tiny maxVisible → window floors at 1; negative scroll clamps
	c, s = ensureDetailCursorVisible(0, -5, 3, 1)
	if s != 0 || c != 0 {
		t.Errorf("tiny window: c=%d s=%d", c, s)
	}
	_ = c
}

func TestScrollValueLines(t *testing.T) {
	lines := make([]string, 20)
	for i := range lines {
		lines[i] = string(rune('a' + i%26))
	}
	// fits
	vis, top, bot, sc := scrollValueLines(lines[:3], 0, 10)
	if len(vis) != 3 || top != "" || bot != "" || sc != 0 {
		t.Errorf("fit: vis=%d top=%q bot=%q sc=%d", len(vis), top, bot, sc)
	}
	// overflow from top
	vis, top, bot, sc = scrollValueLines(lines, 0, 5)
	if sc != 0 || top != "" || bot == "" || len(vis) == 0 {
		t.Errorf("top: vis=%d top=%q bot=%q sc=%d", len(vis), top, bot, sc)
	}
	// overflow mid
	vis, top, bot, sc = scrollValueLines(lines, 5, 5)
	if sc != 5 || top == "" || bot == "" {
		t.Errorf("mid: vis=%d top=%q bot=%q sc=%d", len(vis), top, bot, sc)
	}
	// clamp high scroll — should land near EOF with no bottom hint
	vis, top, bot, sc = scrollValueLines(lines, 999, 5)
	if sc >= 20 {
		t.Errorf("scroll not clamped: %d", sc)
	}
	if bot != "" {
		t.Errorf("expected no bottom hint at EOF, got %q (sc=%d vis=%d)", bot, sc, len(vis))
	}
	if top == "" {
		t.Error("expected top hint when scrolled to end")
	}
	// negative scroll
	_, _, _, sc = scrollValueLines(lines, -3, 5)
	if sc != 0 {
		t.Errorf("neg scroll=%d", sc)
	}
	// tiny / zero maxVisible
	vis, _, bot, _ = scrollValueLines(lines, 0, 1)
	if len(vis) < 1 || bot == "" {
		t.Errorf("tiny window vis=%d bot=%q", len(vis), bot)
	}
	vis, _, _, _ = scrollValueLines(lines, 2, 0)
	if len(vis) < 1 {
		t.Error("zero maxVisible should still show a line")
	}
	// single-line reclaim at EOF with top hint
	_, top, bot, sc = scrollValueLines(lines, 19, 2)
	if sc > 19 {
		t.Errorf("eof scroll=%d", sc)
	}
	_ = top
	_ = bot
	_ = vis
}

func TestParseLogEntry(t *testing.T) {
	tests := []struct {
		name          string
		input         string
		expectedLevel string
		expectedMsg   string
		hasTime       bool
	}{
		{
			"valid JSON with all fields",
			`{"time":"2024-01-15T10:30:00.123456789Z","level":"INFO","msg":"server started"}`,
			"INFO",
			"server started",
			true,
		},
		{
			"missing time field",
			`{"level":"ERROR","msg":"connection failed"}`,
			"ERROR",
			"connection failed",
			false,
		},
		{
			"missing level field",
			`{"time":"2024-01-15T10:30:00Z","msg":"hello"}`,
			"",
			"hello",
			true,
		},
		{
			"non-JSON fallback",
			"plain text log line",
			"",
			"plain text log line",
			false,
		},
		{
			"empty JSON object",
			`{}`,
			"",
			"",
			false,
		},
		{
			"level lowercased in source",
			`{"level":"warn","msg":"low disk"}`,
			"WARN",
			"low disk",
			false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			entry := parseLogEntry(tt.input)
			if entry.Level != tt.expectedLevel {
				t.Errorf("Level = %q, want %q", entry.Level, tt.expectedLevel)
			}
			if entry.Msg != tt.expectedMsg {
				t.Errorf("Msg = %q, want %q", entry.Msg, tt.expectedMsg)
			}
			if tt.hasTime && entry.Time == "" {
				t.Error("expected Time to be set")
			}
			if !tt.hasTime && entry.Time != "" {
				t.Errorf("expected empty Time, got %q", entry.Time)
			}
		})
	}
}

func TestParseLogEntry_RFC3339Nano(t *testing.T) {
	input := `{"time":"2024-01-15T10:30:45.123456789Z","level":"INFO","msg":"test"}`
	entry := parseLogEntry(input)
	expected := time.Date(2024, 1, 15, 10, 30, 45, 123456789, time.UTC).Format("15:04:05")
	if entry.Time != expected {
		t.Errorf("Time = %q, want %q", entry.Time, expected)
	}
}

func TestFindStringEnd(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		start    int
		expected int
	}{
		{"simple string", `"hello"`, 1, 6},
		{"escaped quote", `"he\"llo"`, 1, 8},
		{"escaped backslash", `"he\\llo"`, 1, 8},
		{"no closing quote", `"hello`, 1, -1},
		{"empty string", `""`, 1, 1},
		{"escaped backslash before quote", `"he\\\\"`, 1, 7},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := findStringEnd(tt.input, tt.start)
			if got != tt.expected {
				t.Errorf("findStringEnd(%q, %d) = %d, want %d", tt.input, tt.start, got, tt.expected)
			}
		})
	}
}

func TestFormatPossibleJSON(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		wantEmpty  bool
		wantSame   bool // output should match input (passthrough)
		wantBinary bool // expect binary data message
	}{
		{"empty string", "", true, false, false},
		{"whitespace only", "   ", true, false, false},
		{"plain text passthrough", "hello world", false, true, false},
		{"non-JSON passthrough", "not json at all", false, true, false},
		{"valid JSON object", `{"key":"value"}`, false, false, false},
		{"valid JSON array", `[1,2,3]`, false, false, false},
		{"binary data", "HYLL\x00\x01\x02data", false, false, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := formatPossibleJSON(tt.input)
			if tt.wantEmpty && got != "" {
				t.Errorf("expected empty string, got %q", got)
			}
			if tt.wantSame && got != tt.input {
				t.Errorf("expected passthrough %q, got %q", tt.input, got)
			}
			if tt.wantBinary && !strings.Contains(got, "HyperLogLog") {
				t.Errorf("expected binary data message, got %q", got)
			}
			if !tt.wantEmpty && got == "" {
				t.Error("expected non-empty output")
			}
		})
	}
}

func TestExpandNestedJSON(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"no nested", `{"a":"b"}`, `{"a":"b"}`},
		{"object string", `{"a":"{\"x\":1}"}`, `{"a":{"x":1}}`},
		{"array string twice nested", `["[\"{\\\"y\\\":[2]}\"]"]`, `[[{"y":[2]}]]`},
		{"key left alone", `{"{\"k\":1}" : "[1]"}`, `{"{\"k\":1}" : [1]}`},
		{"invalid nested kept", `{"a":"{oops"}`, `{"a":"{oops"}`},
		{"escaped quote in plain", `{"q":"say \"hi\"","n":"[1]"}`, `{"q":"say \"hi\"","n":[1]}`},
		{"unterminated", `{"a":"[1`, `{"a":"[1`},
		{"leading space", `{"payload":" {\"id\":1}"}`, `{"payload":{"id":1}}`},
		{"escaped bracket", `{"payload":"{\"id\":1}"}`, `{"payload":{"id":1}}`},
		{"escaped array and newline", `{"p":"\n[1]\t"}`, `{"p":[1]}`},
		{"blank string kept", `{"p":"  "}`, `{"p":"  "}`},
		{"escaped plain kept", `{"p":"A"}`, `{"p":"A"}`},
		{"bad escape kept", `{"p":"\q{"}`, `{"p":"\q{"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := string(expandNestedJSON([]byte(tt.in))); got != tt.want {
				t.Errorf("expandNestedJSON(%s) = %s, want %s", tt.in, got, tt.want)
			}
		})
	}
}

func TestIndentJSONText(t *testing.T) {
	for _, tt := range []struct{ in, want string }{
		{`{"payload":"{\"id\":1}"}`, "{\n  \"payload\": {\n    \"id\": 1\n  }\n}"},
		{"plain text", "plain text"},
		{"   ", "   "},
		{"{broken", "{broken"},
	} {
		if got := indentJSONText(tt.in); got != tt.want {
			t.Errorf("indentJSONText(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestLoadKeyValue_CompressedJSONExpands(t *testing.T) {
	m, mock, _ := newTestModel(t)
	if err := mock.Connect(types.Connection{}); err != nil {
		t.Fatalf("connect failed: %v", err)
	}
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	if _, err := w.Write([]byte(`{"payload":"{\"id\":1}"}`)); err != nil {
		t.Fatalf("gzip write failed: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("gzip close failed: %v", err)
	}
	res, ok := decode.TryBinaryFull(buf.Bytes())
	if !ok || res.Format != "gzip+text" {
		t.Fatalf("decode = %+v, %v", res, ok)
	}
	v := types.RedisValue{Type: types.KeyTypeProtobuf, DecodedValue: res.Text, DecodedFormat: res.Format, RawSize: res.RawSize, DecodedSize: res.DecodedSize}
	mock.SetKey("z", v, types.KeyTypeProtobuf, 0)
	msg, ok := m.loadKeyValue("z")().(types.KeyValueLoadedMsg)
	if !ok || msg.Err != nil {
		t.Fatalf("load = %+v", msg)
	}
	if !strings.Contains(msg.Rendered, `"id": 1`) || strings.Contains(msg.Rendered, `\"id\"`) {
		t.Errorf("compressed JSON not expanded: %q", msg.Rendered)
	}
	if got := renderPreview(v, 20); !strings.Contains(got, `"id": 1`) {
		t.Errorf("compressed JSON preview not expanded: %q", got)
	}
}

func TestFormatPossibleJSON_NoPanic(t *testing.T) {
	// Ensure no panic on various inputs
	inputs := []string{
		"",
		"plain",
		`{"valid": true}`,
		`[1, 2, 3]`,
		`{"nested": {"deep": [1, 2]}}`,
		`invalid json {`,
		`{`,
		`[`,
		string([]byte{0x00, 0x01, 0x02}),
	}

	for _, input := range inputs {
		t.Run("no panic", func(t *testing.T) {
			// Should not panic
			_ = formatPossibleJSON(input)
		})
	}
}

func TestColorizeJSON_LinearPaths(t *testing.T) {
	cases := []string{
		`{"a":1,"b":true,"c":null,"d":false}`,
		`[1,2,"x"]`,
		`{"k":"unterminated`,
		`{"n":-1.5e+2}`,
	}
	for _, c := range cases {
		out := colorizeJSON(c)
		if out == "" {
			t.Errorf("empty colorize for %q", c)
		}
	}
}

// BenchmarkColorizeJSONLarge guards against colorizeJSON regressing to
// super-linear behavior on large JSON arrays of strings.
func BenchmarkColorizeJSONLarge(b *testing.B) {
	var sb strings.Builder
	sb.WriteString("[\n")
	for i := 0; i < 20000; i++ {
		sb.WriteString("  \"element-number-with-some-padding-0123456789\",\n")
	}
	sb.WriteString("  \"last\"\n]")
	s := sb.String()
	b.SetBytes(int64(len(s)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = colorizeJSON(s)
	}
}

func TestPreviewBlockAndTypeNames(t *testing.T) {
	got := previewBlock("a\nb\nc\nd\n", 10, 3)
	if len(got) != 3 || !strings.Contains(got[2], "2 more lines") {
		t.Errorf("previewBlock = %q", got)
	}
	if got := previewBlock("a\nb", 10, 3); len(got) != 2 {
		t.Errorf("previewBlock short = %q", got)
	}
	for s, want := range map[string]bool{"BookDto": true, "OrderLineItemDto": true, "Plain": false, "ABC": false, "lower": false, "Two Words": false} {
		if isTypeName(s) != want {
			t.Errorf("isTypeName(%q) != %v", s, want)
		}
	}
	if got := colorizeProtobufLine("  BookDto"); got != "  "+keyStyle.Render("BookDto") {
		t.Errorf("indented type name = %q", got)
	}
	if got := colorizeProtobufLine("◆ f  (gzip+binary, 1 B → 2 B)"); got != dimStyle.Render("◆ ")+hashFieldStyle.Render("f")+"  "+metaDimStyle.Render("(gzip+binary, 1 B → 2 B)") {
		t.Errorf("field line = %q", got)
	}
	if got := colorizeProtobufLine("◆ f"); got != dimStyle.Render("◆ ")+hashFieldStyle.Render("f") {
		t.Errorf("bare field line = %q", got)
	}
}

func TestPreviewPanelHeaderMeta(t *testing.T) {
	m, _, _ := newTestModel(t)
	m.Width, m.Height = 160, 40
	m.Keys = []types.RedisKey{{Key: "p", Type: types.KeyTypeProtobuf}}
	m.PreviewKey = "p"
	m.PreviewValue = types.RedisValue{Type: types.KeyTypeProtobuf, DecodedFormat: "gzip+binary", DecodedValue: "10001234\n\nBookDto\n  a", RawSize: 10, DecodedSize: 20}
	out := m.buildPreviewPanel(70)
	if !strings.Contains(out, "gzip+binary 10 B → 20 B") || !strings.Contains(out, "10001234") || strings.Contains(out, "Format:") {
		t.Errorf("protobuf preview header:\n%s", out)
	}
	m.Keys[0].Type = types.KeyTypeHash
	m.PreviewValue = types.RedisValue{Type: types.KeyTypeHash, HashValue: map[string]string{"f": "v", "g": "w"}}
	if out := m.buildPreviewPanel(70); !strings.Contains(out, "2 fields") || !strings.Contains(out, "f") {
		t.Errorf("hash preview header:\n%s", out)
	}
}

func TestListScreenFitsAndScrolls(t *testing.T) {
	m, _, _ := newTestModel(t)
	m.Width, m.Height = 80, 12
	rows := make([]listRow, 40)
	for i := range rows {
		c := cell(fmt.Sprintf("key-%02d\x01%s", i, strings.Repeat("x", 200)), m.listWidth())
		rows[i] = listRow{plain: c, styled: c}
	}
	check := func(name, out string) {
		t.Helper()
		lines := strings.Split(out, "\n")
		if len(lines) != m.Height {
			t.Errorf("%s: %d lines, want %d", name, len(lines), m.Height)
		}
		for _, l := range lines {
			if lipgloss.Width(l) > m.Width {
				t.Errorf("%s: line wider than screen: %q", name, l)
			}
		}
		if strings.Contains(out, "\x01") {
			t.Errorf("%s: raw control byte leaked", name)
		}
	}
	out := m.listScreen(listView{title: "T", header: "Key", rows: rows, sel: 30, help: "esc:back"})
	check("selected", out)
	if !strings.Contains(out, "▶ key-30") || strings.Contains(out, "key-20") || !strings.Contains(out, "31 of 40") {
		t.Errorf("window should follow the selection:\n%s", out)
	}
	out = m.listScreen(listView{title: "T", rows: rows, tail: true})
	check("tail", out)
	if !strings.Contains(out, "key-39") || strings.Contains(out, "▶") || !strings.Contains(out, "35-40 of 40") {
		t.Errorf("tail should show the newest rows without a band:\n%s", out)
	}
	out = m.listScreen(listView{title: "T", rows: rows[:2], sel: 1, edit: "[input]"})
	if !strings.Contains(out, "[input]") {
		t.Errorf("edit row should show the input:\n%s", out)
	}
	if out := m.listScreen(listView{title: "T", empty: "nothing here"}); !strings.Contains(out, "nothing here") {
		t.Errorf("empty list:\n%s", out)
	}
}

// gzipString compresses s for tests.
func gzipString(t *testing.T, s string) string {
	t.Helper()
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	if _, err := w.Write([]byte(s)); err != nil {
		t.Fatalf("gzip write failed: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("gzip close failed: %v", err)
	}
	return buf.String()
}

func TestFormatPreviewJSON(t *testing.T) {
	big := gzipString(t, strings.Repeat("word ", 20000)+"tail-marker")
	small := gzipString(t, `{"a":1}`)
	tests := []struct {
		name     string
		format   func(string) string
		in       string
		has      string
		lacks    string
		maxBytes int
	}{
		{"full decodes the whole gzip body", formatPossibleJSON, big, "tail-marker", "… truncated", 0},
		{"preview caps the gzip body", formatPreviewJSON, big, "… truncated", "tail-marker", 70 << 10},
		{"preview still pretty-prints gzip json", formatPreviewJSON, small, `"a"`, "… truncated", 0},
		{"preview formats plain json", formatPreviewJSON, `{"b":2}`, `"b"`, "gzip", 0},
		{"preview keeps empty values", formatPreviewJSON, "  ", "", "x", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.format(tt.in)
			if !strings.Contains(got, tt.has) || strings.Contains(got, tt.lacks) {
				t.Errorf("got %d bytes, want %q and not %q", len(got), tt.has, tt.lacks)
			}
			if tt.maxBytes > 0 && len(got) > tt.maxBytes {
				t.Errorf("preview is %d bytes, want at most %d", len(got), tt.maxBytes)
			}
		})
	}
}

func TestWrapPlainRows(t *testing.T) {
	tests := []struct {
		name          string
		lines         []string
		width         int
		rows          []string
		first, starts []int
	}{
		{"short and empty lines keep one row", []string{"", "abc"}, 8, []string{"", "abc"}, []int{0, 1}, []int{0, 0}},
		{"hard wrap records rune offsets", []string{"abcdefghijk", "é"}, 8, []string{"abcdefgh", "ijk", "é"}, []int{0, 2}, []int{0, 8, 0}},
		{"word wrap with indent", []string{"  two sausage links – all pork"}, 16, []string{"  two sausage", "  links – all", "  pork"}, []int{0}, []int{0, 14, 26}},
		{"narrow width clamps to 8", []string{"ééééééééé"}, 2, []string{"éééééééé", "é"}, []int{0}, []int{0, 8}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows, first, starts := wrapPlainRows(tt.lines, tt.width)
			if fmt.Sprint(rows) != fmt.Sprint(tt.rows) || fmt.Sprint(first) != fmt.Sprint(tt.first) || fmt.Sprint(starts) != fmt.Sprint(tt.starts) {
				t.Errorf("got rows=%q first=%v starts=%v", rows, first, starts)
			}
		})
	}
}

func TestFindMatches(t *testing.T) {
	tests := []struct {
		name    string
		content string
		q       string
		want    []types.DetailMatch
	}{
		{"empty query finds nothing", "abc", "", nil},
		{"no match", "abc\ndef", "zzz", nil},
		{"case-insensitive, every hit on a line", "Beta x BETA", "beta", []types.DetailMatch{{Line: 0, Offset: 0}, {Line: 0, Offset: 7}}},
		{"hits keep their source line", "alpha\nxbeta\n\nbeta", "Beta", []types.DetailMatch{{Line: 1, Offset: 1}, {Line: 3, Offset: 0}}},
		{"non-overlapping repeats", "aaaa", "aa", []types.DetailMatch{{Line: 0, Offset: 0}, {Line: 0, Offset: 2}}},
		{"offsets count runes", "ééX", "x", []types.DetailMatch{{Line: 0, Offset: 2}}},
		{"unicode case folding", "une ÉCOLE", "école", []types.DetailMatch{{Line: 0, Offset: 4}}},
		{"phrases span ANSI styling", "\x1b[34m\"id\"\x1b[0m: \x1b[33m5\x1b[0m", `"id": 5`, []types.DetailMatch{{Line: 0, Offset: 5}}},
		{"query is not matched inside escapes", "\x1b[34mab\x1b[0m", "34m", nil},
		{"multiple hits in styled text", "\x1b[1mab\x1b[0m ab", "ab", []types.DetailMatch{{Line: 0, Offset: 4}, {Line: 0, Offset: 11}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := findMatches(tt.content, tt.q); fmt.Sprint(got) != fmt.Sprint(tt.want) {
				t.Errorf("findMatches(%q, %q) = %v, want %v", tt.content, tt.q, got, tt.want)
			}
		})
	}
}

func TestStripStyle(t *testing.T) {
	tests := []struct {
		name, in, plain string
		at              []int
	}{
		{"plain text has no map", "abc", "abc", nil},
		{"drops SGR sequences", "\x1b[1ma\x1b[0mb", "ab", []int{4, 9}},
		{"keeps a bare escape", "\x1b x\x1b[0m", "\x1b x", []int{0, 1, 2}},
		{"drops an unterminated sequence", "a\x1b[3", "a", []int{0}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plain, at := stripStyle(tt.in)
			if plain != tt.plain || fmt.Sprint(at) != fmt.Sprint(tt.at) || (at == nil) != (tt.at == nil) {
				t.Errorf("stripStyle(%q) = %q, %v; want %q, %v", tt.in, plain, at, tt.plain, tt.at)
			}
		})
	}
}
