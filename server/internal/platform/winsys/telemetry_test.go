package winsys

import (
	"context"
	"encoding/binary"
	"math"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestParseLHMDataMultiGPUAndLocales(t *testing.T) {
	payload := `{
		"Text": "Sensor",
		"Children": [{
			"Text": "ALIAXY-WIN10",
			"Children": [
				{
					"Text": "AMD Ryzen 7 7800X3D",
					"ImageURL": "images_icon/cpu.png",
					"Children": [
						{
							"Text": "Temperatures",
							"Children": [
								{"Text": "Core (Tctl/Tdie)", "Value": "61,5 °C", "SensorId": "/amdcpu/0/temperature/2", "Type": "Temperature"},
								{"Text": "CPU Package", "Value": "63.2 °C", "SensorId": "/amdcpu/0/temperature/1", "Type": "Temperature"},
								{"Text": "Distance to TjMax", "Value": "26.0 °C", "SensorId": "/amdcpu/0/temperature/9", "Type": "Temperature"}
							]
						},
						{
							"Text": "Clocks",
							"Children": [
								{"Text": "Bus Speed", "Value": "100.0 MHz", "SensorId": "/amdcpu/0/clock/0", "Type": "Clock"},
								{"Text": "Core #1", "Value": "4,850.0 MHz", "SensorId": "/amdcpu/0/clock/1", "Type": "Clock"}
							]
						},
						{
							"Text": "Powers",
							"Children": [
								{"Text": "CPU Package", "Value": "48.5 W", "SensorId": "/amdcpu/0/power/0", "Type": "Power"}
							]
						}
					]
				},
				{
					"Text": "Motherboard",
					"ImageURL": "images_icon/mainboard.png",
					"Children": [{
						"Text": "Fans",
						"Children": [
							{"Text": "CPU Fan", "Value": "1240 RPM", "SensorId": "/lpc/0/fan/0", "Type": "Fan"}
						]
					}]
				},
				{
					"Text": "Intel UHD Graphics",
					"ImageURL": "images_icon/intel.png",
					"Children": [{
						"Text": "Load",
						"Children": [{"Text": "GPU Core", "Value": "4.0 %", "SensorId": "/gpu-intel/0/load/0"}]
					}]
				},
				{
					"Text": "NVIDIA GeForce RTX 4070",
					"ImageURL": "images_icon/nvidia.png",
					"Children": [
						{
							"Text": "Load",
							"Children": [{"Text": "GPU Core", "Value": "58.0 %", "SensorId": "/gpu-nvidia/0/load/0"}]
						},
						{
							"Text": "Temperatures",
							"Children": [
								{"Text": "GPU Hot Spot", "Value": "79.0 °C", "SensorId": "/gpu-nvidia/0/temperature/2"},
								{"Text": "GPU Core", "Value": "66,0 °C", "SensorId": "/gpu-nvidia/0/temperature/0"}
							]
						},
						{
							"Text": "Small Data",
							"Children": [
								{"Text": "GPU Memory Used", "Value": "6,144.0 MB", "SensorId": "/gpu-nvidia/0/smalldata/1"},
								{"Text": "GPU Memory Total", "Value": "12288.0 MB", "SensorId": "/gpu-nvidia/0/smalldata/2"}
							]
						},
						{
							"Text": "Clocks",
							"Children": [{"Text": "GPU Core", "Value": "2475.0 MHz", "SensorId": "/gpu-nvidia/0/clock/0"}]
						},
						{
							"Text": "Powers",
							"Children": [{"Text": "GPU Package", "Value": "165.0 W", "SensorId": "/gpu-nvidia/0/power/0"}]
						},
						{
							"Text": "Controls",
							"Children": [{"Text": "GPU Fan", "Value": "45.0 %", "SensorId": "/gpu-nvidia/0/control/0"}]
						}
					]
				}
			]
		}]
	}`

	got, err := ParseLHMData([]byte(payload))
	if err != nil {
		t.Fatalf("ParseLHMData: %v", err)
	}
	if got.CPUTempC == nil || math.Abs(*got.CPUTempC-63.2) > 0.01 {
		t.Fatalf("unexpected CPUTempC: %v", got.CPUTempC)
	}
	if got.GPU.UtilPct == nil || math.Abs(*got.GPU.UtilPct-58.0) > 0.01 {
		t.Fatalf("expected discrete GPU util 58%%, got %v", got.GPU.UtilPct)
	}
	if got.GPU.Model != "NVIDIA GeForce RTX 4070" {
		t.Fatalf("expected telemetry-matched GPU model %q, got %q", "NVIDIA GeForce RTX 4070", got.GPU.Model)
	}
	if got.GPU.TempC == nil || math.Abs(*got.GPU.TempC-66.0) > 0.01 {
		t.Fatalf("expected GPU core temp 66C (not hotspot), got %v", got.GPU.TempC)
	}
	if got.GPU.VRAMUsedGB == nil || math.Abs(*got.GPU.VRAMUsedGB-6.0) > 0.01 {
		t.Fatalf("expected VRAM used 6.0 GB, got %v", got.GPU.VRAMUsedGB)
	}
	if got.GPU.VRAMTotalGB == nil || math.Abs(*got.GPU.VRAMTotalGB-12.0) > 0.01 {
		t.Fatalf("expected VRAM total 12.0 GB, got %v", got.GPU.VRAMTotalGB)
	}
	if got.CPUClockMHz == nil || math.Abs(*got.CPUClockMHz-4850.0) > 0.1 {
		t.Fatalf("expected CPU clock 4850 MHz, got %v", got.CPUClockMHz)
	}
	if got.CPUPowerW == nil || math.Abs(*got.CPUPowerW-48.5) > 0.1 {
		t.Fatalf("expected CPU power 48.5 W, got %v", got.CPUPowerW)
	}
	if got.FanRPM == nil || math.Abs(*got.FanRPM-1240.0) > 0.1 {
		t.Fatalf("expected CPU fan 1240 RPM, got %v", got.FanRPM)
	}
	if got.GPU.ClockMHz == nil || math.Abs(*got.GPU.ClockMHz-2475.0) > 0.1 ||
		got.GPU.PowerW == nil || math.Abs(*got.GPU.PowerW-165.0) > 0.1 ||
		got.GPU.FanPct == nil || math.Abs(*got.GPU.FanPct-45.0) > 0.1 {
		t.Fatalf("unexpected extended GPU sensors: %+v", got.GPU)
	}

	if _, err := ParseLHMData([]byte("{bad json")); err == nil {
		t.Fatal("expected error for malformed LHM JSON")
	}
}

func TestLHMClientBackoffResetAndDisable(t *testing.T) {
	var hits atomic.Int32
	var fail atomic.Bool
	fail.Store(true)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		if fail.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(`{"Children":[{"ImageURL":"images_icon/cpu.png","Children":[{"Text":"Temperatures","Children":[{"Text":"Core (Tctl/Tdie)","Value":"55.0 °C"}]}]}]}`))
	}))
	defer srv.Close()

	now := time.Unix(1700000000, 0)
	c := NewLHMClient(srv.URL)
	c.nowFn = func() time.Time { return now }

	if _, ok := c.Fetch(t.Context()); ok {
		t.Fatal("expected initial fetch failure")
	}
	if hits.Load() != 1 {
		t.Fatalf("expected 1 hit, got %d", hits.Load())
	}

	now = now.Add(10 * time.Second)
	if _, ok := c.Fetch(t.Context()); ok {
		t.Fatal("expected failure during cooldown")
	}
	if hits.Load() != 1 {
		t.Fatalf("expected zero requests during cooldown, got %d", hits.Load())
	}

	now = now.Add(6 * time.Second)
	if _, ok := c.Fetch(t.Context()); ok {
		t.Fatal("expected second failure")
	}
	if hits.Load() != 2 {
		t.Fatalf("expected 2 hits after cooldown, got %d", hits.Load())
	}

	fail.Store(false)
	c.Reset()
	got, ok := c.Fetch(t.Context())
	if !ok || got.CPUTempC == nil || math.Abs(*got.CPUTempC-55.0) > 0.01 {
		t.Fatalf("expected successful fetch after Reset, ok=%v got=%+v", ok, got)
	}

	prevHits := hits.Load()
	c.SetURL("off")
	if _, ok := c.Fetch(t.Context()); ok {
		t.Fatal("expected disabled client to return false")
	}
	if hits.Load() != prevHits {
		t.Fatal("expected disabled client to make zero requests")
	}
}

func TestParseMAHMSharedMemory(t *testing.T) {
	now := time.Unix(1700000100, 0)

	buf := buildMAHMFixture(mahmSignature, now.Unix()-2, []mahmFixtureEntry{
		{name: "GPU temperature", val: 58.0, srcID: 0x00000000},
		{name: "CPU1 temperature", val: math.MaxFloat32, srcID: 0x00000081},
		{name: "CPU temperature", val: 64.5, srcID: mahmSrcIDCPUTemp},
	})
	temp, ok := ParseMAHMSharedMemory(buf, now)
	if !ok || math.Abs(temp-64.5) > 0.01 {
		t.Fatalf("expected 64.5C from MAHM, ok=%v temp=%v", ok, temp)
	}

	stale := buildMAHMFixture(mahmSignature, now.Unix()-60, []mahmFixtureEntry{
		{name: "CPU temperature", val: 64.5, srcID: mahmSrcIDCPUTemp},
	})
	if _, ok := ParseMAHMSharedMemory(stale, now); ok {
		t.Fatal("expected stale MAHM buffer to be rejected")
	}

	dead := buildMAHMFixture(mahmDeadSignature, now.Unix(), []mahmFixtureEntry{
		{name: "CPU temperature", val: 64.5, srcID: mahmSrcIDCPUTemp},
	})
	if _, ok := ParseMAHMSharedMemory(dead, now); ok {
		t.Fatal("expected dead MAHM signature to be rejected")
	}
}

func TestParseHWiNFOSharedMemory(t *testing.T) {
	now := time.Unix(1700000200, 0)

	buf := buildHWiNFOFixture(now.Unix()-3,
		[]string{"GPU [#0]: NVIDIA GeForce RTX 4070", "CPU [#0]: AMD Ryzen 7 7800X3D: Enhanced"},
		[]hwinfoFixtureReading{
			{readingType: hwinfoSensorTypeTemp, sensorIdx: 0, label: "GPU Temperature", val: 52.0},
			{readingType: hwinfoSensorTypeTemp, sensorIdx: 1, label: "Core Average", val: 59.0},
			{readingType: hwinfoSensorTypeTemp, sensorIdx: 1, label: "CPU (Tctl/Tdie)", val: 62.5},
			{readingType: hwinfoSensorTypeTemp, sensorIdx: 1, label: "CPU Package", val: 65.0},
			{readingType: hwinfoSensorTypeClock, sensorIdx: 1, label: "Core 0 Clock", val: 4925.0},
			{readingType: hwinfoSensorTypePower, sensorIdx: 1, label: "CPU Package Power", val: 51.2},
			{readingType: hwinfoSensorTypeFan, sensorIdx: 0, label: "CPU Fan", val: 1410.0},
		},
	)
	temp, ok := ParseHWiNFOSharedMemory(buf, now)
	if !ok || math.Abs(temp-65.0) > 0.01 {
		t.Fatalf("expected 65.0C from HWiNFO CPU Package, ok=%v temp=%v", ok, temp)
	}
	ext, ok := ParseHWiNFOSharedMemoryExt(buf, now)
	if !ok || ext.CPUClockMHz == nil || math.Abs(*ext.CPUClockMHz-4925.0) > 0.1 ||
		ext.CPUPowerW == nil || math.Abs(*ext.CPUPowerW-51.2) > 0.1 ||
		ext.FanRPM == nil || math.Abs(*ext.FanRPM-1410.0) > 0.1 {
		t.Fatalf("unexpected extended HWiNFO readings: %+v", ext)
	}

	stale := buildHWiNFOFixture(now.Unix()-90,
		[]string{"CPU [#0]: Intel Core i7"},
		[]hwinfoFixtureReading{{readingType: hwinfoSensorTypeTemp, sensorIdx: 0, label: "CPU Package", val: 60.0}},
	)
	if _, ok := ParseHWiNFOSharedMemory(stale, now); ok {
		t.Fatal("expected stale HWiNFO buffer to be rejected")
	}
}

func TestFallbackChains(t *testing.T) {
	fPtr := func(v float64) *float64 { return &v }

	t.Run("NVML wins GPU and LHM provides CPU temp without invoking fallbacks", func(t *testing.T) {
		lhmCalls, nativeCalls, mahmCalls, hwCalls := 0, 0, 0, 0
		fb := &FallbackChain{
			NVML: func() (GPUReading, bool) {
				return GPUReading{UtilPct: fPtr(42), TempC: fPtr(55), VRAMUsedGB: fPtr(4.5), VRAMTotalGB: fPtr(12)}, true
			},
			LHM: func(ctx context.Context) (LHMReading, bool) {
				lhmCalls++
				return LHMReading{CPUTempC: fPtr(61)}, true
			},
			NativeGPU: func() (GPUReading, bool) { nativeCalls++; return GPUReading{}, false },
			MAHM:      func(time.Time) (float64, bool) { mahmCalls++; return 0, false },
			HWiNFO:    func(time.Time) (float64, bool) { hwCalls++; return 0, false },
		}

		res := fb.Sample(t.Context())
		if res.GPU.UtilPct == nil || *res.GPU.UtilPct != 42 || res.CPUTempC == nil || *res.CPUTempC != 61 {
			t.Fatalf("unexpected result: %+v", res)
		}
		if lhmCalls != 1 || nativeCalls != 0 || mahmCalls != 0 || hwCalls != 0 {
			t.Fatalf("unexpected call counts: lhm=%d native=%d mahm=%d hw=%d", lhmCalls, nativeCalls, mahmCalls, hwCalls)
		}
	})

	t.Run("LHM shared between GPU and CPU temp is fetched only once per tick", func(t *testing.T) {
		lhmCalls, nativeCalls := 0, 0
		fb := &FallbackChain{
			NVML: func() (GPUReading, bool) { return GPUReading{}, false },
			LHM: func(ctx context.Context) (LHMReading, bool) {
				lhmCalls++
				return LHMReading{
					CPUTempC: fPtr(58),
					GPU:      GPUReading{UtilPct: fPtr(77), TempC: fPtr(68)},
				}, true
			},
			NativeGPU: func() (GPUReading, bool) { nativeCalls++; return GPUReading{}, false },
		}

		res := fb.Sample(t.Context())
		if lhmCalls != 1 || nativeCalls != 0 {
			t.Fatalf("expected 1 LHM call and 0 native calls, got lhm=%d native=%d", lhmCalls, nativeCalls)
		}
		if res.GPU.UtilPct == nil || *res.GPU.UtilPct != 77 || res.CPUTempC == nil || *res.CPUTempC != 58 {
			t.Fatalf("unexpected result: %+v", res)
		}
	})

	t.Run("Full fallback to native GPU and HWiNFO CPU temp", func(t *testing.T) {
		fb := &FallbackChain{
			NVML: func() (GPUReading, bool) { return GPUReading{}, false },
			LHM:  func(context.Context) (LHMReading, bool) { return LHMReading{}, false },
			NativeGPU: func() (GPUReading, bool) {
				return GPUReading{UtilPct: fPtr(31), VRAMUsedGB: fPtr(2.0), VRAMTotalGB: fPtr(8.0)}, true
			},
			MAHM:   func(time.Time) (float64, bool) { return 0, false },
			HWiNFO: func(time.Time) (float64, bool) { return 54.5, true },
		}

		res := fb.Sample(t.Context())
		if res.GPU.UtilPct == nil || *res.GPU.UtilPct != 31 || res.CPUTempC == nil || *res.CPUTempC != 54.5 {
			t.Fatalf("unexpected result: %+v", res)
		}
	})

	t.Run("Graceful nil when all optional providers unavailable", func(t *testing.T) {
		fb := &FallbackChain{}
		res := fb.Sample(t.Context())
		if res.GPU.UtilPct != nil || res.GPU.TempC != nil || res.CPUTempC != nil {
			t.Fatalf("expected all optional fields nil, got %+v", res)
		}
	})
}

type mahmFixtureEntry struct {
	name  string
	val   float32
	srcID uint32
}

func buildMAHMFixture(sig uint32, ts int64, entries []mahmFixtureEntry) []byte {
	const (
		headerSize = 32
		entrySize  = 1328
	)
	buf := make([]byte, headerSize+len(entries)*entrySize)
	binary.LittleEndian.PutUint32(buf[0:4], sig)
	binary.LittleEndian.PutUint32(buf[4:8], 0x00020000)
	binary.LittleEndian.PutUint32(buf[8:12], headerSize)
	binary.LittleEndian.PutUint32(buf[12:16], uint32(len(entries)))
	binary.LittleEndian.PutUint32(buf[16:20], entrySize)
	binary.LittleEndian.PutUint32(buf[20:24], uint32(int32(ts)))

	for i, e := range entries {
		off := headerSize + i*entrySize
		copy(buf[off:off+260], e.name)
		binary.LittleEndian.PutUint32(buf[off+mahmEntryDataOff:off+mahmEntryDataOff+4], math.Float32bits(e.val))
		binary.LittleEndian.PutUint32(buf[off+mahmEntrySrcIDOff:off+mahmEntrySrcIDOff+4], e.srcID)
	}
	return buf
}

type hwinfoFixtureReading struct {
	readingType uint32
	sensorIdx   uint32
	label       string
	val         float64
}

func buildHWiNFOFixture(pollTime int64, sensors []string, readings []hwinfoFixtureReading) []byte {
	const (
		sensorSize  = 264
		readingSize = 316
	)
	sensorOff := hwinfoHeaderSize
	readingOff := sensorOff + len(sensors)*sensorSize
	buf := make([]byte, readingOff+len(readings)*readingSize)

	binary.LittleEndian.PutUint32(buf[0:4], hwinfoSignature)
	binary.LittleEndian.PutUint32(buf[4:8], 1)
	binary.LittleEndian.PutUint64(buf[12:20], uint64(pollTime))
	binary.LittleEndian.PutUint32(buf[20:24], uint32(sensorOff))
	binary.LittleEndian.PutUint32(buf[24:28], sensorSize)
	binary.LittleEndian.PutUint32(buf[28:32], uint32(len(sensors)))
	binary.LittleEndian.PutUint32(buf[32:36], uint32(readingOff))
	binary.LittleEndian.PutUint32(buf[36:40], readingSize)
	binary.LittleEndian.PutUint32(buf[40:44], uint32(len(readings)))

	for i, s := range sensors {
		off := sensorOff + i*sensorSize
		copy(buf[off+hwinfoSensorOrigOff:off+hwinfoSensorOrigOff+128], s)
	}
	for i, r := range readings {
		off := readingOff + i*readingSize
		binary.LittleEndian.PutUint32(buf[off:off+4], r.readingType)
		binary.LittleEndian.PutUint32(buf[off+4:off+8], r.sensorIdx)
		copy(buf[off+hwinfoReadingLabelOff:off+hwinfoReadingLabelOff+128], r.label)
		binary.LittleEndian.PutUint64(buf[off+hwinfoReadingValOff:off+hwinfoReadingValOff+8], math.Float64bits(r.val))
	}
	return buf
}
