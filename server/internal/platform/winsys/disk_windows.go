//go:build windows

package winsys

import (
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	pdhCounterDiskRead  = `\PhysicalDisk(_Total)\Disk Read Bytes/sec`
	pdhCounterDiskWrite = `\PhysicalDisk(_Total)\Disk Write Bytes/sec`
)

var procPdhGetFmtValue = modPDH.NewProc("PdhGetFormattedCounterValue")

// DiskIOReader reads aggregate Windows physical disk read/write bytes/sec via PDH
// without spawning subprocesses.
type DiskIOReader struct {
	mu          sync.Mutex
	initialized bool
	ready       bool
	primed      bool
	query       uintptr
	ctrRead     uintptr
	ctrWrite    uintptr
}

// NewDiskIOReader creates a lazy-initialized DiskIOReader.
func NewDiskIOReader() *DiskIOReader {
	return &DiskIOReader{}
}

// Reset clears the PDH delta baseline without tearing down counters.
func (d *DiskIOReader) Reset() {
	d.mu.Lock()
	d.primed = false
	d.mu.Unlock()
}

// Read returns aggregate disk read and write throughput in bytes/sec.
func (d *DiskIOReader) Read() (readPS, writePS float64, ok bool) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if !d.initialized {
		d.initLocked()
	}
	if !d.ready {
		return 0, 0, false
	}
	if r, _, _ := procPdhCollectData.Call(d.query); r != pdhStatusSuccess {
		return 0, 0, false
	}
	if !d.primed {
		d.primed = true
		return 0, 0, true
	}

	var readOK, writeOK bool
	if d.ctrRead != 0 {
		readPS, readOK = readPDHScalarDouble(d.ctrRead)
	}
	if d.ctrWrite != 0 {
		writePS, writeOK = readPDHScalarDouble(d.ctrWrite)
	}
	if !readOK && !writeOK {
		return 0, 0, false
	}
	if readPS < 0 {
		readPS = 0
	}
	if writePS < 0 {
		writePS = 0
	}
	return readPS, writePS, true
}

func (d *DiskIOReader) initLocked() {
	d.initialized = true
	if procPdhOpenQueryW.Find() != nil || procPdhAddEngCtrW.Find() != nil ||
		procPdhCollectData.Find() != nil || procPdhGetFmtValue.Find() != nil {
		return
	}

	var q uintptr
	if r, _, _ := procPdhOpenQueryW.Call(0, 0, uintptr(unsafe.Pointer(&q))); r != pdhStatusSuccess || q == 0 {
		return
	}
	d.query = q

	if p, err := windows.UTF16PtrFromString(pdhCounterDiskRead); err == nil {
		var h uintptr
		if r, _, _ := procPdhAddEngCtrW.Call(q, uintptr(unsafe.Pointer(p)), 0, uintptr(unsafe.Pointer(&h))); r == pdhStatusSuccess {
			d.ctrRead = h
		}
	}
	if p, err := windows.UTF16PtrFromString(pdhCounterDiskWrite); err == nil {
		var h uintptr
		if r, _, _ := procPdhAddEngCtrW.Call(q, uintptr(unsafe.Pointer(p)), 0, uintptr(unsafe.Pointer(&h))); r == pdhStatusSuccess {
			d.ctrWrite = h
		}
	}
	d.ready = d.ctrRead != 0 || d.ctrWrite != 0
}

func readPDHScalarDouble(counter uintptr) (float64, bool) {
	var val pdhFmtCounterValue
	r, _, _ := procPdhGetFmtValue.Call(
		counter,
		uintptr(pdhFmtDouble),
		0,
		uintptr(unsafe.Pointer(&val)),
	)
	if r != pdhStatusSuccess || (val.CStatus != pdhCStatusValid && val.CStatus != pdhCStatusNew) {
		return 0, false
	}
	return val.DoubleValue, true
}
