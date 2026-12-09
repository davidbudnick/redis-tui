package decode

import (
	"bytes"
	"compress/gzip"
	"io"
	"strings"
	"unicode/utf8"
)

const (
	maxGzipBytes    = 4 << 20
	maxSummaryBytes = 4 << 10
	minStringRun    = 3
)

// Gzip inflates a gzip value and renders it as protobuf, text, or the readable strings inside it.
func Gzip(raw []byte) (Result, bool) {
	inflated, ok := gunzip(raw, maxGzipBytes)
	if !ok {
		return Result{}, false
	}
	res := Result{RawSize: len(raw), DecodedSize: len(inflated)}
	switch {
	case isValidProtobuf(inflated):
		res.Format = "gzip+protobuf"
		res.Text, _ = formatProtobuf(inflated)
	case isPrintableUTF8(inflated):
		res.Format = "gzip+text"
		res.Text = string(inflated[:min(len(inflated), maxDecodeText)])
	default:
		res.Format = "gzip+binary"
		res.Text = groupStrings(extractStrings(inflated, maxDecodeText))
	}
	return res, true
}

// Summary returns a one-line readable form of a gzip value.
func Summary(raw []byte) (string, bool) {
	inflated, ok := gunzip(raw, maxSummaryBytes)
	if !ok {
		return "", false
	}
	if isPrintableUTF8(inflated) {
		return string(inflated), true
	}
	var text, ids []string
	seen := map[string]bool{}
	for _, p := range extractStrings(inflated, maxSummaryBytes) {
		switch {
		case seen[p], isClassName(p):
		case IsID(p), strings.Contains(p, "://"):
			ids = append(ids, p)
		default:
			text = append(text, p)
		}
		seen[p] = true
	}
	if len(text) == 0 {
		text = ids
	}
	return strings.Join(text, " · "), true
}

// isGzip reports whether raw starts with the gzip magic bytes.
func isGzip(raw []byte) bool {
	return len(raw) >= 2 && raw[0] == 0x1f && raw[1] == 0x8b
}

// gunzip inflates up to limit bytes, keeping partial output from a truncated stream.
func gunzip(raw []byte, limit int64) ([]byte, bool) {
	if !isGzip(raw) {
		return nil, false
	}
	zr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, false
	}
	// A preview fetch may cut the stream short; the bytes read so far are still useful.
	out, _ := io.ReadAll(io.LimitReader(zr, limit))
	return out, len(out) > 0
}

// groupStrings renders each serialized object as its short class name followed by its indented values.
func groupStrings(parts []string) string {
	var b strings.Builder
	indent := ""
	for i, p := range parts {
		if i > 0 && p == parts[i-1] {
			continue
		}
		if isClassName(p) {
			if b.Len() > 0 {
				b.WriteString("\n")
			}
			b.WriteString(p[strings.LastIndexByte(p, '.')+1:])
			b.WriteString("\n")
			indent = "  "
			continue
		}
		b.WriteString(indent)
		b.WriteString(p)
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// isClassName reports whether s looks like a fully qualified Java class name.
func isClassName(s string) bool {
	return strings.Count(s, ".") >= 2 && !strings.ContainsAny(s, " /:")
}

// extractStrings returns printable runs, keeping UTF-8 and undoing Kryo's high-bit end-of-string marker.
func extractStrings(b []byte, limit int) []string {
	var out []string
	var cur []byte
	total := 0
	flush := func() {
		if len(strings.TrimSpace(string(cur))) >= minStringRun {
			out = append(out, strings.TrimSpace(string(cur)))
			total += len(cur)
		}
		cur = cur[:0]
	}
	for i := 0; i < len(b) && total < limit; {
		c := b[i]
		if c >= 0x20 && c < 0x7f {
			cur = append(cur, c)
			i++
			continue
		}
		if c >= 0x80 {
			// Kryo prefixes a UTF-8 string with a varint of len+1 flagged 0x80, or marks the last char of an ASCII string with the high bit.
			if l, hdr := kryoLength(b[i:]); l >= minStringRun {
				if n, ok := prefixedString(b[i+hdr:], l); ok {
					flush()
					cur = append(cur, b[i+hdr:i+hdr+n]...)
					flush()
					i += hdr + n
					continue
				}
			}
			if c >= 0xa0 && c < 0xff && len(cur) > 0 {
				cur = append(cur, c&0x7f)
			}
		}
		flush()
		i++
	}
	flush()
	return out
}

// kryoLength decodes a Kryo string length header: 6 bits in the first byte, 0x40 set when 7-bit groups follow.
func kryoLength(b []byte) (int, int) {
	v, n := int(b[0]&0x3f), 1
	for more, shift := b[0]&0x40 != 0, 6; more && n < len(b) && n < 5; shift += 7 {
		v |= int(b[n]&0x7f) << shift
		more = b[n]&0x80 != 0
		n++
	}
	return v - 1, n
}

// prefixedString returns the byte length of an l-character string at the start of b when the text run there
// is exactly l characters, or longer and ends in a Kryo high-bit marker (another string packed right after it).
func prefixedString(b []byte, l int) (int, bool) {
	chars, n, i := 0, 0, 0
	for i < len(b) {
		r, size := utf8.DecodeRune(b[i:])
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) || (r == utf8.RuneError && size == 1) {
			break
		}
		if chars == l {
			n = i
		}
		chars++
		i += size
	}
	if chars == l {
		return i, true
	}
	if chars > l && i < len(b) && b[i] >= 0xa0 && b[i] < 0xff {
		return n, true
	}
	return 0, false
}

// IsID reports whether s is a bare identifier such as a UUID or number.
func IsID(s string) bool {
	if len(s) < 4 {
		return false
	}
	for _, r := range s {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') && (r < 'A' || r > 'F') && r != '-' {
			return false
		}
	}
	return true
}
