//go:build windows

package winsys

import (
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	fileMapRead      = 0x0004
	shmMaxMapBytes   = 4 << 20
	shmMinBackoff    = 15 * time.Second
	shmMaxBackoff    = 60 * time.Second
	mahmMappingName  = "MAHMSharedMemory"
	hwinfoGlobalName = `Global\HWiNFO_SENS_SM2`
	hwinfoLocalName  = `Local\HWiNFO_SENS_SM2`
)

var (
	modKernel32SHM   = windows.NewLazySystemDLL("kernel32.dll")
	procOpenFileMapW = modKernel32SHM.NewProc("OpenFileMappingW")
	procVirtualQuery = modKernel32SHM.NewProc("VirtualQuery")
)

type memoryBasicInfo struct {
	BaseAddress       uintptr
	AllocationBase    uintptr
	AllocationProtect uint32
	PartitionID       uint16
	_                 uint16
	RegionSize        uintptr
	State             uint32
	Protect           uint32
	Type              uint32
	_                 uint32
}

type shmCooldown struct {
	nextTry time.Time
	backoff time.Duration
}

func (c *shmCooldown) allow(now time.Time) bool {
	return c.nextTry.IsZero() || !now.Before(c.nextTry)
}

func (c *shmCooldown) success() {
	c.nextTry = time.Time{}
	c.backoff = 0
}

func (c *shmCooldown) fail(now time.Time) {
	if c.backoff < shmMinBackoff {
		c.backoff = shmMinBackoff
	} else {
		c.backoff = min(c.backoff*2, shmMaxBackoff)
	}
	c.nextTry = now.Add(c.backoff)
}

// SharedMemReader reads optional MSI Afterburner and HWiNFO shared-memory
// sensor buffers with absence backoff so unconfigured sources cost zero CPU.
type SharedMemReader struct {
	mu     sync.Mutex
	mahm   shmCooldown
	hwinfo shmCooldown
}

// NewSharedMemReader creates a SharedMemReader.
func NewSharedMemReader() *SharedMemReader {
	return &SharedMemReader{}
}

// Reset clears absence cooldowns so the next sample re-probes shared memory.
func (r *SharedMemReader) Reset() {
	r.mu.Lock()
	r.mahm.success()
	r.hwinfo.success()
	r.mu.Unlock()
}

// ReadMAHM reads CPU temperature from MSI Afterburner's MAHMSharedMemory.
func (r *SharedMemReader) ReadMAHM(now time.Time) (float64, bool) {
	r.mu.Lock()
	if !r.mahm.allow(now) {
		r.mu.Unlock()
		return 0, false
	}
	r.mu.Unlock()

	var (
		temp float64
		ok   bool
	)
	if withFileMapping(mahmMappingName, func(data []byte) {
		temp, ok = ParseMAHMSharedMemory(data, now)
	}) && ok {
		r.mu.Lock()
		r.mahm.success()
		r.mu.Unlock()
		return temp, true
	}

	r.mu.Lock()
	r.mahm.fail(now)
	r.mu.Unlock()
	return 0, false
}

// ReadHWiNFO reads CPU temperature from HWiNFO's shared memory mapping.
func (r *SharedMemReader) ReadHWiNFO(now time.Time) (float64, bool) {
	ext, ok := r.ReadHWiNFOExt(now)
	if !ok || ext.CPUTempC == nil {
		return 0, false
	}
	return *ext.CPUTempC, true
}

// ReadHWiNFOExt reads CPU temperature, clock, power, and fan RPM from HWiNFO's shared memory mapping.
func (r *SharedMemReader) ReadHWiNFOExt(now time.Time) (HWiNFOReading, bool) {
	r.mu.Lock()
	if !r.hwinfo.allow(now) {
		r.mu.Unlock()
		return HWiNFOReading{}, false
	}
	r.mu.Unlock()

	var (
		ext HWiNFOReading
		ok  bool
	)
	for _, name := range []string{hwinfoGlobalName, hwinfoLocalName} {
		if withFileMapping(name, func(data []byte) {
			ext, ok = ParseHWiNFOSharedMemoryExt(data, now)
		}) && ok {
			r.mu.Lock()
			r.hwinfo.success()
			r.mu.Unlock()
			return ext, true
		}
	}

	r.mu.Lock()
	r.hwinfo.fail(now)
	r.mu.Unlock()
	return HWiNFOReading{}, false
}

func withFileMapping(name string, fn func(data []byte)) bool {
	namePtr, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return false
	}
	handle, _, _ := procOpenFileMapW.Call(
		uintptr(fileMapRead),
		0,
		uintptr(unsafe.Pointer(namePtr)),
	)
	if handle == 0 {
		return false
	}
	defer func() {
		_ = windows.CloseHandle(windows.Handle(handle))
	}()

	addr, err := windows.MapViewOfFile(windows.Handle(handle), fileMapRead, 0, 0, 0)
	if err != nil || addr == 0 {
		return false
	}
	defer func() {
		_ = windows.UnmapViewOfFile(addr)
	}()

	var mbi memoryBasicInfo
	ret, _, _ := procVirtualQuery.Call(addr, uintptr(unsafe.Pointer(&mbi)), unsafe.Sizeof(mbi))
	if ret == 0 || mbi.RegionSize == 0 {
		return false
	}
	size := int(min(mbi.RegionSize, shmMaxMapBytes))
	//nolint:govet // unsafeptr: addr is an OS-managed MapViewOfFile view outside the Go heap
	data := unsafe.Slice((*byte)(unsafe.Pointer(addr)), size)
	fn(data)
	return true
}
