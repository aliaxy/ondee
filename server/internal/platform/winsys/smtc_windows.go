//go:build windows

package winsys

import (
	"fmt"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	roInitMultithreaded = 1
	asyncStatusStarted  = 0
	asyncStatusComplete = 1

	smtcPlaybackPlaying = 4
	smtcPlaybackPaused  = 5
	smtcPollTimeout     = 1200 * time.Millisecond
	smtcMaxArtBytes     = 2 << 20 // 2 MiB
	winrtTicksPerMS     = 10000
)

var (
	modCombase          = windows.NewLazySystemDLL("combase.dll")
	procRoInitialize    = modCombase.NewProc("RoInitialize")
	procRoUninitialize  = modCombase.NewProc("RoUninitialize")
	procRoGetActFactory = modCombase.NewProc("RoGetActivationFactory")
	procWinCreateStrRef = modCombase.NewProc("WindowsCreateStringReference")
	procWinGetStrRawBuf = modCombase.NewProc("WindowsGetStringRawBuffer")
	procWinDeleteStr    = modCombase.NewProc("WindowsDeleteString")

	// Windows.Media.Control.GlobalSystemMediaTransportControlsSessionManagerStatics
	iidSMTCManagerStatics = windows.GUID{
		Data1: 0x2050c4ee,
		Data2: 0x11a0,
		Data3: 0x57de,
		Data4: [8]byte{0xae, 0xd7, 0xc9, 0x7c, 0x70, 0x33, 0x82, 0x45},
	}
	// Windows.Foundation.IAsyncInfo
	iidIAsyncInfo = windows.GUID{
		Data1: 0x00000036,
		Data2: 0x0000,
		Data3: 0x0000,
		Data4: [8]byte{0xc0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46},
	}
	// Windows.Storage.Streams.IBufferFactory
	iidIBufferFactory = windows.GUID{
		Data1: 0x71af914d,
		Data2: 0xc10f,
		Data3: 0x484b,
		Data4: [8]byte{0xbc, 0x50, 0x14, 0xbc, 0x62, 0x3b, 0x3a, 0x27},
	}
	// Windows.Storage.Streams.IBufferByteAccess
	iidIBufferByteAccess = windows.GUID{
		Data1: 0x905a0fef,
		Data2: 0xbc53,
		Data3: 0x11df,
		Data4: [8]byte{0x8c, 0x49, 0x00, 0x1e, 0x4f, 0xc6, 0x86, 0xda},
	}
	// Windows.Storage.Streams.IInputStream
	iidIInputStream = windows.GUID{
		Data1: 0x905a0fe2,
		Data2: 0xbc53,
		Data3: 0x11df,
		Data4: [8]byte{0x8c, 0x49, 0x00, 0x1e, 0x4f, 0xc6, 0x86, 0xda},
	}
)

type hstringHeader struct {
	Reserved [24]byte
}

// SMTCSnapshot holds one read of the active Windows SMTC media session.
type SMTCSnapshot struct {
	Available  bool
	Playing    bool
	Title      string
	Artist     string
	AppID      string
	PositionMS int64
	DurationMS int64
	ArtRaw     []byte
}

// ReadSMTC queries the current Windows GlobalSystemMediaTransportControls session
// purely via in-process WinRT COM (CGO_ENABLED=0, zero subprocesses).
// Thumbnail bytes are only read when wantArt(appID, title, artist) returns true.
func ReadSMTC(wantArt func(appID, title, artist string) bool) (SMTCSnapshot, error) {
	if procRoInitialize.Find() != nil || procRoGetActFactory.Find() != nil {
		return SMTCSnapshot{}, fmt.Errorf("winrt combase unavailable")
	}

	type res struct {
		snap SMTCSnapshot
		err  error
	}
	ch := make(chan res, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		s, err := readSMTCOnThread(wantArt)
		ch <- res{snap: s, err: err}
	}()
	out := <-ch
	return out.snap, out.err
}

func readSMTCOnThread(wantArt func(appID, title, artist string) bool) (SMTCSnapshot, error) {
	hr, _, _ := procRoInitialize.Call(roInitMultithreaded)
	needUninit := hr == 0 || hr == 1 // S_OK or S_FALSE
	if needUninit {
		defer func() { _, _, _ = procRoUninitialize.Call() }()
	}

	statics, err := winrtActivationFactory(
		"Windows.Media.Control.GlobalSystemMediaTransportControlsSessionManager",
		&iidSMTCManagerStatics,
	)
	if err != nil {
		return SMTCSnapshot{}, err
	}
	defer winrtRelease(statics)

	// IGlobalSystemMediaTransportControlsSessionManagerStatics::RequestAsync (vtable 6).
	var mgrOp uintptr
	hr, _, _ = syscall.SyscallN(winrtVtbl(statics, 6), statics, uintptr(unsafe.Pointer(&mgrOp)))
	if winrtFailed(hr) || mgrOp == 0 {
		return SMTCSnapshot{}, fmt.Errorf("SMTC RequestAsync failed: 0x%x", uint32(hr))
	}
	defer winrtRelease(mgrOp)

	mgrPtr, err := waitAsyncPtr(mgrOp)
	if err != nil || mgrPtr == 0 {
		return SMTCSnapshot{}, err
	}
	defer winrtRelease(mgrPtr)

	// GetCurrentSession (vtable 6).
	var session uintptr
	hr, _, _ = syscall.SyscallN(winrtVtbl(mgrPtr, 6), mgrPtr, uintptr(unsafe.Pointer(&session)))
	if winrtFailed(hr) || session == 0 {
		return SMTCSnapshot{Available: false}, nil
	}
	defer winrtRelease(session)

	var out SMTCSnapshot
	// get_SourceAppUserModelId (vtable 6).
	var appHS uintptr
	if hr, _, _ = syscall.SyscallN(winrtVtbl(session, 6), session, uintptr(unsafe.Pointer(&appHS))); !winrtFailed(hr) && appHS != 0 {
		out.AppID = consumeHString(appHS)
	}

	// GetPlaybackInfo (vtable 8) -> get_PlaybackStatus (vtable 8).
	var pbInfo uintptr
	if hr, _, _ = syscall.SyscallN(winrtVtbl(session, 8), session, uintptr(unsafe.Pointer(&pbInfo))); !winrtFailed(hr) && pbInfo != 0 {
		var status int32
		if hr2, _, _ := syscall.SyscallN(winrtVtbl(pbInfo, 8), pbInfo, uintptr(unsafe.Pointer(&status))); !winrtFailed(hr2) {
			out.Playing = status == smtcPlaybackPlaying
			if status == smtcPlaybackPlaying || status == smtcPlaybackPaused {
				out.Available = true
			}
		}
		winrtRelease(pbInfo)
	}

	// GetTimelineProperties (vtable 7): get_StartTime(6), get_EndTime(7), get_Position(10).
	var tl uintptr
	if hr, _, _ = syscall.SyscallN(winrtVtbl(session, 7), session, uintptr(unsafe.Pointer(&tl))); !winrtFailed(hr) && tl != 0 {
		var startTicks, endTicks, posTicks int64
		_, _, _ = syscall.SyscallN(winrtVtbl(tl, 6), tl, uintptr(unsafe.Pointer(&startTicks)))
		_, _, _ = syscall.SyscallN(winrtVtbl(tl, 7), tl, uintptr(unsafe.Pointer(&endTicks)))
		_, _, _ = syscall.SyscallN(winrtVtbl(tl, 10), tl, uintptr(unsafe.Pointer(&posTicks)))
		if endTicks > startTicks {
			out.DurationMS = (endTicks - startTicks) / winrtTicksPerMS
		}
		if posTicks >= startTicks {
			out.PositionMS = (posTicks - startTicks) / winrtTicksPerMS
		}
		winrtRelease(tl)
	}

	// TryGetMediaPropertiesAsync (vtable 9).
	var propsOp uintptr
	if hr, _, _ = syscall.SyscallN(winrtVtbl(session, 9), session, uintptr(unsafe.Pointer(&propsOp))); !winrtFailed(hr) && propsOp != 0 {
		defer winrtRelease(propsOp)
		if props, waitErr := waitAsyncPtr(propsOp); waitErr == nil && props != 0 {
			defer winrtRelease(props)
			var titleHS, artistHS uintptr
			if hr2, _, _ := syscall.SyscallN(winrtVtbl(props, 6), props, uintptr(unsafe.Pointer(&titleHS))); !winrtFailed(hr2) && titleHS != 0 {
				out.Title = consumeHString(titleHS)
			}
			if hr2, _, _ := syscall.SyscallN(winrtVtbl(props, 8), props, uintptr(unsafe.Pointer(&artistHS))); !winrtFailed(hr2) && artistHS != 0 {
				out.Artist = consumeHString(artistHS)
			}
			if out.Title != "" {
				out.Available = true
			}
			if out.Title != "" && wantArt != nil && wantArt(out.AppID, out.Title, out.Artist) {
				var thumbRef uintptr
				// get_Thumbnail (vtable 14) -> IRandomAccessStreamReference.
				if hr2, _, _ := syscall.SyscallN(winrtVtbl(props, 14), props, uintptr(unsafe.Pointer(&thumbRef))); !winrtFailed(hr2) && thumbRef != 0 {
					out.ArtRaw = readStreamRefBytes(thumbRef)
					winrtRelease(thumbRef)
				}
			}
		}
	}

	return out, nil
}

func readStreamRefBytes(streamRef uintptr) []byte {
	// IRandomAccessStreamReference::OpenReadAsync (vtable 6).
	var openOp uintptr
	hr, _, _ := syscall.SyscallN(winrtVtbl(streamRef, 6), streamRef, uintptr(unsafe.Pointer(&openOp)))
	if winrtFailed(hr) || openOp == 0 {
		return nil
	}
	defer winrtRelease(openOp)

	stream, err := waitAsyncPtr(openOp)
	if err != nil || stream == 0 {
		return nil
	}
	defer winrtRelease(stream)

	// IRandomAccessStream::get_Size (vtable 6).
	var size uint64
	if hr, _, _ = syscall.SyscallN(winrtVtbl(stream, 6), stream, uintptr(unsafe.Pointer(&size))); winrtFailed(hr) || size == 0 || size > smtcMaxArtBytes {
		return nil
	}

	// QueryInterface for IInputStream.
	var inStream uintptr
	if hr, _, _ = syscall.SyscallN(winrtVtbl(stream, 0), stream, uintptr(unsafe.Pointer(&iidIInputStream)), uintptr(unsafe.Pointer(&inStream))); winrtFailed(hr) || inStream == 0 {
		return nil
	}
	defer winrtRelease(inStream)

	bufFactory, err := winrtActivationFactory("Windows.Storage.Streams.Buffer", &iidIBufferFactory)
	if err != nil {
		return nil
	}
	defer winrtRelease(bufFactory)

	var bufPtr uintptr
	// IBufferFactory::Create (vtable 6).
	if hr, _, _ = syscall.SyscallN(winrtVtbl(bufFactory, 6), bufFactory, uintptr(size), uintptr(unsafe.Pointer(&bufPtr))); winrtFailed(hr) || bufPtr == 0 {
		return nil
	}
	defer winrtRelease(bufPtr)

	// IInputStream::ReadAsync (vtable 6): (buffer, count, InputStreamOptions=0, &asyncOp).
	var readOp uintptr
	if hr, _, _ = syscall.SyscallN(winrtVtbl(inStream, 6), inStream, bufPtr, uintptr(size), 0, uintptr(unsafe.Pointer(&readOp))); winrtFailed(hr) || readOp == 0 {
		return nil
	}
	defer winrtRelease(readOp)

	resBuf, err := waitAsyncPtr(readOp)
	if err != nil || resBuf == 0 {
		return nil
	}
	defer winrtRelease(resBuf)

	// IBuffer::get_Length (vtable 7).
	var gotLen uint32
	if hr, _, _ = syscall.SyscallN(winrtVtbl(resBuf, 7), resBuf, uintptr(unsafe.Pointer(&gotLen))); winrtFailed(hr) || gotLen == 0 || gotLen > smtcMaxArtBytes {
		return nil
	}

	var byteAccess uintptr
	if hr, _, _ = syscall.SyscallN(winrtVtbl(resBuf, 0), resBuf, uintptr(unsafe.Pointer(&iidIBufferByteAccess)), uintptr(unsafe.Pointer(&byteAccess))); winrtFailed(hr) || byteAccess == 0 {
		return nil
	}
	defer winrtRelease(byteAccess)

	var rawPtr uintptr
	// IBufferByteAccess::Buffer (vtable 3).
	if hr, _, _ = syscall.SyscallN(winrtVtbl(byteAccess, 3), byteAccess, uintptr(unsafe.Pointer(&rawPtr))); winrtFailed(hr) || rawPtr == 0 {
		return nil
	}

	//nolint:gosec // G103: WinRT IBufferByteAccess returns a pinned contiguous byte buffer
	src := unsafe.Slice((*byte)(unsafe.Pointer(rawPtr)), gotLen)
	cp := make([]byte, gotLen)
	copy(cp, src)
	return cp
}

func waitAsyncPtr(op uintptr) (uintptr, error) {
	var asyncInfo uintptr
	hr, _, _ := syscall.SyscallN(winrtVtbl(op, 0), op, uintptr(unsafe.Pointer(&iidIAsyncInfo)), uintptr(unsafe.Pointer(&asyncInfo)))
	if winrtFailed(hr) || asyncInfo == 0 {
		return 0, fmt.Errorf("QI IAsyncInfo failed: 0x%x", uint32(hr))
	}
	defer winrtRelease(asyncInfo)

	deadline := time.Now().Add(smtcPollTimeout)
	for {
		var status uint32
		// IAsyncInfo::get_Status (vtable 7).
		hr, _, _ = syscall.SyscallN(winrtVtbl(asyncInfo, 7), asyncInfo, uintptr(unsafe.Pointer(&status)))
		if winrtFailed(hr) {
			return 0, fmt.Errorf("IAsyncInfo::get_Status failed: 0x%x", uint32(hr))
		}
		if status == asyncStatusComplete {
			break
		}
		if status != asyncStatusStarted {
			return 0, fmt.Errorf("WinRT async status %d", status)
		}
		if time.Now().After(deadline) {
			return 0, fmt.Errorf("WinRT async timeout")
		}
		time.Sleep(5 * time.Millisecond)
	}

	// IAsyncOperation::GetResults (vtable 8).
	var result uintptr
	hr, _, _ = syscall.SyscallN(winrtVtbl(op, 8), op, uintptr(unsafe.Pointer(&result)))
	if winrtFailed(hr) {
		return 0, fmt.Errorf("IAsyncOperation::GetResults failed: 0x%x", uint32(hr))
	}
	return result, nil
}

func winrtActivationFactory(className string, iid *windows.GUID) (uintptr, error) {
	u16, err := windows.UTF16FromString(className)
	if err != nil {
		return 0, err
	}
	var hdr hstringHeader
	var hs uintptr
	hr, _, _ := procWinCreateStrRef.Call(
		uintptr(unsafe.Pointer(&u16[0])),
		uintptr(len(u16)-1),
		uintptr(unsafe.Pointer(&hdr)),
		uintptr(unsafe.Pointer(&hs)),
	)
	if winrtFailed(hr) {
		return 0, fmt.Errorf("WindowsCreateStringReference(%s) failed: 0x%x", className, uint32(hr))
	}
	var factory uintptr
	hr, _, _ = procRoGetActFactory.Call(hs, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&factory)))
	if winrtFailed(hr) || factory == 0 {
		return 0, fmt.Errorf("RoGetActivationFactory(%s) failed: 0x%x", className, uint32(hr))
	}
	return factory, nil
}

func consumeHString(hs uintptr) string {
	defer func() { _, _, _ = procWinDeleteStr.Call(hs) }()
	var n uint32
	ptr, _, _ := procWinGetStrRawBuf.Call(hs, uintptr(unsafe.Pointer(&n)))
	if ptr == 0 || n == 0 {
		return ""
	}
	//nolint:gosec // G103: WindowsGetStringRawBuffer returns valid UTF-16 buffer of length n
	u16 := unsafe.Slice((*uint16)(unsafe.Pointer(ptr)), n)
	return windows.UTF16ToString(u16)
}

func winrtVtbl(obj uintptr, idx uintptr) uintptr {
	//nolint:gosec // G103: standard COM/WinRT vtable dereference
	vtbl := *(*uintptr)(unsafe.Pointer(obj))
	//nolint:gosec // G103: standard COM/WinRT vtable slot lookup
	return *(*uintptr)(unsafe.Pointer(vtbl + idx*unsafe.Sizeof(uintptr(0))))
}

func winrtRelease(obj uintptr) {
	if obj != 0 {
		_, _, _ = syscall.SyscallN(winrtVtbl(obj, 2), obj)
	}
}

func winrtFailed(hr uintptr) bool {
	return int32(hr) < 0
}
