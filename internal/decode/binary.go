package decode

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/klauspost/compress/s2"
	"google.golang.org/protobuf/encoding/protowire"
)

// Result is a successful decode of binary Redis string payload.
type Result struct {
	// Format is a short label such as "protobuf" or "s2+protobuf".
	Format string
	// Text is a schema-less pretty-print of the message (protoc --decode_raw style).
	Text string
	// RawSize is the original Redis value length in bytes.
	RawSize int
	// DecodedSize is the size after decompression (equals RawSize when uncompressed).
	DecodedSize int
}

const (
	// maxDecodeText caps pretty-printed output so huge menus stay usable.
	maxDecodeText = 64 * 1024
	// maxDepth limits nested message expansion.
	maxDepth = 8
	// maxFields caps how many fields are rendered per message level in previews.
	maxFields = 5000
	// maxFieldNumber is the protobuf wire max field number (2^29 - 1).
	maxFieldNumber = 536870911
	// Wire types kept as uint64 so tag bits need no narrowing casts (gosec G115).
	wireVarint  uint64 = 0
	wireFixed64 uint64 = 1
	wireBytes   uint64 = 2
	wireFixed32 uint64 = 5
)

// TryBinary attempts gzip, then s2 decompression, then schema-less protobuf decoding.
func TryBinary(raw []byte) (Result, bool) {
	return tryBinary(raw, maxDecodeText)
}

// TryBinaryFull decodes like TryBinary but renders up to the full inflated size for the detail view.
func TryBinaryFull(raw []byte) (Result, bool) {
	return tryBinary(raw, maxFullBytes)
}

// tryBinary decodes raw, rendering at most limit bytes of text.
func tryBinary(raw []byte, limit int) (Result, bool) {
	if len(raw) == 0 {
		return Result{}, false
	}

	if res, ok := gzipText(raw, limit); ok {
		return res, true
	}

	if decompressed, err := s2.Decode(nil, raw); err == nil && len(decompressed) > 0 {
		if text, ok := formatProtobuf(decompressed, limit); ok {
			return Result{
				Format:      "s2+protobuf",
				Text:        text,
				RawSize:     len(raw),
				DecodedSize: len(decompressed),
			}, true
		}
	}

	if text, ok := formatProtobuf(raw, limit); ok && !isPrintableUTF8(raw) {
		return Result{
			Format:      "protobuf",
			Text:        text,
			RawSize:     len(raw),
			DecodedSize: len(raw),
		}, true
	}

	return Result{}, false
}

// LooksLikeProtobuf reports whether raw is gzip, s2-compressed protobuf, or raw protobuf.
func LooksLikeProtobuf(raw []byte) bool {
	if len(raw) == 0 {
		return false
	}
	if isGzip(raw) || isZstd(raw) {
		return true
	}
	if decompressed, err := s2.Decode(nil, raw); err == nil && len(decompressed) > 0 {
		if isValidProtobuf(decompressed) {
			return true
		}
	}
	return !isPrintableUTF8(raw) && isValidProtobuf(raw)
}

// isValidProtobuf walks the full wire payload; every field must parse cleanly.
func isValidProtobuf(b []byte) bool {
	if len(b) == 0 {
		return false
	}
	return consumeMessage(b) == len(b)
}

// splitTag extracts field number and wire type from a protobuf tag without narrowing casts.
func splitTag(tag uint64) (fieldNum, wireType uint64, ok bool) {
	fieldNum = tag >> 3
	wireType = tag & 7
	if fieldNum < 1 || fieldNum > maxFieldNumber {
		return 0, 0, false
	}
	return fieldNum, wireType, true
}

// consumeMessage returns bytes consumed if b is a valid message, else -1.
func consumeMessage(b []byte) int {
	i := 0
	fields := 0
	for i < len(b) {
		tag, n := protowire.ConsumeVarint(b[i:])
		if n < 0 {
			return -1
		}
		i += n
		_, wt, ok := splitTag(tag)
		if !ok {
			return -1
		}
		switch wt {
		case wireVarint:
			_, n = protowire.ConsumeVarint(b[i:])
		case wireFixed64:
			_, n = protowire.ConsumeFixed64(b[i:])
		case wireBytes:
			_, n = protowire.ConsumeBytes(b[i:])
		case wireFixed32:
			_, n = protowire.ConsumeFixed32(b[i:])
		default:
			// Groups (3/4) and unknown wire types are rejected.
			return -1
		}
		if n < 0 {
			return -1
		}
		i += n
		fields++
	}
	if fields == 0 {
		return -1
	}
	return i
}

// formatProtobuf pretty-prints a wire message up to limit bytes; ok is false if invalid.
func formatProtobuf(b []byte, limit int) (string, bool) {
	if !isValidProtobuf(b) {
		return "", false
	}
	var sb strings.Builder
	writeMessage(&sb, b, 0, limit)
	return sb.String(), true
}

// writeMessage appends a pretty-printed message (caller validated the wire).
func writeMessage(sb *strings.Builder, b []byte, depth, limit int) {
	i := 0
	fields := 0
	for i < len(b) {
		if sb.Len() >= limit {
			fmt.Fprintf(sb, "%s… truncated\n", indent(depth))
			return
		}
		if limit <= maxDecodeText && fields >= maxFields {
			fmt.Fprintf(sb, "%s… more fields\n", indent(depth))
			return
		}
		tag, n := protowire.ConsumeVarint(b[i:])
		i += n
		num, wt, ok := splitTag(tag)
		if !ok {
			return
		}

		switch wt {
		case wireVarint:
			v, n := protowire.ConsumeVarint(b[i:])
			i += n
			fmt.Fprintf(sb, "%s%d: %d\n", indent(depth), num, v)
		case wireFixed64:
			v, n := protowire.ConsumeFixed64(b[i:])
			i += n
			fmt.Fprintf(sb, "%s%d: 0x%x\n", indent(depth), num, v)
		case wireBytes:
			v, n := protowire.ConsumeBytes(b[i:])
			i += n
			writeBytesField(sb, num, v, depth, limit)
		case wireFixed32:
			v, n := protowire.ConsumeFixed32(b[i:])
			i += n
			fmt.Fprintf(sb, "%s%d: 0x%x\n", indent(depth), num, v)
		}
		fields++
	}
}

// writeBytesField renders a length-delimited field as string, nested message, or bytes.
func writeBytesField(sb *strings.Builder, num uint64, v []byte, depth, limit int) {
	if isPrintableUTF8(v) {
		fmt.Fprintf(sb, "%s%d: %q\n", indent(depth), num, string(v))
		return
	}
	if depth < maxDepth && isValidProtobuf(v) {
		fmt.Fprintf(sb, "%s%d: {\n", indent(depth), num)
		writeMessage(sb, v, depth+1, limit)
		fmt.Fprintf(sb, "%s}\n", indent(depth))
		return
	}
	fmt.Fprintf(sb, "%s%d: <%d bytes>\n", indent(depth), num, len(v))
}

// isPrintableUTF8 reports whether b is valid UTF-8 with no control chars (except tab/newline).
func isPrintableUTF8(b []byte) bool {
	if len(b) == 0 {
		return false
	}
	if !utf8.Valid(b) {
		return false
	}
	for _, r := range string(b) {
		if r == '\t' || r == '\n' || r == '\r' {
			continue
		}
		if r < 32 || r == 0x7f {
			return false
		}
	}
	return true
}

// indent returns depth*2 spaces.
func indent(depth int) string {
	if depth <= 0 {
		return ""
	}
	return strings.Repeat("  ", depth)
}
