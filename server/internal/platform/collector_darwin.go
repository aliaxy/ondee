//go:build darwin

package platform

import (
	"context"
	"encoding/binary"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/unix"
)

const (
	kernSuccess          = 0
	hostCPULoadInfo      = 3
	hostCPULoadInfoCount = 4
	hostVMInfo64         = 4
	hostVMInfo64Count    = 38 // sizeof(struct vm_statistics64) / sizeof(integer_t) = 152 / 4

	vmStatSizeBytes     = 152
	vmOffWireCount      = 12
	vmOffPurgeableCount = 88
	vmOffCompressor     = 128
	vmOffInternal       = 140

	ctlNet        = 4
	pfRoute       = 17
	netRTIfList2  = 6
	rtmIfInfo2    = 0x12
	ifMsghdr2Size = 160
	ifOffMsgLen   = 0
	ifOffType     = 3
	ifOffFlags    = 8
	ifOffIBytes   = 96
	ifOffOBytes   = 104
	sdlOffNLen    = 5
	sdlOffData    = 8

	cfStringEncodingUTF8 = 0x08000100
	cfNumberSInt64Type   = 4
	bytesPerGiB          = 1024 * 1024 * 1024
)

func newPlatform(icons *IconCache, logger *slog.Logger) (*Provider, error) {
	collector, err := newDarwinCollector(logger)
	if err != nil {
		return nil, err
	}
	autostart, err := newDarwinAutostart()
	if err != nil {
		return nil, err
	}
	launcher := newDarwinLauncher(icons, logger)
	return &Provider{
		Collector: collector,
		Launcher:  launcher,
		Autostart: autostart,
		Icons:     icons,
	}, nil
}

type darwinCollector struct {
	logger *slog.Logger

	machHost         uint32
	pageSize         uint64
	totalRAMBytes    uint64
	hostStatistics   func(host uint32, flavor int32, info unsafe.Pointer, count *uint32) int32
	hostStatistics64 func(host uint32, flavor int32, info unsafe.Pointer, count *uint32) int32

	iokitReady bool
	ioMatching func(name string) uintptr
	ioGetSvcs  func(mainPort uint32, matching uintptr, existing *uint32) int32
	ioIterNext func(iterator uint32) uint32
	ioCreateP  func(entry uint32, key uintptr, allocator uintptr, options uint32) uintptr
	ioRelease  func(object uint32) int32

	cfDictGetVal  func(dict uintptr, key uintptr) uintptr
	cfNumGetVal   func(number uintptr, theType int32, valuePtr unsafe.Pointer) bool
	cfGetTypeID   func(cf uintptr) uintptr
	cfDictTypeID  uintptr
	cfNumTypeID   uintptr
	cfRelease     func(cf uintptr)
	cfKeyPerfStat uintptr
	cfKeyDevUtil  uintptr
	cfKeyRendUtil uintptr
	cfKeyInUseMem uintptr

	mu        sync.Mutex
	hasCPU    bool
	prevCPU   [4]uint32
	hasNet    bool
	prevRx    uint64
	prevTx    uint64
	prevNetAt time.Time
	netBuf    []byte
}

func newDarwinCollector(logger *slog.Logger) (*darwinCollector, error) {
	libSys, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return nil, fmt.Errorf("dlopen libSystem: %w", err)
	}

	var machHostSelf func() uint32
	purego.RegisterLibFunc(&machHostSelf, libSys, "mach_host_self")

	c := &darwinCollector{
		logger:   logger,
		machHost: machHostSelf(),
		pageSize: uint64(os.Getpagesize()), //nolint:gosec // page size is always positive
	}
	purego.RegisterLibFunc(&c.hostStatistics, libSys, "host_statistics")
	purego.RegisterLibFunc(&c.hostStatistics64, libSys, "host_statistics64")

	totalRAM, err := unix.SysctlUint64("hw.memsize")
	if err != nil {
		return nil, fmt.Errorf("sysctl hw.memsize: %w", err)
	}
	c.totalRAMBytes = totalRAM

	c.initIOKit()
	return c, nil
}

func (c *darwinCollector) initIOKit() {
	ioKit, err := purego.Dlopen("/System/Library/Frameworks/IOKit.framework/IOKit", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		c.logger.Debug("IOKit unavailable, GPU telemetry disabled", "err", err)
		return
	}
	cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		c.logger.Debug("CoreFoundation unavailable, GPU telemetry disabled", "err", err)
		return
	}

	var (
		cfStrCreate     func(alloc uintptr, cStr string, encoding uint32) uintptr
		cfDictGetTypeID func() uintptr
		cfNumGetTypeID  func() uintptr
	)
	purego.RegisterLibFunc(&c.ioMatching, ioKit, "IOServiceMatching")
	purego.RegisterLibFunc(&c.ioGetSvcs, ioKit, "IOServiceGetMatchingServices")
	purego.RegisterLibFunc(&c.ioIterNext, ioKit, "IOIteratorNext")
	purego.RegisterLibFunc(&c.ioCreateP, ioKit, "IORegistryEntryCreateCFProperty")
	purego.RegisterLibFunc(&c.ioRelease, ioKit, "IOObjectRelease")

	purego.RegisterLibFunc(&cfStrCreate, cf, "CFStringCreateWithCString")
	purego.RegisterLibFunc(&c.cfDictGetVal, cf, "CFDictionaryGetValue")
	purego.RegisterLibFunc(&c.cfNumGetVal, cf, "CFNumberGetValue")
	purego.RegisterLibFunc(&c.cfGetTypeID, cf, "CFGetTypeID")
	purego.RegisterLibFunc(&cfDictGetTypeID, cf, "CFDictionaryGetTypeID")
	purego.RegisterLibFunc(&cfNumGetTypeID, cf, "CFNumberGetTypeID")
	purego.RegisterLibFunc(&c.cfRelease, cf, "CFRelease")

	c.cfDictTypeID = cfDictGetTypeID()
	c.cfNumTypeID = cfNumGetTypeID()
	c.cfKeyPerfStat = cfStrCreate(0, "PerformanceStatistics", cfStringEncodingUTF8)
	c.cfKeyDevUtil = cfStrCreate(0, "Device Utilization %", cfStringEncodingUTF8)
	c.cfKeyRendUtil = cfStrCreate(0, "Renderer Utilization %", cfStringEncodingUTF8)
	c.cfKeyInUseMem = cfStrCreate(0, "In use system memory", cfStringEncodingUTF8)
	c.iokitReady = c.cfKeyPerfStat != 0 && c.cfKeyDevUtil != 0 && c.cfKeyRendUtil != 0 && c.cfKeyInUseMem != 0
}

func (c *darwinCollector) Reset() {
	c.mu.Lock()
	c.hasCPU = false
	c.hasNet = false
	c.mu.Unlock()
}

func (c *darwinCollector) Collect(ctx context.Context) (Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return Snapshot{}, err
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	var snap Snapshot

	cpuPct, err := c.readCPULocked()
	if err != nil {
		return Snapshot{}, err
	}
	snap.CPUPercent = cpuPct

	usedGB, totalGB, ramPct, err := c.readRAM()
	if err != nil {
		return Snapshot{}, err
	}
	snap.RAMUsedGB = usedGB
	snap.RAMTotalGB = totalGB
	snap.RAMPercent = ramPct

	rxPS, txPS, err := c.readNetLocked()
	if err == nil {
		snap.NetRxBytesPS = rxPS
		snap.NetTxBytesPS = txPS
	}

	if gpuPct, vramUsedGB, ok := c.readGPU(); ok {
		snap.GPUPercent = &gpuPct
		if vramUsedGB > 0 {
			snap.VRAMUsedGB = &vramUsedGB
		}
	}

	return snap, nil
}

func (c *darwinCollector) readCPULocked() (float64, error) {
	var ticks [4]uint32
	count := uint32(hostCPULoadInfoCount)
	kr := c.hostStatistics(c.machHost, hostCPULoadInfo, unsafe.Pointer(&ticks[0]), &count)
	if kr != kernSuccess {
		return 0, fmt.Errorf("host_statistics(HOST_CPU_LOAD_INFO) failed: %d", kr)
	}
	if !c.hasCPU {
		c.prevCPU = ticks
		c.hasCPU = true
		return 0, nil
	}

	dUser := uint64(ticks[0] - c.prevCPU[0])
	dSys := uint64(ticks[1] - c.prevCPU[1])
	dIdle := uint64(ticks[2] - c.prevCPU[2])
	dNice := uint64(ticks[3] - c.prevCPU[3])
	c.prevCPU = ticks

	total := dUser + dSys + dIdle + dNice
	if total == 0 {
		return 0, nil
	}
	pct := float64(dUser+dSys+dNice) * 100.0 / float64(total)
	return clampFloat(pct, 0, 100), nil
}

func (c *darwinCollector) readRAM() (usedGB, totalGB, pct float64, err error) {
	var raw [vmStatSizeBytes]byte
	count := uint32(hostVMInfo64Count)
	kr := c.hostStatistics64(c.machHost, hostVMInfo64, unsafe.Pointer(&raw[0]), &count)
	if kr != kernSuccess {
		return 0, 0, 0, fmt.Errorf("host_statistics64(HOST_VM_INFO64) failed: %d", kr)
	}

	wire := uint64(binary.LittleEndian.Uint32(raw[vmOffWireCount : vmOffWireCount+4]))
	purgeable := uint64(binary.LittleEndian.Uint32(raw[vmOffPurgeableCount : vmOffPurgeableCount+4]))
	compressor := uint64(binary.LittleEndian.Uint32(raw[vmOffCompressor : vmOffCompressor+4]))
	internal := uint64(binary.LittleEndian.Uint32(raw[vmOffInternal : vmOffInternal+4]))

	// Align with macOS Activity Monitor: App Memory (internal - purgeable) + Wired + Compressed.
	var appPages uint64
	if internal > purgeable {
		appPages = internal - purgeable
	}
	usedBytes := min((appPages+wire+compressor)*c.pageSize, c.totalRAMBytes)

	totalGB = float64(c.totalRAMBytes) / bytesPerGiB
	usedGB = float64(usedBytes) / bytesPerGiB
	if c.totalRAMBytes > 0 {
		pct = clampFloat(float64(usedBytes)*100.0/float64(c.totalRAMBytes), 0, 100)
	}
	return usedGB, totalGB, pct, nil
}

func (c *darwinCollector) readNetLocked() (rxPS, txPS float64, err error) {
	rxTotal, txTotal, err := c.readNetTotalsLocked()
	if err != nil {
		return 0, 0, err
	}
	now := time.Now()
	if !c.hasNet {
		c.prevRx = rxTotal
		c.prevTx = txTotal
		c.prevNetAt = now
		c.hasNet = true
		return 0, 0, nil
	}

	elapsed := now.Sub(c.prevNetAt).Seconds()
	var dRx, dTx uint64
	if rxTotal >= c.prevRx {
		dRx = rxTotal - c.prevRx
	}
	if txTotal >= c.prevTx {
		dTx = txTotal - c.prevTx
	}
	c.prevRx = rxTotal
	c.prevTx = txTotal
	c.prevNetAt = now

	if elapsed <= 0 {
		return 0, 0, nil
	}
	return float64(dRx) / elapsed, float64(dTx) / elapsed, nil
}

func (c *darwinCollector) readNetTotalsLocked() (rxBytes, txBytes uint64, err error) {
	mib := [6]int32{ctlNet, pfRoute, 0, 0, netRTIfList2, 0}
	var need uintptr
	_, _, errno := unix.Syscall6(
		unix.SYS___SYSCTL,
		uintptr(unsafe.Pointer(&mib[0])),
		uintptr(len(mib)),
		0,
		uintptr(unsafe.Pointer(&need)),
		0,
		0,
	)
	if errno != 0 {
		return 0, 0, errno
	}
	if need == 0 {
		return 0, 0, nil
	}
	if cap(c.netBuf) < int(need) {
		c.netBuf = make([]byte, need+1024)
	}
	buf := c.netBuf[:need]
	_, _, errno = unix.Syscall6(
		unix.SYS___SYSCTL,
		uintptr(unsafe.Pointer(&mib[0])),
		uintptr(len(mib)),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&need)),
		0,
		0,
	)
	if errno != 0 {
		return 0, 0, errno
	}
	buf = buf[:need]

	for off := 0; off+4 <= len(buf); {
		msgLen := int(binary.LittleEndian.Uint16(buf[off+ifOffMsgLen : off+ifOffMsgLen+2]))
		if msgLen <= 0 || off+msgLen > len(buf) {
			break
		}
		if buf[off+ifOffType] == rtmIfInfo2 && msgLen >= ifMsghdr2Size {
			flags := binary.LittleEndian.Uint32(buf[off+ifOffFlags : off+ifOffFlags+4])
			const activeMask = unix.IFF_UP | unix.IFF_RUNNING
			if flags&activeMask == activeMask && flags&unix.IFF_LOOPBACK == 0 {
				name := parseInterfaceName(buf[off+ifMsghdr2Size : off+msgLen])
				if !isVirtualInterface(name) {
					rxBytes += binary.LittleEndian.Uint64(buf[off+ifOffIBytes : off+ifOffIBytes+8])
					txBytes += binary.LittleEndian.Uint64(buf[off+ifOffOBytes : off+ifOffOBytes+8])
				}
			}
		}
		off += msgLen
	}
	return rxBytes, txBytes, nil
}

func (c *darwinCollector) readGPU() (utilPct, vramUsedGB float64, ok bool) {
	if !c.iokitReady {
		return 0, 0, false
	}
	matching := c.ioMatching("IOAccelerator")
	if matching == 0 {
		return 0, 0, false
	}
	var iter uint32
	if kr := c.ioGetSvcs(0, matching, &iter); kr != kernSuccess || iter == 0 {
		return 0, 0, false
	}
	defer c.ioRelease(iter)

	for {
		entry := c.ioIterNext(iter)
		if entry == 0 {
			break
		}
		prop := c.ioCreateP(entry, c.cfKeyPerfStat, 0, 0)
		c.ioRelease(entry)
		if prop == 0 {
			continue
		}
		if c.cfGetTypeID(prop) != c.cfDictTypeID {
			c.cfRelease(prop)
			continue
		}

		val, hasUtil := c.readCFInt64(prop, c.cfKeyDevUtil)
		if !hasUtil {
			val, hasUtil = c.readCFInt64(prop, c.cfKeyRendUtil)
		}
		memBytes, hasMem := c.readCFInt64(prop, c.cfKeyInUseMem)
		c.cfRelease(prop)

		if hasUtil {
			var used float64
			if hasMem && memBytes > 0 {
				used = float64(memBytes) / bytesPerGiB
			}
			return clampFloat(float64(val), 0, 100), used, true
		}
	}
	return 0, 0, false
}

func (c *darwinCollector) readCFInt64(dict, key uintptr) (int64, bool) {
	ref := c.cfDictGetVal(dict, key)
	if ref == 0 || c.cfGetTypeID(ref) != c.cfNumTypeID {
		return 0, false
	}
	var out int64
	if !c.cfNumGetVal(ref, cfNumberSInt64Type, unsafe.Pointer(&out)) {
		return 0, false
	}
	return out, true
}

func parseInterfaceName(sdl []byte) string {
	if len(sdl) <= sdlOffData {
		return ""
	}
	nlen := int(sdl[sdlOffNLen])
	if nlen <= 0 || sdlOffData+nlen > len(sdl) {
		return ""
	}
	return string(sdl[sdlOffData : sdlOffData+nlen])
}

func isVirtualInterface(name string) bool {
	if name == "" {
		return false
	}
	for _, prefix := range []string{"lo", "utun", "awdl", "llw", "bridge", "gif", "stf", "anpi", "ap"} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}

func clampFloat(v, lo, hi float64) float64 {
	return min(max(v, lo), hi)
}
