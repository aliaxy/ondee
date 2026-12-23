//go:build windows

package platform

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/aliaxy/ondee/server/internal/platform/winsys"
)

const (
	winIconSize         = 64
	startMenuMaxDepth   = 4
	programDirsMaxDepth = 2
	maxScannedApps      = 400
	maxLnkFileBytes     = 1 << 20
	gwlExStyle          = -20
	gwOwner             = 4
	wsExToolWindow      = 0x00000080
	dwmwaCloaked        = 14
	swShowNormal        = 1
	swRestore           = 9
	asfwAny             = 0xFFFFFFFF
	shgfiIcon           = 0x00000100
	shgfiLargeIcon      = 0x00000000
	dibRGBColors        = 0
	biRGB               = 0
	shellExecuteSuccess = 32
)

// ErrInvalidAppTarget indicates a launcher target is not a valid local .exe or .lnk file.
var ErrInvalidAppTarget = errors.New("invalid Windows application target")

var (
	modKernel32Launch  = windows.NewLazySystemDLL("kernel32.dll")
	procExpandEnvStrsW = modKernel32Launch.NewProc("ExpandEnvironmentStringsW")

	modUser32Launch          = windows.NewLazySystemDLL("user32.dll")
	procPrivateExtractIconsW = modUser32Launch.NewProc("PrivateExtractIconsW")
	procGetIconInfo          = modUser32Launch.NewProc("GetIconInfo")
	procDestroyIcon          = modUser32Launch.NewProc("DestroyIcon")
	procGetDC                = modUser32Launch.NewProc("GetDC")
	procReleaseDC            = modUser32Launch.NewProc("ReleaseDC")
	procEnumWindows          = modUser32Launch.NewProc("EnumWindows")
	procIsWindowVisible      = modUser32Launch.NewProc("IsWindowVisible")
	procIsIconic             = modUser32Launch.NewProc("IsIconic")
	procGetWindow            = modUser32Launch.NewProc("GetWindow")
	procGetWindowLongPtrW    = modUser32Launch.NewProc("GetWindowLongPtrW")
	procGetWindowThreadPID   = modUser32Launch.NewProc("GetWindowThreadProcessId")
	procGetForegroundWindow  = modUser32Launch.NewProc("GetForegroundWindow")
	procAttachThreadInput    = modUser32Launch.NewProc("AttachThreadInput")
	procShowWindow           = modUser32Launch.NewProc("ShowWindow")
	procBringWindowToTop     = modUser32Launch.NewProc("BringWindowToTop")
	procSetForegroundWindow  = modUser32Launch.NewProc("SetForegroundWindow")
	procSetActiveWindow      = modUser32Launch.NewProc("SetActiveWindow")
	procSwitchToThisWindow   = modUser32Launch.NewProc("SwitchToThisWindow")
	procAllowSetForeground   = modUser32Launch.NewProc("AllowSetForegroundWindow")

	modDwmAPILaunch           = windows.NewLazySystemDLL("dwmapi.dll")
	procDwmGetWindowAttribute = modDwmAPILaunch.NewProc("DwmGetWindowAttribute")

	modGDI32Launch   = windows.NewLazySystemDLL("gdi32.dll")
	procGetObjectW   = modGDI32Launch.NewProc("GetObjectW")
	procGetDIBits    = modGDI32Launch.NewProc("GetDIBits")
	procDeleteObject = modGDI32Launch.NewProc("DeleteObject")

	modShell32Launch   = windows.NewLazySystemDLL("shell32.dll")
	procExtractIconExW = modShell32Launch.NewProc("ExtractIconExW")
	procSHGetFileInfoW = modShell32Launch.NewProc("SHGetFileInfoW")
	procShellExecuteW  = modShell32Launch.NewProc("ShellExecuteW")
)

type winIconInfo struct {
	FIcon    int32
	XHotspot uint32
	YHotspot uint32
	_        uint32
	HbmMask  uintptr
	HbmColor uintptr
}

type winBitmap struct {
	BmType       int32
	BmWidth      int32
	BmHeight     int32
	BmWidthBytes int32
	BmPlanes     uint16
	BmBitsPixel  uint16
	_            uint32
	BmBits       uintptr
}

type bitmapInfoHeader struct {
	BiSize          uint32
	BiWidth         int32
	BiHeight        int32
	BiPlanes        uint16
	BiBitCount      uint16
	BiCompression   uint32
	BiSizeImage     uint32
	BiXPelsPerMeter int32
	BiYPelsPerMeter int32
	BiClrUsed       uint32
	BiClrImportant  uint32
}

type bitmapInfo1Bpp struct {
	Header bitmapInfoHeader
	Colors [2]uint32
}

type shFileInfoW struct {
	HIcon         uintptr
	IIcon         int32
	DwAttributes  uint32
	SzDisplayName [260]uint16
	SzTypeName    [80]uint16
}

// Compile-time Win32 amd64 ABI layout assertions.
var (
	_ [32]byte  = [unsafe.Sizeof(winIconInfo{})]byte{}
	_ [32]byte  = [unsafe.Sizeof(winBitmap{})]byte{}
	_ [40]byte  = [unsafe.Sizeof(bitmapInfoHeader{})]byte{}
	_ [48]byte  = [unsafe.Sizeof(bitmapInfo1Bpp{})]byte{}
	_ [696]byte = [unsafe.Sizeof(shFileInfoW{})]byte{}
)

type enumWindowSearch struct {
	targetExeLower string
	bestNormal     uintptr
	bestOwned      uintptr
	bestTool       uintptr
}

var (
	enumWinMu     sync.Mutex
	enumWinOnce   sync.Once
	enumWinCB     uintptr
	enumWinActive *enumWindowSearch
)

func getEnumWindowsCallback() uintptr {
	enumWinOnce.Do(func() {
		enumWinCB = syscall.NewCallback(enumWindowsProc)
	})
	return enumWinCB
}

func enumWindowsProc(hwnd, _ uintptr) uintptr {
	st := enumWinActive
	if st == nil {
		return 0
	}
	if r, _, _ := procIsWindowVisible.Call(hwnd); r == 0 {
		return 1
	}
	if isWindowCloaked(hwnd) {
		return 1
	}

	var pid uint32
	_, _, _ = procGetWindowThreadPID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return 1
	}
	exePath, ok := queryProcessExePath(pid)
	if !ok || strings.ToLower(filepath.Clean(exePath)) != st.targetExeLower {
		return 1
	}

	exStyleIdx := gwlExStyle
	exStyle, _, _ := procGetWindowLongPtrW.Call(hwnd, uintptr(exStyleIdx))
	if exStyle&wsExToolWindow != 0 {
		if st.bestTool == 0 {
			st.bestTool = hwnd
		}
		return 1
	}

	if owner, _, _ := procGetWindow.Call(hwnd, uintptr(gwOwner)); owner != 0 {
		if st.bestOwned == 0 {
			st.bestOwned = hwnd
		}
		return 1
	}

	st.bestNormal = hwnd
	return 0 // stop enumerating once an unowned normal visible window is found
}

func isWindowCloaked(hwnd uintptr) bool {
	if procDwmGetWindowAttribute.Find() != nil {
		return false
	}
	var cloaked uint32
	hr, _, _ := procDwmGetWindowAttribute.Call(
		hwnd,
		uintptr(dwmwaCloaked),
		uintptr(unsafe.Pointer(&cloaked)),
		unsafe.Sizeof(cloaked),
	)
	return hr == 0 && cloaked != 0
}

type windowsLauncher struct {
	icons  *IconCache
	logger *slog.Logger
	system SystemController
}

func newWindowsLauncher(icons *IconCache, logger *slog.Logger) *windowsLauncher {
	return &windowsLauncher{
		icons:  icons,
		logger: logger,
	}
}

type winAppScanner struct {
	l           *windowsLauncher
	seenTargets map[string]struct{}
	seenExes    map[string]struct{}
	apps        []AppInfo
}

func (s *winAppScanner) add(label, target, exePath, iconPath string, iconIndex int32) {
	if len(s.apps) >= maxScannedApps {
		return
	}
	label = strings.TrimSpace(label)
	target = filepath.Clean(strings.TrimSpace(target))
	exePath = filepath.Clean(strings.TrimSpace(exePath))
	if label == "" || target == "" || exePath == "" || !isRegularFile(exePath) {
		return
	}
	targetKey := strings.ToLower(target)
	exeKey := strings.ToLower(exePath)
	if _, dup := s.seenTargets[targetKey]; dup {
		return
	}
	if _, dup := s.seenExes[exeKey]; dup {
		return
	}
	s.seenTargets[targetKey] = struct{}{}
	s.seenExes[exeKey] = struct{}{}

	var iconHash string
	if iconPath != "" {
		if h, err := s.l.extractAndCacheIcon(iconPath, iconIndex); err == nil {
			iconHash = h
		}
	}
	if iconHash == "" && !strings.EqualFold(iconPath, exePath) {
		if h, err := s.l.extractAndCacheIcon(exePath, 0); err == nil {
			iconHash = h
		}
	}

	s.apps = append(s.apps, AppInfo{
		Label:    label,
		Target:   target,
		IconHash: iconHash,
	})
}

func (l *windowsLauncher) ScanApps(ctx context.Context) ([]AppInfo, error) {
	sc := &winAppScanner{
		l:           l,
		seenTargets: make(map[string]struct{}),
		seenExes:    make(map[string]struct{}),
	}

	// Priority 1: Start Menu shortcuts (cleanest display labels and icon references).
	if err := sc.scanStartMenu(ctx); err != nil {
		return nil, err
	}
	// Priority 2: Registry App Paths (covers apps without Start Menu shortcuts).
	sc.scanRegistryAppPaths(ctx)
	// Priority 3: Registry Uninstall keys (DisplayIcon / InstallLocation).
	sc.scanRegistryUninstall(ctx)
	// Priority 4: Shallow Program Files / LocalAppData\Programs scan.
	sc.scanProgramDirs(ctx)

	apps := sc.apps
	slices.SortFunc(apps, func(a, b AppInfo) int {
		return cmp.Compare(strings.ToLower(a.Label), strings.ToLower(b.Label))
	})

	usedIDs := make(map[string]int, len(apps))
	for i := range apps {
		baseID := slugifyAppID(apps[i].Label)
		usedIDs[baseID]++
		if usedIDs[baseID] == 1 {
			apps[i].ID = baseID
		} else {
			apps[i].ID = fmt.Sprintf("%s-%d", baseID, usedIDs[baseID])
		}
	}
	return apps, nil
}

func (s *winAppScanner) scanStartMenu(ctx context.Context) error {
	var dirs []string
	for _, folderID := range []*windows.KNOWNFOLDERID{windows.FOLDERID_CommonPrograms, windows.FOLDERID_Programs} {
		if dir, err := windows.KnownFolderPath(folderID, 0); err == nil && strings.TrimSpace(dir) != "" {
			dirs = append(dirs, dir)
		}
	}

	for _, rootDir := range dirs {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !isExistingDir(rootDir) {
			continue
		}

		rootClean := filepath.Clean(rootDir)
		_ = filepath.WalkDir(rootClean, func(p string, d fs.DirEntry, walkErr error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if walkErr != nil {
				//nolint:nilerr // skip unreadable Start Menu entries and continue scanning
				return nil
			}
			if d.IsDir() {
				if relativeDepth(rootClean, p) > startMenuMaxDepth {
					return filepath.SkipDir
				}
				return nil
			}

			ext := strings.ToLower(filepath.Ext(d.Name()))
			if ext != ".lnk" && ext != ".exe" {
				return nil
			}

			label := strings.TrimSpace(strings.TrimSuffix(d.Name(), filepath.Ext(d.Name())))
			var (
				target    string
				exePath   string
				iconPath  string
				iconIndex int32
			)

			if ext == ".lnk" {
				resolved, ok := parseAndResolveLnkFile(p)
				if !ok || resolved.ExePath == "" {
					return nil
				}
				exePath = filepath.Clean(resolved.ExePath)
				if winsys.ShouldSkipStartMenuApp(label, exePath) || !isRegularFile(exePath) {
					return nil
				}
				if resolved.HasArgs {
					target = filepath.Clean(p)
				} else {
					target = exePath
				}
				iconPath = resolved.IconPath
				iconIndex = resolved.IconIndex
			} else {
				exePath = filepath.Clean(p)
				if winsys.ShouldSkipStartMenuApp(label, exePath) {
					return nil
				}
				target = exePath
				iconPath = exePath
			}

			s.add(label, target, exePath, iconPath, iconIndex)
			return nil
		})
	}
	return nil
}

func (s *winAppScanner) scanRegistryAppPaths(ctx context.Context) {
	roots := []registry.Key{registry.LOCAL_MACHINE, registry.CURRENT_USER}
	const subKey = `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths`
	for _, root := range roots {
		if ctx.Err() != nil {
			return
		}
		k, err := registry.OpenKey(root, subKey, registry.READ)
		if err != nil {
			continue
		}
		names, _ := k.ReadSubKeyNames(-1)
		_ = k.Close()
		for _, name := range names {
			if ctx.Err() != nil || len(s.apps) >= maxScannedApps {
				return
			}
			sk, err := registry.OpenKey(root, subKey+`\`+name, registry.READ)
			if err != nil {
				continue
			}
			raw, _, err := sk.GetStringValue("")
			_ = sk.Close()
			if err != nil || strings.TrimSpace(raw) == "" {
				continue
			}
			exe := winsys.ExtractExeFromCommand(expandWindowsEnv(raw))
			if exe == "" || !isRegularFile(exe) {
				continue
			}
			label := strings.TrimSuffix(filepath.Base(name), filepath.Ext(name))
			if label == "" {
				label = strings.TrimSuffix(filepath.Base(exe), filepath.Ext(exe))
			}
			if winsys.ShouldSkipProgramExe(label, exe) {
				continue
			}
			s.add(label, exe, exe, exe, 0)
		}
	}
}

func (s *winAppScanner) scanRegistryUninstall(ctx context.Context) {
	type regLoc struct {
		root registry.Key
		path string
	}
	locs := []regLoc{
		{registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`},
		{registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall`},
		{registry.CURRENT_USER, `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`},
	}
	for _, loc := range locs {
		if ctx.Err() != nil {
			return
		}
		k, err := registry.OpenKey(loc.root, loc.path, registry.READ)
		if err != nil {
			continue
		}
		names, _ := k.ReadSubKeyNames(-1)
		_ = k.Close()
		for _, name := range names {
			if ctx.Err() != nil || len(s.apps) >= maxScannedApps {
				return
			}
			s.inspectUninstallKey(loc.root, loc.path+`\`+name)
		}
	}
}

func (s *winAppScanner) inspectUninstallKey(root registry.Key, keyPath string) {
	sk, err := registry.OpenKey(root, keyPath, registry.READ)
	if err != nil {
		return
	}
	defer func() {
		_ = sk.Close()
	}()

	if sysComp, _, err := sk.GetIntegerValue("SystemComponent"); err == nil && sysComp == 1 {
		return
	}
	if parent, _, err := sk.GetStringValue("ParentKeyName"); err == nil && strings.TrimSpace(parent) != "" {
		return
	}
	displayName, _, err := sk.GetStringValue("DisplayName")
	if err != nil || strings.TrimSpace(displayName) == "" {
		return
	}
	displayName = strings.TrimSpace(displayName)

	var (
		exePath   string
		iconPath  string
		iconIndex int32
	)
	if rawIcon, _, err := sk.GetStringValue("DisplayIcon"); err == nil && strings.TrimSpace(rawIcon) != "" {
		p, idx := winsys.ParseDisplayIconPath(expandWindowsEnv(rawIcon))
		if p != "" && isRegularFile(p) {
			iconPath = p
			iconIndex = idx
			if strings.EqualFold(filepath.Ext(p), ".exe") {
				exePath = p
			}
		}
	}
	if exePath == "" {
		if instDir, _, err := sk.GetStringValue("InstallLocation"); err == nil {
			instDir = strings.Trim(expandWindowsEnv(strings.TrimSpace(instDir)), `"'`)
			if isExistingDir(instDir) {
				exePath = findBestExeInDir(instDir, displayName)
			}
		}
	}
	if exePath == "" || winsys.ShouldSkipProgramExe(displayName, exePath) {
		return
	}
	if iconPath == "" {
		iconPath = exePath
	}
	s.add(displayName, exePath, exePath, iconPath, iconIndex)
}

func (s *winAppScanner) scanProgramDirs(ctx context.Context) {
	var roots []string
	for _, envName := range []string{"ProgramFiles", "ProgramFiles(x86)"} {
		if d := strings.TrimSpace(os.Getenv(envName)); d != "" && isExistingDir(d) {
			roots = append(roots, filepath.Clean(d))
		}
	}
	if localApp := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); localApp != "" {
		progDir := filepath.Join(localApp, "Programs")
		if isExistingDir(progDir) {
			roots = append(roots, filepath.Clean(progDir))
		}
	}

	seenRoots := make(map[string]struct{}, len(roots))
	for _, rootDir := range roots {
		if ctx.Err() != nil || len(s.apps) >= maxScannedApps {
			return
		}
		rk := strings.ToLower(rootDir)
		if _, dup := seenRoots[rk]; dup {
			continue
		}
		seenRoots[rk] = struct{}{}

		entries, err := os.ReadDir(rootDir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if ctx.Err() != nil || len(s.apps) >= maxScannedApps {
				return
			}
			if !entry.IsDir() {
				continue
			}
			dirName := entry.Name()
			if shouldSkipProgramDir(dirName) {
				continue
			}
			subDir := filepath.Join(rootDir, dirName)
			if exe := findBestExeInDir(subDir, dirName); exe != "" {
				label := strings.TrimSuffix(filepath.Base(exe), filepath.Ext(exe))
				if len(dirName) >= len(label) && !strings.EqualFold(dirName, "bin") {
					label = dirName
				}
				if !winsys.ShouldSkipProgramExe(label, exe) {
					s.add(label, exe, exe, exe, 0)
				}
			}
		}
	}
}

func shouldSkipProgramDir(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	switch lower {
	case "common files", "windowsapps", "windows defender", "windows mail",
		"windows media player", "windows nt", "windows photo viewer",
		"windows portable devices", "windows sidebar", "internet explorer",
		"reference assemblies", "msbuild", "dotnet", "microsoft.net",
		"uninstall information", "modifiablewindowsapps", "package cache":
		return true
	}
	return strings.HasPrefix(lower, ".")
}

// findBestExeInDir looks at depth 1 (and direct `bin`/`app` child dirs up to depth 2)
// inside an application directory to locate its primary executable.
func findBestExeInDir(dir, hintName string) string {
	hintLower := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(hintName), " ", ""))
	var best string
	bestScore := -1

	inspectDir := func(d string, depth int) {
		entries, err := os.ReadDir(d)
		if err != nil {
			return
		}
		for _, e := range entries {
			if e.IsDir() {
				if depth < programDirsMaxDepth {
					lowerSub := strings.ToLower(e.Name())
					if lowerSub == "bin" || lowerSub == "app" || strings.HasPrefix(lowerSub, "app-") {
						entries2, err2 := os.ReadDir(filepath.Join(d, e.Name()))
						if err2 == nil {
							for _, e2 := range entries2 {
								if e2.IsDir() || !strings.EqualFold(filepath.Ext(e2.Name()), ".exe") {
									continue
								}
								cand := filepath.Join(d, e.Name(), e2.Name())
								stem := strings.TrimSuffix(e2.Name(), filepath.Ext(e2.Name()))
								if winsys.ShouldSkipProgramExe(stem, cand) {
									continue
								}
								score := scoreExeCandidate(stem, hintLower, depth+1)
								if score > bestScore {
									bestScore = score
									best = cand
								}
							}
						}
					}
				}
				continue
			}
			if !strings.EqualFold(filepath.Ext(e.Name()), ".exe") {
				continue
			}
			cand := filepath.Join(d, e.Name())
			stem := strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
			if winsys.ShouldSkipProgramExe(stem, cand) {
				continue
			}
			score := scoreExeCandidate(stem, hintLower, depth)
			if score > bestScore {
				bestScore = score
				best = cand
			}
		}
	}

	inspectDir(dir, 1)
	return best
}

func scoreExeCandidate(stem, hintLower string, depth int) int {
	s := strings.ToLower(strings.ReplaceAll(stem, " ", ""))
	score := 10 - depth*2
	if hintLower != "" {
		switch {
		case s == hintLower:
			score += 50
		case strings.Contains(hintLower, s) || strings.Contains(s, hintLower):
			score += 25
		}
	}
	return score
}

func (l *windowsLauncher) ExtractIcon(ctx context.Context, target string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	clean, err := validateWindowsTarget(target)
	if err != nil {
		return "", err
	}

	if strings.EqualFold(filepath.Ext(clean), ".lnk") {
		if resolved, ok := parseAndResolveLnkFile(clean); ok {
			if resolved.IconPath != "" {
				if h, err := l.extractAndCacheIcon(resolved.IconPath, resolved.IconIndex); err == nil {
					return h, nil
				}
			}
			if resolved.ExePath != "" {
				if h, err := l.extractAndCacheIcon(resolved.ExePath, 0); err == nil {
					return h, nil
				}
			}
		}
	}
	return l.extractAndCacheIcon(clean, 0)
}

func (l *windowsLauncher) LaunchOrFocus(ctx context.Context, target string) (LaunchMode, error) {
	return l.LaunchAction(ctx, "app", target)
}

func (l *windowsLauncher) LaunchAction(ctx context.Context, kind, target string) (LaunchMode, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	switch strings.TrimSpace(kind) {
	case "", "app":
		return l.launchApp(target)
	case "url":
		u, err := ValidateURLTarget(target)
		if err != nil {
			return "", err
		}
		if err := shellExecuteOpen(u, ""); err != nil {
			return "", err
		}
		return LaunchModeLaunched, nil
	case "folder":
		dir, err := ValidateFolderTarget(target)
		if err != nil {
			return "", err
		}
		if err := shellExecuteOpen(dir, dir); err != nil {
			return "", err
		}
		return LaunchModeLaunched, nil
	case "command":
		cmdStr, err := ValidateCommandTarget(target)
		if err != nil {
			return "", err
		}
		//nolint:noctx // detached user-configured local desktop command outlives HTTP request context
		cmd := exec.Command("cmd.exe", "/C", cmdStr)
		cmd.SysProcAttr = &syscall.SysProcAttr{
			HideWindow:    true,
			CreationFlags: 0x08000000, // CREATE_NO_WINDOW
		}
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
			sys = newWindowsSystemController(l.logger)
		}
		if err := sys.ExecuteSystemAction(ctx, target); err != nil {
			return "", err
		}
		return LaunchModeExecuted, nil
	default:
		return "", fmt.Errorf("%w: unsupported action kind %q", ErrInvalidActionTarget, kind)
	}
}

func (l *windowsLauncher) launchApp(target string) (LaunchMode, error) {
	clean, err := validateWindowsTarget(target)
	if err != nil {
		return "", err
	}

	focusExe := clean
	workDir := filepath.Dir(clean)
	tryFocus := true

	if strings.EqualFold(filepath.Ext(clean), ".lnk") {
		if resolved, ok := parseAndResolveLnkFile(clean); ok {
			if resolved.WorkingDir != "" {
				workDir = resolved.WorkingDir
			}
			if resolved.HasArgs || resolved.ExePath == "" {
				// Shortcuts with explicit arguments (e.g. PWAs, terminal profiles) launch via ShellExecuteW.
				tryFocus = false
			} else {
				focusExe = filepath.Clean(resolved.ExePath)
			}
		} else {
			tryFocus = false
		}
	}

	if tryFocus && focusRunningExecutable(focusExe) {
		return LaunchModeFocused, nil
	}

	if err := shellExecuteOpen(clean, workDir); err != nil {
		return "", err
	}
	return LaunchModeLaunched, nil
}

func (l *windowsLauncher) extractAndCacheIcon(sourcePath string, iconIndex int32) (string, error) {
	clean := filepath.Clean(strings.TrimSpace(sourcePath))
	if clean == "" {
		return "", ErrIconNotFound
	}
	info, err := os.Stat(clean)
	if err != nil || info.IsDir() {
		return "", ErrIconNotFound
	}

	cacheKey := fmt.Sprintf("%s#%d", strings.ToLower(clean), iconIndex)
	if h, ok := l.icons.LookupSource(cacheKey, info.ModTime()); ok {
		return h, nil
	}

	pngBytes, err := extractWinIconPNG(clean, iconIndex)
	if err != nil {
		return "", err
	}
	hash, err := l.icons.PutPNG(pngBytes)
	if err != nil {
		return "", err
	}
	l.icons.RememberSource(cacheKey, info.ModTime(), hash)
	return hash, nil
}

func extractWinIconPNG(path string, iconIndex int32) ([]byte, error) {
	hIcon := loadHIcon(path, iconIndex)
	if hIcon == 0 {
		return nil, ErrIconNotFound
	}
	defer func() {
		_, _, _ = procDestroyIcon.Call(hIcon)
	}()

	var iconInfo winIconInfo
	if r, _, _ := procGetIconInfo.Call(hIcon, uintptr(unsafe.Pointer(&iconInfo))); r == 0 {
		return nil, ErrIconNotFound
	}
	if iconInfo.HbmColor != 0 {
		defer func() {
			_, _, _ = procDeleteObject.Call(iconInfo.HbmColor)
		}()
	}
	if iconInfo.HbmMask != 0 {
		defer func() {
			_, _, _ = procDeleteObject.Call(iconInfo.HbmMask)
		}()
	}
	if iconInfo.HbmColor == 0 {
		return nil, ErrIconNotFound
	}

	var bm winBitmap
	if r, _, _ := procGetObjectW.Call(iconInfo.HbmColor, unsafe.Sizeof(bm), uintptr(unsafe.Pointer(&bm))); r == 0 {
		return nil, ErrIconNotFound
	}
	width := int(bm.BmWidth)
	height := int(bm.BmHeight)
	if width <= 0 || height <= 0 || width > 1024 || height > 1024 {
		return nil, ErrIconNotFound
	}

	hdc, _, _ := procGetDC.Call(0)
	if hdc == 0 {
		return nil, ErrIconNotFound
	}
	defer func() {
		_, _, _ = procReleaseDC.Call(0, hdc)
	}()

	colorHdr := bitmapInfoHeader{
		BiSize:        uint32(unsafe.Sizeof(bitmapInfoHeader{})),
		BiWidth:       int32(width),
		BiHeight:      int32(-height),
		BiPlanes:      1,
		BiBitCount:    32,
		BiCompression: biRGB,
	}
	colorBits := make([]byte, width*height*4)
	r, _, _ := procGetDIBits.Call(
		hdc,
		iconInfo.HbmColor,
		0,
		uintptr(height),
		uintptr(unsafe.Pointer(&colorBits[0])),
		uintptr(unsafe.Pointer(&colorHdr)),
		uintptr(dibRGBColors),
	)
	if r == 0 {
		return nil, ErrIconNotFound
	}

	var maskBits []byte
	if iconInfo.HbmMask != 0 {
		maskStride := ((width + 31) / 32) * 4
		maskBits = make([]byte, maskStride*height)
		maskInfo := bitmapInfo1Bpp{
			Header: bitmapInfoHeader{
				BiSize:        uint32(unsafe.Sizeof(bitmapInfoHeader{})),
				BiWidth:       int32(width),
				BiHeight:      int32(-height),
				BiPlanes:      1,
				BiBitCount:    1,
				BiCompression: biRGB,
			},
		}
		if mr, _, _ := procGetDIBits.Call(
			hdc,
			iconInfo.HbmMask,
			0,
			uintptr(height),
			uintptr(unsafe.Pointer(&maskBits[0])),
			uintptr(unsafe.Pointer(&maskInfo)),
			uintptr(dibRGBColors),
		); mr == 0 {
			maskBits = nil
		}
	}

	img, err := winsys.DecodeBGRAIcon(colorBits, maskBits, width, height)
	if err != nil {
		return nil, err
	}
	return winsys.EncodeResizedPNG(img, winIconSize)
}

func loadHIcon(path string, iconIndex int32) uintptr {
	pathPtr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0
	}

	// 1. Prefer PrivateExtractIconsW at exact 64x64 resolution.
	if procPrivateExtractIconsW.Find() == nil {
		var (
			hIcon  uintptr
			iconID uint32
		)
		idx := int(iconIndex)
		n, _, _ := procPrivateExtractIconsW.Call(
			uintptr(unsafe.Pointer(pathPtr)),
			uintptr(idx),
			uintptr(winIconSize),
			uintptr(winIconSize),
			uintptr(unsafe.Pointer(&hIcon)),
			uintptr(unsafe.Pointer(&iconID)),
			1,
			0,
		)
		if n > 0 && hIcon != 0 {
			return hIcon
		}
	}

	// 2. Fallback to ExtractIconExW (large icon).
	if procExtractIconExW.Find() == nil {
		var large uintptr
		idx := int(iconIndex)
		n, _, _ := procExtractIconExW.Call(
			uintptr(unsafe.Pointer(pathPtr)),
			uintptr(idx),
			uintptr(unsafe.Pointer(&large)),
			0,
			1,
		)
		if n > 0 && large != 0 {
			return large
		}
	}

	// 3. Fallback to SHGetFileInfoW for shell items or .lnk files.
	if procSHGetFileInfoW.Find() == nil {
		var sfi shFileInfoW
		r, _, _ := procSHGetFileInfoW.Call(
			uintptr(unsafe.Pointer(pathPtr)),
			0,
			uintptr(unsafe.Pointer(&sfi)),
			unsafe.Sizeof(sfi),
			uintptr(shgfiIcon|shgfiLargeIcon),
		)
		if r != 0 && sfi.HIcon != 0 {
			return sfi.HIcon
		}
	}
	return 0
}

func focusRunningExecutable(exePath string) bool {
	targetLower := strings.ToLower(filepath.Clean(exePath))
	if targetLower == "" {
		return false
	}

	enumWinMu.Lock()
	search := &enumWindowSearch{targetExeLower: targetLower}
	enumWinActive = search
	_, _, _ = procEnumWindows.Call(getEnumWindowsCallback(), 0)
	enumWinActive = nil
	enumWinMu.Unlock()

	hwnd := search.bestNormal
	if hwnd == 0 {
		hwnd = search.bestOwned
	}
	if hwnd == 0 {
		hwnd = search.bestTool
	}
	if hwnd == 0 {
		return false
	}

	activateWindow(hwnd)
	return true
}

func activateWindow(hwnd uintptr) {
	if r, _, _ := procIsIconic.Call(hwnd); r != 0 {
		_, _, _ = procShowWindow.Call(hwnd, uintptr(swRestore))
	}
	_, _, _ = procAllowSetForeground.Call(uintptr(asfwAny))
	_, _, _ = procBringWindowToTop.Call(hwnd)
	_, _, _ = procSetForegroundWindow.Call(hwnd)

	fg, _, _ := procGetForegroundWindow.Call()
	if fg == hwnd {
		return
	}

	curThread := uintptr(windows.GetCurrentThreadId())
	var fgThread uintptr
	if fg != 0 {
		fgThread, _, _ = procGetWindowThreadPID.Call(fg, 0)
	}
	targetThread, _, _ := procGetWindowThreadPID.Call(hwnd, 0)

	attachedFG := false
	if fgThread != 0 && fgThread != curThread {
		if r, _, _ := procAttachThreadInput.Call(curThread, fgThread, 1); r != 0 {
			attachedFG = true
		}
	}
	attachedTarget := false
	if targetThread != 0 && targetThread != curThread && targetThread != fgThread {
		if r, _, _ := procAttachThreadInput.Call(curThread, targetThread, 1); r != 0 {
			attachedTarget = true
		}
	}

	_, _, _ = procBringWindowToTop.Call(hwnd)
	_, _, _ = procSetForegroundWindow.Call(hwnd)
	if procSetActiveWindow.Find() == nil {
		_, _, _ = procSetActiveWindow.Call(hwnd)
	}

	if attachedTarget {
		_, _, _ = procAttachThreadInput.Call(curThread, targetThread, 0)
	}
	if attachedFG {
		_, _, _ = procAttachThreadInput.Call(curThread, fgThread, 0)
	}

	if fgNow, _, _ := procGetForegroundWindow.Call(); fgNow != hwnd && procSwitchToThisWindow.Find() == nil {
		_, _, _ = procSwitchToThisWindow.Call(hwnd, 1)
	}
}

func queryProcessExePath(pid uint32) (string, bool) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return "", false
	}
	defer func() {
		_ = windows.CloseHandle(h)
	}()

	var buf [windows.MAX_LONG_PATH]uint16
	size := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &size); err != nil || size == 0 {
		return "", false
	}
	return windows.UTF16ToString(buf[:size]), true
}

func shellExecuteOpen(target, workDir string) error {
	verbPtr, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	filePtr, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	var dirPtr uintptr
	if workDir != "" {
		if p, dirErr := windows.UTF16PtrFromString(workDir); dirErr == nil {
			dirPtr = uintptr(unsafe.Pointer(p))
		}
	}

	r, _, _ := procShellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(verbPtr)),
		uintptr(unsafe.Pointer(filePtr)),
		0,
		dirPtr,
		uintptr(swShowNormal),
	)
	if r <= shellExecuteSuccess {
		return fmt.Errorf("ShellExecuteW(%q) failed with code %d", target, r)
	}
	return nil
}

func parseAndResolveLnkFile(lnkPath string) (winsys.ResolvedLnk, bool) {
	raw, err := readBoundedFileInDir(filepath.Dir(lnkPath), filepath.Base(lnkPath), maxLnkFileBytes)
	if err != nil {
		return winsys.ResolvedLnk{}, false
	}
	info, err := winsys.ParseLnk(raw)
	if err != nil {
		return winsys.ResolvedLnk{}, false
	}
	return winsys.ResolveLnk(lnkPath, &info, expandWindowsEnv), true
}

func readBoundedFileInDir(dir, name string, maxBytes int64) ([]byte, error) {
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
	return io.ReadAll(io.LimitReader(f, maxBytes))
}

func expandWindowsEnv(s string) string {
	if !strings.Contains(s, "%") {
		return s
	}
	src, err := windows.UTF16PtrFromString(s)
	if err != nil {
		return s
	}
	n, _, _ := procExpandEnvStrsW.Call(uintptr(unsafe.Pointer(src)), 0, 0)
	if n == 0 || n > 32768 {
		return s
	}
	buf := make([]uint16, n)
	r, _, _ := procExpandEnvStrsW.Call(uintptr(unsafe.Pointer(src)), uintptr(unsafe.Pointer(&buf[0])), n)
	if r == 0 {
		return s
	}
	return windows.UTF16ToString(buf)
}

func validateWindowsTarget(target string) (string, error) {
	trimmed := strings.TrimSpace(target)
	if len(trimmed) >= 2 && ((trimmed[0] == '"' && trimmed[len(trimmed)-1] == '"') ||
		(trimmed[0] == '\'' && trimmed[len(trimmed)-1] == '\'')) {
		trimmed = strings.TrimSpace(trimmed[1 : len(trimmed)-1])
	}
	clean := filepath.Clean(trimmed)
	if !filepath.IsAbs(clean) {
		return "", fmt.Errorf("%w: %q", ErrInvalidAppTarget, target)
	}
	ext := strings.ToLower(filepath.Ext(clean))
	if ext != ".exe" && ext != ".lnk" {
		return "", fmt.Errorf("%w: %q", ErrInvalidAppTarget, target)
	}
	info, err := os.Stat(clean)
	if err != nil || info.IsDir() {
		return "", fmt.Errorf("%w: %q", ErrInvalidAppTarget, target)
	}
	return clean, nil
}

func relativeDepth(root, target string) int {
	rel, err := filepath.Rel(root, target)
	if err != nil || rel == "." {
		return 0
	}
	return strings.Count(rel, string(filepath.Separator)) + 1
}

func isExistingDir(path string) bool {
	//nolint:gosec // G703: local Windows installation directory probe from system roots/registry
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func isRegularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
