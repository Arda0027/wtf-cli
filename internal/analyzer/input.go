package analyzer

import (
	"fmt"
	"io"
	"os"
	"strings"
)

// IsPiped reports whether stdin is receiving piped/redirected data rather than an interactive TTY.
func IsPiped(f *os.File) bool {
	if f == nil {
		return false
	}
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return (info.Mode() & os.ModeCharDevice) == 0
}

// ReadBounded reads up to maxBytes*4 from r and, if the content exceeds maxBytes,
// preserves the head and tail (where terminal errors usually appear) within maxBytes.
func ReadBounded(r io.Reader, maxBytes int) (string, bool, error) {
	if maxBytes <= 0 {
		maxBytes = 65536
	}
	// Read at most 4x maxBytes so we never OOM on huge logs, while still keeping the tail.
	hardCap := int64(maxBytes * 4)
	if hardCap < 256*1024 {
		hardCap = 256 * 1024
	}
	data, err := io.ReadAll(io.LimitReader(r, hardCap+1))
	if err != nil {
		return "", false, err
	}

	overflowed := int64(len(data)) > hardCap
	if overflowed {
		data = data[:hardCap]
	}

	text := string(data)
	if len(text) <= maxBytes && !overflowed {
		return text, false, nil
	}

	if len(text) <= maxBytes {
		return text, true, nil
	}

	// Preserve 20% head + 80% tail (stack traces & final errors are at the tail)
	headLen := maxBytes / 5
	tailLen := maxBytes - headLen - 64
	if tailLen < 0 {
		tailLen = maxBytes / 2
	}
	marker := fmt.Sprintf("\n... [truncated %d bytes; preserved head & tail] ...\n", len(text)-headLen-tailLen)
	trimmed := strings.TrimSpace(text[:headLen]) + marker + strings.TrimSpace(text[len(text)-tailLen:])
	return trimmed, true, nil
}
