//go:build darwin

package platform

import (
	"bytes"
	"cmp"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unsafe"

	"github.com/ebitengine/purego"
)

const procPidPathMaxSize = 4096

// ErrInvalidAppTarget indicates a launcher target is not a valid local .app bundle.
var ErrInvalidAppTarget = errors.New("invalid macOS application target")

type darwinLauncher struct {
	icons  *IconCache
	logger *slog.Logger

	procReady    bool
	listAllPids  func(buf unsafe.Pointer, bufSize int32) int32
	procPidPathF func(pid int32, buf unsafe.Pointer, bufSize uint32) int32
}

func newDarwinLauncher(icons *IconCache, logger *slog.Logger) *darwinLauncher {
	l := &darwinLauncher{
		icons:  icons,
		logger: logger,
	}
	if libSys, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL); err == nil {
		purego.RegisterLibFunc(&l.listAllPids, libSys, "proc_listallpids")
		purego.RegisterLibFunc(&l.procPidPathF, libSys, "proc_pidpath")
		l.procReady = true
	}
	return l
}

func (l *darwinLauncher) ScanApps(ctx context.Context) ([]AppInfo, error) {
	dirs := []string{"/Applications", "/System/Applications"}
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, "Applications"))
	}
	return l.scanAppDirs(ctx, dirs)
}

func (l *darwinLauncher) scanAppDirs(ctx context.Context, dirs []string) ([]AppInfo, error) {
	seenPaths := make(map[string]struct{})
	usedIDs := make(map[string]int)
	var apps []AppInfo

	for _, dir := range dirs {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !strings.HasSuffix(entry.Name(), ".app") {
				continue
			}
			appPath := filepath.Join(dir, entry.Name())
			if _, dup := seenPaths[appPath]; dup {
				continue
			}
			seenPaths[appPath] = struct{}{}

			label, iconFile := l.readAppMetadata(ctx, appPath)
			if label == "" {
				label = strings.TrimSuffix(entry.Name(), ".app")
			}

			var iconHash string
			if iconFile != "" {
				if h, err := l.extractIconFile(ctx, iconFile); err == nil {
					iconHash = h
				}
			}

			baseID := slugifyAppID(label)
			usedIDs[baseID]++
			id := baseID
			if usedIDs[baseID] > 1 {
				id = fmt.Sprintf("%s-%d", baseID, usedIDs[baseID])
			}

			apps = append(apps, AppInfo{
				ID:       id,
				Label:    label,
				Target:   appPath,
				IconHash: iconHash,
			})
		}
	}

	slices.SortFunc(apps, func(a, b AppInfo) int {
		return cmp.Compare(strings.ToLower(a.Label), strings.ToLower(b.Label))
	})
	return apps, nil
}

func (l *darwinLauncher) ExtractIcon(ctx context.Context, target string) (string, error) {
	clean, err := validateAppBundlePath(target)
	if err != nil {
		return "", err
	}
	_, iconFile := l.readAppMetadata(ctx, clean)
	if iconFile == "" {
		return "", ErrIconNotFound
	}
	return l.extractIconFile(ctx, iconFile)
}

func (l *darwinLauncher) LaunchOrFocus(ctx context.Context, target string) (LaunchMode, error) {
	clean, err := validateAppBundlePath(target)
	if err != nil {
		return "", err
	}

	wasRunning := l.isAppRunning(clean)
	cmd := exec.CommandContext(ctx, "/usr/bin/open", "-a", clean)
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("open %q failed: %w (%s)", clean, err, strings.TrimSpace(string(out)))
	}
	if wasRunning {
		return LaunchModeFocused, nil
	}
	return LaunchModeLaunched, nil
}

func (l *darwinLauncher) isAppRunning(appPath string) bool {
	if !l.procReady {
		return false
	}
	resolved, err := filepath.EvalSymlinks(appPath)
	if err != nil {
		resolved = appPath
	}
	prefix := filepath.Clean(resolved) + "/Contents/"

	nBytes := l.listAllPids(nil, 0)
	if nBytes <= 0 {
		return false
	}
	// Allocate headroom for newly spawned PIDs.
	capPids := int(nBytes)/4 + 64
	pids := make([]int32, capPids)
	//nolint:gosec // G103: required for Darwin proc_listallpids C ABI
	written := l.listAllPids(unsafe.Pointer(&pids[0]), int32(len(pids)*4))
	if written <= 0 {
		return false
	}
	count := min(int(written)/4, len(pids))
	var pathBuf [procPidPathMaxSize]byte
	for i := range count {
		pid := pids[i]
		if pid <= 0 {
			continue
		}
		n := l.procPidPathF(pid, unsafe.Pointer(&pathBuf[0]), uint32(len(pathBuf)))
		if n <= 0 {
			continue
		}
		if strings.HasPrefix(string(pathBuf[:n]), prefix) {
			return true
		}
	}
	return false
}

func (l *darwinLauncher) readAppMetadata(ctx context.Context, appPath string) (label, iconFile string) {
	contentsDir := filepath.Join(appPath, "Contents")
	plistData, err := readFileInDirRoot(contentsDir, "Info.plist")
	if err != nil {
		return "", ""
	}

	if bytes.HasPrefix(plistData, []byte("bplist00")) {
		plistPath := filepath.Join(contentsDir, "Info.plist")
		out, convErr := exec.CommandContext(ctx, "/usr/bin/plutil", "-convert", "xml1", "-o", "-", plistPath).Output()
		if convErr != nil {
			return "", ""
		}
		plistData = out
	}

	kv := parsePlistTopDict(plistData)
	label = firstNonEmpty(kv["CFBundleDisplayName"], kv["CFBundleName"])

	iconName := firstNonEmpty(kv["CFBundleIconFile"], kv["CFBundleIconName"])
	if iconName != "" {
		iconFile = resolveIconPath(filepath.Join(contentsDir, "Resources"), iconName)
	}
	return label, iconFile
}

func (l *darwinLauncher) extractIconFile(ctx context.Context, iconFile string) (string, error) {
	info, err := os.Stat(iconFile)
	if err != nil {
		return "", err
	}
	if h, ok := l.icons.LookupSource(iconFile, info.ModTime()); ok {
		return h, nil
	}

	if strings.EqualFold(filepath.Ext(iconFile), ".png") {
		raw, readErr := readFileInDirRoot(filepath.Dir(iconFile), filepath.Base(iconFile))
		if readErr == nil {
			if h, putErr := l.icons.PutPNG(raw); putErr == nil {
				l.icons.RememberSource(iconFile, info.ModTime(), h)
				return h, nil
			}
		}
	}

	tmpDir, err := os.MkdirTemp("", "ondee-icon-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmpDir)

	outName := "icon.png"
	outPath := filepath.Join(tmpDir, outName)
	cmd := exec.CommandContext(ctx, "/usr/bin/sips", "-s", "format", "png", "-z", "64", "64", iconFile, "--out", outPath)
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("sips convert %q failed: %w (%s)", iconFile, err, strings.TrimSpace(string(out)))
	}
	pngBytes, err := readFileInDirRoot(tmpDir, outName)
	if err != nil {
		return "", err
	}
	hash, err := l.icons.PutPNG(pngBytes)
	if err != nil {
		return "", err
	}
	l.icons.RememberSource(iconFile, info.ModTime(), hash)
	return hash, nil
}

func validateAppBundlePath(target string) (string, error) {
	clean := filepath.Clean(strings.TrimSpace(target))
	if !filepath.IsAbs(clean) || !strings.HasSuffix(clean, ".app") {
		return "", fmt.Errorf("%w: %q", ErrInvalidAppTarget, target)
	}
	info, err := os.Stat(clean)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("%w: %q", ErrInvalidAppTarget, target)
	}
	return clean, nil
}

func resolveIconPath(resourcesDir, iconName string) string {
	candidates := []string{iconName}
	if filepath.Ext(iconName) == "" {
		candidates = append(candidates, iconName+".icns", iconName+".png")
	}
	for _, cand := range candidates {
		full := filepath.Join(resourcesDir, cand)
		if info, err := os.Stat(full); err == nil && !info.IsDir() {
			return full
		}
	}
	return ""
}

func parsePlistTopDict(data []byte) map[string]string {
	res := make(map[string]string)
	dec := xml.NewDecoder(bytes.NewReader(data))
	depth := 0
	var currentKey string

	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "dict":
				depth++
			case "key":
				if depth == 1 {
					var k string
					if dec.DecodeElement(&k, &t) == nil {
						currentKey = k
					}
				}
			case "string":
				if depth == 1 && currentKey != "" {
					var v string
					if dec.DecodeElement(&v, &t) == nil {
						res[currentKey] = v
					}
					currentKey = ""
				}
			default:
				if depth == 1 && currentKey != "" {
					currentKey = ""
				}
			}
		case xml.EndElement:
			if t.Name.Local == "dict" && depth > 0 {
				depth--
			}
		}
	}
	return res
}

func readFileInDirRoot(dir, name string) ([]byte, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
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
