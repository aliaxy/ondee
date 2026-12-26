//go:build darwin

package platform

import (
	"cmp"
	"context"
	"encoding/binary"
	"fmt"
	"log/slog"
	"os"
	"runtime"
	"slices"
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
	diskSpaceCacheTTL    = 30 * time.Second
)

func newPlatform(icons *IconCache, logger *slog.Logger, _ platformOptions) (*Provider, error) {
	collector, err := newDarwinCollector(logger)
	if err != nil {
		return nil, err
	}
	autostart, err := newDarwinAutostart()
	if err != nil {
		return nil, err
	}
	launcher := newDarwinLauncher(icons, logger)
	sysCtrl := newDarwinSystemController(logger)
	launcher.system = sysCtrl
	mediaCtrl := newDarwinMediaController(sysCtrl, launcher, logger)
	return &Provider{
		Collector: collector,
		Launcher:  launcher,
		System:    sysCtrl,
		Media:     mediaCtrl,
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
	cfBoolGetVal  func(boolean uintptr) bool
	cfStrGetCStr  func(str uintptr, buf unsafe.Pointer, bufSize int64, encoding uint32) bool
	cfDataGetLen  func(data uintptr) int64
	cfDataGetByte func(data uintptr, loc int64, length int64, buf unsafe.Pointer)
	cfGetTypeID   func(cf uintptr) uintptr
	cfDictTypeID  uintptr
	cfNumTypeID   uintptr
	cfBoolTypeID  uintptr
	cfStrTypeID   uintptr
	cfDataTypeID  uintptr
	cfRelease     func(cf uintptr)
	cfKeyPerfStat uintptr
	cfKeyDevUtil  uintptr
	cfKeyRendUtil uintptr
	cfKeyInUseMem uintptr
	cfKeyModel    uintptr

	cfKeyDiskStats     uintptr
	cfKeyBytesRead     uintptr
	cfKeyBytesWritten  uintptr
	cfKeyBatInstalled  uintptr
	cfKeyBatCurCap     uintptr
	cfKeyBatMaxCap     uintptr
	cfKeyBatIsCharging uintptr
	cfKeyBatExternal   uintptr

	mu            sync.Mutex
	cpuModel      string
	gpuModel      string
	osVersion     string
	kernelVersion string
	resolution    string
	localIP       string
	localIPAt     time.Time
	hasCPU        bool
	prevCPU       [4]uint32
	hasNet        bool
	prevRx        uint64
	prevTx        uint64
	prevIfNet     map[string][2]uint64
	prevNetAt     time.Time
	netBuf        []byte
	hasDiskIO     bool
	prevDiskRead  uint64
	prevDiskWrite uint64
	prevDiskIOAt  time.Time
	diskSpaceAt   time.Time
	diskUsedGB    float64
	diskTotalGB   float64
	diskPercent   float64
	diskVolumes   []DiskVolume
	hasDiskSpace  bool
	lastGPUAvail  bool
	lastDiskIOOK  bool
	lastBatteryOK bool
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
	if brand, err := unix.Sysctl("machdep.cpu.brand_string"); err == nil {
		c.cpuModel = SimplifyHardwareModel(brand)
	}
	if ver, err := unix.Sysctl("kern.osproductversion"); err == nil && strings.TrimSpace(ver) != "" {
		c.osVersion = "macOS " + strings.TrimSpace(ver) + " · " + runtime.GOARCH
	} else {
		c.osVersion = "macOS · " + runtime.GOARCH
	}
	if rel, err := unix.Sysctl("kern.osrelease"); err == nil && strings.TrimSpace(rel) != "" {
		c.kernelVersion = "Darwin " + strings.TrimSpace(rel)
	}
	c.resolution = readDarwinDisplayResolution()

	c.initIOKit()
	return c, nil
}

func readDarwinDisplayResolution() string {
	cg, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return ""
	}
	var (
		mainDisplay func() uint32
		pixelsWide  func(uint32) uintptr
		pixelsHigh  func(uint32) uintptr
	)
	purego.RegisterLibFunc(&mainDisplay, cg, "CGMainDisplayID")
	purego.RegisterLibFunc(&pixelsWide, cg, "CGDisplayPixelsWide")
	purego.RegisterLibFunc(&pixelsHigh, cg, "CGDisplayPixelsHigh")
	id := mainDisplay()
	if id == 0 {
		return ""
	}
	w, h := pixelsWide(id), pixelsHigh(id)
	if w == 0 || h == 0 {
		return ""
	}
	return fmt.Sprintf("%dx%d", w, h)
}

func readDarwinLoad1() (float64, bool) {
	raw, err := unix.SysctlRaw("vm.loadavg")
	if err != nil || len(raw) < 24 {
		return 0, false
	}
	fscale := binary.LittleEndian.Uint64(raw[16:24])
	if fscale == 0 {
		return 0, false
	}
	ld0 := binary.LittleEndian.Uint32(raw[0:4])
	return float64(ld0) / float64(fscale), true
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
		cfBoolGetTypeID func() uintptr
		cfStrGetTypeID  func() uintptr
		cfDataGetTypeID func() uintptr
	)
	purego.RegisterLibFunc(&c.ioMatching, ioKit, "IOServiceMatching")
	purego.RegisterLibFunc(&c.ioGetSvcs, ioKit, "IOServiceGetMatchingServices")
	purego.RegisterLibFunc(&c.ioIterNext, ioKit, "IOIteratorNext")
	purego.RegisterLibFunc(&c.ioCreateP, ioKit, "IORegistryEntryCreateCFProperty")
	purego.RegisterLibFunc(&c.ioRelease, ioKit, "IOObjectRelease")

	purego.RegisterLibFunc(&cfStrCreate, cf, "CFStringCreateWithCString")
	purego.RegisterLibFunc(&c.cfDictGetVal, cf, "CFDictionaryGetValue")
	purego.RegisterLibFunc(&c.cfNumGetVal, cf, "CFNumberGetValue")
	purego.RegisterLibFunc(&c.cfBoolGetVal, cf, "CFBooleanGetValue")
	purego.RegisterLibFunc(&c.cfStrGetCStr, cf, "CFStringGetCString")
	purego.RegisterLibFunc(&c.cfDataGetLen, cf, "CFDataGetLength")
	purego.RegisterLibFunc(&c.cfDataGetByte, cf, "CFDataGetBytes")
	purego.RegisterLibFunc(&c.cfGetTypeID, cf, "CFGetTypeID")
	purego.RegisterLibFunc(&cfDictGetTypeID, cf, "CFDictionaryGetTypeID")
	purego.RegisterLibFunc(&cfNumGetTypeID, cf, "CFNumberGetTypeID")
	purego.RegisterLibFunc(&cfBoolGetTypeID, cf, "CFBooleanGetTypeID")
	purego.RegisterLibFunc(&cfStrGetTypeID, cf, "CFStringGetTypeID")
	purego.RegisterLibFunc(&cfDataGetTypeID, cf, "CFDataGetTypeID")
	purego.RegisterLibFunc(&c.cfRelease, cf, "CFRelease")

	c.cfDictTypeID = cfDictGetTypeID()
	c.cfNumTypeID = cfNumGetTypeID()
	c.cfBoolTypeID = cfBoolGetTypeID()
	c.cfStrTypeID = cfStrGetTypeID()
	c.cfDataTypeID = cfDataGetTypeID()
	c.cfKeyPerfStat = cfStrCreate(0, "PerformanceStatistics", cfStringEncodingUTF8)
	c.cfKeyDevUtil = cfStrCreate(0, "Device Utilization %", cfStringEncodingUTF8)
	c.cfKeyRendUtil = cfStrCreate(0, "Renderer Utilization %", cfStringEncodingUTF8)
	c.cfKeyInUseMem = cfStrCreate(0, "In use system memory", cfStringEncodingUTF8)
	c.cfKeyModel = cfStrCreate(0, "model", cfStringEncodingUTF8)

	c.cfKeyDiskStats = cfStrCreate(0, "Statistics", cfStringEncodingUTF8)
	c.cfKeyBytesRead = cfStrCreate(0, "Bytes (Read)", cfStringEncodingUTF8)
	c.cfKeyBytesWritten = cfStrCreate(0, "Bytes (Write)", cfStringEncodingUTF8)
	c.cfKeyBatInstalled = cfStrCreate(0, "BatteryInstalled", cfStringEncodingUTF8)
	c.cfKeyBatCurCap = cfStrCreate(0, "CurrentCapacity", cfStringEncodingUTF8)
	c.cfKeyBatMaxCap = cfStrCreate(0, "MaxCapacity", cfStringEncodingUTF8)
	c.cfKeyBatIsCharging = cfStrCreate(0, "IsCharging", cfStringEncodingUTF8)
	c.cfKeyBatExternal = cfStrCreate(0, "ExternalConnected", cfStringEncodingUTF8)

	c.iokitReady = c.cfKeyPerfStat != 0 && c.cfKeyDevUtil != 0 && c.cfKeyRendUtil != 0 && c.cfKeyInUseMem != 0
}

func (c *darwinCollector) Reset() {
	c.mu.Lock()
	c.hasCPU = false
	c.hasNet = false
	c.prevIfNet = nil
	c.hasDiskIO = false
	c.mu.Unlock()
}

func (c *darwinCollector) Diagnostics() []SensorSourceStatus {
	c.mu.Lock()
	gpuOK := c.lastGPUAvail
	diskIOOK := c.lastDiskIOOK
	diskSpaceOK := c.hasDiskSpace
	batOK := c.lastBatteryOK
	c.mu.Unlock()

	diskSrc := "statfs (/)"
	if diskIOOK {
		diskSrc = "IOKit IOBlockStorageDriver + statfs"
	}
	batSrc := "unavailable"
	if batOK {
		batSrc = "IOKit AppleSmartBattery"
	}
	gpuSrc := "unavailable"
	if gpuOK {
		gpuSrc = "IOKit IOAccelerator"
	}

	return []SensorSourceStatus{
		{Key: "cpu", Source: "Mach host_statistics", Available: true},
		{Key: "cpu_temp", Source: "unavailable", Available: false, Detail: "requires privileged SMC/powermetrics on macOS"},
		{Key: "gpu", Source: gpuSrc, Available: gpuOK},
		{Key: "ram", Source: "Mach host_statistics64", Available: true},
		{Key: "net", Source: "BSD sysctl NET_RT_IFLIST2", Available: true},
		{Key: "disk", Source: diskSrc, Available: diskIOOK || diskSpaceOK},
		{Key: "battery", Source: batSrc, Available: batOK},
	}
}

func (c *darwinCollector) Collect(ctx context.Context) (Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return Snapshot{}, err
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	var snap Snapshot
	snap.CPUModel = c.cpuModel
	snap.CPUCores = runtime.NumCPU()
	snap.OSVersion = c.osVersion
	snap.KernelVersion = c.kernelVersion
	snap.Resolution = c.resolution
	if c.localIP == "" || time.Since(c.localIPAt) >= diskSpaceCacheTTL {
		c.localIP = PrimaryLANIP()
		c.localIPAt = time.Now()
	}
	snap.LocalIP = c.localIP
	if ld, ok := readDarwinLoad1(); ok {
		snap.Load1 = &ld
	}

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

	rxPS, txPS, ifaces, err := c.readNetLocked()
	if err == nil {
		snap.NetRxBytesPS = rxPS
		snap.NetTxBytesPS = txPS
		snap.NetInterfaces = ifaces
	}

	if gpuPct, vramUsedGB, model, ok := c.readGPU(c.gpuModel == ""); ok {
		c.lastGPUAvail = true
		if c.gpuModel == "" && model != "" {
			c.gpuModel = SimplifyHardwareModel(model)
		}
		snap.GPUPercent = &gpuPct
		if vramUsedGB > 0 {
			snap.VRAMUsedGB = &vramUsedGB
		}
	}
	snap.GPUModel = c.gpuModel

	if readPS, writePS, ok := c.readDiskIOLocked(); ok {
		c.lastDiskIOOK = true
		snap.DiskReadBytesPS = &readPS
		snap.DiskWriteBytesPS = &writePS
	}

	if usedGB, totalGB, pct, vols, ok := c.readDiskSpaceLocked(); ok {
		snap.DiskUsedGB = &usedGB
		snap.DiskTotalGB = &totalGB
		snap.DiskPercent = &pct
		snap.DiskVolumes = vols
	}

	if swUsed, swTot, swPct, ok := readDarwinSwap(); ok {
		snap.SwapUsedGB = &swUsed
		snap.SwapTotalGB = &swTot
		snap.SwapPercent = &swPct
	}

	if up, ok := readDarwinUptime(); ok {
		snap.UptimeSec = &up
	}

	if batPct, charging, ok := c.readBattery(); ok {
		c.lastBatteryOK = true
		snap.BatteryPct = &batPct
		snap.BatteryCharging = &charging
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
	return clampPercent(pct), nil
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
		pct = clampPercent(float64(usedBytes) * 100.0 / float64(c.totalRAMBytes))
	}
	return usedGB, totalGB, pct, nil
}

func (c *darwinCollector) readNetLocked() (rxPS, txPS float64, ifaces []NetInterface, err error) {
	rxTotal, txTotal, perIf, err := c.readNetTotalsLocked()
	if err != nil {
		return 0, 0, nil, err
	}
	now := time.Now()
	if !c.hasNet {
		c.prevRx = rxTotal
		c.prevTx = txTotal
		c.prevIfNet = perIf
		c.prevNetAt = now
		c.hasNet = true
		for name := range perIf {
			ifaces = append(ifaces, NetInterface{ID: name, Label: name})
		}
		slices.SortFunc(ifaces, func(a, b NetInterface) int { return cmp.Compare(a.ID, b.ID) })
		return 0, 0, ifaces, nil
	}

	elapsed := now.Sub(c.prevNetAt).Seconds()
	var dRx, dTx uint64
	if rxTotal >= c.prevRx {
		dRx = rxTotal - c.prevRx
	}
	if txTotal >= c.prevTx {
		dTx = txTotal - c.prevTx
	}
	if elapsed > 0 {
		ifaces = make([]NetInterface, 0, len(perIf))
		for name, cur := range perIf {
			var iRx, iTx float64
			if prev, ok := c.prevIfNet[name]; ok {
				if cur[0] >= prev[0] {
					iRx = float64(cur[0]-prev[0]) / elapsed
				}
				if cur[1] >= prev[1] {
					iTx = float64(cur[1]-prev[1]) / elapsed
				}
			}
			ifaces = append(ifaces, NetInterface{
				ID:        name,
				Label:     name,
				RxBytesPS: iRx,
				TxBytesPS: iTx,
			})
		}
		slices.SortFunc(ifaces, func(a, b NetInterface) int { return cmp.Compare(a.ID, b.ID) })
	}
	c.prevRx = rxTotal
	c.prevTx = txTotal
	c.prevIfNet = perIf
	c.prevNetAt = now

	if elapsed <= 0 {
		return 0, 0, ifaces, nil
	}
	return float64(dRx) / elapsed, float64(dTx) / elapsed, ifaces, nil
}

func (c *darwinCollector) readNetTotalsLocked() (rxBytes, txBytes uint64, perIf map[string][2]uint64, err error) {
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
		return 0, 0, nil, errno
	}
	if need == 0 {
		return 0, 0, nil, nil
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
		return 0, 0, nil, errno
	}
	buf = buf[:need]
	perIf = make(map[string][2]uint64)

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
				if name != "" && !isVirtualInterface(name) {
					ib := binary.LittleEndian.Uint64(buf[off+ifOffIBytes : off+ifOffIBytes+8])
					ob := binary.LittleEndian.Uint64(buf[off+ifOffOBytes : off+ifOffOBytes+8])
					rxBytes += ib
					txBytes += ob
					cur := perIf[name]
					cur[0] += ib
					cur[1] += ob
					perIf[name] = cur
				}
			}
		}
		off += msgLen
	}
	return rxBytes, txBytes, perIf, nil
}

func (c *darwinCollector) readGPU(wantModel bool) (utilPct, vramUsedGB float64, model string, ok bool) {
	if !c.iokitReady {
		return 0, 0, "", false
	}
	matching := c.ioMatching("IOAccelerator")
	if matching == 0 {
		return 0, 0, "", false
	}
	var iter uint32
	if kr := c.ioGetSvcs(0, matching, &iter); kr != kernSuccess || iter == 0 {
		return 0, 0, "", false
	}
	defer c.ioRelease(iter)

	for {
		entry := c.ioIterNext(iter)
		if entry == 0 {
			break
		}
		prop := c.ioCreateP(entry, c.cfKeyPerfStat, 0, 0)
		if prop == 0 {
			c.ioRelease(entry)
			continue
		}
		if c.cfGetTypeID(prop) != c.cfDictTypeID {
			c.cfRelease(prop)
			c.ioRelease(entry)
			continue
		}

		val, hasUtil := c.readCFInt64(prop, c.cfKeyDevUtil)
		if !hasUtil {
			val, hasUtil = c.readCFInt64(prop, c.cfKeyRendUtil)
		}
		memBytes, hasMem := c.readCFInt64(prop, c.cfKeyInUseMem)
		c.cfRelease(prop)

		if hasUtil {
			if wantModel && c.cfKeyModel != 0 {
				model = c.readEntryString(entry, c.cfKeyModel)
			}
			c.ioRelease(entry)
			var used float64
			if hasMem && memBytes > 0 {
				used = float64(memBytes) / bytesPerGiB
			}
			return clampPercent(float64(val)), used, model, true
		}
		c.ioRelease(entry)
	}
	return 0, 0, "", false
}

func (c *darwinCollector) readEntryString(entry uint32, key uintptr) string {
	prop := c.ioCreateP(entry, key, 0, 0)
	if prop == 0 {
		return ""
	}
	defer c.cfRelease(prop)

	switch c.cfGetTypeID(prop) {
	case c.cfStrTypeID:
		var buf [128]byte
		if c.cfStrGetCStr(prop, unsafe.Pointer(&buf[0]), int64(len(buf)), cfStringEncodingUTF8) {
			return cStringFromBytes(buf[:])
		}
	case c.cfDataTypeID:
		n := c.cfDataGetLen(prop)
		if n <= 0 {
			return ""
		}
		if n > 128 {
			n = 128
		}
		var buf [128]byte
		c.cfDataGetByte(prop, 0, n, unsafe.Pointer(&buf[0]))
		return cStringFromBytes(buf[:n])
	}
	return ""
}

func cStringFromBytes(b []byte) string {
	for i, ch := range b {
		if ch == 0 {
			return strings.TrimSpace(string(b[:i]))
		}
	}
	return strings.TrimSpace(string(b))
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

func (c *darwinCollector) readEntryInt64(entry uint32, key uintptr) (int64, bool) {
	prop := c.ioCreateP(entry, key, 0, 0)
	if prop == 0 {
		return 0, false
	}
	defer c.cfRelease(prop)
	if c.cfGetTypeID(prop) != c.cfNumTypeID {
		return 0, false
	}
	var out int64
	if !c.cfNumGetVal(prop, cfNumberSInt64Type, unsafe.Pointer(&out)) {
		return 0, false
	}
	return out, true
}

func (c *darwinCollector) readEntryBool(entry uint32, key uintptr) (bool, bool) {
	prop := c.ioCreateP(entry, key, 0, 0)
	if prop == 0 {
		return false, false
	}
	defer c.cfRelease(prop)
	if c.cfGetTypeID(prop) != c.cfBoolTypeID {
		return false, false
	}
	return c.cfBoolGetVal(prop), true
}

func (c *darwinCollector) readDiskSpaceLocked() (usedGB, totalGB, pct float64, vols []DiskVolume, ok bool) {
	now := time.Now()
	if c.hasDiskSpace && now.Sub(c.diskSpaceAt) < diskSpaceCacheTTL {
		return c.diskUsedGB, c.diskTotalGB, c.diskPercent, c.diskVolumes, true
	}

	candidates := []struct {
		id    string
		label string
		path  string
	}{
		{id: "/", label: "System (/)", path: "/"},
	}
	if entries, err := os.ReadDir("/Volumes"); err == nil {
		for _, e := range entries {
			name := e.Name()
			if strings.HasPrefix(name, ".") {
				continue
			}
			full := "/Volumes/" + name
			candidates = append(candidates, struct {
				id    string
				label string
				path  string
			}{id: full, label: name, path: full})
		}
	}

	seenFS := make(map[unix.Fsid]struct{})
	var (
		sumTotal uint64
		sumUsed  uint64
		outVols  []DiskVolume
	)
	for _, cand := range candidates {
		var st unix.Statfs_t
		if err := unix.Statfs(cand.path, &st); err != nil || st.Blocks == 0 || st.Bsize <= 0 {
			continue
		}
		// Skip macOS hidden/system APFS mounts (e.g. /Volumes/Recovery, Preboot, VM) marked nobrowse.
		if cand.path != "/" && st.Flags&unix.MNT_DONTBROWSE != 0 {
			continue
		}
		if _, dup := seenFS[st.Fsid]; dup {
			continue
		}
		seenFS[st.Fsid] = struct{}{}
		bsize := uint64(st.Bsize)
		tBytes := st.Blocks * bsize
		aBytes := st.Bavail * bsize
		var uBytes uint64
		if tBytes > aBytes {
			uBytes = tBytes - aBytes
		}
		sumTotal += tBytes
		sumUsed += uBytes
		outVols = append(outVols, DiskVolume{
			ID:      cand.id,
			Label:   cand.label,
			UsedGB:  float64(uBytes) / bytesPerGiB,
			TotalGB: float64(tBytes) / bytesPerGiB,
			Percent: clampPercent(float64(uBytes) * 100.0 / float64(tBytes)),
		})
	}
	if sumTotal == 0 {
		return 0, 0, 0, nil, false
	}

	totalGB = float64(sumTotal) / bytesPerGiB
	usedGB = float64(sumUsed) / bytesPerGiB
	pct = clampPercent(float64(sumUsed) * 100.0 / float64(sumTotal))

	c.diskUsedGB = usedGB
	c.diskTotalGB = totalGB
	c.diskPercent = pct
	c.diskVolumes = outVols
	c.diskSpaceAt = now
	c.hasDiskSpace = true
	return usedGB, totalGB, pct, outVols, true
}

func readDarwinSwap() (usedGB, totalGB, pct float64, ok bool) {
	raw, err := unix.SysctlRaw("vm.swapusage")
	if err != nil || len(raw) < 24 {
		return 0, 0, 0, false
	}
	totalBytes := binary.LittleEndian.Uint64(raw[0:8])
	usedBytes := binary.LittleEndian.Uint64(raw[16:24])
	if totalBytes == 0 {
		return 0, 0, 0, false
	}
	totalGB = float64(totalBytes) / bytesPerGiB
	usedGB = float64(usedBytes) / bytesPerGiB
	pct = clampPercent(float64(usedBytes) * 100.0 / float64(totalBytes))
	return usedGB, totalGB, pct, true
}

func readDarwinUptime() (uint64, bool) {
	tv, err := unix.SysctlTimeval("kern.boottime")
	if err != nil || tv.Sec <= 0 {
		return 0, false
	}
	nowSec := time.Now().Unix()
	diff := nowSec - tv.Sec
	if diff <= 0 {
		return 0, false
	}
	return uint64(diff), true
}

func (c *darwinCollector) readDiskIOLocked() (readPS, writePS float64, ok bool) {
	readTotal, writeTotal, found := c.readDiskIOTotals()
	if !found {
		return 0, 0, false
	}
	now := time.Now()
	if !c.hasDiskIO {
		c.prevDiskRead = readTotal
		c.prevDiskWrite = writeTotal
		c.prevDiskIOAt = now
		c.hasDiskIO = true
		return 0, 0, true
	}
	elapsed := now.Sub(c.prevDiskIOAt).Seconds()
	var dRead, dWrite uint64
	if readTotal >= c.prevDiskRead {
		dRead = readTotal - c.prevDiskRead
	}
	if writeTotal >= c.prevDiskWrite {
		dWrite = writeTotal - c.prevDiskWrite
	}
	c.prevDiskRead = readTotal
	c.prevDiskWrite = writeTotal
	c.prevDiskIOAt = now
	if elapsed <= 0 {
		return 0, 0, true
	}
	return float64(dRead) / elapsed, float64(dWrite) / elapsed, true
}

func (c *darwinCollector) readDiskIOTotals() (readBytes, writeBytes uint64, ok bool) {
	if !c.iokitReady || c.cfKeyDiskStats == 0 || c.cfKeyBytesRead == 0 || c.cfKeyBytesWritten == 0 {
		return 0, 0, false
	}
	matching := c.ioMatching("IOBlockStorageDriver")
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
		prop := c.ioCreateP(entry, c.cfKeyDiskStats, 0, 0)
		c.ioRelease(entry)
		if prop == 0 {
			continue
		}
		if c.cfGetTypeID(prop) != c.cfDictTypeID {
			c.cfRelease(prop)
			continue
		}
		if r, rok := c.readCFInt64(prop, c.cfKeyBytesRead); rok && r >= 0 {
			readBytes += uint64(r)
			ok = true
		}
		if w, wok := c.readCFInt64(prop, c.cfKeyBytesWritten); wok && w >= 0 {
			writeBytes += uint64(w)
			ok = true
		}
		c.cfRelease(prop)
	}
	return readBytes, writeBytes, ok
}

func (c *darwinCollector) ReadBattery() (pct float64, charging, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.readBattery()
}

func (c *darwinCollector) readBattery() (pct float64, charging, ok bool) {
	if !c.iokitReady || c.cfKeyBatCurCap == 0 || c.cfKeyBatMaxCap == 0 {
		return 0, false, false
	}
	matching := c.ioMatching("AppleSmartBattery")
	if matching == 0 {
		return 0, false, false
	}
	var iter uint32
	if kr := c.ioGetSvcs(0, matching, &iter); kr != kernSuccess || iter == 0 {
		return 0, false, false
	}
	defer c.ioRelease(iter)

	for {
		entry := c.ioIterNext(iter)
		if entry == 0 {
			break
		}
		installed, hasInst := c.readEntryBool(entry, c.cfKeyBatInstalled)
		if hasInst && !installed {
			c.ioRelease(entry)
			continue
		}
		cur, hasCur := c.readEntryInt64(entry, c.cfKeyBatCurCap)
		mx, hasMax := c.readEntryInt64(entry, c.cfKeyBatMaxCap)
		isChg, _ := c.readEntryBool(entry, c.cfKeyBatIsCharging)
		extConn, _ := c.readEntryBool(entry, c.cfKeyBatExternal)
		c.ioRelease(entry)

		if hasCur && hasMax && mx > 0 {
			pct = clampPercent(float64(cur) * 100.0 / float64(mx))
			return pct, isChg || extConn, true
		}
	}
	return 0, false, false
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
