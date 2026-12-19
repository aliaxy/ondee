//go:build windows

package platform

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/aliaxy/ondee/server/internal/platform/winsys"
)

var (
	modKernel32Win     = windows.NewLazySystemDLL("kernel32.dll")
	procGetSystemTimes = modKernel32Win.NewProc("GetSystemTimes")
	procGlobalMemStat  = modKernel32Win.NewProc("GlobalMemoryStatusEx")

	modIPHlpAPI      = windows.NewLazySystemDLL("iphlpapi.dll")
	procGetIfTable2  = modIPHlpAPI.NewProc("GetIfTable2")
	procFreeMibTable = modIPHlpAPI.NewProc("FreeMibTable")
)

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
	_ [winsys.MIBIfRow2Size]byte = [unsafe.Sizeof(mibIfRow2{})]byte{}
	_ [8]byte                    = [unsafe.Offsetof(mibIfTable2{}.Table)]byte{}
)

func newPlatform(icons *IconCache, logger *slog.Logger, opts platformOptions) (*Provider, error) {
	return &Provider{
		Collector: newWindowsCollector(opts.lhmURL, logger),
		Launcher:  newWindowsLauncher(icons, logger),
		Autostart: newWindowsAutostart(),
		Icons:     icons,
	}, nil
}

type windowsCollector struct {
	logger    *slog.Logger
	lhm       *winsys.LHMClient
	nvml      *winsys.NVMLReader
	nativeGPU *winsys.NativeGPUReader
	shm       *winsys.SharedMemReader
	fallback  *winsys.FallbackChain

	mu         sync.Mutex
	hasCPU     bool
	prevIdle   uint64
	prevKernel uint64
	prevUser   uint64
	hasNet     bool
	prevRx     uint64
	prevTx     uint64
	prevNetAt  time.Time
}

func newWindowsCollector(lhmURL string, logger *slog.Logger) *windowsCollector {
	lhm := winsys.NewLHMClient(lhmURL)
	nvml := winsys.NewNVMLReader()
	nativeGPU := winsys.NewNativeGPUReader()
	shm := winsys.NewSharedMemReader()

	return &windowsCollector{
		logger:    logger,
		lhm:       lhm,
		nvml:      nvml,
		nativeGPU: nativeGPU,
		shm:       shm,
		fallback: &winsys.FallbackChain{
			NVML:      nvml.Read,
			LHM:       lhm.Fetch,
			NativeGPU: nativeGPU.Read,
			MAHM:      shm.ReadMAHM,
			HWiNFO:    shm.ReadHWiNFO,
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
	c.mu.Unlock()

	c.lhm.Reset()
	c.shm.Reset()
	c.nativeGPU.Reset()
}

func (c *windowsCollector) Collect(ctx context.Context) (Snapshot, error) {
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

	usedGB, totalGB, ramPct, err := readWindowsRAM()
	if err != nil {
		return Snapshot{}, err
	}
	snap.RAMUsedGB = usedGB
	snap.RAMTotalGB = totalGB
	snap.RAMPercent = ramPct

	if rxPS, txPS, netErr := c.readNetLocked(); netErr == nil {
		snap.NetRxBytesPS = rxPS
		snap.NetTxBytesPS = txPS
	}

	ext := c.fallback.Sample(ctx)
	snap.CPUTempC = ext.CPUTempC
	snap.GPUPercent = ext.GPU.UtilPct
	snap.GPUTempC = ext.GPU.TempC
	snap.VRAMUsedGB = ext.GPU.VRAMUsedGB
	snap.VRAMTotalGB = ext.GPU.VRAMTotalGB

	return snap, nil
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

func readWindowsRAM() (usedGB, totalGB, pct float64, err error) {
	var ms memoryStatusEx
	ms.Length = uint32(unsafe.Sizeof(ms))
	r, _, callErr := procGlobalMemStat.Call(uintptr(unsafe.Pointer(&ms)))
	if r == 0 {
		return 0, 0, 0, fmt.Errorf("GlobalMemoryStatusEx failed: %w", callErr)
	}
	if ms.TotalPhys == 0 {
		return 0, 0, 0, nil
	}

	var usedBytes uint64
	if ms.TotalPhys > ms.AvailPhys {
		usedBytes = ms.TotalPhys - ms.AvailPhys
	}
	totalGB = float64(ms.TotalPhys) / bytesPerGiB
	usedGB = float64(usedBytes) / bytesPerGiB
	pct = clampPercent(float64(usedBytes) * 100.0 / float64(ms.TotalPhys))
	return usedGB, totalGB, pct, nil
}

func (c *windowsCollector) readNetLocked() (rxPS, txPS float64, err error) {
	rxTotal, txTotal, err := readWindowsNetTotals()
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

func readWindowsNetTotals() (rxBytes, txBytes uint64, err error) {
	var table *mibIfTable2
	r, _, _ := procGetIfTable2.Call(uintptr(unsafe.Pointer(&table)))
	if r != 0 || table == nil {
		return 0, 0, fmt.Errorf("GetIfTable2 failed: error code %d", r)
	}
	defer func() {
		_, _, _ = procFreeMibTable.Call(uintptr(unsafe.Pointer(table)))
	}()

	count := int(table.NumEntries)
	if count <= 0 {
		return 0, 0, nil
	}

	rows := unsafe.Slice(&table.Table[0], count)
	for i := range rows {
		row := &rows[i]
		desc := windows.UTF16ToString(row.Description[:])
		alias := windows.UTF16ToString(row.Alias[:])
		if winsys.IsPhysicalWindowsAdapter(row.Type, row.InterfaceAndOperStatusFlags, row.OperStatus, desc, alias) {
			rxBytes += row.InOctets
			txBytes += row.OutOctets
		}
	}
	return rxBytes, txBytes, nil
}

func filetimeToUint64(ft windows.Filetime) uint64 {
	return uint64(ft.HighDateTime)<<32 | uint64(ft.LowDateTime)
}
