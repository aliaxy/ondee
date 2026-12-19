//go:build windows

package winsys

import (
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	pdhStatusSuccess = 0x00000000
	pdhMoreData      = 0x800007D2
	pdhFmtDouble     = 0x00000200
	pdhCStatusValid  = 0x00000000
	pdhCStatusNew    = 0x00000001

	pdhCounterGPU3D      = `\GPU Engine(*engtype_3D)\Utilization Percentage`
	pdhCounterVRAMUsed   = `\GPU Adapter Memory(*)\Dedicated Usage`
	kmtQAIGetSegmentSize = 3
	kmtQAIAdapterType    = 15
	kmtSoftwareDeviceBit = 1 << 2
	d3dkmtBytesPerGiB    = 1024 * 1024 * 1024
)

var (
	modPDH              = windows.NewLazySystemDLL("pdh.dll")
	procPdhOpenQueryW   = modPDH.NewProc("PdhOpenQueryW")
	procPdhAddEngCtrW   = modPDH.NewProc("PdhAddEnglishCounterW")
	procPdhCollectData  = modPDH.NewProc("PdhCollectQueryData")
	procPdhGetFmtArrayW = modPDH.NewProc("PdhGetFormattedCounterArrayW")

	modGDI32GPU          = windows.NewLazySystemDLL("gdi32.dll")
	procD3DEnumAdapters2 = modGDI32GPU.NewProc("D3DKMTEnumAdapters2")
	procD3DQueryInfo     = modGDI32GPU.NewProc("D3DKMTQueryAdapterInfo")
	procD3DCloseAdapter  = modGDI32GPU.NewProc("D3DKMTCloseAdapter")
)

type winLUID struct {
	LowPart  uint32
	HighPart int32
}

type d3dkmtAdapterInfo struct {
	HAdapter                     uint32
	AdapterLuid                  winLUID
	NumOfSources                 uint32
	BPresentMoveRegionsPreferred int32
}

type d3dkmtEnumAdapters2 struct {
	NumAdapters uint32
	PAdapters   *d3dkmtAdapterInfo
}

type d3dkmtQueryAdapterInfo struct {
	HAdapter              uint32
	Type                  uint32
	PPrivateDriverData    unsafe.Pointer
	PrivateDriverDataSize uint32
}

type d3dkmtSegmentSizeInfo struct {
	DedicatedVideoMemorySize  uint64
	DedicatedSystemMemorySize uint64
	SharedSystemMemorySize    uint64
}

type d3dkmtCloseAdapter struct {
	HAdapter uint32
}

type pdhFmtCounterValue struct {
	CStatus     uint32
	DoubleValue float64
}

type pdhFmtCounterValueItemW struct {
	SzName   *uint16
	FmtValue pdhFmtCounterValue
}

// Compile-time Win32 amd64 ABI layout guards.
var (
	_ [20]byte = [unsafe.Sizeof(d3dkmtAdapterInfo{})]byte{}
	_ [16]byte = [unsafe.Sizeof(d3dkmtEnumAdapters2{})]byte{}
	_ [24]byte = [unsafe.Sizeof(d3dkmtSegmentSizeInfo{})]byte{}
	_ [24]byte = [unsafe.Sizeof(pdhFmtCounterValueItemW{})]byte{}
)

// NativeGPUReader reads Windows native GPU utilization and dedicated VRAM via
// PDH (pdh.dll) and D3DKMT (gdi32.dll), initializing lazily only if invoked.
type NativeGPUReader struct {
	mu          sync.Mutex
	initialized bool
	pdhReady    bool
	primed      bool
	query       uintptr
	ctrGPU3D    uintptr
	ctrVRAMUsed uintptr
	vramTotalGB float64
	pdhScratch  []byte
}

// NewNativeGPUReader creates a lazy NativeGPUReader.
func NewNativeGPUReader() *NativeGPUReader {
	return &NativeGPUReader{}
}

// Reset clears the PDH delta baseline without tearing down counters.
func (g *NativeGPUReader) Reset() {
	g.mu.Lock()
	g.primed = false
	g.mu.Unlock()
}

// Read returns Windows native GPU utilization and VRAM metrics.
func (g *NativeGPUReader) Read() (GPUReading, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if !g.initialized {
		g.initLocked()
	}

	var out GPUReading
	if g.vramTotalGB > 0 {
		total := g.vramTotalGB
		out.VRAMTotalGB = &total
	}

	if !g.pdhReady {
		ok := out.HasAny()
		return out, ok
	}

	if r, _, _ := procPdhCollectData.Call(g.query); r != pdhStatusSuccess {
		ok := out.HasAny()
		return out, ok
	}

	if g.ctrVRAMUsed != 0 {
		if maxBytes, ok := g.readCounterMaxLocked(g.ctrVRAMUsed); ok && maxBytes >= 0 {
			used := maxBytes / d3dkmtBytesPerGiB
			out.VRAMUsedGB = &used
		}
	}

	if !g.primed {
		g.primed = true
		ok := out.HasAny()
		return out, ok
	}

	if g.ctrGPU3D != 0 {
		if sumPct, ok := g.readCounterSumLocked(g.ctrGPU3D); ok {
			pct := clampPercent(sumPct)
			out.UtilPct = &pct
		}
	}

	ok := out.HasAny()
	return out, ok
}

func (g *NativeGPUReader) initLocked() {
	g.initialized = true
	g.vramTotalGB = queryD3DKMTMaxDedicatedVRAMGB()

	if procPdhOpenQueryW.Find() != nil || procPdhAddEngCtrW.Find() != nil ||
		procPdhCollectData.Find() != nil || procPdhGetFmtArrayW.Find() != nil {
		return
	}

	var q uintptr
	if r, _, _ := procPdhOpenQueryW.Call(0, 0, uintptr(unsafe.Pointer(&q))); r != pdhStatusSuccess || q == 0 {
		return
	}
	g.query = q

	if p, err := windows.UTF16PtrFromString(pdhCounterGPU3D); err == nil {
		var h uintptr
		if r, _, _ := procPdhAddEngCtrW.Call(q, uintptr(unsafe.Pointer(p)), 0, uintptr(unsafe.Pointer(&h))); r == pdhStatusSuccess {
			g.ctrGPU3D = h
		}
	}
	if p, err := windows.UTF16PtrFromString(pdhCounterVRAMUsed); err == nil {
		var h uintptr
		if r, _, _ := procPdhAddEngCtrW.Call(q, uintptr(unsafe.Pointer(p)), 0, uintptr(unsafe.Pointer(&h))); r == pdhStatusSuccess {
			g.ctrVRAMUsed = h
		}
	}

	g.pdhReady = g.ctrGPU3D != 0 || g.ctrVRAMUsed != 0
}

func (g *NativeGPUReader) readCounterSumLocked(counter uintptr) (float64, bool) {
	items, ok := g.readCounterArrayLocked(counter)
	if !ok {
		return 0, false
	}
	var sum float64
	found := false
	for i := range items {
		st := items[i].FmtValue.CStatus
		if st == pdhCStatusValid || st == pdhCStatusNew {
			sum += items[i].FmtValue.DoubleValue
			found = true
		}
	}
	return sum, found
}

func (g *NativeGPUReader) readCounterMaxLocked(counter uintptr) (float64, bool) {
	items, ok := g.readCounterArrayLocked(counter)
	if !ok {
		return 0, false
	}
	var best float64
	found := false
	for i := range items {
		st := items[i].FmtValue.CStatus
		if st == pdhCStatusValid || st == pdhCStatusNew {
			v := items[i].FmtValue.DoubleValue
			if !found || v > best {
				best = v
				found = true
			}
		}
	}
	return best, found
}

func (g *NativeGPUReader) readCounterArrayLocked(counter uintptr) ([]pdhFmtCounterValueItemW, bool) {
	var (
		bufSize   uint32
		itemCount uint32
	)
	r, _, _ := procPdhGetFmtArrayW.Call(
		counter,
		uintptr(pdhFmtDouble),
		uintptr(unsafe.Pointer(&bufSize)),
		uintptr(unsafe.Pointer(&itemCount)),
		0,
	)
	if r != pdhMoreData || bufSize == 0 {
		return nil, false
	}
	if cap(g.pdhScratch) < int(bufSize) {
		g.pdhScratch = make([]byte, int(bufSize)+1024)
	}
	buf := g.pdhScratch[:bufSize]
	r, _, _ = procPdhGetFmtArrayW.Call(
		counter,
		uintptr(pdhFmtDouble),
		uintptr(unsafe.Pointer(&bufSize)),
		uintptr(unsafe.Pointer(&itemCount)),
		uintptr(unsafe.Pointer(&buf[0])),
	)
	if r != pdhStatusSuccess || itemCount == 0 {
		return nil, false
	}
	maxItems := int(bufSize) / int(unsafe.Sizeof(pdhFmtCounterValueItemW{}))
	n := min(int(itemCount), maxItems)
	if n <= 0 {
		return nil, false
	}
	return unsafe.Slice((*pdhFmtCounterValueItemW)(unsafe.Pointer(&buf[0])), n), true
}

func queryD3DKMTMaxDedicatedVRAMGB() float64 {
	if procD3DEnumAdapters2.Find() != nil || procD3DQueryInfo.Find() != nil || procD3DCloseAdapter.Find() != nil {
		return 0
	}

	var enum d3dkmtEnumAdapters2
	if r, _, _ := procD3DEnumAdapters2.Call(uintptr(unsafe.Pointer(&enum))); r != 0 || enum.NumAdapters == 0 {
		return 0
	}

	adapters := make([]d3dkmtAdapterInfo, enum.NumAdapters)
	enum.PAdapters = &adapters[0]
	if r, _, _ := procD3DEnumAdapters2.Call(uintptr(unsafe.Pointer(&enum))); r != 0 {
		return 0
	}

	var maxBytes uint64
	for i := range enum.NumAdapters {
		h := adapters[i].HAdapter
		if h == 0 {
			continue
		}
		if !isD3DKMTSoftwareAdapter(h) {
			if segBytes := queryD3DKMTDedicatedVRAM(h); segBytes > maxBytes {
				maxBytes = segBytes
			}
		}
		closeArg := d3dkmtCloseAdapter{HAdapter: h}
		_, _, _ = procD3DCloseAdapter.Call(uintptr(unsafe.Pointer(&closeArg)))
	}

	if maxBytes == 0 {
		return 0
	}
	return float64(maxBytes) / d3dkmtBytesPerGiB
}

func isD3DKMTSoftwareAdapter(hAdapter uint32) bool {
	var adapterType uint32
	req := d3dkmtQueryAdapterInfo{
		HAdapter:              hAdapter,
		Type:                  kmtQAIAdapterType,
		PPrivateDriverData:    unsafe.Pointer(&adapterType),
		PrivateDriverDataSize: uint32(unsafe.Sizeof(adapterType)),
	}
	if r, _, _ := procD3DQueryInfo.Call(uintptr(unsafe.Pointer(&req))); r != 0 {
		return false
	}
	return adapterType&kmtSoftwareDeviceBit != 0
}

func queryD3DKMTDedicatedVRAM(hAdapter uint32) uint64 {
	var seg d3dkmtSegmentSizeInfo
	req := d3dkmtQueryAdapterInfo{
		HAdapter:              hAdapter,
		Type:                  kmtQAIGetSegmentSize,
		PPrivateDriverData:    unsafe.Pointer(&seg),
		PrivateDriverDataSize: uint32(unsafe.Sizeof(seg)),
	}
	if r, _, _ := procD3DQueryInfo.Call(uintptr(unsafe.Pointer(&req))); r != 0 {
		return 0
	}
	return seg.DedicatedVideoMemorySize
}
