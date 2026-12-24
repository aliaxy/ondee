//go:build windows

package platform

import (
	"fmt"
	"slices"
	"unsafe"

	"github.com/aliaxy/ondee/server/internal/config"
)

const (
	keyeventfExtendedKey = 0x0001
	vkControl            = 0x11
	vkMenu               = 0x12 // Alt
	vkShift              = 0x10
)

// HotkeyAccessibilityStatus reports OS hotkey injection readiness.
func HotkeyAccessibilityStatus() (supported, granted bool, detail string) {
	return true, true, "Win32 SendInput ready"
}

func sendHotkeyChord(chord config.ParsedHotkeyChord) error {
	primaryVK, extended, ok := windowsVirtualKey(chord.Key)
	if !ok {
		return fmt.Errorf("unsupported Windows key %q", chord.Key)
	}

	mods := make([]uint16, 0, 4)
	if chord.Ctrl {
		mods = append(mods, vkControl)
	}
	if chord.Alt {
		mods = append(mods, vkMenu)
	}
	if chord.Shift {
		mods = append(mods, vkShift)
	}
	if chord.Meta {
		mods = append(mods, vkLWin)
	}

	inputs := make([]winInput, 0, (len(mods)+1)*2)
	for _, vk := range mods {
		var flags uint32
		if vk == vkLWin {
			flags = keyeventfExtendedKey
		}
		inputs = append(inputs, winInput{
			Type: inputKeyboard,
			Ki:   winKeybdInput{WVk: vk, DwFlags: flags},
		})
	}

	var pDownFlags uint32
	if extended {
		pDownFlags = keyeventfExtendedKey
	}
	inputs = append(inputs,
		winInput{Type: inputKeyboard, Ki: winKeybdInput{WVk: primaryVK, DwFlags: pDownFlags}},
		winInput{Type: inputKeyboard, Ki: winKeybdInput{WVk: primaryVK, DwFlags: pDownFlags | keyeventfKeyUp}},
	)

	for _, vk := range slices.Backward(mods) {
		flags := uint32(keyeventfKeyUp)
		if vk == vkLWin {
			flags |= keyeventfExtendedKey
		}
		inputs = append(inputs, winInput{
			Type: inputKeyboard,
			Ki:   winKeybdInput{WVk: vk, DwFlags: flags},
		})
	}

	sent, _, err := procSendInput.Call(
		uintptr(len(inputs)),
		uintptr(unsafe.Pointer(&inputs[0])),
		unsafe.Sizeof(inputs[0]),
	)
	if int(sent) != len(inputs) {
		return fmt.Errorf("SendInput sent %d/%d events: %w", sent, len(inputs), err)
	}
	return nil
}

func windowsVirtualKey(key string) (vk uint16, extended bool, ok bool) {
	if len(key) == 1 {
		ch := key[0]
		if ch >= 'a' && ch <= 'z' {
			return uint16('A' + (ch - 'a')), false, true
		}
		if ch >= '0' && ch <= '9' {
			return uint16(ch), false, true
		}
	}
	switch key {
	case "f1":
		return 0x70, false, true
	case "f2":
		return 0x71, false, true
	case "f3":
		return 0x72, false, true
	case "f4":
		return 0x73, false, true
	case "f5":
		return 0x74, false, true
	case "f6":
		return 0x75, false, true
	case "f7":
		return 0x76, false, true
	case "f8":
		return 0x77, false, true
	case "f9":
		return 0x78, false, true
	case "f10":
		return 0x79, false, true
	case "f11":
		return 0x7A, false, true
	case "f12":
		return 0x7B, false, true
	case "enter":
		return 0x0D, false, true
	case "tab":
		return 0x09, false, true
	case "space":
		return 0x20, false, true
	case "esc":
		return 0x1B, false, true
	case "backspace":
		return 0x08, false, true
	case "delete":
		return 0x2E, true, true
	case "insert":
		return 0x2D, true, true
	case "home":
		return 0x24, true, true
	case "end":
		return 0x23, true, true
	case "pageup":
		return 0x21, true, true
	case "pagedown":
		return 0x22, true, true
	case "up":
		return 0x26, true, true
	case "down":
		return 0x28, true, true
	case "left":
		return 0x25, true, true
	case "right":
		return 0x27, true, true
	case "minus":
		return 0xBD, false, true
	case "equal":
		return 0xBB, false, true
	case "bracketleft":
		return 0xDB, false, true
	case "bracketright":
		return 0xDD, false, true
	case "backslash":
		return 0xDC, false, true
	case "semicolon":
		return 0xBA, false, true
	case "quote":
		return 0xDE, false, true
	case "comma":
		return 0xBC, false, true
	case "period":
		return 0xBE, false, true
	case "slash":
		return 0xBF, false, true
	case "grave":
		return 0xC0, false, true
	case "printscreen":
		return 0x2C, true, true
	case "media_play_pause":
		return 0xB3, true, true
	case "media_next":
		return 0xB0, true, true
	case "media_prev":
		return 0xB1, true, true
	case "volume_up":
		return 0xAF, true, true
	case "volume_down":
		return 0xAE, true, true
	case "volume_mute":
		return 0xAD, true, true
	default:
		return 0, false, false
	}
}
