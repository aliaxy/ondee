//go:build darwin

package platform

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os/exec"
	"strings"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

const (
	kAudioObjectSystemObject      uint32 = 1
	kAudioObjectPropertyScopeGlob uint32 = 0x676C6F62 // 'glob'
	kAudioDevicePropertyScopeOut  uint32 = 0x6F757470 // 'outp'
	kAudioObjectPropertyElemMain  uint32 = 0
	kAudioHardwareDefaultOutDev   uint32 = 0x644F7574 // 'dOut'
	kAudioVirtualMainVolume       uint32 = 0x766D7663 // 'vmvc'
	kAudioDeviceVolumeScalar      uint32 = 0x766F6C6D // 'volm'
	kAudioDeviceMute              uint32 = 0x6D757465 // 'mute'

	nxSysDefined              uint32 = 14
	nxSubtypeAuxControlButton uint16 = 8
	nxKeyTypePlay             uint32 = 16
	nxKeyStateDown            uint32 = 0x0A
	nxKeyStateUp              uint32 = 0x0B
	kIOHIDParamConnectType    uint32 = 1
)

type audioObjectPropertyAddress struct {
	Selector uint32
	Scope    uint32
	Element  uint32
}

type darwinSystemController struct {
	logger *slog.Logger
	mu     sync.Mutex

	caReady      bool
	caHasProp    func(objectID uint32, addr *audioObjectPropertyAddress) bool
	caGetProp    func(objectID uint32, addr *audioObjectPropertyAddress, qSize uint32, qData unsafe.Pointer, ioSize *uint32, outData unsafe.Pointer) int32
	caSetProp    func(objectID uint32, addr *audioObjectPropertyAddress, qSize uint32, qData unsafe.Pointer, inSize uint32, inData unsafe.Pointer) int32
	atReady      bool
	atHasProp    func(objectID uint32, addr *audioObjectPropertyAddress) bool
	atGetProp    func(objectID uint32, addr *audioObjectPropertyAddress, qSize uint32, qData unsafe.Pointer, ioSize *uint32, outData unsafe.Pointer) int32
	atSetProp    func(objectID uint32, addr *audioObjectPropertyAddress, qSize uint32, qData unsafe.Pointer, inSize uint32, inData unsafe.Pointer) int32
	lockScreenFn func()

	ioReady         bool
	ioMatching      func(name string) uintptr
	ioGetMatching   func(mainPort uint32, matching uintptr) uint32
	ioSetCFProp     func(entry uint32, propName uintptr, propVal uintptr) int32
	ioServiceOpen   func(service uint32, owningTask uint32, connType uint32, connect *uint32) int32
	ioServiceClose  func(connect uint32) int32
	ioObjectRelease func(object uint32) int32
	ioHIDPostEvent  func(connect uint32, eventType uint32, location uint32, eventData unsafe.Pointer, version uint32, flags uint32, setCursor bool) int32
	machTaskSelf    uint32
	cfStrReqIdle    uintptr
	cfBoolTrue      uintptr
}

func newDarwinSystemController(logger *slog.Logger) *darwinSystemController {
	s := &darwinSystemController{logger: logger}
	s.initCoreAudio()
	s.initLoginFramework()
	s.initIOKit()
	return s
}

func (s *darwinSystemController) initCoreAudio() {
	caLib, err := purego.Dlopen("/System/Library/Frameworks/CoreAudio.framework/CoreAudio", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err == nil {
		purego.RegisterLibFunc(&s.caHasProp, caLib, "AudioObjectHasProperty")
		purego.RegisterLibFunc(&s.caGetProp, caLib, "AudioObjectGetPropertyData")
		purego.RegisterLibFunc(&s.caSetProp, caLib, "AudioObjectSetPropertyData")
		s.caReady = true
	}
	atLib, err := purego.Dlopen("/System/Library/Frameworks/AudioToolbox.framework/AudioToolbox", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err == nil {
		purego.RegisterLibFunc(&s.atHasProp, atLib, "AudioHardwareServiceHasProperty")
		purego.RegisterLibFunc(&s.atGetProp, atLib, "AudioHardwareServiceGetPropertyData")
		purego.RegisterLibFunc(&s.atSetProp, atLib, "AudioHardwareServiceSetPropertyData")
		s.atReady = true
	}
}

func (s *darwinSystemController) initLoginFramework() {
	lib, err := purego.Dlopen("/System/Library/PrivateFrameworks/login.framework/Versions/A/login", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return
	}
	if _, symErr := purego.Dlsym(lib, "SACLockScreenImmediate"); symErr == nil {
		purego.RegisterLibFunc(&s.lockScreenFn, lib, "SACLockScreenImmediate")
	}
}

func (s *darwinSystemController) initIOKit() {
	ioLib, err := purego.Dlopen("/System/Library/Frameworks/IOKit.framework/IOKit", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return
	}
	cfLib, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return
	}
	sysLib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return
	}

	var cfStrCreate func(alloc uintptr, cStr string, encoding uint32) uintptr
	purego.RegisterLibFunc(&cfStrCreate, cfLib, "CFStringCreateWithCString")
	boolTrueSym, err := purego.Dlsym(cfLib, "kCFBooleanTrue")
	if err != nil {
		return
	}
	// kCFBooleanTrue is a pointer-sized global containing the CFBooleanRef.
	s.cfBoolTrue = derefUintptr(boolTrueSym)
	s.cfStrReqIdle = cfStrCreate(0, "IORequestIdle", cfStringEncodingUTF8)

	if taskSym, err := purego.Dlsym(sysLib, "mach_task_self_"); err == nil {
		s.machTaskSelf = derefUint32(taskSym)
	}

	purego.RegisterLibFunc(&s.ioMatching, ioLib, "IOServiceMatching")
	purego.RegisterLibFunc(&s.ioGetMatching, ioLib, "IOServiceGetMatchingService")
	purego.RegisterLibFunc(&s.ioSetCFProp, ioLib, "IORegistryEntrySetCFProperty")
	purego.RegisterLibFunc(&s.ioServiceOpen, ioLib, "IOServiceOpen")
	purego.RegisterLibFunc(&s.ioServiceClose, ioLib, "IOServiceClose")
	purego.RegisterLibFunc(&s.ioObjectRelease, ioLib, "IOObjectRelease")
	purego.RegisterLibFunc(&s.ioHIDPostEvent, ioLib, "IOHIDPostEvent")
	s.ioReady = true
}

func (s *darwinSystemController) GetAudioState(ctx context.Context) (AudioState, error) {
	if err := ctx.Err(); err != nil {
		return AudioState{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.readAudioStateLocked()
}

func (s *darwinSystemController) AdjustVolume(ctx context.Context, delta int) (AudioState, error) {
	if err := ctx.Err(); err != nil {
		return AudioState{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	cur, err := s.readAudioStateLocked()
	if err != nil {
		return AudioState{}, err
	}
	if !cur.Available {
		return cur, errors.New("no adjustable audio output device")
	}
	next := clampInt(cur.Volume+delta, 0, 100)
	if err := s.writeVolumeLocked(next); err != nil {
		return cur, err
	}
	if cur.Muted && delta > 0 {
		_ = s.writeMuteLocked(false)
	}
	return s.readAudioStateLocked()
}

func (s *darwinSystemController) SetVolume(ctx context.Context, level int) (AudioState, error) {
	if err := ctx.Err(); err != nil {
		return AudioState{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	level = clampInt(level, 0, 100)
	if err := s.writeVolumeLocked(level); err != nil {
		return AudioState{}, err
	}
	return s.readAudioStateLocked()
}

func (s *darwinSystemController) ToggleMute(ctx context.Context) (AudioState, error) {
	if err := ctx.Err(); err != nil {
		return AudioState{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	cur, err := s.readAudioStateLocked()
	if err != nil {
		return AudioState{}, err
	}
	if !cur.Available {
		return cur, errors.New("no adjustable audio output device")
	}
	if err := s.writeMuteLocked(!cur.Muted); err != nil {
		return cur, err
	}
	return s.readAudioStateLocked()
}

func (s *darwinSystemController) ExecuteSystemAction(ctx context.Context, target string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	switch strings.TrimSpace(target) {
	case "lock_screen":
		if s.lockScreenFn == nil {
			return errors.New("SACLockScreenImmediate unavailable")
		}
		s.lockScreenFn()
		return nil
	case "display_off":
		if s.sleepDisplayIOKit() {
			return nil
		}
		cmd := exec.CommandContext(ctx, "/usr/bin/pmset", "displaysleepnow")
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("display_off failed: %w (%s)", err, strings.TrimSpace(string(out)))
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
		return s.postHIDAuxKey(nxKeyTypePlay)
	case "screenshot":
		cmd := exec.CommandContext(ctx, "/usr/bin/open", "-b", "com.apple.screenshot.launcher")
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("screenshot launcher failed: %w (%s)", err, strings.TrimSpace(string(out)))
		}
		return nil
	default:
		return fmt.Errorf("%w: unknown system target %q", ErrInvalidActionTarget, target)
	}
}

func (s *darwinSystemController) defaultOutputDeviceLocked() (uint32, bool) {
	if !s.caReady {
		return 0, false
	}
	addr := audioObjectPropertyAddress{
		Selector: kAudioHardwareDefaultOutDev,
		Scope:    kAudioObjectPropertyScopeGlob,
		Element:  kAudioObjectPropertyElemMain,
	}
	var devID uint32
	size := uint32(unsafe.Sizeof(devID))
	if st := s.caGetProp(kAudioObjectSystemObject, &addr, 0, nil, &size, unsafe.Pointer(&devID)); st != 0 || devID == 0 {
		return 0, false
	}
	return devID, true
}

func (s *darwinSystemController) readAudioStateLocked() (AudioState, error) {
	devID, ok := s.defaultOutputDeviceLocked()
	if !ok {
		return AudioState{Available: false}, nil
	}

	vol, volOK := s.readVolumeLocked(devID)
	muted, muteOK := s.readMuteLocked(devID)
	if !volOK && !muteOK {
		return AudioState{Available: false}, nil
	}
	return AudioState{
		Volume:    vol,
		Muted:     muted,
		Available: true,
	}, nil
}

func (s *darwinSystemController) readVolumeLocked(devID uint32) (int, bool) {
	if s.atReady {
		addr := audioObjectPropertyAddress{
			Selector: kAudioVirtualMainVolume,
			Scope:    kAudioDevicePropertyScopeOut,
			Element:  kAudioObjectPropertyElemMain,
		}
		if s.atHasProp(devID, &addr) {
			var scalar float32
			size := uint32(unsafe.Sizeof(scalar))
			if s.atGetProp(devID, &addr, 0, nil, &size, unsafe.Pointer(&scalar)) == 0 {
				return clampInt(int(math.Round(float64(scalar)*100)), 0, 100), true
			}
		}
	}
	for _, elem := range []uint32{0, 1, 2} {
		addr := audioObjectPropertyAddress{
			Selector: kAudioDeviceVolumeScalar,
			Scope:    kAudioDevicePropertyScopeOut,
			Element:  elem,
		}
		if !s.caHasProp(devID, &addr) {
			continue
		}
		var scalar float32
		size := uint32(unsafe.Sizeof(scalar))
		if s.caGetProp(devID, &addr, 0, nil, &size, unsafe.Pointer(&scalar)) == 0 {
			return clampInt(int(math.Round(float64(scalar)*100)), 0, 100), true
		}
	}
	return 0, false
}

func (s *darwinSystemController) writeVolumeLocked(level int) error {
	devID, ok := s.defaultOutputDeviceLocked()
	if !ok {
		return errors.New("no default audio output device")
	}
	scalar := float32(clampInt(level, 0, 100)) / 100.0
	size := uint32(unsafe.Sizeof(scalar))

	if s.atReady {
		addr := audioObjectPropertyAddress{
			Selector: kAudioVirtualMainVolume,
			Scope:    kAudioDevicePropertyScopeOut,
			Element:  kAudioObjectPropertyElemMain,
		}
		if s.atHasProp(devID, &addr) && s.atSetProp(devID, &addr, 0, nil, size, unsafe.Pointer(&scalar)) == 0 {
			return nil
		}
	}
	var wrote bool
	for _, elem := range []uint32{0, 1, 2} {
		addr := audioObjectPropertyAddress{
			Selector: kAudioDeviceVolumeScalar,
			Scope:    kAudioDevicePropertyScopeOut,
			Element:  elem,
		}
		if s.caHasProp(devID, &addr) && s.caSetProp(devID, &addr, 0, nil, size, unsafe.Pointer(&scalar)) == 0 {
			wrote = true
			if elem == 0 {
				return nil
			}
		}
	}
	if !wrote {
		return errors.New("audio output device does not support volume control")
	}
	return nil
}

func (s *darwinSystemController) readMuteLocked(devID uint32) (bool, bool) {
	for _, elem := range []uint32{0, 1} {
		addr := audioObjectPropertyAddress{
			Selector: kAudioDeviceMute,
			Scope:    kAudioDevicePropertyScopeOut,
			Element:  elem,
		}
		if !s.caHasProp(devID, &addr) {
			continue
		}
		var val uint32
		size := uint32(unsafe.Sizeof(val))
		if s.caGetProp(devID, &addr, 0, nil, &size, unsafe.Pointer(&val)) == 0 {
			return val != 0, true
		}
	}
	return false, false
}

func (s *darwinSystemController) writeMuteLocked(muted bool) error {
	devID, ok := s.defaultOutputDeviceLocked()
	if !ok {
		return errors.New("no default audio output device")
	}
	var val uint32
	if muted {
		val = 1
	}
	size := uint32(unsafe.Sizeof(val))
	var wrote bool
	for _, elem := range []uint32{0, 1} {
		addr := audioObjectPropertyAddress{
			Selector: kAudioDeviceMute,
			Scope:    kAudioDevicePropertyScopeOut,
			Element:  elem,
		}
		if s.caHasProp(devID, &addr) && s.caSetProp(devID, &addr, 0, nil, size, unsafe.Pointer(&val)) == 0 {
			wrote = true
			if elem == 0 {
				return nil
			}
		}
	}
	if !wrote {
		return errors.New("audio output device does not support mute")
	}
	return nil
}

func (s *darwinSystemController) sleepDisplayIOKit() bool {
	if !s.ioReady || s.cfStrReqIdle == 0 || s.cfBoolTrue == 0 {
		return false
	}
	matching := s.ioMatching("IODisplayWrangler")
	if matching == 0 {
		return false
	}
	svc := s.ioGetMatching(0, matching)
	if svc == 0 {
		return false
	}
	defer s.ioObjectRelease(svc)
	return s.ioSetCFProp(svc, s.cfStrReqIdle, s.cfBoolTrue) == kernSuccess
}

func (s *darwinSystemController) postHIDAuxKey(keyType uint32) error {
	if !s.ioReady || s.machTaskSelf == 0 {
		return errors.New("IOHIDSystem unavailable")
	}
	matching := s.ioMatching("IOHIDSystem")
	if matching == 0 {
		return errors.New("IOServiceMatching(IOHIDSystem) failed")
	}
	svc := s.ioGetMatching(0, matching)
	if svc == 0 {
		return errors.New("IOHIDSystem service not found")
	}
	defer s.ioObjectRelease(svc)

	var conn uint32
	if st := s.ioServiceOpen(svc, s.machTaskSelf, kIOHIDParamConnectType, &conn); st != kernSuccess {
		return fmt.Errorf("IOServiceOpen(IOHIDSystem) failed: %d", st)
	}
	defer s.ioServiceClose(conn)

	for _, state := range []uint32{nxKeyStateDown, nxKeyStateUp} {
		var ev [48]byte
		// NXEventData.compound: reserved(0..1), subType(2..3), misc.L[0](4..7).
		binary.LittleEndian.PutUint16(ev[2:4], nxSubtypeAuxControlButton)
		binary.LittleEndian.PutUint32(ev[4:8], (keyType<<16)|(state<<8))
		if st := s.ioHIDPostEvent(conn, nxSysDefined, 0, unsafe.Pointer(&ev[0]), 0, 0, false); st != kernSuccess {
			return fmt.Errorf("IOHIDPostEvent failed: %d", st)
		}
	}
	return nil
}

func clampInt(v, lo, hi int) int {
	return min(max(v, lo), hi)
}

func derefUintptr(addr uintptr) uintptr {
	p := *(**uintptr)(unsafe.Pointer(&addr))
	return *p
}

func derefUint32(addr uintptr) uint32 {
	p := *(**uint32)(unsafe.Pointer(&addr))
	return *p
}
