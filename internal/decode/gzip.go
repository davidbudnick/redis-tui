package decode

import (
	"bytes"
	"compress/gzip"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/klauspost/compress/zstd"
)

const (
	maxGzipBytes = 4 << 20
	// maxFullBytes caps inflate and text size for the full detail view.
	maxFullBytes    = 32 << 20
	maxSummaryBytes = 4 << 10
	minStringRun    = 3
	// truncatedMarker flags decoded output that a decode limit cut short.
	truncatedMarker = "… truncated"
)

// Gzip inflates a gzip value and renders it in full as text, protobuf, or the readable strings inside it.
func Gzip(raw []byte) (Result, bool) {
	return gzipText(raw, maxFullBytes)
}

// GzipPreview inflates a gzip value like Gzip but caps the rendered text for previews.
func GzipPreview(raw []byte) (Result, bool) {
	return gzipText(raw, maxDecodeText)
}

// gzipText inflates a gzip or zstd value and renders at most limit bytes of text.
func gzipText(raw []byte, limit int) (Result, bool) {
	codec, inflated, ok, truncated := inflate(raw, int64(max(limit, maxGzipBytes)))
	if !ok {
		return Result{}, false
	}
	res := Result{RawSize: len(raw), DecodedSize: len(inflated)}
	switch {
	case isPrintableUTF8(inflated):
		res.Format = codec + "+text"
		text := inflated
		if len(text) > limit {
			text, truncated = text[:limit], true
		}
		res.Text = string(text)
	case isValidProtobuf(inflated):
		res.Format = codec + "+protobuf"
		res.Text, _ = formatProtobuf(inflated, limit)
	default:
		res.Format = codec + "+binary"
		parts, cut := extractStrings(inflated, limit)
		res.Text = groupStrings(parts)
		truncated = truncated || cut
	}
	if truncated && !strings.HasSuffix(res.Text, truncatedMarker) {
		res.Text = strings.TrimRight(res.Text, "\n") + "\n" + truncatedMarker
	}
	return res, true
}

// Summary returns a one-line readable form of a gzip or zstd value.
func Summary(raw []byte) (string, bool) {
	_, inflated, ok, _ := inflate(raw, maxSummaryBytes)
	if !ok {
		return "", false
	}
	if isPrintableUTF8(inflated) {
		return string(inflated), true
	}
	var text, ids []string
	seen := map[string]bool{}
	parts, _ := extractStrings(inflated, maxSummaryBytes)
	for _, p := range parts {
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

// isZstd reports whether raw starts with the zstd frame magic bytes.
func isZstd(raw []byte) bool {
	return len(raw) >= 4 && raw[0] == 0x28 && raw[1] == 0xb5 && raw[2] == 0x2f && raw[3] == 0xfd
}

// inflate decompresses a gzip or zstd value up to limit bytes and names the codec it used.
func inflate(raw []byte, limit int64) (string, []byte, bool, bool) {
	if isZstd(raw) {
		out, ok, truncated := unzstd(raw, limit)
		return "zstd", out, ok, truncated
	}
	out, ok, truncated := gunzip(raw, limit)
	return "gzip", out, ok, truncated
}

// zstdMaxMemory caps what one zstd decode may allocate, including a frame's declared window.
var zstdMaxMemory uint64 = 64 << 20

// unzstd decompresses up to limit bytes, keeping partial output from a truncated frame and reporting the cut.
func unzstd(raw []byte, limit int64) ([]byte, bool, bool) {
	zr, err := zstd.NewReader(bytes.NewReader(raw), zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(zstdMaxMemory))
	if err != nil {
		return nil, false, false
	}
	defer zr.Close()
	out, err := io.ReadAll(io.LimitReader(zr, limit+1))
	truncated := err != nil
	if int64(len(out)) > limit {
		out, truncated = out[:limit], true
	}
	return out, len(out) > 0, truncated
}

// gunzip inflates up to limit bytes, keeping partial output from a truncated stream and reporting the cut.
func gunzip(raw []byte, limit int64) ([]byte, bool, bool) {
	if !isGzip(raw) {
		return nil, false, false
	}
	zr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, false, false
	}
	out, err := io.ReadAll(io.LimitReader(zr, limit+1))
	truncated := err != nil
	if int64(len(out)) > limit {
		out, truncated = out[:limit], true
	}
	return out, len(out) > 0, truncated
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

// extractStrings returns printable runs capped at limit bytes, keeping UTF-8 and undoing Kryo's high-bit end-of-string marker.
func extractStrings(b []byte, limit int) ([]string, bool) {
	var out []string
	var cur []byte
	total := 0
	truncated := false
	flush := func() {
		if len(strings.TrimSpace(string(cur))) >= minStringRun {
			out = append(out, strings.TrimSpace(string(cur)))
			total += len(cur)
		}
		cur = cur[:0]
	}
	add := func(src []byte) {
		room := max(limit-total-len(cur), 0)
		if len(src) > room {
			src, truncated = src[:room], true
		}
		cur = append(cur, src...)
	}
	for i := 0; i < len(b); {
		if total+len(cur) >= limit {
			truncated = truncated || len(b) > i
			break
		}
		c := b[i]
		if c >= 0x20 && c < 0x7f {
			add(b[i : i+1])
			i++
			continue
		}
		if c >= 0x80 {
			// Kryo prefixes a UTF-8 string with a varint of len+1 flagged 0x80, or marks the last char of an ASCII string with the high bit.
			if l, hdr := kryoLength(b[i:]); l >= minStringRun {
				if n, ok := prefixedString(b[i+hdr:], l); ok {
					flush()
					add(b[i+hdr : i+hdr+n])
					flush()
					i += hdr + n
					continue
				}
			}
			if c >= 0xa0 && c < 0xff && len(cur) > 0 {
				add([]byte{c & 0x7f})
			}
		}
		flush()
		i++
	}
	flush()
	return out, truncated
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
