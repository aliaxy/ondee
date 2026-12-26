//go:build windows

package platform

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/aliaxy/ondee/server/internal/platform/winsys"
)

const (
	winDiskSpaceCacheTTL = 30 * time.Second
	winDriveFixed        = 3
)

var (
	modKernel32Win      = windows.NewLazySystemDLL("kernel32.dll")
	procGetSystemTimes  = modKernel32Win.NewProc("GetSystemTimes")
	procGlobalMemStat   = modKernel32Win.NewProc("GlobalMemoryStatusEx")
	procGetDiskFreeExW  = modKernel32Win.NewProc("GetDiskFreeSpaceExW")
	procGetLogicalDrvs  = modKernel32Win.NewProc("GetLogicalDrives")
	procGetDriveTypeW   = modKernel32Win.NewProc("GetDriveTypeW")
	procGetTickCount64  = modKernel32Win.NewProc("GetTickCount64")
	procGetSysPowerStat = modKernel32Win.NewProc("GetSystemPowerStatus")

	modIPHlpAPI      = windows.NewLazySystemDLL("iphlpapi.dll")
	procGetIfTable2  = modIPHlpAPI.NewProc("GetIfTable2")
	procFreeMibTable = modIPHlpAPI.NewProc("FreeMibTable")

	modUser32Win        = windows.NewLazySystemDLL("user32.dll")
	procGetSystemMetric = modUser32Win.NewProc("GetSystemMetrics")
)

type systemPowerStatus struct {
	ACLineStatus        byte
	BatteryFlag         byte
	BatteryLifePercent  byte
	SystemStatusFlag    byte
	BatteryLifeTime     uint32
	BatteryFullLifeTime uint32
}

type memoryStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

type mibIfRow2 struct {
	InterfaceLuid               uint64
	InterfaceIndex              uint32
	InterfaceGUID               windows.GUID
	Alias                       [257]uint16
	Description                 [257]uint16
	PhysicalAddressLength       uint32
	PhysicalAddress             [32]byte
	PermanentPhysicalAddress    [32]byte
	MTU                         uint32
	Type                        uint32
	TunnelType                  uint32
	MediaType                   uint32
	PhysicalMediumType          uint32
	AccessType                  uint32
	DirectionType               uint32
	InterfaceAndOperStatusFlags uint8
	OperStatus                  uint32
	AdminStatus                 uint32
	MediaConnectState           uint32
	NetworkGUID                 windows.GUID
	ConnectionType              uint32
	TransmitLinkSpeed           uint64
	ReceiveLinkSpeed            uint64
	InOctets                    uint64
	InUcastPkts                 uint64
	InNUcastPkts                uint64
	InDiscards                  uint64
	InErrors                    uint64
	InUnknownProtos             uint64
	InUcastOctets               uint64
	InMulticastOctets           uint64
	InBroadcastOctets           uint64
	OutOctets                   uint64
	OutUcastPkts                uint64
	OutNUcastPkts               uint64
	OutDiscards                 uint64
	OutErrors                   uint64
	OutUcastOctets              uint64
	OutMulticastOctets          uint64
	OutBroadcastOctets          uint64
	OutQLen                     uint64
}

type mibIfTable2 struct {
	NumEntries uint32
	Table      [1]mibIfRow2
}

// Compile-time Win32 ABI layout assertions.
var (
	_ [64]byte                   = [unsafe.Sizeof(memoryStatusEx{})]byte{}
	_ [12]byte                   = [unsafe.Sizeof(systemPowerStatus{})]byte{}
	_ [winsys.MIBIfRow2Size]byte = [unsafe.Sizeof(mibIfRow2{})]byte{}
	_ [8]byte                    = [unsafe.Offsetof(mibIfTable2{}.Table)]byte{}
)

func newPlatform(icons *IconCache, logger *slog.Logger, opts platformOptions) (*Provider, error) {
	launcher := newWindowsLauncher(icons, logger)
	sysCtrl := newWindowsSystemController(logger)
	launcher.system = sysCtrl
	return &Provider{
		Collector: newWindowsCollector(opts.lhmURL, logger),
		Launcher:  launcher,
		System:    sysCtrl,
		Media:     newWindowsMediaController(logger),
		Autostart: newWindowsAutostart(),
		Icons:     icons,
	}, nil
}

type windowsCollector struct {
	logger    *slog.Logger
	lhm       *winsys.LHMClient
	nvml      *winsys.NVMLReader
	nativeGPU *winsys.NativeGPUReader
	diskIO    *winsys.DiskIOReader
	shm       *winsys.SharedMemReader
	fallback  *winsys.FallbackChain

	mu            sync.Mutex
	cpuModel      string
	gpuModel      string
	osVersion     string
	kernelVersion string
	resolution    string
	localIP       string
	localIPAt     time.Time
	hasCPU        bool
	prevIdle      uint64
	prevKernel    uint64
	prevUser      uint64
	hasNet        bool
	prevRx        uint64
	prevTx        uint64
	prevIfNet     map[string][2]uint64
	prevNetAt     time.Time
	diskSpaceAt   time.Time
	diskUsedGB    float64
	diskTotalGB   float64
	diskPercent   float64
	diskVolumes   []DiskVolume
	hasDiskSpace  bool
	lastDiskIOOK  bool
	lastBatteryOK bool
	lastGPUSrc    string
	lastCPUTmpSrc string
}

func newWindowsCollector(lhmURL string, logger *slog.Logger) *windowsCollector {
	lhm := winsys.NewLHMClient(lhmURL)
	nvml := winsys.NewNVMLReader()
	nativeGPU := winsys.NewNativeGPUReader()
	diskIO := winsys.NewDiskIOReader()
	shm := winsys.NewSharedMemReader()

	osVer, kernVer := readWindowsOSVersion()
	return &windowsCollector{
		logger:        logger,
		cpuModel:      readWindowsCPUModel(),
		osVersion:     osVer,
		kernelVersion: kernVer,
		resolution:    readWindowsResolution(),
		lhm:           lhm,
		nvml:          nvml,
		nativeGPU:     nativeGPU,
		diskIO:        diskIO,
		shm:           shm,
		fallback: &winsys.FallbackChain{
			NVML:      nvml.Read,
			LHM:       lhm.Fetch,
			NativeGPU: nativeGPU.Read,
			MAHM:      shm.ReadMAHM,
			HWiNFO:    shm.ReadHWiNFO,
			HWiNFOExt: shm.ReadHWiNFOExt,
		},
	}
}

func (c *windowsCollector) SetLHMURL(url string) {
	c.lhm.SetURL(url)
}

func (c *windowsCollector) Reset() {
	c.mu.Lock()
	c.hasCPU = false
	c.hasNet = false
	c.prevIfNet = nil
	c.mu.Unlock()

	c.lhm.Reset()
	c.shm.Reset()
	c.nativeGPU.Reset()
	c.diskIO.Reset()
}

func (c *windowsCollector) Diagnostics() []SensorSourceStatus {
	c.mu.Lock()
	gpuSrc := c.lastGPUSrc
	cpuTempSrc := c.lastCPUTmpSrc
	diskIOOK := c.lastDiskIOOK
	diskSpaceOK := c.hasDiskSpace
	batOK := c.lastBatteryOK
	c.mu.Unlock()

	lhmSt := c.lhm.Status()
	if gpuSrc == "" {
		gpuSrc = "unavailable"
	}
	if cpuTempSrc == "" {
		cpuTempSrc = "unavailable"
	}
	diskSrc := "Win32 GetDiskFreeSpaceExW"
	if diskIOOK {
		diskSrc = "Win32 PDH PhysicalDisk + GetDiskFreeSpaceExW"
	}
	batSrc := "unavailable"
	if batOK {
		batSrc = "Win32 GetSystemPowerStatus"
	}
	lhmSrc := "disabled"
	if lhmSt.Enabled {
		if lhmSt.Connected {
			lhmSrc = "connected"
		} else {
			lhmSrc = "waiting"
		}
	}

	return []SensorSourceStatus{
		{Key: "cpu", Source: "Win32 GetSystemTimes", Available: true},
		{Key: "cpu_temp", Source: cpuTempSrc, Available: cpuTempSrc != "unavailable"},
		{Key: "gpu", Source: gpuSrc, Available: gpuSrc != "unavailable"},
		{Key: "ram", Source: "Win32 GlobalMemoryStatusEx", Available: true},
		{Key: "net", Source: "Win32 IP Helper GetIfTable2", Available: true},
		{Key: "disk", Source: diskSrc, Available: diskIOOK || diskSpaceOK, Detail: systemDriveRoot()},
		{Key: "battery", Source: batSrc, Available: batOK},
		{Key: "lhm", Source: lhmSrc, Available: lhmSt.Connected, Detail: lhmSt.Detail},
	}
}

func (c *windowsCollector) Collect(ctx context.Context) (Snapshot, error) {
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
	if c.localIP == "" || time.Since(c.localIPAt) >= winDiskSpaceCacheTTL {
		c.localIP = PrimaryLANIP()
		c.localIPAt = time.Now()
	}
	snap.LocalIP = c.localIP

	cpuPct, err := c.readCPULocked()
	if err != nil {
		return Snapshot{}, err
	}
	snap.CPUPercent = cpuPct

	usedGB, totalGB, ramPct, swUsed, swTotal, swPct, hasSwap, err := readWindowsRAMAndSwap()
	if err != nil {
		return Snapshot{}, err
	}
	snap.RAMUsedGB = usedGB
	snap.RAMTotalGB = totalGB
	snap.RAMPercent = ramPct
	if hasSwap {
		snap.SwapUsedGB = &swUsed
		snap.SwapTotalGB = &swTotal
		snap.SwapPercent = &swPct
	}

	if rxPS, txPS, ifaces, netErr := c.readNetLocked(); netErr == nil {
		snap.NetRxBytesPS = rxPS
		snap.NetTxBytesPS = txPS
		snap.NetInterfaces = ifaces
	}

	ext := c.fallback.Sample(ctx)
	snap.CPUTempC = ext.CPUTempC
	snap.CPUClockMHz = ext.CPUClockMHz
	snap.CPUPowerW = ext.CPUPowerW
	snap.FanRPM = ext.FanRPM
	snap.GPUPercent = ext.GPU.UtilPct
	snap.GPUTempC = ext.GPU.TempC
	snap.GPUClockMHz = ext.GPU.ClockMHz
	snap.GPUPowerW = ext.GPU.PowerW
	snap.GPUFanPct = ext.GPU.FanPct
	snap.VRAMUsedGB = ext.GPU.VRAMUsedGB
	snap.VRAMTotalGB = ext.GPU.VRAMTotalGB
	if ext.GPU.Model != "" {
		c.gpuModel = SimplifyHardwareModel(ext.GPU.Model)
	}
	snap.GPUModel = c.gpuModel
	c.lastGPUSrc = ext.GPUSource
	c.lastCPUTmpSrc = ext.CPUTempSource

	if readPS, writePS, ok := c.diskIO.Read(); ok {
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
	if up, ok := readWindowsUptime(); ok {
		snap.UptimeSec = &up
	}
	if batPct, charging, ok := readWindowsBattery(); ok {
		c.lastBatteryOK = true
		snap.BatteryPct = &batPct
		snap.BatteryCharging = &charging
	}

	return snap, nil
}

func (c *windowsCollector) ReadBattery() (pct float64, charging, ok bool) {
	return readWindowsBattery()
}

func readWindowsOSVersion() (osVer, kernelVer string) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion`, registry.QUERY_VALUE)
	if err != nil {
		return "Windows · " + runtime.GOARCH, ""
	}
	defer k.Close()

	buildStr, _, _ := k.GetStringValue("CurrentBuildNumber")
	dispVer, _, _ := k.GetStringValue("DisplayVersion")
	buildNum, _ := strconv.Atoi(strings.TrimSpace(buildStr))
	name := "Windows 10"
	if buildNum >= 22000 {
		name = "Windows 11"
	}
	if strings.TrimSpace(dispVer) != "" {
		name += " " + strings.TrimSpace(dispVer)
	}
	osVer = name + " · " + runtime.GOARCH
	if strings.TrimSpace(buildStr) != "" {
		kernelVer = "NT 10.0." + strings.TrimSpace(buildStr)
	}
	return osVer, kernelVer
}

func readWindowsResolution() string {
	w, _, _ := procGetSystemMetric.Call(0)
	h, _, _ := procGetSystemMetric.Call(1)
	if w == 0 || h == 0 {
		return ""
	}
	return fmt.Sprintf("%dx%d", w, h)
}

func (c *windowsCollector) readCPULocked() (float64, error) {
	var idle, kernel, user windows.Filetime
	r, _, callErr := procGetSystemTimes.Call(
		uintptr(unsafe.Pointer(&idle)),
		uintptr(unsafe.Pointer(&kernel)),
		uintptr(unsafe.Pointer(&user)),
	)
	if r == 0 {
		return 0, fmt.Errorf("GetSystemTimes failed: %w", callErr)
	}

	curIdle := filetimeToUint64(idle)
	curKernel := filetimeToUint64(kernel)
	curUser := filetimeToUint64(user)

	if !c.hasCPU {
		c.prevIdle = curIdle
		c.prevKernel = curKernel
		c.prevUser = curUser
		c.hasCPU = true
		return 0, nil
	}

	pct := winsys.CPUTickDeltaPercent(c.prevIdle, c.prevKernel, c.prevUser, curIdle, curKernel, curUser)
	c.prevIdle = curIdle
	c.prevKernel = curKernel
	c.prevUser = curUser
	return pct, nil
}

func readWindowsRAMAndSwap() (usedGB, totalGB, pct, swUsedGB, swTotalGB, swPct float64, hasSwap bool, err error) {
	var ms memoryStatusEx
	ms.Length = uint32(unsafe.Sizeof(ms))
	r, _, callErr := procGlobalMemStat.Call(uintptr(unsafe.Pointer(&ms)))
	if r == 0 {
		return 0, 0, 0, 0, 0, 0, false, fmt.Errorf("GlobalMemoryStatusEx failed: %w", callErr)
	}
	if ms.TotalPhys == 0 {
		return 0, 0, 0, 0, 0, 0, false, nil
	}

	var usedBytes uint64
	if ms.TotalPhys > ms.AvailPhys {
		usedBytes = ms.TotalPhys - ms.AvailPhys
	}
	totalGB = float64(ms.TotalPhys) / bytesPerGiB
	usedGB = float64(usedBytes) / bytesPerGiB
	pct = clampPercent(float64(usedBytes) * 100.0 / float64(ms.TotalPhys))

	if ms.TotalPageFile > ms.TotalPhys {
		swTotalBytes := ms.TotalPageFile - ms.TotalPhys
		var commitUsed uint64
		if ms.TotalPageFile > ms.AvailPageFile {
			commitUsed = ms.TotalPageFile - ms.AvailPageFile
		}
		var swUsedBytes uint64
		if commitUsed > usedBytes {
			swUsedBytes = min(commitUsed-usedBytes, swTotalBytes)
		}
		swTotalGB = float64(swTotalBytes) / bytesPerGiB
		swUsedGB = float64(swUsedBytes) / bytesPerGiB
		swPct = clampPercent(float64(swUsedBytes) * 100.0 / float64(swTotalBytes))
		hasSwap = true
	}
	return usedGB, totalGB, pct, swUsedGB, swTotalGB, swPct, hasSwap, nil
}

func (c *windowsCollector) readNetLocked() (rxPS, txPS float64, ifaces []NetInterface, err error) {
	rxTotal, txTotal, perIf, err := readWindowsNetTotals()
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

func readWindowsNetTotals() (rxBytes, txBytes uint64, perIf map[string][2]uint64, err error) {
	var table *mibIfTable2
	r, _, _ := procGetIfTable2.Call(uintptr(unsafe.Pointer(&table)))
	if r != 0 || table == nil {
		return 0, 0, nil, fmt.Errorf("GetIfTable2 failed: error code %d", r)
	}
	defer func() {
		_, _, _ = procFreeMibTable.Call(uintptr(unsafe.Pointer(table)))
	}()

	count := int(table.NumEntries)
	if count <= 0 {
		return 0, 0, nil, nil
	}

	perIf = make(map[string][2]uint64)
	rows := unsafe.Slice(&table.Table[0], count)
	for i := range rows {
		row := &rows[i]
		desc := windows.UTF16ToString(row.Description[:])
		alias := windows.UTF16ToString(row.Alias[:])
		if winsys.IsPhysicalWindowsAdapter(row.Type, row.InterfaceAndOperStatusFlags, row.OperStatus, desc, alias) {
			rxBytes += row.InOctets
			txBytes += row.OutOctets
			name := strings.TrimSpace(alias)
			if name == "" {
				name = strings.TrimSpace(desc)
			}
			if name != "" {
				cur := perIf[name]
				cur[0] += row.InOctets
				cur[1] += row.OutOctets
				perIf[name] = cur
			}
		}
	}
	return rxBytes, txBytes, perIf, nil
}

func filetimeToUint64(ft windows.Filetime) uint64 {
	return uint64(ft.HighDateTime)<<32 | uint64(ft.LowDateTime)
}

func readWindowsCPUModel() string {
	k, err := registry.OpenKey(
		registry.LOCAL_MACHINE,
		`HARDWARE\DESCRIPTION\System\CentralProcessor\0`,
		registry.QUERY_VALUE,
	)
	if err != nil {
		return ""
	}
	defer k.Close()
	name, _, err := k.GetStringValue("ProcessorNameString")
	if err != nil {
		return ""
	}
	return SimplifyHardwareModel(name)
}

func systemDriveRoot() string {
	drive := strings.TrimSpace(os.Getenv("SystemDrive"))
	if drive == "" {
		return `C:\`
	}
	if !strings.HasSuffix(drive, `\`) {
		drive += `\`
	}
	return drive
}

func (c *windowsCollector) readDiskSpaceLocked() (usedGB, totalGB, pct float64, vols []DiskVolume, ok bool) {
	now := time.Now()
	if c.hasDiskSpace && now.Sub(c.diskSpaceAt) < winDiskSpaceCacheTTL {
		return c.diskUsedGB, c.diskTotalGB, c.diskPercent, c.diskVolumes, true
	}

	var roots []string
	if mask, _, _ := procGetLogicalDrvs.Call(); mask != 0 {
		for bit := range 26 {
			if mask&(1<<uint(bit)) == 0 {
				continue
			}
			root := fmt.Sprintf(`%c:\`, 'A'+bit)
			ptr, err := windows.UTF16PtrFromString(root)
			if err != nil {
				continue
			}
			if dt, _, _ := procGetDriveTypeW.Call(uintptr(unsafe.Pointer(ptr))); dt == winDriveFixed {
				roots = append(roots, root)
			}
		}
	}
	if len(roots) == 0 {
		roots = []string{systemDriveRoot()}
	}

	var (
		sumTotal uint64
		sumUsed  uint64
		outVols  []DiskVolume
	)
	for _, root := range roots {
		rootPtr, err := windows.UTF16PtrFromString(root)
		if err != nil {
			continue
		}
		var freeAvail, totalBytes, totalFree uint64
		r, _, _ := procGetDiskFreeExW.Call(
			uintptr(unsafe.Pointer(rootPtr)),
			uintptr(unsafe.Pointer(&freeAvail)),
			uintptr(unsafe.Pointer(&totalBytes)),
			uintptr(unsafe.Pointer(&totalFree)),
		)
		if r == 0 || totalBytes == 0 {
			continue
		}
		var usedBytes uint64
		if totalBytes > totalFree {
			usedBytes = totalBytes - totalFree
		}
		sumTotal += totalBytes
		sumUsed += usedBytes
		id := strings.TrimSuffix(root, `\`)
		outVols = append(outVols, DiskVolume{
			ID:      id,
			Label:   id,
			UsedGB:  float64(usedBytes) / bytesPerGiB,
			TotalGB: float64(totalBytes) / bytesPerGiB,
			Percent: clampPercent(float64(usedBytes) * 100.0 / float64(totalBytes)),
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

func readWindowsUptime() (uint64, bool) {
	if procGetTickCount64.Find() != nil {
		return 0, false
	}
	ms, _, _ := procGetTickCount64.Call()
	if ms == 0 {
		return 0, false
	}
	return uint64(ms) / 1000, true
}

func readWindowsBattery() (pct float64, charging, ok bool) {
	if procGetSysPowerStat.Find() != nil {
		return 0, false, false
	}
	var st systemPowerStatus
	if r, _, _ := procGetSysPowerStat.Call(uintptr(unsafe.Pointer(&st))); r == 0 {
		return 0, false, false
	}
	// BatteryFlag 128 = no system battery, 255 = unknown; BatteryLifePercent 255 = unknown.
	if st.BatteryFlag&128 != 0 || st.BatteryFlag == 255 || st.BatteryLifePercent > 100 {
		return 0, false, false
	}
	return float64(st.BatteryLifePercent), st.ACLineStatus == 1 || st.BatteryFlag&8 != 0, true
}
