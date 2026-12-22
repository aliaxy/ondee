package winsys

import (
	"bytes"
	"encoding/binary"
	"errors"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
)

const (
	lnkHeaderSize         = 0x0000004C // 76 bytes
	lnkFlagHasIDList      = 1 << 0
	lnkFlagHasLinkInfo    = 1 << 1
	lnkFlagHasName        = 1 << 2
	lnkFlagHasRelPath     = 1 << 3
	lnkFlagHasWorkDir     = 1 << 4
	lnkFlagHasArgs        = 1 << 5
	lnkFlagHasIconLoc     = 1 << 6
	lnkFlagIsUnicode      = 1 << 7
	lnkInfoFlagLocalBase  = 1 << 0
	lnkInfoUnicodeHdrSize = 0x24

	lnkExtraEnvTargetSig = 0xA0000001
	lnkExtraIconEnvSig   = 0xA0000007
	lnkExtraEnvBlockMin  = 788 // 4+4+260+520
)

var (
	// ErrInvalidLnk indicates a file is not a valid Windows Shell Link (.lnk).
	ErrInvalidLnk = errors.New("invalid windows shortcut (.lnk)")

	lnkCLSID = [16]byte{
		0x01, 0x14, 0x02, 0x00, 0x00, 0x00, 0x00, 0x00,
		0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46,
	}
)

// LnkInfo contains raw fields parsed from a Windows MS-SHLLINK (.lnk) binary.
type LnkInfo struct {
	LocalBasePath   string
	RelativePath    string
	WorkingDir      string
	Arguments       string
	IconLocation    string
	IconIndex       int32
	EnvTarget       string
	IconEnvLocation string
}

// ResolvedLnk contains resolved executable, icon, and launch metadata from a .lnk file.
type ResolvedLnk struct {
	ExePath    string
	WorkingDir string
	IconPath   string
	IconIndex  int32
	HasArgs    bool
}

// ParseLnk parses a Windows Shell Link (.lnk) binary according to MS-SHLLINK.
func ParseLnk(data []byte) (LnkInfo, error) {
	if len(data) < lnkHeaderSize {
		return LnkInfo{}, ErrInvalidLnk
	}
	if binary.LittleEndian.Uint32(data[0:4]) != lnkHeaderSize {
		return LnkInfo{}, ErrInvalidLnk
	}
	if !bytes.Equal(data[4:20], lnkCLSID[:]) {
		return LnkInfo{}, ErrInvalidLnk
	}

	flags := binary.LittleEndian.Uint32(data[20:24])
	info := LnkInfo{
		IconIndex: int32(binary.LittleEndian.Uint32(data[56:60])), //nolint:gosec // G115: MS-SHLLINK IconIndex is signed int32
	}

	off := lnkHeaderSize

	// 1. Optional LinkTargetIDList.
	if flags&lnkFlagHasIDList != 0 {
		if off+2 > len(data) {
			return LnkInfo{}, ErrInvalidLnk
		}
		idListSize := int(binary.LittleEndian.Uint16(data[off : off+2]))
		off += 2 + idListSize
		if off > len(data) {
			return LnkInfo{}, ErrInvalidLnk
		}
	}

	// 2. Optional LinkInfo.
	if flags&lnkFlagHasLinkInfo != 0 {
		if off+4 > len(data) {
			return LnkInfo{}, ErrInvalidLnk
		}
		linkInfoSize := int(binary.LittleEndian.Uint32(data[off : off+4]))
		if linkInfoSize < 28 || off+linkInfoSize > len(data) {
			return LnkInfo{}, ErrInvalidLnk
		}
		info.LocalBasePath = parseLnkLocalBasePath(data[off : off+linkInfoSize])
		off += linkInfoSize
	}

	// 3. Optional StringData (strictly ordered per MS-SHLLINK 2.4).
	isUnicode := flags&lnkFlagIsUnicode != 0
	readStr := func() (string, bool) {
		if off+2 > len(data) {
			return "", false
		}
		charCount := int(binary.LittleEndian.Uint16(data[off : off+2]))
		off += 2
		byteLen := charCount
		if isUnicode {
			byteLen = charCount * 2
		}
		if off+byteLen > len(data) {
			return "", false
		}
		raw := data[off : off+byteLen]
		off += byteLen
		if isUnicode {
			return decodeUTF16LE(raw), true
		}
		return string(raw), true
	}

	if flags&lnkFlagHasName != 0 {
		if _, ok := readStr(); !ok {
			return info, nil
		}
	}
	if flags&lnkFlagHasRelPath != 0 {
		if s, ok := readStr(); ok {
			info.RelativePath = s
		} else {
			return info, nil
		}
	}
	if flags&lnkFlagHasWorkDir != 0 {
		if s, ok := readStr(); ok {
			info.WorkingDir = s
		} else {
			return info, nil
		}
	}
	if flags&lnkFlagHasArgs != 0 {
		if s, ok := readStr(); ok {
			info.Arguments = s
		} else {
			return info, nil
		}
	}
	if flags&lnkFlagHasIconLoc != 0 {
		if s, ok := readStr(); ok {
			info.IconLocation = s
		} else {
			return info, nil
		}
	}

	// 4. Optional ExtraData blocks.
	for off+4 <= len(data) {
		blockSize := int(binary.LittleEndian.Uint32(data[off : off+4]))
		if blockSize < 4 || off+blockSize > len(data) {
			break
		}
		if blockSize >= lnkExtraEnvBlockMin {
			sig := binary.LittleEndian.Uint32(data[off+4 : off+8])
			block := data[off : off+blockSize]
			switch sig {
			case lnkExtraEnvTargetSig:
				info.EnvTarget = readEnvDataBlockTarget(block)
			case lnkExtraIconEnvSig:
				info.IconEnvLocation = readEnvDataBlockTarget(block)
			}
		}
		off += blockSize
	}

	return info, nil
}

// ResolveLnk computes the effective target executable, working directory, and
// icon location from parsed LnkInfo using expandEnv for %VAR% expansion.
func ResolveLnk(lnkPath string, info *LnkInfo, expandEnv func(string) string) ResolvedLnk {
	expand := func(s string) string {
		s = strings.TrimSpace(s)
		if s == "" {
			return ""
		}
		if expandEnv != nil {
			s = strings.TrimSpace(expandEnv(s))
		}
		return s
	}

	var exePath string
	switch {
	case strings.TrimSpace(info.LocalBasePath) != "":
		exePath = expand(info.LocalBasePath)
	case strings.TrimSpace(info.EnvTarget) != "":
		exePath = expand(info.EnvTarget)
	case strings.TrimSpace(info.RelativePath) != "":
		rel := expand(info.RelativePath)
		exePath = resolveRelativeWindowsPath(lnkPath, rel)
	}

	iconPath := expand(info.IconEnvLocation)
	if iconPath == "" {
		iconPath = expand(info.IconLocation)
	}
	if iconPath == "" {
		iconPath = exePath
	}

	return ResolvedLnk{
		ExePath:    exePath,
		WorkingDir: expand(info.WorkingDir),
		IconPath:   iconPath,
		IconIndex:  info.IconIndex,
		HasArgs:    strings.TrimSpace(info.Arguments) != "",
	}
}

// ShouldSkipStartMenuApp filters out non-application Start Menu items such as
// uninstallers, documentation shortcuts, and non-executable targets.
func ShouldSkipStartMenuApp(label, targetPath string) bool {
	lowerLabel := strings.ToLower(strings.TrimSpace(label))
	if lowerLabel == "" {
		return true
	}
	for _, skip := range []string{
		"uninstall",
		"unins000",
		"remove ",
		"readme",
		"read me",
		"license",
		"changelog",
		"release notes",
		"documentation",
		"manual",
		"website",
		"web site",
		"homepage",
		"help",
		"support",
		"visit ",
		"check for updates",
	} {
		if strings.Contains(lowerLabel, skip) {
			return true
		}
	}

	trimmedTarget := strings.TrimSpace(targetPath)
	if trimmedTarget == "" {
		return true
	}
	lowerTarget := strings.ToLower(trimmedTarget)
	if !strings.HasSuffix(lowerTarget, ".exe") {
		return true
	}

	base := lowerTarget
	if idx := strings.LastIndexAny(base, `/\`); idx >= 0 {
		base = base[idx+1:]
	}
	if strings.HasPrefix(base, "unins") || strings.HasPrefix(base, "uninstall") || base == "msiexec.exe" {
		return true
	}
	return false
}

// ShouldSkipProgramExe filters noisy helper, updater, runtime, and installer
// executables when scanning Registry entries or Program Files directories.
func ShouldSkipProgramExe(label, targetPath string) bool {
	if ShouldSkipStartMenuApp(label, targetPath) {
		return true
	}
	lowerLabel := strings.ToLower(strings.TrimSpace(label))
	for _, skip := range []string{
		"updater",
		"update",
		"installer",
		"setup",
		"crashpad",
		"crashreport",
		"crash handler",
		"redistributable",
		"runtime",
		"sdk",
		"driver",
		"helper",
		"service",
		"daemon",
		"elevat",
		"watchdog",
		"telemetry",
	} {
		if strings.Contains(lowerLabel, skip) {
			return true
		}
	}

	lowerTarget := strings.ToLower(strings.TrimSpace(targetPath))
	base := lowerTarget
	if idx := strings.LastIndexAny(base, `/\`); idx >= 0 {
		base = base[idx+1:]
	}
	stem := strings.TrimSuffix(base, ".exe")
	if slices.Contains([]string{
		"setup",
		"install",
		"installer",
		"update",
		"updater",
		"squirrel",
		"crashpad_handler",
		"crashreporter",
		"werfault",
		"createdump",
		"conhost",
		"cmd",
		"powershell",
		"pwsh",
		"wscript",
		"cscript",
		"rundll32",
		"regsvr32",
		"taskkill",
		"dxsetup",
		"vcredist",
		"vc_redist",
		"python",
		"pythonw",
		"node",
		"java",
		"javaw",
		"git-bash",
		"ssh",
		"ssh-agent",
	}, stem) {
		return true
	}
	for _, part := range []string{
		"unins",
		"uninstall",
		"updater",
		"update_helper",
		"crashpad",
		"crashreport",
		"bugreport",
		"redist",
		"elevat",
		"broker",
		"helper",
		"daemon",
		"watchdog",
		"notification_helper",
		"chrome_proxy",
		"chrome_pwa_launcher",
		"msedgewebview",
	} {
		if strings.Contains(stem, part) {
			return true
		}
	}
	return false
}

// ParseDisplayIconPath parses Windows Registry DisplayIcon values such as
// `"C:\Program Files\App\app.exe",0` or `C:\App\app.exe,-101` into a path and icon index.
func ParseDisplayIconPath(raw string) (string, int32) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", 0
	}
	var iconIdx int32
	if comma := strings.LastIndex(s, ","); comma > 0 {
		tail := strings.TrimSpace(s[comma+1:])
		if n, err := strconv.ParseInt(tail, 10, 32); err == nil {
			iconIdx = int32(n)
			s = strings.TrimSpace(s[:comma])
		}
	}
	s = strings.Trim(s, `"'`)
	return strings.TrimSpace(s), iconIdx
}

// ExtractExeFromCommand extracts a clean .exe path from a quoted or unquoted
// Windows Registry command/path string.
func ExtractExeFromCommand(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if s[0] == '"' {
		if end := strings.Index(s[1:], `"`); end > 0 {
			cand := strings.TrimSpace(s[1 : 1+end])
			if strings.HasSuffix(strings.ToLower(cand), ".exe") {
				return cand
			}
		}
	}
	lower := strings.ToLower(s)
	if idx := strings.Index(lower, ".exe"); idx > 0 {
		return strings.Trim(strings.TrimSpace(s[:idx+4]), `"'`)
	}
	return ""
}

func parseLnkLocalBasePath(block []byte) string {
	hdrSize := int(binary.LittleEndian.Uint32(block[4:8]))
	infoFlags := binary.LittleEndian.Uint32(block[8:12])
	if infoFlags&lnkInfoFlagLocalBase == 0 {
		return ""
	}

	var base, suffix string
	if hdrSize >= lnkInfoUnicodeHdrSize && len(block) >= 36 {
		baseOff := int(binary.LittleEndian.Uint32(block[28:32]))
		suffixOff := int(binary.LittleEndian.Uint32(block[32:36]))
		if baseOff > 0 && baseOff < len(block) {
			base = readUTF16LENul(block[baseOff:])
		}
		if suffixOff > 0 && suffixOff < len(block) {
			suffix = readUTF16LENul(block[suffixOff:])
		}
	}
	if base == "" {
		baseOff := int(binary.LittleEndian.Uint32(block[16:20]))
		suffixOff := int(binary.LittleEndian.Uint32(block[24:28]))
		if baseOff > 0 && baseOff < len(block) {
			base = readCString(block[baseOff:])
		}
		if suffixOff > 0 && suffixOff < len(block) {
			suffix = readCString(block[suffixOff:])
		}
	}
	return joinWindowsPath(base, suffix)
}

func readEnvDataBlockTarget(block []byte) string {
	if len(block) < lnkExtraEnvBlockMin {
		return ""
	}
	if u := readUTF16LENul(block[268:788]); u != "" {
		return u
	}
	return readCString(block[8:268])
}

func decodeUTF16LE(raw []byte) string {
	n := len(raw) / 2
	if n == 0 {
		return ""
	}
	u16 := make([]uint16, n)
	for i := range n {
		u16[i] = binary.LittleEndian.Uint16(raw[i*2 : i*2+2])
	}
	return string(utf16.Decode(u16))
}

func readUTF16LENul(raw []byte) string {
	n := len(raw) / 2
	u16 := make([]uint16, 0, n)
	for i := range n {
		v := binary.LittleEndian.Uint16(raw[i*2 : i*2+2])
		if v == 0 {
			break
		}
		u16 = append(u16, v)
	}
	return string(utf16.Decode(u16))
}

func joinWindowsPath(base, suffix string) string {
	if base == "" {
		return suffix
	}
	if suffix == "" {
		return base
	}
	if strings.HasSuffix(base, `\`) || strings.HasSuffix(base, `/`) {
		return base + strings.TrimLeft(suffix, `\/`)
	}
	return base + `\` + strings.TrimLeft(suffix, `\/`)
}

func resolveRelativeWindowsPath(lnkPath, rel string) string {
	if len(rel) >= 2 && rel[1] == ':' || strings.HasPrefix(rel, `\\`) {
		return rel
	}
	// Normalize slashes temporarily so filepath.Clean resolves ".." identically on macOS tests and Windows.
	normDir := strings.ReplaceAll(lnkPath, `\`, "/")
	if idx := strings.LastIndexByte(normDir, '/'); idx >= 0 {
		normDir = normDir[:idx]
	} else {
		normDir = ""
	}
	normRel := strings.ReplaceAll(rel, `\`, "/")
	joined := filepath.Clean(normDir + "/" + normRel)
	if strings.Contains(lnkPath, `\`) {
		return strings.ReplaceAll(joined, "/", `\`)
	}
	return joined
}
