package winsys

import (
	"bytes"
	"encoding/binary"
	"math"
	"strings"
	"time"
)

const (
	mahmSignature      = 0x4D41484D // 'MAHM'
	mahmDeadSignature  = 0x0000DEAD
	mahmMinHeaderSize  = 24
	mahmMinEntrySize   = 1324
	mahmMaxEntries     = 4096
	mahmEntryDataOff   = 1300
	mahmEntrySrcIDOff  = 1320
	mahmSrcIDCPUTemp   = 0x00000080
	mahmStaleThreshold = 30 * time.Second

	hwinfoSignature       = 0x53695748 // 'HWiS'
	hwinfoHeaderSize      = 44
	hwinfoMinSensorSize   = 264
	hwinfoMinReadingSize  = 292
	hwinfoMaxSensors      = 4096
	hwinfoMaxReadings     = 16384
	hwinfoSensorTypeTemp  = 1
	hwinfoSensorTypeFan   = 3
	hwinfoSensorTypePower = 5
	hwinfoSensorTypeClock = 6
	hwinfoStaleThreshold  = 30 * time.Second
	hwinfoSensorOrigOff   = 8
	hwinfoSensorUserOff   = 136
	hwinfoReadingLabelOff = 12
	hwinfoReadingValOff   = 284
)

// ParseMAHMSharedMemory parses MSI Afterburner's MAHMSharedMemory buffer and
// extracts the CPU temperature in Celsius when fresh and available.
func ParseMAHMSharedMemory(buf []byte, now time.Time) (float64, bool) {
	if len(buf) < mahmMinHeaderSize {
		return 0, false
	}

	sig := binary.LittleEndian.Uint32(buf[0:4])
	if sig != mahmSignature || sig == mahmDeadSignature {
		return 0, false
	}

	headerSize := uint64(binary.LittleEndian.Uint32(buf[8:12]))
	numEntries := uint64(binary.LittleEndian.Uint32(buf[12:16]))
	entrySize := uint64(binary.LittleEndian.Uint32(buf[16:20]))
	pollTime := int64(int32(binary.LittleEndian.Uint32(buf[20:24]))) //nolint:gosec // G115: MAHM time field is signed 32-bit time_t

	if headerSize < mahmMinHeaderSize || entrySize < mahmMinEntrySize || numEntries == 0 || numEntries > mahmMaxEntries {
		return 0, false
	}
	if pollTime > 0 && !now.IsZero() && now.Unix()-pollTime > int64(mahmStaleThreshold.Seconds()) {
		return 0, false
	}

	totalLen := uint64(len(buf))
	var (
		bestScore int
		bestTemp  float64
	)
	for i := range numEntries {
		start := headerSize + i*entrySize
		end := start + entrySize
		if end > totalLen || end < start {
			break
		}
		entry := buf[start:end]

		val := float64(math.Float32frombits(binary.LittleEndian.Uint32(entry[mahmEntryDataOff : mahmEntryDataOff+4])))
		if !isPlausibleTempC(val) {
			continue
		}

		srcID := binary.LittleEndian.Uint32(entry[mahmEntrySrcIDOff : mahmEntrySrcIDOff+4])
		srcName := readCString(entry[0:260])

		if score := scoreMAHMSource(srcID, srcName); score > bestScore {
			bestScore = score
			bestTemp = val
		}
	}

	if bestScore == 0 {
		return 0, false
	}
	return bestTemp, true
}

// ParseHWiNFOSharedMemory parses HWiNFO's HWiNFO_SENSORS_SHARED_MEM2 buffer and
// extracts the best available CPU temperature reading in Celsius.
func ParseHWiNFOSharedMemory(buf []byte, now time.Time) (float64, bool) {
	ext, ok := ParseHWiNFOSharedMemoryExt(buf, now)
	if !ok || ext.CPUTempC == nil {
		return 0, false
	}
	return *ext.CPUTempC, true
}

// ParseHWiNFOSharedMemoryExt parses HWiNFO's HWiNFO_SENSORS_SHARED_MEM2 buffer and
// extracts CPU temperature, clock, package power, and primary fan RPM in one pass.
func ParseHWiNFOSharedMemoryExt(buf []byte, now time.Time) (HWiNFOReading, bool) {
	if len(buf) < hwinfoHeaderSize {
		return HWiNFOReading{}, false
	}
	if binary.LittleEndian.Uint32(buf[0:4]) != hwinfoSignature {
		return HWiNFOReading{}, false
	}

	pollTime := int64(binary.LittleEndian.Uint64(buf[12:20])) //nolint:gosec // G115: HWiNFO poll_time is signed 64-bit time_t
	if pollTime > 0 && !now.IsZero() && now.Unix()-pollTime > int64(hwinfoStaleThreshold.Seconds()) {
		return HWiNFOReading{}, false
	}

	sensorOff := uint64(binary.LittleEndian.Uint32(buf[20:24]))
	sensorSize := uint64(binary.LittleEndian.Uint32(buf[24:28]))
	sensorCount := uint64(binary.LittleEndian.Uint32(buf[28:32]))
	readingOff := uint64(binary.LittleEndian.Uint32(buf[32:36]))
	readingSize := uint64(binary.LittleEndian.Uint32(buf[36:40]))
	readingCount := uint64(binary.LittleEndian.Uint32(buf[40:44]))

	if sensorSize < hwinfoMinSensorSize || readingSize < hwinfoMinReadingSize ||
		sensorCount == 0 || sensorCount > hwinfoMaxSensors ||
		readingCount == 0 || readingCount > hwinfoMaxReadings {
		return HWiNFOReading{}, false
	}

	totalLen := uint64(len(buf))
	cpuSensors := make(map[uint32]bool)
	for i := range sensorCount {
		start := sensorOff + i*sensorSize
		end := start + sensorSize
		if end > totalLen || end < start {
			break
		}
		elem := buf[start:end]
		orig := readCString(elem[hwinfoSensorOrigOff : hwinfoSensorOrigOff+128])
		user := readCString(elem[hwinfoSensorUserOff : hwinfoSensorUserOff+128])
		if isHWiNFOCPUSensor(orig) || isHWiNFOCPUSensor(user) {
			cpuSensors[uint32(i)] = true
		}
	}

	var (
		bestTempScore  int
		bestTemp       float64
		bestClockMHz   float64
		bestPowerScore int
		bestPowerW     float64
		bestFanScore   int
		bestFanRPM     float64
	)
	for i := range readingCount {
		start := readingOff + i*readingSize
		end := start + readingSize
		if end > totalLen || end < start {
			break
		}
		elem := buf[start:end]
		rType := binary.LittleEndian.Uint32(elem[0:4])
		sensorIdx := binary.LittleEndian.Uint32(elem[4:8])
		val := math.Float64frombits(binary.LittleEndian.Uint64(elem[hwinfoReadingValOff : hwinfoReadingValOff+8]))
		if math.IsNaN(val) || math.IsInf(val, 0) {
			continue
		}
		label := readCString(elem[hwinfoReadingLabelOff : hwinfoReadingLabelOff+128])
		lower := strings.ToLower(strings.TrimSpace(label))

		switch rType {
		case hwinfoSensorTypeTemp:
			if !cpuSensors[sensorIdx] || !isPlausibleTempC(val) {
				continue
			}
			if score := scoreCPUTempLabel(label); score > bestTempScore {
				bestTempScore = score
				bestTemp = val
			}
		case hwinfoSensorTypeClock:
			if !cpuSensors[sensorIdx] || val < 200 || val > 10000 || strings.Contains(lower, "bus") {
				continue
			}
			if val > bestClockMHz {
				bestClockMHz = val
			}
		case hwinfoSensorTypePower:
			if !cpuSensors[sensorIdx] || val <= 0 || val > 1000 {
				continue
			}
			score := 1
			if strings.Contains(lower, "package") {
				score = 3
			} else if strings.Contains(lower, "core") {
				score = 2
			}
			if score > bestPowerScore {
				bestPowerScore = score
				bestPowerW = val
			}
		case hwinfoSensorTypeFan:
			if val <= 0 || val > 20000 {
				continue
			}
			score := 1
			if strings.Contains(lower, "cpu") {
				score = 3
			}
			if score > bestFanScore || (score == bestFanScore && val > bestFanRPM) {
				bestFanScore = score
				bestFanRPM = val
			}
		}
	}

	var out HWiNFOReading
	if bestTempScore > 0 {
		v := bestTemp
		out.CPUTempC = &v
	}
	if bestClockMHz > 0 {
		v := bestClockMHz
		out.CPUClockMHz = &v
	}
	if bestPowerScore > 0 {
		v := bestPowerW
		out.CPUPowerW = &v
	}
	if bestFanScore > 0 {
		v := bestFanRPM
		out.FanRPM = &v
	}
	ok := out.CPUTempC != nil || out.CPUClockMHz != nil || out.CPUPowerW != nil || out.FanRPM != nil
	return out, ok
}

func scoreMAHMSource(srcID uint32, srcName string) int {
	if srcID == mahmSrcIDCPUTemp {
		return 3
	}
	lower := strings.ToLower(strings.TrimSpace(srcName))
	switch {
	case lower == "cpu temperature" || lower == "cpu package":
		return 2
	case strings.HasPrefix(lower, "cpu") && strings.Contains(lower, "temp"):
		return 1
	default:
		return 0
	}
}

func isHWiNFOCPUSensor(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	if lower == "" {
		return false
	}
	for _, reject := range []string{"gpu", "geforce", "radeon", "rtx", "gtx", "arc ", "graphics"} {
		if strings.Contains(lower, reject) {
			return false
		}
	}
	for _, match := range []string{"cpu", "ryzen", "intel core", "amd ", "dts", "enhanced"} {
		if strings.Contains(lower, match) {
			return true
		}
	}
	return false
}

func readCString(b []byte) string {
	if idx := bytes.IndexByte(b, 0); idx >= 0 {
		b = b[:idx]
	}
	return string(b)
}
