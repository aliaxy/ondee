//go:build windows

package winsys

import (
	"os"
	"path/filepath"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	nvmlSuccess      = 0
	nvmlTempGPU      = 0
	nvmlClockGraph   = 0
	nvmlMaxProbeDevs = 16
	nvmlBytesPerGiB  = 1024 * 1024 * 1024
)

type nvmlUtilization struct {
	GPU    uint32
	Memory uint32
}

type nvmlMemory struct {
	Total uint64
	Free  uint64
	Used  uint64
}

// NVMLReader reads NVIDIA GPU utilization, temperature, and VRAM directly from
// nvml.dll without spawning subprocesses.
type NVMLReader struct {
	initOnce sync.Once
	ready    bool
	handle   uintptr
	model    string

	procShutdown *windows.LazyProc
	procUtil     *windows.LazyProc
	procTemp     *windows.LazyProc
	procMem      *windows.LazyProc
	procClock    *windows.LazyProc
	procPower    *windows.LazyProc
	procFan      *windows.LazyProc
}

// NewNVMLReader creates a lazy-initialized NVMLReader.
func NewNVMLReader() *NVMLReader {
	return &NVMLReader{}
}

// Read returns primary NVIDIA GPU metrics when nvml.dll is available.
func (n *NVMLReader) Read() (GPUReading, bool) {
	n.initOnce.Do(n.init)
	if !n.ready {
		return GPUReading{}, false
	}

	var out GPUReading
	out.Model = n.model

	var util nvmlUtilization
	if r, _, _ := n.procUtil.Call(n.handle, uintptr(unsafe.Pointer(&util))); r == nvmlSuccess {
		v := clampPercent(float64(util.GPU))
		out.UtilPct = &v
	}

	var temp uint32
	if r, _, _ := n.procTemp.Call(n.handle, uintptr(nvmlTempGPU), uintptr(unsafe.Pointer(&temp))); r == nvmlSuccess {
		t := float64(temp)
		if isPlausibleTempC(t) {
			out.TempC = &t
		}
	}

	var mem nvmlMemory
	if r, _, _ := n.procMem.Call(n.handle, uintptr(unsafe.Pointer(&mem))); r == nvmlSuccess && mem.Total > 0 {
		used := float64(mem.Used) / nvmlBytesPerGiB
		total := float64(mem.Total) / nvmlBytesPerGiB
		out.VRAMUsedGB = &used
		out.VRAMTotalGB = &total
	}

	if n.procClock != nil {
		var mhz uint32
		if r, _, _ := n.procClock.Call(n.handle, uintptr(nvmlClockGraph), uintptr(unsafe.Pointer(&mhz))); r == nvmlSuccess && mhz > 0 {
			clk := float64(mhz)
			out.ClockMHz = &clk
		}
	}

	if n.procPower != nil {
		var mw uint32
		if r, _, _ := n.procPower.Call(n.handle, uintptr(unsafe.Pointer(&mw))); r == nvmlSuccess && mw > 0 {
			w := float64(mw) / 1000.0
			out.PowerW = &w
		}
	}

	if n.procFan != nil {
		var fan uint32
		if r, _, _ := n.procFan.Call(n.handle, uintptr(unsafe.Pointer(&fan))); r == nvmlSuccess && fan <= 100 {
			f := float64(fan)
			out.FanPct = &f
		}
	}

	ok := out.HasAny()
	return out, ok
}

func (n *NVMLReader) init() {
	dll := loadNVMLDLL()
	if dll == nil {
		return
	}
	procInit := dll.NewProc("nvmlInit_v2")
	procShutdown := dll.NewProc("nvmlShutdown")
	procCount := dll.NewProc("nvmlDeviceGetCount_v2")
	procByIndex := dll.NewProc("nvmlDeviceGetHandleByIndex_v2")
	procUtil := dll.NewProc("nvmlDeviceGetUtilizationRates")
	procTemp := dll.NewProc("nvmlDeviceGetTemperature")
	procMem := dll.NewProc("nvmlDeviceGetMemoryInfo")

	if procInit.Find() != nil || procCount.Find() != nil || procByIndex.Find() != nil ||
		procUtil.Find() != nil || procTemp.Find() != nil || procMem.Find() != nil {
		return
	}

	if r, _, _ := procInit.Call(); r != nvmlSuccess {
		return
	}

	var count uint32
	if r, _, _ := procCount.Call(uintptr(unsafe.Pointer(&count))); r != nvmlSuccess || count == 0 {
		_, _, _ = procShutdown.Call()
		return
	}

	var (
		bestHandle uintptr
		bestVRAM   uint64
	)
	limit := min(count, nvmlMaxProbeDevs)
	for i := range limit {
		var h uintptr
		if r, _, _ := procByIndex.Call(uintptr(i), uintptr(unsafe.Pointer(&h))); r != nvmlSuccess || h == 0 {
			continue
		}
		var mem nvmlMemory
		if r, _, _ := procMem.Call(h, uintptr(unsafe.Pointer(&mem))); r == nvmlSuccess {
			if bestHandle == 0 || mem.Total > bestVRAM {
				bestHandle = h
				bestVRAM = mem.Total
			}
		} else if bestHandle == 0 {
			bestHandle = h
		}
	}

	if bestHandle == 0 {
		_, _, _ = procShutdown.Call()
		return
	}

	n.handle = bestHandle
	n.procShutdown = procShutdown
	n.procUtil = procUtil
	n.procTemp = procTemp
	n.procMem = procMem
	if p := dll.NewProc("nvmlDeviceGetClockInfo"); p.Find() == nil {
		n.procClock = p
	}
	if p := dll.NewProc("nvmlDeviceGetPowerUsage"); p.Find() == nil {
		n.procPower = p
	}
	if p := dll.NewProc("nvmlDeviceGetFanSpeed"); p.Find() == nil {
		n.procFan = p
	}
	if p := dll.NewProc("nvmlDeviceGetName"); p.Find() == nil {
		var buf [96]byte
		if r, _, _ := p.Call(bestHandle, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf))); r == nvmlSuccess {
			n.model = nvmlCString(buf[:])
		}
	}
	n.ready = true
}

func nvmlCString(buf []byte) string {
	for i, b := range buf {
		if b == 0 {
			return string(buf[:i])
		}
	}
	return string(buf)
}

func loadNVMLDLL() *windows.LazyDLL {
	sys := windows.NewLazySystemDLL("nvml.dll")
	if sys.Load() == nil {
		return sys
	}
	if pf := os.Getenv("ProgramFiles"); pf != "" {
		alt := windows.NewLazyDLL(filepath.Join(pf, "NVIDIA Corporation", "NVSMI", "nvml.dll"))
		if alt.Load() == nil {
			return alt
		}
	}
	return nil
}
