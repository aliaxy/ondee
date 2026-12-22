package winsys

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
	"unicode/utf16"
)

func TestParseAndResolveLnkUnicodeLinkInfo(t *testing.T) {
	raw := buildLnkFixture(&lnkFixtureSpec{
		idList:      []byte{0x04, 0x00, 0x1F, 0x50, 0x00, 0x00},
		localBase:   `C:\Program Files\VS Code\Code.exe`,
		unicodeInfo: true,
		relPath:     `..\..\Code.exe`,
		workDir:     `C:\Program Files\VS Code`,
		args:        `--new-window`,
		iconLoc:     `C:\Program Files\VS Code\Code.exe`,
		iconIndex:   2,
	})

	info, err := ParseLnk(raw)
	if err != nil {
		t.Fatalf("ParseLnk: %v", err)
	}
	if info.LocalBasePath != `C:\Program Files\VS Code\Code.exe` {
		t.Fatalf("LocalBasePath = %q", info.LocalBasePath)
	}
	if info.Arguments != `--new-window` || info.IconIndex != 2 {
		t.Fatalf("unexpected args/iconIndex: %+v", info)
	}

	res := ResolveLnk(`C:\ProgramData\Microsoft\Windows\Start Menu\Programs\VS Code.lnk`, &info, nil)
	if res.ExePath != `C:\Program Files\VS Code\Code.exe` || !res.HasArgs || res.IconIndex != 2 {
		t.Fatalf("unexpected ResolvedLnk: %+v", res)
	}
}

func TestParseAndResolveLnkEnvBlocksAndErrors(t *testing.T) {
	raw := buildLnkFixture(&lnkFixtureSpec{
		envTarget:   `%LOCALAPPDATA%\Programs\Discord\Update.exe`,
		iconEnvLoc:  `%LOCALAPPDATA%\Programs\Discord\app.ico`,
		unicodeInfo: false,
	})
	info, err := ParseLnk(raw)
	if err != nil {
		t.Fatalf("ParseLnk env block: %v", err)
	}

	expand := func(s string) string {
		return strings.ReplaceAll(s, "%LOCALAPPDATA%", `C:\Users\Alice\AppData\Local`)
	}
	res := ResolveLnk(`C:\Start\Discord.lnk`, &info, expand)
	if res.ExePath != `C:\Users\Alice\AppData\Local\Programs\Discord\Update.exe` {
		t.Fatalf("unexpected expanded ExePath: %q", res.ExePath)
	}
	if res.IconPath != `C:\Users\Alice\AppData\Local\Programs\Discord\app.ico` || res.HasArgs {
		t.Fatalf("unexpected ResolvedLnk: %+v", res)
	}

	// Relative path fallback.
	relInfo := LnkInfo{RelativePath: `..\App\tool.exe`}
	relRes := ResolveLnk(`C:\Users\Alice\Links\Tool.lnk`, &relInfo, nil)
	if relRes.ExePath != `C:\Users\Alice\App\tool.exe` {
		t.Fatalf("unexpected relative ExePath: %q", relRes.ExePath)
	}

	// Corrupt/truncated buffers must fail cleanly.
	if _, err := ParseLnk([]byte("short")); err == nil {
		t.Fatal("expected error for truncated lnk")
	}
	badMagic := make([]byte, lnkHeaderSize)
	if _, err := ParseLnk(badMagic); err == nil {
		t.Fatal("expected error for invalid magic")
	}
}

func TestShouldSkipStartMenuApp(t *testing.T) {
	cases := []struct {
		label  string
		target string
		skip   bool
	}{
		{"Visual Studio Code", `C:\Users\A\AppData\Local\Programs\Microsoft VS Code\Code.exe`, false},
		{"Windows Terminal", `C:\Program Files\WindowsApps\wt.exe`, false},
		{"Uninstall Discord", `C:\Users\A\Discord\unins000.exe`, true},
		{"App Readme", `C:\App\readme.txt`, true},
		{"MSI Repair", `C:\Windows\System32\msiexec.exe`, true},
		{"Help Documentation", `C:\App\app.exe`, true},
		{"Website", `C:\App\site.url`, true},
	}
	for _, tc := range cases {
		if got := ShouldSkipStartMenuApp(tc.label, tc.target); got != tc.skip {
			t.Fatalf("ShouldSkipStartMenuApp(%q, %q) = %v, want %v", tc.label, tc.target, got, tc.skip)
		}
	}
}

func TestShouldSkipProgramExeAndRegistryParsers(t *testing.T) {
	cases := []struct {
		label  string
		target string
		skip   bool
	}{
		{"WeChat", `C:\Program Files\Tencent\WeChat\WeChat.exe`, false},
		{"Steam", `C:\Program Files (x86)\Steam\steam.exe`, false},
		{"Crashpad", `C:\Program Files\App\crashpad_handler.exe`, true},
		{"App Updater", `C:\Program Files\App\updater.exe`, true},
		{"VC Redist", `C:\Program Files\App\vc_redist.x64.exe`, true},
		{"Edge WebView", `C:\Program Files\Edge\msedgewebview2.exe`, true},
	}
	for _, tc := range cases {
		if got := ShouldSkipProgramExe(tc.label, tc.target); got != tc.skip {
			t.Fatalf("ShouldSkipProgramExe(%q, %q) = %v, want %v", tc.label, tc.target, got, tc.skip)
		}
	}

	p, idx := ParseDisplayIconPath(`"C:\Program Files\App\app.exe",0`)
	if p != `C:\Program Files\App\app.exe` || idx != 0 {
		t.Fatalf("ParseDisplayIconPath quoted = (%q, %d)", p, idx)
	}
	p2, idx2 := ParseDisplayIconPath(`C:\Foo\bar.exe,-101`)
	if p2 != `C:\Foo\bar.exe` || idx2 != -101 {
		t.Fatalf("ParseDisplayIconPath negative idx = (%q, %d)", p2, idx2)
	}
	if got := ExtractExeFromCommand(`"C:\Program Files\Foo\foo.exe" --flag`); got != `C:\Program Files\Foo\foo.exe` {
		t.Fatalf("ExtractExeFromCommand quoted = %q", got)
	}
	if got := ExtractExeFromCommand(`C:\Tools\tool.exe /silent`); got != `C:\Tools\tool.exe` {
		t.Fatalf("ExtractExeFromCommand unquoted = %q", got)
	}
}

func TestDecodeBGRAIconAndEncodeResizedPNG(t *testing.T) {
	// 1. 32-bit BGRA with explicit alpha channel.
	bgra := []byte{
		0xFF, 0x00, 0x00, 0x80, // Blue (B=255, G=0, R=0, A=128)
		0x00, 0xFF, 0x00, 0xFF, // Green
		0x00, 0x00, 0xFF, 0xFF, // Red
		0x00, 0x00, 0x00, 0x00, // Transparent
	}
	img, err := DecodeBGRAIcon(bgra, nil, 2, 2)
	if err != nil {
		t.Fatalf("DecodeBGRAIcon: %v", err)
	}
	if got := img.NRGBAAt(0, 0); got != (color.NRGBA{R: 0, G: 0, B: 255, A: 128}) {
		t.Fatalf("pixel (0,0) = %+v", got)
	}
	if got := img.NRGBAAt(1, 1); got.A != 0 {
		t.Fatalf("expected transparent pixel (1,1), got %+v", got)
	}

	// 2. Legacy 0-alpha BGRA using 1-bit AND mask (row stride = 4 bytes for width 2).
	legacyBGRA := []byte{
		0x00, 0x00, 0xFF, 0x00, // (0,0) Red, mask=0 -> opaque
		0xFF, 0x00, 0x00, 0x00, // (1,0) Blue, mask=1 -> transparent
		0x00, 0xFF, 0x00, 0x00, // (0,1) Green, mask=0 -> opaque
		0xFF, 0xFF, 0xFF, 0x00, // (1,1) White, mask=1 -> transparent
	}
	// Bit 7 (x=0) = 0, Bit 6 (x=1) = 1 => 0b0100_0000 = 0x40.
	mask := []byte{
		0x40, 0, 0, 0,
		0x40, 0, 0, 0,
	}
	legacyImg, err := DecodeBGRAIcon(legacyBGRA, mask, 2, 2)
	if err != nil {
		t.Fatalf("DecodeBGRAIcon legacy: %v", err)
	}
	if legacyImg.NRGBAAt(0, 0).A != 255 || legacyImg.NRGBAAt(1, 0).A != 0 {
		t.Fatalf("unexpected legacy alpha: (0,0)=%+v (1,0)=%+v", legacyImg.NRGBAAt(0, 0), legacyImg.NRGBAAt(1, 0))
	}

	// 3. Downscale 128x128 -> 64x64 and upscale 16x16 -> 64x64.
	for _, dim := range []int{128, 16, 64} {
		src := image.NewNRGBA(image.Rect(0, 0, dim, dim))
		for y := range dim {
			for x := range dim {
				if x < dim/2 {
					src.SetNRGBA(x, y, color.NRGBA{R: 56, G: 189, B: 248, A: 255})
				}
			}
		}
		pngBytes, err := EncodeResizedPNG(src, 64)
		if err != nil {
			t.Fatalf("EncodeResizedPNG(%d->64): %v", dim, err)
		}
		decoded, err := png.Decode(bytes.NewReader(pngBytes))
		if err != nil {
			t.Fatalf("png.Decode(%d): %v", dim, err)
		}
		if decoded.Bounds().Dx() != 64 || decoded.Bounds().Dy() != 64 {
			t.Fatalf("decoded size = %v, want 64x64", decoded.Bounds())
		}
	}
}

type lnkFixtureSpec struct {
	idList      []byte
	localBase   string
	unicodeInfo bool
	relPath     string
	workDir     string
	args        string
	iconLoc     string
	iconIndex   int32
	envTarget   string
	iconEnvLoc  string
}

func buildLnkFixture(spec *lnkFixtureSpec) []byte {
	var buf bytes.Buffer
	hdr := make([]byte, lnkHeaderSize)
	binary.LittleEndian.PutUint32(hdr[0:4], lnkHeaderSize)
	copy(hdr[4:20], lnkCLSID[:])

	var flags uint32 = lnkFlagIsUnicode
	if len(spec.idList) > 0 {
		flags |= lnkFlagHasIDList
	}
	if spec.localBase != "" {
		flags |= lnkFlagHasLinkInfo
	}
	if spec.relPath != "" {
		flags |= lnkFlagHasRelPath
	}
	if spec.workDir != "" {
		flags |= lnkFlagHasWorkDir
	}
	if spec.args != "" {
		flags |= lnkFlagHasArgs
	}
	if spec.iconLoc != "" {
		flags |= lnkFlagHasIconLoc
	}
	binary.LittleEndian.PutUint32(hdr[20:24], flags)
	binary.LittleEndian.PutUint32(hdr[56:60], uint32(spec.iconIndex))
	buf.Write(hdr)

	if len(spec.idList) > 0 {
		_ = binary.Write(&buf, binary.LittleEndian, uint16(len(spec.idList)))
		buf.Write(spec.idList)
	}

	if spec.localBase != "" {
		buf.Write(buildLinkInfoFixture(spec.localBase, spec.unicodeInfo))
	}

	writeStr := func(s string) {
		if s == "" {
			return
		}
		u16 := utf16.Encode([]rune(s))
		_ = binary.Write(&buf, binary.LittleEndian, uint16(len(u16)))
		for _, v := range u16 {
			_ = binary.Write(&buf, binary.LittleEndian, v)
		}
	}
	writeStr(spec.relPath)
	writeStr(spec.workDir)
	writeStr(spec.args)
	writeStr(spec.iconLoc)

	writeEnvBlock := func(sig uint32, target string) {
		if target == "" {
			return
		}
		blk := make([]byte, lnkExtraEnvBlockMin)
		binary.LittleEndian.PutUint32(blk[0:4], lnkExtraEnvBlockMin)
		binary.LittleEndian.PutUint32(blk[4:8], sig)
		copy(blk[8:268], target)
		u16 := utf16.Encode([]rune(target))
		for i, v := range u16 {
			if 268+i*2+2 > len(blk) {
				break
			}
			binary.LittleEndian.PutUint16(blk[268+i*2:], v)
		}
		buf.Write(blk)
	}
	writeEnvBlock(lnkExtraEnvTargetSig, spec.envTarget)
	writeEnvBlock(lnkExtraIconEnvSig, spec.iconEnvLoc)
	_ = binary.Write(&buf, binary.LittleEndian, uint32(0)) // terminal ExtraData block
	return buf.Bytes()
}

func buildLinkInfoFixture(localBase string, unicode bool) []byte {
	hdrSize := 28
	if unicode {
		hdrSize = lnkInfoUnicodeHdrSize
	}
	ansiBytes := append([]byte(localBase), 0)
	var u16Bytes []byte
	if unicode {
		for _, v := range append(utf16.Encode([]rune(localBase)), 0) {
			var b [2]byte
			binary.LittleEndian.PutUint16(b[:], v)
			u16Bytes = append(u16Bytes, b[:]...)
		}
	}
	ansiOff := hdrSize
	u16Off := ansiOff + len(ansiBytes)
	total := u16Off + len(u16Bytes)
	out := make([]byte, total)
	binary.LittleEndian.PutUint32(out[0:4], uint32(total))
	binary.LittleEndian.PutUint32(out[4:8], uint32(hdrSize))
	binary.LittleEndian.PutUint32(out[8:12], lnkInfoFlagLocalBase)
	binary.LittleEndian.PutUint32(out[16:20], uint32(ansiOff))
	if unicode {
		binary.LittleEndian.PutUint32(out[28:32], uint32(u16Off))
	}
	copy(out[ansiOff:], ansiBytes)
	copy(out[u16Off:], u16Bytes)
	return out
}
