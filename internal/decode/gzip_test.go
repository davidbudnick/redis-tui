package decode

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"
)

// gz compresses b for tests.
func gz(t *testing.T, b []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	if _, err := w.Write(b); err != nil {
		t.Fatalf("gzip write failed: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("gzip close failed: %v", err)
	}
	return buf.Bytes()
}

func TestGzip(t *testing.T) {
	kryo := []byte("\x01\x031234567\xb8\x0d\x8f\x01\x00com.example.BookDt\xef\x00\x01Widget\xf3\x0d\x84")
	tests := []struct {
		name, format string
		in           []byte
		want         string
	}{
		{"kryo strings", "gzip+binary", kryo, "12345678\n\nBookDto\n  Widgets"},
		{"text", "gzip+text", []byte(`{"a":1}`), `{"a":1}`},
		{"protobuf", "gzip+protobuf", encodeStringField(1, "hello"), `1: "hello"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, ok := TryBinary(gz(t, tt.in))
			if !ok || res.Format != tt.format || !strings.Contains(res.Text, tt.want) {
				t.Fatalf("TryBinary = %+v, %v; want %s containing %q", res, ok, tt.format, tt.want)
			}
		})
	}
}

// zst compresses b with zstd for tests.
func zst(t *testing.T, b []byte) []byte {
	t.Helper()
	enc, err := zstd.NewWriter(nil)
	if err != nil {
		t.Fatalf("zstd writer failed: %v", err)
	}
	defer func() {
		if err := enc.Close(); err != nil {
			t.Fatalf("zstd close failed: %v", err)
		}
	}()
	return enc.EncodeAll(b, nil)
}

func TestZstd(t *testing.T) {
	for _, tt := range []struct {
		format, want string
		in           []byte
	}{
		{"zstd+text", `{"a":1}`, []byte(`{"a":1}`)},
		{"zstd+protobuf", `1: "hello"`, encodeStringField(1, "hello")},
	} {
		res, ok := TryBinary(zst(t, tt.in))
		if !ok || res.Format != tt.format || !strings.Contains(res.Text, tt.want) {
			t.Errorf("TryBinary = %+v, %v; want %s containing %q", res, ok, tt.format, tt.want)
		}
	}
	var lines bytes.Buffer
	for i := range 100000 {
		fmt.Fprintf(&lines, "sample text line %d\n", i*7919%100003)
	}
	full := zst(t, lines.Bytes())
	if res, ok := Gzip(full[:len(full)/2]); !ok || !strings.HasPrefix(res.Text, "sample text line") {
		t.Errorf("a truncated frame keeps its decoded prefix: %v", ok)
	}
	if got, ok := Summary(zst(t, []byte("hi there"))); !ok || got != "hi there" {
		t.Errorf("Summary = %q, %v", got, ok)
	}
	if !LooksLikeProtobuf([]byte{0x28, 0xb5, 0x2f, 0xfd, 0x00}) {
		t.Error("a zstd frame is decodable binary")
	}
	if _, ok := Gzip([]byte{0x28, 0xb5, 0x2f, 0xfd}); ok {
		t.Error("a bare zstd magic decodes nothing")
	}
	zstdMaxMemory = 0
	if _, ok, _ := unzstd(zst(t, []byte("x")), 10); ok {
		t.Error("a decoder that cannot start decodes nothing")
	}
	zstdMaxMemory = 64 << 20
	big := zst(t, bytes.Repeat([]byte("y"), 64))
	if out, ok, cut := unzstd(big, 10); !ok || !cut || len(out) != 10 {
		t.Errorf("limit cuts output: %d %v %v", len(out), ok, cut)
	}
}

func TestGzipRejects(t *testing.T) {
	for _, in := range [][]byte{nil, []byte("plain"), {0x1f, 0x8b, 0x00}} {
		if _, ok := Gzip(in); ok {
			t.Errorf("Gzip(%q) ok, want false", in)
		}
		if _, ok := Summary(in); ok {
			t.Errorf("Summary(%q) ok, want false", in)
		}
	}
}

func TestGzipTruncatedKeepsPrefix(t *testing.T) {
	full := gz(t, bytes.Repeat([]byte("sample text line "), 2000))
	res, ok := Gzip(full[:len(full)/2])
	if !ok || !strings.HasPrefix(res.Text, "sample text line") {
		t.Fatalf("Gzip truncated = %v, %q", ok, res.Text[:min(len(res.Text), 40)])
	}
}

func TestSummary(t *testing.T) {
	got, ok := Summary(gz(t, []byte("\x01abc\x00com.example.BookDt\xef\x00Widget\xf3\x85caf\xc3\xa9\x00\xe4\xb3\xa1d")))
	if !ok || got != "abc · Widgets · café" {
		t.Errorf("Summary = %q, %v", got, ok)
	}
	got, ok = Summary(gz(t, []byte("hello")))
	if !ok || got != "hello" {
		t.Errorf("Summary text = %q, %v", got, ok)
	}
}

func TestExtractStringsLimit(t *testing.T) {
	got, _ := extractStrings([]byte("aaaa\x00bbbb\x00cccc"), 4)
	if len(got) != 1 || got[0] != "aaaa" {
		t.Errorf("extractStrings = %q", got)
	}
}

func TestExtractStringsLengthPrefix(t *testing.T) {
	uuid := "0a1b2c3d-4e5f-4a7b-8c9d-0e1f2a3b4c5d"
	in := []byte("\x01" + uuid + "\xa5" + uuid + "\x00")
	got, _ := extractStrings(in, maxDecodeText)
	if len(got) != 2 || got[0] != uuid || got[1] != uuid {
		t.Errorf("length prefix leaked into string: %q", got)
	}
	if text := groupStrings(got); text != uuid {
		t.Errorf("groupStrings did not collapse duplicates: %q", text)
	}
}

func TestSummaryPrefersText(t *testing.T) {
	got, ok := Summary(gz(t, []byte("\x0126042244\x00aa129046-da41-46a8-b388-570618e05aea\x00Crispy noodles.\x00Crispy noodles.\x00")))
	if !ok || got != "Crispy noodles." {
		t.Errorf("Summary = %q, %v", got, ok)
	}
	got, _ = Summary(gz(t, []byte("\x0126042244\x00https://x.io/a.png\x00")))
	if got != "26042244 · https://x.io/a.png" {
		t.Errorf("id-only Summary = %q", got)
	}
}

func TestIsID(t *testing.T) {
	for s, want := range map[string]bool{"26042244": true, "aa129046-da41-46a8": true, "abc": false, "Entree": false} {
		if IsID(s) != want {
			t.Errorf("IsID(%q) = %v", s, !want)
		}
	}
}

func TestExtractStringsPrefixedThenASCII(t *testing.T) {
	in := []byte("\x00\x85abcdSample Valu\xe5\x01")
	got, _ := extractStrings(in, maxDecodeText)
	if len(got) != 2 || got[0] != "abcd" || got[1] != "Sample Value" {
		t.Errorf("extractStrings = %q", got)
	}
}

func TestPrefixedString(t *testing.T) {
	if n, ok := prefixedString([]byte("abcd\x00"), 4); !ok || n != 4 {
		t.Errorf("exact run = %d, %v", n, ok)
	}
	if n, ok := prefixedString([]byte("abcdOrigina\xec\x01"), 4); !ok || n != 4 {
		t.Errorf("packed run = %d, %v", n, ok)
	}
	if _, ok := prefixedString([]byte("abcdefgh\x01"), 4); ok {
		t.Error("longer run without a Kryo marker is not a prefixed string")
	}
	if _, ok := prefixedString([]byte("ab\x00"), 4); ok {
		t.Error("short run is not a prefixed string")
	}
}

func TestKryoLength(t *testing.T) {
	for _, tt := range []struct {
		in      []byte
		l, size int
	}{
		{[]byte{0xa5}, 36, 1},
		{[]byte{0xe3, 0x04}, 290, 2},
		{[]byte{0xda, 0x01}, 89, 2},
		{[]byte{0xc1, 0x81, 0x01}, 8256, 3},
		{[]byte{0xc1}, 0, 1},
	} {
		if l, size := kryoLength(tt.in); l != tt.l || size != tt.size {
			t.Errorf("kryoLength(% x) = %d, %d; want %d, %d", tt.in, l, size, tt.l, tt.size)
		}
	}
	long := strings.Repeat("x", 100) + " – ok"
	got, _ := extractStrings(append([]byte{0xea, 0x01}, long+"\x01"...), maxDecodeText)
	if len(got) != 1 || got[0] != long {
		t.Errorf("long UTF-8 string = %q", got)
	}
}

func TestGzipPrintableTextBeforeProtobuf(t *testing.T) {
	res, ok := Gzip(gz(t, []byte("10.0.1.10")))
	if !ok || res.Format != "gzip+text" || res.Text != "10.0.1.10" {
		t.Errorf("Gzip = %+v, %v; want gzip+text 10.0.1.10", res, ok)
	}
}

func TestGzipDecodeLimitMarksTruncated(t *testing.T) {
	res, ok := gzipText(gz(t, bytes.Repeat([]byte("x"), maxGzipBytes+10)), maxDecodeText)
	if !ok || !strings.HasSuffix(res.Text, truncatedMarker) || len(res.Text) > maxGzipBytes+len(truncatedMarker)+1 {
		t.Errorf("Gzip over inflate limit: ok=%v len=%d suffix=%q", ok, len(res.Text), res.Text[max(len(res.Text)-20, 0):])
	}
	res, ok = gzipText(gz(t, []byte(strings.Repeat("word ", maxDecodeText/5+100))), maxDecodeText)
	if !ok || res.Format != "gzip+text" || !strings.HasSuffix(res.Text, truncatedMarker) || len(res.Text) != maxDecodeText+len(truncatedMarker)+1 {
		t.Errorf("Gzip long text: ok=%v format=%s len=%d", ok, res.Format, len(res.Text))
	}
	res, ok = Gzip(gz(t, []byte("short text")))
	if !ok || strings.Contains(res.Text, truncatedMarker) {
		t.Errorf("Gzip short text marked truncated: %q", res.Text)
	}
	long := strings.Repeat("word ", maxDecodeText/5+100)
	if res, ok = TryBinaryFull(gz(t, []byte(long))); !ok || res.Text != long {
		t.Errorf("TryBinaryFull long text: ok=%v len=%d, want %d", ok, len(res.Text), len(long))
	}
	if res, ok = Gzip(gz(t, []byte(long))); !ok || res.Text != long {
		t.Errorf("Gzip long text: ok=%v len=%d, want %d", ok, len(res.Text), len(long))
	}
}

func TestExtractStringsCapsLongRun(t *testing.T) {
	got, cut := extractStrings(append([]byte{0x00}, bytes.Repeat([]byte("a"), 1000)...), 10)
	if !cut || len(got) != 1 || len(got[0]) != 10 {
		t.Errorf("extractStrings long run = %q, cut=%v", got, cut)
	}
	got, cut = extractStrings([]byte("\x00\x8b"+"abcdefghij"+"\x00"), 4)
	if !cut || strings.Join(got, "") != "abcd" {
		t.Errorf("extractStrings prefixed long run = %q, cut=%v", got, cut)
	}
	got, cut = extractStrings([]byte("abc\x00def"), 100)
	if cut || len(got) != 2 {
		t.Errorf("extractStrings short = %q, cut=%v", got, cut)
	}
}

func TestGzipPreviewCapsText(t *testing.T) {
	long := strings.Repeat("word ", maxDecodeText/5+100)
	tests := []struct {
		name    string
		decode  func([]byte) (Result, bool)
		wantLen int
		cut     bool
	}{
		{"preview keeps the small cap", GzipPreview, maxDecodeText + len(truncatedMarker) + 1, true},
		{"full returns the whole body", Gzip, len(long), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, ok := tt.decode(gz(t, []byte(long)))
			if !ok || len(res.Text) != tt.wantLen || strings.HasSuffix(res.Text, truncatedMarker) != tt.cut {
				t.Errorf("ok=%v len=%d want %d cut=%v", ok, len(res.Text), tt.wantLen, tt.cut)
			}
		})
	}
}
