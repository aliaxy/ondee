package winsys

import (
	"context"
	"time"
)

// GPUReading holds optional GPU telemetry fields sampled from one provider.
type GPUReading struct {
	Model       string
	UtilPct     *float64
	TempC       *float64
	ClockMHz    *float64
	PowerW      *float64
	FanPct      *float64
	VRAMUsedGB  *float64
	VRAMTotalGB *float64
}

// HasAny reports whether at least one GPU telemetry field is populated.
func (g *GPUReading) HasAny() bool {
	return g.UtilPct != nil || g.TempC != nil || g.ClockMHz != nil || g.PowerW != nil ||
		g.FanPct != nil || g.VRAMUsedGB != nil || g.VRAMTotalGB != nil
}

// HWiNFOReading holds optional CPU and fan sensors parsed from HWiNFO shared memory.
type HWiNFOReading struct {
	CPUTempC    *float64
	CPUClockMHz *float64
	CPUPowerW   *float64
	FanRPM      *float64
}

// TelemetryResult holds the combined optional GPU, CPU, and fan readings
// resolved by FallbackChain along with active source labels for diagnostics.
type TelemetryResult struct {
	CPUTempC      *float64
	CPUClockMHz   *float64
	CPUPowerW     *float64
	FanRPM        *float64
	GPU           GPUReading
	GPUSource     string
	CPUTempSource string
}

// FallbackChain orchestrates GPU and CPU temperature/sensor fallback providers while
// guaranteeing at most one LibreHardwareMonitor HTTP request per sample.
type FallbackChain struct {
	NVML      func() (GPUReading, bool)
	LHM       func(ctx context.Context) (LHMReading, bool)
	NativeGPU func() (GPUReading, bool)
	MAHM      func(now time.Time) (float64, bool)
	HWiNFO    func(now time.Time) (float64, bool)
	HWiNFOExt func(now time.Time) (HWiNFOReading, bool)
	NowFn     func() time.Time
}

// Sample resolves GPU metrics (NVML -> LHM -> Native) and CPU temperature/sensors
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
			out.GPUSource = "NVML"
			gpuFilled = true
		}
	}
	if !gpuFilled {
		if r, ok := fetchLHM(); ok && r.GPU.HasAny() {
			out.GPU = copyGPUReading(&r.GPU)
			out.GPUSource = "LibreHardwareMonitor"
			gpuFilled = true
		}
	}
	if !gpuFilled && f.NativeGPU != nil {
		if g, ok := f.NativeGPU(); ok && g.HasAny() {
			out.GPU = copyGPUReading(&g)
			out.GPUSource = "Windows PDH + D3DKMT"
		}
	}

	// CPU temperature & extended sensor fallback chain: LHM -> MSI Afterburner -> HWiNFO -> nil.
	if r, ok := fetchLHM(); ok {
		if r.CPUClockMHz != nil {
			v := *r.CPUClockMHz
			out.CPUClockMHz = &v
		}
		if r.CPUPowerW != nil {
			v := *r.CPUPowerW
			out.CPUPowerW = &v
		}
		if r.FanRPM != nil {
			v := *r.FanRPM
			out.FanRPM = &v
		}
		if r.CPUTempC != nil {
			v := *r.CPUTempC
			out.CPUTempC = &v
			out.CPUTempSource = "LibreHardwareMonitor"
			return out
		}
	}

	now := time.Now()
	if f.NowFn != nil {
		now = f.NowFn()
	}
	if f.MAHM != nil {
		if temp, ok := f.MAHM(now); ok {
			v := temp
			out.CPUTempC = &v
			out.CPUTempSource = "MSI Afterburner"
			return out
		}
	}
	if f.HWiNFOExt != nil {
		if hw, ok := f.HWiNFOExt(now); ok {
			if hw.CPUTempC != nil {
				v := *hw.CPUTempC
				out.CPUTempC = &v
				out.CPUTempSource = "HWiNFO"
			}
			if out.CPUClockMHz == nil && hw.CPUClockMHz != nil {
				v := *hw.CPUClockMHz
				out.CPUClockMHz = &v
			}
			if out.CPUPowerW == nil && hw.CPUPowerW != nil {
				v := *hw.CPUPowerW
				out.CPUPowerW = &v
			}
			if out.FanRPM == nil && hw.FanRPM != nil {
				v := *hw.FanRPM
				out.FanRPM = &v
			}
			return out
		}
	}
	if f.HWiNFO != nil {
		if temp, ok := f.HWiNFO(now); ok {
			v := temp
			out.CPUTempC = &v
			out.CPUTempSource = "HWiNFO"
		}
	}
	return out
}

func copyGPUReading(g *GPUReading) GPUReading {
	out := GPUReading{Model: g.Model}
	if g.UtilPct != nil {
		v := clampPercent(*g.UtilPct)
		out.UtilPct = &v
	}
	if g.TempC != nil {
		v := *g.TempC
		out.TempC = &v
	}
	if g.ClockMHz != nil {
		v := *g.ClockMHz
		out.ClockMHz = &v
	}
	if g.PowerW != nil {
		v := *g.PowerW
		out.PowerW = &v
	}
	if g.FanPct != nil {
		v := clampPercent(*g.FanPct)
		out.FanPct = &v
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
