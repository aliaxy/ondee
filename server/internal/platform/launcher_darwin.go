//go:build darwin

package platform

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

const (
	procPidPathMaxSize = 4096
	darwinIconSize     = 64
)

const jxaBatchIconScript = `ObjC.import("AppKit");
ObjC.import("Foundation");

function run(argv) {
  if (!argv || argv.length < 2) return;
  var manifestPath = argv[0];
  var outDir = argv[1];
  var raw = $.NSString.stringWithContentsOfFileEncodingError(manifestPath, $.NSUTF8StringEncoding, null);
  if (!raw) return;
  var paths = JSON.parse(ObjC.unwrap(raw));
  var ws = $.NSWorkspace.sharedWorkspace;
  for (var i = 0; i < paths.length; i++) {
    try {
      var img = ws.iconForFile(paths[i]);
      if (!img) continue;
      img.setSize($.NSMakeSize(64, 64));
      var rep = $.NSBitmapImageRep.alloc.initWithBitmapDataPlanesPixelsWidePixelsHighBitsPerSampleSamplesPerPixelHasAlphaIsPlanarColorSpaceNameBytesPerRowBitsPerPixel(
        null, 64, 64, 8, 4, true, false, $.NSCalibratedRGBColorSpace, 0, 0
      );
      $.NSGraphicsContext.saveGraphicsState;
      $.NSGraphicsContext.setCurrentContext($.NSGraphicsContext.graphicsContextWithBitmapImageRep(rep));
      img.drawInRectFromRectOperationFraction($.NSMakeRect(0, 0, 64, 64), $.NSZeroRect, $.NSCompositingOperationSourceOver, 1.0);
      $.NSGraphicsContext.restoreGraphicsState;
      var pngData = rep.representationUsingTypeProperties($.NSBitmapImageFileTypePNG, $());
      if (pngData) {
        pngData.writeToFileAtomically(outDir + "/" + i + ".png", true);
      }
    } catch (e) {}
  }
}
`

// ErrInvalidAppTarget indicates a launcher target is not a valid local .app bundle.
var ErrInvalidAppTarget = errors.New("invalid macOS application target")

type darwinLauncher struct {
	icons  *IconCache
	logger *slog.Logger
	system SystemController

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

	type pendingApp struct {
		app      AppInfo
		iconFile string
		modTime  time.Time
		needWS   bool
	}
	var scanned []pendingApp

	for _, dir := range dirs {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		for _, appPath := range collectAppBundles(dir) {
			if _, dup := seenPaths[appPath]; dup {
				continue
			}
			seenPaths[appPath] = struct{}{}

			label, iconFile := l.readAppMetadata(ctx, appPath)
			if label == "" {
				label = strings.TrimSuffix(filepath.Base(appPath), ".app")
			}

			var iconHash string
			needWS := false
			modTime := bundleIconModTime(appPath, iconFile)

			switch {
			case iconFile != "" && strings.EqualFold(filepath.Ext(iconFile), ".png"):
				if h, err := l.extractIconFile(ctx, iconFile); err == nil {
					iconHash = h
				}
			default:
				if h, ok := l.icons.LookupSource(wsCacheKey(appPath), modTime); ok {
					iconHash = h
				} else {
					needWS = true
				}
			}

			baseID := slugifyAppID(label)
			usedIDs[baseID]++
			id := baseID
			if usedIDs[baseID] > 1 {
				id = fmt.Sprintf("%s-%d", baseID, usedIDs[baseID])
			}

			scanned = append(scanned, pendingApp{
				app: AppInfo{
					ID:       id,
					Label:    label,
					Target:   appPath,
					IconHash: iconHash,
				},
				iconFile: iconFile,
				modTime:  modTime,
				needWS:   needWS,
			})
		}
	}

	var batchIndices []int
	var batchPaths []string
	for i := range scanned {
		if scanned[i].needWS {
			batchIndices = append(batchIndices, i)
			batchPaths = append(batchPaths, scanned[i].app.Target)
		}
	}

	if len(batchPaths) > 0 {
		rendered := l.renderWorkspaceIcons(ctx, batchPaths)
		for pos, idx := range batchIndices {
			if pngBytes, ok := rendered[pos]; ok && len(pngBytes) > 0 {
				if h, err := l.icons.PutPNG(pngBytes); err == nil {
					l.icons.RememberSource(wsCacheKey(scanned[idx].app.Target), scanned[idx].modTime, h)
					scanned[idx].app.IconHash = h
					continue
				}
			}
			if scanned[idx].iconFile != "" {
				if h, err := l.extractIconFile(ctx, scanned[idx].iconFile); err == nil {
					scanned[idx].app.IconHash = h
				}
			}
		}
	}

	apps := make([]AppInfo, len(scanned))
	for i := range scanned {
		apps[i] = scanned[i].app
	}
	slices.SortFunc(apps, func(a, b AppInfo) int {
		return cmp.Compare(strings.ToLower(a.Label), strings.ToLower(b.Label))
	})
	return apps, nil
}

// collectAppBundles returns *.app bundles at depth 0 and depth 1 (e.g. Utilities/),
// without descending into .app bundle internals or hidden folders.
func collectAppBundles(rootDir string) []string {
	entries, err := os.ReadDir(rootDir)
	if err != nil {
		return nil
	}
	var bundles []string
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		fullPath := filepath.Join(rootDir, name)
		if strings.HasSuffix(name, ".app") {
			bundles = append(bundles, fullPath)
			continue
		}
		if !entry.IsDir() {
			continue
		}
		subEntries, subErr := os.ReadDir(fullPath)
		if subErr != nil {
			continue
		}
		for _, sub := range subEntries {
			subName := sub.Name()
			if strings.HasPrefix(subName, ".") || !strings.HasSuffix(subName, ".app") {
				continue
			}
			bundles = append(bundles, filepath.Join(fullPath, subName))
		}
	}
	return bundles
}

func (l *darwinLauncher) ExtractIcon(ctx context.Context, target string) (string, error) {
	clean, err := validateAppBundlePath(target)
	if err != nil {
		return "", err
	}
	_, iconFile := l.readAppMetadata(ctx, clean)
	if iconFile != "" && strings.EqualFold(filepath.Ext(iconFile), ".png") {
		return l.extractIconFile(ctx, iconFile)
	}

	modTime := bundleIconModTime(clean, iconFile)
	if h, ok := l.icons.LookupSource(wsCacheKey(clean), modTime); ok {
		return h, nil
	}
	rendered := l.renderWorkspaceIcons(ctx, []string{clean})
	if pngBytes, ok := rendered[0]; ok && len(pngBytes) > 0 {
		if h, putErr := l.icons.PutPNG(pngBytes); putErr == nil {
			l.icons.RememberSource(wsCacheKey(clean), modTime, h)
			return h, nil
		}
	}
	if iconFile == "" {
		return "", ErrIconNotFound
	}
	return l.extractIconFile(ctx, iconFile)
}

func (l *darwinLauncher) renderWorkspaceIcons(ctx context.Context, appPaths []string) map[int][]byte {
	result := make(map[int][]byte, len(appPaths))
	if len(appPaths) == 0 {
		return result
	}

	tmpDir, err := os.MkdirTemp("", "ondee-ws-icons-*")
	if err != nil {
		return result
	}
	defer os.RemoveAll(tmpDir)

	manifestBytes, err := json.Marshal(appPaths)
	if err != nil {
		return result
	}
	scriptPath := filepath.Join(tmpDir, "render.js")
	manifestPath := filepath.Join(tmpDir, "apps.json")
	if err := os.WriteFile(scriptPath, []byte(jxaBatchIconScript), 0o600); err != nil {
		return result
	}
	if err := os.WriteFile(manifestPath, manifestBytes, 0o600); err != nil {
		return result
	}

	cmd := exec.CommandContext(ctx, "/usr/bin/osascript", "-l", "JavaScript", scriptPath, manifestPath, tmpDir)
	if out, runErr := cmd.CombinedOutput(); runErr != nil {
		if l.logger != nil {
			l.logger.Debug("NSWorkspace icon render failed, falling back to sips", "err", runErr, "out", strings.TrimSpace(string(out)))
		}
		return result
	}

	for i := range appPaths {
		name := strconv.Itoa(i) + ".png"
		if raw, readErr := readFileInDirRoot(tmpDir, name); readErr == nil && len(raw) > 0 {
			result[i] = raw
		}
	}
	return result
}

func wsCacheKey(appPath string) string {
	return "nsworkspace:" + appPath
}

func bundleIconModTime(appPath, iconFile string) time.Time {
	candidates := []string{
		appPath,
		filepath.Join(appPath, "Contents", "Info.plist"),
		filepath.Join(appPath, "Contents", "Resources", "Assets.car"),
	}
	if iconFile != "" {
		candidates = append(candidates, iconFile)
	}
	var latest time.Time
	for _, p := range candidates {
		if info, err := os.Stat(p); err == nil && info.ModTime().After(latest) {
			latest = info.ModTime()
		}
	}
	return latest
}

func (l *darwinLauncher) LaunchOrFocus(ctx context.Context, target string) (LaunchMode, error) {
	return l.LaunchAction(ctx, "app", target)
}

func (l *darwinLauncher) LaunchAction(ctx context.Context, kind, target string) (LaunchMode, error) {
	switch strings.TrimSpace(kind) {
	case "", "app":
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
	case "url":
		u, err := ValidateURLTarget(target)
		if err != nil {
			return "", err
		}
		cmd := exec.CommandContext(ctx, "/usr/bin/open", u)
		if out, err := cmd.CombinedOutput(); err != nil {
			return "", fmt.Errorf("open url failed: %w (%s)", err, strings.TrimSpace(string(out)))
		}
		return LaunchModeLaunched, nil
	case "folder":
		dir, err := ValidateFolderTarget(target)
		if err != nil {
			return "", err
		}
		cmd := exec.CommandContext(ctx, "/usr/bin/open", dir)
		if out, err := cmd.CombinedOutput(); err != nil {
			return "", fmt.Errorf("open folder failed: %w (%s)", err, strings.TrimSpace(string(out)))
		}
		return LaunchModeLaunched, nil
	case "command":
		cmdStr, err := ValidateCommandTarget(target)
		if err != nil {
			return "", err
		}
		//nolint:noctx // detached user-configured local desktop command outlives HTTP request context
		cmd := exec.Command("/bin/sh", "-c", cmdStr)
		if err := cmd.Start(); err != nil {
			return "", fmt.Errorf("start command failed: %w", err)
		}
		go func() {
			_ = cmd.Wait()
		}()
		return LaunchModeLaunched, nil
	case "system":
		sys := l.system
		if sys == nil {
			sys = newDarwinSystemController(l.logger)
		}
		if err := sys.ExecuteSystemAction(ctx, target); err != nil {
			return "", err
		}
		return LaunchModeExecuted, nil
	default:
		return "", fmt.Errorf("%w: unsupported action kind %q", ErrInvalidActionTarget, kind)
	}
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
