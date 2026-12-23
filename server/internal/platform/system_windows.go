//go:build windows

package platform

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	coinitMultithreaded = 0x0
	clsctxAll           = 0x17
	eRender             = 0
	eConsole            = 0

	wmSysCommand      = 0x0112
	scMonitorPower    = 0xF170
	hwndBroadcast     = 0xFFFF
	inputKeyboard     = 1
	keyeventfKeyUp    = 0x0002
	vkLWin            = 0x5B
	vkLShift          = 0xA0
	vkKeyS            = 0x53
	vkMediaPlayPause  = 0xB3
	hrFalseSuccess    = 0x00000001
	hrRPCChangedMode  = 0x80010106
	maxVolumeStepIter = 128

	oleCCStdCall = 4
	oleVTI4      = 3  // VT_I4 (HRESULT)
	oleVTR4      = 4  // VT_R4 (float32)
	oleVTUI4     = 19 // VT_UI4 (32-bit pointer)
	oleVTUI8     = 21 // VT_UI8 (64-bit pointer)

	vtableSetMasterVolumeLevelScalar = 7
)

var (
	modOle32Sys       = windows.NewLazySystemDLL("ole32.dll")
	procCoInitEx      = modOle32Sys.NewProc("CoInitializeEx")
	procCoUninit      = modOle32Sys.NewProc("CoUninitialize")
	procCoCreateInst  = modOle32Sys.NewProc("CoCreateInstance")
	modOleAut32Sys    = windows.NewLazySystemDLL("oleaut32.dll")
	procDispCallFunc  = modOleAut32Sys.NewProc("DispCallFunc")
	modUser32Sys      = windows.NewLazySystemDLL("user32.dll")
	procLockWorkStn   = modUser32Sys.NewProc("LockWorkStation")
	procPostMessageW  = modUser32Sys.NewProc("PostMessageW")
	procSendInput     = modUser32Sys.NewProc("SendInput")
	clsidMMDevEnum    = windows.GUID{Data1: 0xBCDE0395, Data2: 0xE52F, Data3: 0x467C, Data4: [8]byte{0x8E, 0x3D, 0xC4, 0x57, 0x92, 0x91, 0x69, 0x2E}}
	iidIMMDevEnum     = windows.GUID{Data1: 0xA95664D2, Data2: 0x9614, Data3: 0x4F35, Data4: [8]byte{0xA7, 0x46, 0xDE, 0x8D, 0xB6, 0x36, 0x17, 0xE6}}
	iidIAudioEndptVol = windows.GUID{Data1: 0x5CDF2C82, Data2: 0x841E, Data3: 0x4546, Data4: [8]byte{0x97, 0x22, 0x0C, 0xF7, 0x40, 0x78, 0x22, 0x9A}}
)

type winKeybdInput struct {
	WVk         uint16
	WScan       uint16
	DwFlags     uint32
	Time        uint32
	DwExtraInfo uintptr
}

type winInput struct {
	Type uint32
	_    uint32
	Ki   winKeybdInput
	_    [8]byte // pad union to sizeof(MOUSEINPUT) = 32 bytes on amd64
}

var _ [40]byte = [unsafe.Sizeof(winInput{})]byte{}

// oleVariant matches the Win32/Win64 VARIANT layout (16 bytes on 386, 24 bytes on amd64/arm64).
type oleVariant struct {
	vt         uint16
	wReserved1 uint16
	wReserved2 uint16
	wReserved3 uint16
	valLo      uintptr
	valHi      uintptr
}

var _ [8 + 2*unsafe.Sizeof(uintptr(0))]byte = [unsafe.Sizeof(oleVariant{})]byte{}

type windowsSystemController struct {
	logger *slog.Logger
	mu     sync.Mutex
}

func newWindowsSystemController(logger *slog.Logger) *windowsSystemController {
	return &windowsSystemController{logger: logger}
}

func (s *windowsSystemController) GetAudioState(ctx context.Context) (AudioState, error) {
	if err := ctx.Err(); err != nil {
		return AudioState{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	var state AudioState
	err := withEndpointVolume(func(vol uintptr) error {
		st, err := readEndpointState(vol)
		if err != nil {
			return err
		}
		state = st
		return nil
	})
	if err != nil {
		return AudioState{Available: false}, nil
	}
	return state, nil
}

func (s *windowsSystemController) AdjustVolume(ctx context.Context, delta int) (AudioState, error) {
	if err := ctx.Err(); err != nil {
		return AudioState{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	var state AudioState
	err := withEndpointVolume(func(vol uintptr) error {
		cur, err := readEndpointState(vol)
		if err != nil {
			return err
		}
		target := clampInt(cur.Volume+delta, 0, 100)
		if err := setEndpointPercent(vol, target); err != nil {
			return err
		}
		if cur.Muted && delta > 0 {
			_ = setEndpointMute(vol, false)
		}
		state, err = readEndpointState(vol)
		return err
	})
	return state, err
}

func (s *windowsSystemController) SetVolume(ctx context.Context, level int) (AudioState, error) {
	if err := ctx.Err(); err != nil {
		return AudioState{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	target := clampInt(level, 0, 100)
	var state AudioState
	err := withEndpointVolume(func(vol uintptr) error {
		if err := setEndpointPercent(vol, target); err != nil {
			return err
		}
		var err error
		state, err = readEndpointState(vol)
		return err
	})
	return state, err
}

func (s *windowsSystemController) ToggleMute(ctx context.Context) (AudioState, error) {
	if err := ctx.Err(); err != nil {
		return AudioState{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	var state AudioState
	err := withEndpointVolume(func(vol uintptr) error {
		cur, err := readEndpointState(vol)
		if err != nil {
			return err
		}
		if err := setEndpointMute(vol, !cur.Muted); err != nil {
			return err
		}
		state, err = readEndpointState(vol)
		return err
	})
	return state, err
}

func (s *windowsSystemController) ExecuteSystemAction(ctx context.Context, target string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	switch strings.TrimSpace(target) {
	case "lock_screen":
		r, _, callErr := procLockWorkStn.Call()
		if r == 0 {
			return fmt.Errorf("LockWorkStation failed: %w", callErr)
		}
		return nil
	case "display_off":
		r, _, callErr := procPostMessageW.Call(hwndBroadcast, wmSysCommand, scMonitorPower, 2)
		if r == 0 {
			return fmt.Errorf("PostMessageW(SC_MONITORPOWER) failed: %w", callErr)
		}
		return nil
	case "mute_toggle":
		_, err := s.ToggleMute(ctx)
		return err
	case "volume_up":
		_, err := s.AdjustVolume(ctx, DefaultVolumeStep)
		return err
	case "volume_down":
		_, err := s.AdjustVolume(ctx, -DefaultVolumeStep)
		return err
	case "media_play_pause":
		return sendKeyCombo(vkMediaPlayPause)
	case "screenshot":
		return sendKeyCombo(vkLWin, vkLShift, vkKeyS)
	default:
		return fmt.Errorf("%w: unknown system target %q", ErrInvalidActionTarget, target)
	}
}

func sendKeyCombo(vks ...uint16) error {
	inputs := make([]winInput, 0, len(vks)*2)
	for _, vk := range vks {
		inputs = append(inputs, winInput{
			Type: inputKeyboard,
			Ki:   winKeybdInput{WVk: vk},
		})
	}
	for _, vk := range slices.Backward(vks) {
		inputs = append(inputs, winInput{
			Type: inputKeyboard,
			Ki:   winKeybdInput{WVk: vk, DwFlags: keyeventfKeyUp},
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

// withEndpointVolume runs fn on a locked OS thread with COM initialized and the
// default render endpoint's IAudioEndpointVolume activated, releasing all COM
// interfaces before returning so idle CPU stays 0.0%.
func withEndpointVolume(fn func(vol uintptr) error) error {
	errCh := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		hr, _, _ := procCoInitEx.Call(0, coinitMultithreaded)
		needUninit := hr == 0 || hr == hrFalseSuccess
		if !needUninit && hrCode(hr) != hrRPCChangedMode {
			errCh <- fmt.Errorf("CoInitializeEx failed: 0x%x", hrCode(hr))
			return
		}
		if needUninit {
			defer func() { _, _, _ = procCoUninit.Call() }()
		}

		var enumPtr uintptr
		hr, _, _ = procCoCreateInst.Call(
			uintptr(unsafe.Pointer(&clsidMMDevEnum)),
			0,
			clsctxAll,
			uintptr(unsafe.Pointer(&iidIMMDevEnum)),
			uintptr(unsafe.Pointer(&enumPtr)),
		)
		if hrFailed(hr) || enumPtr == 0 {
			errCh <- fmt.Errorf("CoCreateInstance(MMDeviceEnumerator) failed: 0x%x", hrCode(hr))
			return
		}
		defer comRelease(enumPtr)

		var devPtr uintptr
		// IMMDeviceEnumerator::GetDefaultAudioEndpoint is vtable index 4.
		hr, _, _ = syscall.SyscallN(comVtableFn(enumPtr, 4), enumPtr, eRender, eConsole, uintptr(unsafe.Pointer(&devPtr)))
		if hrFailed(hr) || devPtr == 0 {
			errCh <- fmt.Errorf("GetDefaultAudioEndpoint failed: 0x%x", hrCode(hr))
			return
		}
		defer comRelease(devPtr)

		var volPtr uintptr
		// IMMDevice::Activate is vtable index 3.
		hr, _, _ = syscall.SyscallN(
			comVtableFn(devPtr, 3),
			devPtr,
			uintptr(unsafe.Pointer(&iidIAudioEndptVol)),
			clsctxAll,
			0,
			uintptr(unsafe.Pointer(&volPtr)),
		)
		if hrFailed(hr) || volPtr == 0 {
			errCh <- fmt.Errorf("IMMDevice::Activate(IAudioEndpointVolume) failed: 0x%x", hrCode(hr))
			return
		}
		defer comRelease(volPtr)

		errCh <- fn(volPtr)
	}()
	return <-errCh
}

func readEndpointState(volPtr uintptr) (AudioState, error) {
	var scalar float32
	// IAudioEndpointVolume::GetMasterVolumeLevelScalar is vtable index 9 (pointer arg, ABI-safe).
	hr, _, _ := syscall.SyscallN(comVtableFn(volPtr, 9), volPtr, uintptr(unsafe.Pointer(&scalar)))
	if hrFailed(hr) {
		return AudioState{}, fmt.Errorf("GetMasterVolumeLevelScalar failed: 0x%x", hrCode(hr))
	}
	var muted int32
	// IAudioEndpointVolume::GetMute is vtable index 15 (pointer arg, ABI-safe).
	hr, _, _ = syscall.SyscallN(comVtableFn(volPtr, 15), volPtr, uintptr(unsafe.Pointer(&muted)))
	if hrFailed(hr) {
		return AudioState{}, fmt.Errorf("GetMute failed: 0x%x", hrCode(hr))
	}
	return AudioState{
		Volume:    clampInt(int(math.Round(float64(scalar)*100)), 0, 100),
		Muted:     muted != 0,
		Available: true,
	}, nil
}

func setEndpointMute(volPtr uintptr, muted bool) error {
	var b int32
	if muted {
		b = 1
	}
	// IAudioEndpointVolume::SetMute is vtable index 14 (integer arg, ABI-safe).
	hr, _, _ := syscall.SyscallN(comVtableFn(volPtr, 14), volPtr, uintptr(b), 0)
	if hrFailed(hr) {
		return fmt.Errorf("SetMute failed: 0x%x", hrCode(hr))
	}
	return nil
}

// setEndpointPercent sets the exact 0..100% master volume scalar via oleaut32!DispCallFunc
// calling IAudioEndpointVolume::SetMasterVolumeLevelScalar (vtable 7). DispCallFunc takes
// integer/pointer-only arguments through syscall.SyscallN and natively marshals VT_R4 into XMM1
// on Win64, avoiding the 2%-quantized (+6/-4) rounding of VolumeStepUp/VolumeStepDown.
// Falls back to stepEndpointToPercent if DispCallFunc is unavailable.
func setEndpointPercent(volPtr uintptr, targetPct int) error {
	if err := setEndpointScalarDisp(volPtr, targetPct); err == nil {
		return nil
	}
	return stepEndpointToPercent(volPtr, targetPct)
}

func setEndpointScalarDisp(volPtr uintptr, targetPct int) error {
	scalar := float32(clampInt(targetPct, 0, 100)) / 100.0
	ptrVT := uint16(oleVTUI8)
	if unsafe.Sizeof(uintptr(0)) == 4 {
		ptrVT = oleVTUI4
	}
	argLevel := oleVariant{
		vt:    oleVTR4,
		valLo: uintptr(math.Float32bits(scalar)),
	}
	argCtx := oleVariant{
		vt:    ptrVT,
		valLo: 0,
	}
	vts := [2]uint16{oleVTR4, ptrVT}
	argPtrs := [2]*oleVariant{&argLevel, &argCtx}
	var result oleVariant

	oVft := uintptr(vtableSetMasterVolumeLevelScalar) * unsafe.Sizeof(uintptr(0))
	hr, _, _ := procDispCallFunc.Call(
		volPtr,
		oVft,
		oleCCStdCall,
		oleVTI4,
		uintptr(len(vts)),
		uintptr(unsafe.Pointer(&vts[0])),
		uintptr(unsafe.Pointer(&argPtrs[0])),
		uintptr(unsafe.Pointer(&result)),
	)
	runtime.KeepAlive(&argLevel)
	runtime.KeepAlive(&argCtx)
	runtime.KeepAlive(&vts)
	runtime.KeepAlive(&argPtrs)
	runtime.KeepAlive(&result)
	if hrFailed(hr) {
		return fmt.Errorf("DispCallFunc(SetMasterVolumeLevelScalar) failed: 0x%x", hrCode(hr))
	}
	if hrFailed(result.valLo) {
		return fmt.Errorf("SetMasterVolumeLevelScalar failed: 0x%x", hrCode(result.valLo))
	}
	return nil
}

// stepEndpointToPercent adjusts master volume using integer-only IAudioEndpointVolume
// GetVolumeStepInfo (vtable 16), VolumeStepUp (17), and VolumeStepDown (18) as a fallback.
func stepEndpointToPercent(volPtr uintptr, targetPct int) error {
	var curStep, stepCount uint32
	hr, _, _ := syscall.SyscallN(
		comVtableFn(volPtr, 16),
		volPtr,
		uintptr(unsafe.Pointer(&curStep)),
		uintptr(unsafe.Pointer(&stepCount)),
	)
	if hrFailed(hr) || stepCount < 2 {
		return errors.New("GetVolumeStepInfo unavailable")
	}
	maxStep := stepCount - 1
	targetStep := uint32(math.Round(float64(clampInt(targetPct, 0, 100)) * float64(maxStep) / 100.0))
	if targetStep == curStep {
		return nil
	}
	var vtableIdx uintptr = 17 // VolumeStepUp
	diff := int(targetStep) - int(curStep)
	if diff < 0 {
		vtableIdx = 18 // VolumeStepDown
		diff = -diff
	}
	if diff > maxVolumeStepIter {
		diff = maxVolumeStepIter
	}
	fn := comVtableFn(volPtr, vtableIdx)
	for range diff {
		hr, _, _ = syscall.SyscallN(fn, volPtr, 0)
		if hrFailed(hr) {
			return fmt.Errorf("volume step failed: 0x%x", hrCode(hr))
		}
	}
	return nil
}

func hrCode(hr uintptr) uint32 {
	return uint32(hr & 0xFFFFFFFF)
}

func hrFailed(hr uintptr) bool {
	return hr&0x80000000 != 0
}

func comVtableFn(obj uintptr, index uintptr) uintptr {
	vtablePtr := *(**uintptr)(unsafe.Pointer(&obj))
	fnAddr := *vtablePtr + index*unsafe.Sizeof(uintptr(0))
	fnPtr := *(**uintptr)(unsafe.Pointer(&fnAddr))
	return *fnPtr
}

func comRelease(obj uintptr) {
	if obj == 0 {
		return
	}
	_, _, _ = syscall.SyscallN(comVtableFn(obj, 2), obj)
}

func clampInt(v, lo, hi int) int {
	return min(max(v, lo), hi)
}
