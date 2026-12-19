package winsys

import (
	"context"
	"time"
)

// GPUReading holds optional GPU telemetry fields sampled from one provider.
type GPUReading struct {
	UtilPct     *float64
	TempC       *float64
	VRAMUsedGB  *float64
	VRAMTotalGB *float64
}

// HasAny reports whether at least one GPU telemetry field is populated.
func (g *GPUReading) HasAny() bool {
	return g.UtilPct != nil || g.TempC != nil || g.VRAMUsedGB != nil || g.VRAMTotalGB != nil
}

// TelemetryResult holds the combined optional GPU and CPU temperature readings
// resolved by FallbackChain.
type TelemetryResult struct {
	CPUTempC *float64
	GPU      GPUReading
}

// FallbackChain orchestrates GPU and CPU temperature fallback providers while
// guaranteeing at most one LibreHardwareMonitor HTTP request per sample.
type FallbackChain struct {
	NVML      func() (GPUReading, bool)
	LHM       func(ctx context.Context) (LHMReading, bool)
	NativeGPU func() (GPUReading, bool)
	MAHM      func(now time.Time) (float64, bool)
	HWiNFO    func(now time.Time) (float64, bool)
	NowFn     func() time.Time
}

// Sample resolves GPU metrics (NVML -> LHM -> Native) and CPU temperature
// (LHM -> Afterburner -> HWiNFO -> nil) for one telemetry tick.
func (f *FallbackChain) Sample(ctx context.Context) TelemetryResult {
	var (
		out        TelemetryResult
		lhmFetched bool
		lhmData    LHMReading
		lhmOK      bool
	)
	fetchLHM := func() (LHMReading, bool) {
		if !lhmFetched {
			lhmFetched = true
			if f.LHM != nil {
				lhmData, lhmOK = f.LHM(ctx)
			}
		}
		return lhmData, lhmOK
	}

	// GPU fallback chain: NVML -> LibreHardwareMonitor HTTP -> Windows native (PDH + D3DKMT).
	gpuFilled := false
	if f.NVML != nil {
		if g, ok := f.NVML(); ok && g.HasAny() {
			out.GPU = copyGPUReading(&g)
			gpuFilled = true
		}
	}
	if !gpuFilled {
		if r, ok := fetchLHM(); ok && r.GPU.HasAny() {
			out.GPU = copyGPUReading(&r.GPU)
			gpuFilled = true
		}
	}
	if !gpuFilled && f.NativeGPU != nil {
		if g, ok := f.NativeGPU(); ok && g.HasAny() {
			out.GPU = copyGPUReading(&g)
		}
	}

	// CPU temperature fallback chain: LibreHardwareMonitor HTTP -> MSI Afterburner -> HWiNFO -> nil.
	if r, ok := fetchLHM(); ok && r.CPUTempC != nil {
		v := *r.CPUTempC
		out.CPUTempC = &v
		return out
	}

	now := time.Now()
	if f.NowFn != nil {
		now = f.NowFn()
	}
	if f.MAHM != nil {
		if temp, ok := f.MAHM(now); ok {
			v := temp
			out.CPUTempC = &v
			return out
		}
	}
	if f.HWiNFO != nil {
		if temp, ok := f.HWiNFO(now); ok {
			v := temp
			out.CPUTempC = &v
		}
	}
	return out
}

func copyGPUReading(g *GPUReading) GPUReading {
	var out GPUReading
	if g.UtilPct != nil {
		v := clampPercent(*g.UtilPct)
		out.UtilPct = &v
	}
	if g.TempC != nil {
		v := *g.TempC
		out.TempC = &v
	}
	if g.VRAMUsedGB != nil {
		v := *g.VRAMUsedGB
		out.VRAMUsedGB = &v
	}
	if g.VRAMTotalGB != nil {
		v := *g.VRAMTotalGB
		out.VRAMTotalGB = &v
	}
	return out
}
