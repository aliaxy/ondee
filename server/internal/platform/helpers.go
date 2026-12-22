package platform

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

const bytesPerGiB = 1024 * 1024 * 1024

// ErrEphemeralExecutable is returned when attempting to register a temporary
// binary (such as `go run`) as a login autostart item.
var ErrEphemeralExecutable = errors.New("refusing to enable autostart for temporary go-run executable")

// ErrInvalidActionTarget indicates a custom launcher target failed validation for its kind.
var ErrInvalidActionTarget = errors.New("invalid launcher action target")

// ValidateURLTarget verifies that raw is an http:// or https:// URL with a non-empty host.
func ValidateURLTarget(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	u, err := url.Parse(trimmed)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || strings.TrimSpace(u.Host) == "" {
		return "", fmt.Errorf("%w: url must use http:// or https:// with a host", ErrInvalidActionTarget)
	}
	return trimmed, nil
}

// ValidateFolderTarget verifies that raw is an absolute path to an existing directory.
func ValidateFolderTarget(raw string) (string, error) {
	clean := filepath.Clean(strings.TrimSpace(raw))
	if !filepath.IsAbs(clean) {
		return "", fmt.Errorf("%w: folder path must be absolute", ErrInvalidActionTarget)
	}
	info, err := os.Stat(clean)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("%w: folder does not exist: %q", ErrInvalidActionTarget, clean)
	}
	return clean, nil
}

// ValidateCommandTarget verifies that a local shell command string is non-empty.
func ValidateCommandTarget(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("%w: command must not be empty", ErrInvalidActionTarget)
	}
	return trimmed, nil
}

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

// SimplifyHardwareModel trims noisy vendor trademarks and boilerplate from CPU/GPU
// model names so they fit cleanly on compact 533x320 dp desk displays.
func SimplifyHardwareModel(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	for _, token := range []string{"(R)", "(TM)", "(C)", "®", "™"} {
		s = strings.ReplaceAll(s, token, "")
	}
	s = strings.Join(strings.Fields(s), " ")

	if idx := strings.Index(s, " @ "); idx > 0 {
		s = strings.TrimSpace(s[:idx])
	}
	if idx := strings.Index(strings.ToLower(s), " with radeon"); idx > 0 {
		s = strings.TrimSpace(s[:idx])
	}
	for _, suffix := range []string{" CPU", " Processor"} {
		if trimmed, ok := strings.CutSuffix(s, suffix); ok {
			s = strings.TrimSpace(trimmed)
		}
	}
	// Trim trailing "<N>-Core" (e.g. "AMD Ryzen 7 7800X3D 8-Core").
	if fields := strings.Fields(s); len(fields) >= 2 && strings.HasSuffix(strings.ToLower(fields[len(fields)-1]), "-core") {
		s = strings.Join(fields[:len(fields)-1], " ")
	}
	// Trim leading "<N>th Gen " Intel prefix (e.g. "13th Gen Intel Core i7-13700K").
	if fields := strings.Fields(s); len(fields) >= 3 && strings.EqualFold(fields[1], "gen") {
		f0 := strings.ToLower(fields[0])
		if strings.HasSuffix(f0, "th") || strings.HasSuffix(f0, "nd") ||
			strings.HasSuffix(f0, "rd") || strings.HasSuffix(f0, "st") {
			s = strings.Join(fields[2:], " ")
		}
	}
	for _, prefix := range []string{"NVIDIA GeForce ", "NVIDIA ", "AMD ", "Intel "} {
		if len(s) > len(prefix) && strings.HasPrefix(s, prefix) {
			rest := strings.TrimSpace(s[len(prefix):])
			if rest != "" {
				s = rest
				break
			}
		}
	}
	return strings.TrimSpace(s)
}
