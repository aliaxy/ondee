package platform

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

const bytesPerGiB = 1024 * 1024 * 1024

// ErrEphemeralExecutable is returned when attempting to register a temporary
// binary (such as `go run`) as a login autostart item.
var ErrEphemeralExecutable = errors.New("refusing to enable autostart for temporary go-run executable")

func isEphemeralBinary(exePath string) bool {
	clean := filepath.Clean(exePath)
	tmp := filepath.Clean(os.TempDir())
	if strings.HasPrefix(strings.ToLower(clean), strings.ToLower(tmp+string(filepath.Separator))) {
		return true
	}
	return strings.Contains(strings.ToLower(clean), string(filepath.Separator)+"go-build")
}

func clampPercent(v float64) float64 {
	return min(max(v, 0), 100)
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func slugifyAppID(label string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(label) {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			prevDash = false
		case unicode.IsSpace(r) || r == '-' || r == '_' || r == '.':
			if b.Len() > 0 && !prevDash {
				b.WriteByte('-')
				prevDash = true
			}
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "app"
	}
	return out
}
