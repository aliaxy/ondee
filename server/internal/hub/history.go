package hub

import (
	"math"

	"github.com/aliaxy/ondee/server/internal/platform"
)

const (
	// HistoryLength is the fixed number of telemetry samples kept per metric series.
	HistoryLength = 60

	// Minimum peak floors for dynamic-scale throughput charts so tiny background
	// noise (e.g. 2 KB/s) does not stretch to 100% of the sparkline height.
	netScaleFloorBytesPS  = 128 * 1024.0      // 128 KB/s
	diskScaleFloorBytesPS = 4 * 1024 * 1024.0 // 4 MB/s
	pingScaleFloorMs      = 100.0             // 100 ms floor so 15 ms renders proportionally
)

// HistorySnapshot is a JSON-serializable map of normalized 0..100 sparkline series
// used by both frame builders and the Web Console live preview.
type HistorySnapshot struct {
	CPU       []int `json:"cpu,omitempty"`
	GPU       []int `json:"gpu,omitempty"`
	RAM       []int `json:"ram,omitempty"`
	NetTx     []int `json:"net_tx,omitempty"`
	NetRx     []int `json:"net_rx,omitempty"`
	Ping      []int `json:"ping,omitempty"`
	DiskRead  []int `json:"disk_read,omitempty"`
	DiskWrite []int `json:"disk_write,omitempty"`
	DiskSpace []int `json:"disk_space,omitempty"`
	Battery   []int `json:"battery,omitempty"`
}

type percentRing struct {
	vals       [HistoryLength]int
	seeded     bool
	seedWas0   bool
	sampleSeen int
}

func (r *percentRing) push(pct float64, allowWarmupReseed bool) {
	v := int(math.Round(clampPercent(pct)))
	if !r.seeded || (allowWarmupReseed && r.sampleSeen == 1 && r.seedWas0) {
		for i := range r.vals {
			r.vals[i] = v
		}
		r.seeded = true
		r.seedWas0 = v == 0
		r.sampleSeen++
		return
	}
	copy(r.vals[:], r.vals[1:])
	r.vals[HistoryLength-1] = v
	r.sampleSeen++
}

func (r *percentRing) slice() []int {
	if !r.seeded {
		return nil
	}
	out := make([]int, HistoryLength)
	copy(out, r.vals[:])
	return out
}

type ratePairRing struct {
	a          [HistoryLength]float64
	b          [HistoryLength]float64
	seeded     bool
	seedWas0   bool
	sampleSeen int
}

func (r *ratePairRing) push(va, vb float64) {
	va = sanitizeNonNegative(va)
	vb = sanitizeNonNegative(vb)
	if !r.seeded || (r.sampleSeen == 1 && r.seedWas0) {
		for i := range r.a {
			r.a[i] = va
			r.b[i] = vb
		}
		r.seeded = true
		r.seedWas0 = va == 0 && vb == 0
		r.sampleSeen++
		return
	}
	copy(r.a[:], r.a[1:])
	copy(r.b[:], r.b[1:])
	r.a[HistoryLength-1] = va
	r.b[HistoryLength-1] = vb
	r.sampleSeen++
}

func (r *ratePairRing) normalized(floor float64) (serA, serB []int) {
	if !r.seeded {
		return nil, nil
	}
	peak := floor
	for i := range HistoryLength {
		if r.a[i] > peak {
			peak = r.a[i]
		}
		if r.b[i] > peak {
			peak = r.b[i]
		}
	}
	serA = make([]int, HistoryLength)
	serB = make([]int, HistoryLength)
	for i := range HistoryLength {
		serA[i] = int(math.Round(clampPercent(r.a[i] * 100.0 / peak)))
		serB[i] = int(math.Round(clampPercent(r.b[i] * 100.0 / peak)))
	}
	return serA, serB
}

// MetricHistory maintains lightweight in-memory 60-sample ring buffers for active
// telemetry metrics. It is only populated while >=1 metric viewer or preview is active.
type MetricHistory struct {
	cpu       percentRing
	gpu       percentRing
	ram       percentRing
	diskSpace percentRing
	battery   percentRing
	net       ratePairRing
	ping      ratePairRing
	diskIO    ratePairRing
}

// NewMetricHistory creates an empty MetricHistory.
func NewMetricHistory() *MetricHistory {
	return &MetricHistory{}
}

// Reset clears all ring buffers (called when the last metric viewer disconnects).
func (m *MetricHistory) Reset() {
	*m = MetricHistory{}
}

// Push records one telemetry Snapshot into all applicable metric ring buffers.
func (m *MetricHistory) Push(snap *platform.Snapshot) {
	if snap == nil {
		return
	}
	m.cpu.push(snap.CPUPercent, true)
	if snap.GPUPercent != nil {
		m.gpu.push(*snap.GPUPercent, false)
	}
	m.ram.push(snap.RAMPercent, false)
	m.net.push(snap.NetTxBytesPS, snap.NetRxBytesPS)
	if snap.PingMs != nil {
		m.ping.push(*snap.PingMs, 0)
	}
	if snap.DiskReadBytesPS != nil || snap.DiskWriteBytesPS != nil {
		var r, w float64
		if snap.DiskReadBytesPS != nil {
			r = *snap.DiskReadBytesPS
		}
		if snap.DiskWriteBytesPS != nil {
			w = *snap.DiskWriteBytesPS
		}
		m.diskIO.push(r, w)
	}
	if snap.DiskPercent != nil {
		m.diskSpace.push(*snap.DiskPercent, false)
	}
	if snap.BatteryPct != nil {
		m.battery.push(*snap.BatteryPct, false)
	}
}

// Snapshot returns copies of all populated 0..100 sparkline series.
func (m *MetricHistory) Snapshot() HistorySnapshot {
	if m == nil {
		return HistorySnapshot{}
	}
	netTx, netRx := m.net.normalized(netScaleFloorBytesPS)
	pingSer, _ := m.ping.normalized(pingScaleFloorMs)
	diskR, diskW := m.diskIO.normalized(diskScaleFloorBytesPS)
	return HistorySnapshot{
		CPU:       m.cpu.slice(),
		GPU:       m.gpu.slice(),
		RAM:       m.ram.slice(),
		NetTx:     netTx,
		NetRx:     netRx,
		Ping:      pingSer,
		DiskRead:  diskR,
		DiskWrite: diskW,
		DiskSpace: m.diskSpace.slice(),
		Battery:   m.battery.slice(),
	}
}

func sanitizeNonNegative(v float64) float64 {
	if v < 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return v
}
