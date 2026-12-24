//go:build darwin

package platform

import (
	"errors"
	"fmt"
	"sync"

	"github.com/ebitengine/purego"

	"github.com/aliaxy/ondee/server/internal/config"
)

const (
	cgHIDEventTap        uint32 = 0
	cgEventFlagShift     uint64 = 0x00020000
	cgEventFlagControl   uint64 = 0x00040000
	cgEventFlagAlternate uint64 = 0x00080000
	cgEventFlagCommand   uint64 = 0x00100000
)

var (
	darwinHotkeyOnce     sync.Once
	darwinHotkeyReady    bool
	cgEventCreateKeyFn   func(source uintptr, virtualKey uint16, keyDown bool) uintptr
	cgEventSetFlagsFn    func(event uintptr, flags uint64)
	cgEventPostFn        func(tap uint32, event uintptr)
	cfReleaseHotkeyFn    func(ref uintptr)
	axIsProcessTrustedFn func() bool
)

func initDarwinHotkey() {
	darwinHotkeyOnce.Do(func() {
		cgLib, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			return
		}
		cfLib, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			return
		}
		axLib, err := purego.Dlopen("/System/Library/Frameworks/ApplicationServices.framework/ApplicationServices", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err == nil {
			if _, symErr := purego.Dlsym(axLib, "AXIsProcessTrusted"); symErr == nil {
				purego.RegisterLibFunc(&axIsProcessTrustedFn, axLib, "AXIsProcessTrusted")
			}
		}
		purego.RegisterLibFunc(&cgEventCreateKeyFn, cgLib, "CGEventCreateKeyboardEvent")
		purego.RegisterLibFunc(&cgEventSetFlagsFn, cgLib, "CGEventSetFlags")
		purego.RegisterLibFunc(&cgEventPostFn, cgLib, "CGEventPost")
		purego.RegisterLibFunc(&cfReleaseHotkeyFn, cfLib, "CFRelease")
		darwinHotkeyReady = true
	})
}

// HotkeyAccessibilityStatus checks macOS Accessibility (AXIsProcessTrusted) permission.
func HotkeyAccessibilityStatus() (supported, granted bool, detail string) {
	initDarwinHotkey()
	if !darwinHotkeyReady {
		return false, false, "CoreGraphics unavailable"
	}
	if axIsProcessTrustedFn == nil {
		return true, true, "CoreGraphics ready"
	}
	if axIsProcessTrustedFn() {
		return true, true, "Accessibility granted (CGEventPost)"
	}
	return true, false, "Grant Accessibility permission in System Settings → Privacy & Security → Accessibility"
}

func sendHotkeyChord(chord config.ParsedHotkeyChord) error {
	initDarwinHotkey()
	if !darwinHotkeyReady {
		return errors.New("CoreGraphics framework unavailable")
	}
	if axIsProcessTrustedFn != nil && !axIsProcessTrustedFn() {
		return errors.New("macOS Accessibility permission required (System Settings → Privacy & Security → Accessibility)")
	}
	code, ok := darwinVirtualKey(chord.Key)
	if !ok {
		return fmt.Errorf("unsupported macOS key %q", chord.Key)
	}
	var flags uint64
	if chord.Ctrl {
		flags |= cgEventFlagControl
	}
	if chord.Alt {
		flags |= cgEventFlagAlternate
	}
	if chord.Shift {
		flags |= cgEventFlagShift
	}
	if chord.Meta {
		flags |= cgEventFlagCommand
	}

	down := cgEventCreateKeyFn(0, code, true)
	if down == 0 {
		return errors.New("CGEventCreateKeyboardEvent(down) failed")
	}
	defer cfReleaseHotkeyFn(down)
	if flags != 0 {
		cgEventSetFlagsFn(down, flags)
	}

	up := cgEventCreateKeyFn(0, code, false)
	if up == 0 {
		return errors.New("CGEventCreateKeyboardEvent(up) failed")
	}
	defer cfReleaseHotkeyFn(up)
	if flags != 0 {
		cgEventSetFlagsFn(up, flags)
	}

	cgEventPostFn(cgHIDEventTap, down)
	cgEventPostFn(cgHIDEventTap, up)
	return nil
}

var darwinKeyMap = map[string]uint16{
	"a": 0x00, "s": 0x01, "d": 0x02, "f": 0x03, "h": 0x04, "g": 0x05, "z": 0x06, "x": 0x07,
	"c": 0x08, "v": 0x09, "b": 0x0B, "q": 0x0C, "w": 0x0D, "e": 0x0E, "r": 0x0F, "y": 0x10,
	"t": 0x11, "1": 0x12, "2": 0x13, "3": 0x14, "4": 0x15, "6": 0x16, "5": 0x17, "equal": 0x18,
	"9": 0x19, "7": 0x1A, "minus": 0x1B, "8": 0x1C, "0": 0x1D, "bracketright": 0x1E, "o": 0x1F,
	"u": 0x20, "bracketleft": 0x21, "i": 0x22, "p": 0x23, "enter": 0x24, "l": 0x25, "j": 0x26,
	"quote": 0x27, "k": 0x28, "semicolon": 0x29, "backslash": 0x2A, "comma": 0x2B, "slash": 0x2C,
	"n": 0x2D, "m": 0x2E, "period": 0x2F, "tab": 0x30, "space": 0x31, "grave": 0x32,
	"backspace": 0x33, "esc": 0x35,
	"f1": 0x7A, "f2": 0x78, "f3": 0x63, "f4": 0x76, "f5": 0x60, "f6": 0x61,
	"f7": 0x62, "f8": 0x64, "f9": 0x65, "f10": 0x6D, "f11": 0x67, "f12": 0x6F,
	"delete": 0x75, "home": 0x73, "end": 0x77, "pageup": 0x74, "pagedown": 0x79,
	"left": 0x7B, "right": 0x7C, "down": 0x7D, "up": 0x7E,
	"volume_up": 0x48, "volume_down": 0x49, "volume_mute": 0x4A,
}

func darwinVirtualKey(key string) (uint16, bool) {
	v, ok := darwinKeyMap[key]
	return v, ok
}
