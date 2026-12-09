package decode

import (
	"bytes"
	"compress/gzip"
	"strings"
	"testing"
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
		{"kryo strings", "gzip+binary", kryo, "  12345678\n\nBookDto\n  Widgets"},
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
	got, ok := Summary(gz(t, []byte("\x01abc\x00com.example.BookDt\xef\x00Widget\xf3 caf\xc3\xa9")))
	if !ok || got != "abc · Widgets · café" {
		t.Errorf("Summary = %q, %v", got, ok)
	}
	got, ok = Summary(gz(t, []byte("hello")))
	if !ok || got != "hello" {
		t.Errorf("Summary text = %q, %v", got, ok)
	}
}

func TestExtractStringsLimit(t *testing.T) {
	got := extractStrings([]byte("aaaa\x00bbbb\x00cccc"), 4)
	if len(got) != 1 || got[0] != "aaaa" {
		t.Errorf("extractStrings = %q", got)
	}
}

func TestExtractStringsLengthPrefix(t *testing.T) {
	uuid := "0a1b2c3d-4e5f-4a7b-8c9d-0e1f2a3b4c5d"
	in := []byte("\x01" + uuid + "\xa5" + uuid + "\x00")
	got := extractStrings(in, maxDecodeText)
	if len(got) != 2 || got[0] != uuid || got[1] != uuid {
		t.Errorf("length prefix leaked into string: %q", got)
	}
	if text := groupStrings(got); text != "  "+uuid {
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
	got := extractStrings(in, maxDecodeText)
	if len(got) != 2 || got[0] != "abcd" || got[1] != "Sample Value" {
		t.Errorf("extractStrings = %q", got)
	}
}
