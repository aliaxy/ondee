// Package winsys provides pure-Go parsers and low-level Win32 telemetry and
// shell helpers for Windows hosts, keeping platform-agnostic parsing logic
// directly testable on non-Windows development machines.
package winsys

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultLHMURL is the default local LibreHardwareMonitor HTTP JSON endpoint.
	DefaultLHMURL = "http://127.0.0.1:8085/data.json"

	lhmHTTPTimeout  = 300 * time.Millisecond
	lhmMaxBodyBytes = 4 << 20
	lhmMinBackoff   = 15 * time.Second
	lhmMaxBackoff   = 60 * time.Second
)

// LHMReading holds CPU, GPU, and fan telemetry extracted from LibreHardwareMonitor.
type LHMReading struct {
	CPUTempC    *float64
	CPUClockMHz *float64
	CPUPowerW   *float64
	FanRPM      *float64
	GPU         GPUReading
}

// LHMStatus summarizes LibreHardwareMonitor client reachability for diagnostics.
type LHMStatus struct {
	URL       string
	Enabled   bool
	Connected bool
	Detail    string
}

type lhmNode struct {
	Text     string    `json:"Text"`
	Value    string    `json:"Value"`
	ImageURL string    `json:"ImageURL"`
	SensorID string    `json:"SensorId"`
	Type     string    `json:"Type"`
	Children []lhmNode `json:"Children"`
}

// LHMClient queries LibreHardwareMonitor's loopback HTTP server with failure backoff.
type LHMClient struct {
	mu         sync.Mutex
	targetURL  string
	disabled   bool
	httpClient *http.Client
	nowFn      func() time.Time
	nextTry    time.Time
	backoff    time.Duration
	connected  bool
	lastErr    string
}

// NewLHMClient creates an LHMClient targeting rawURL (empty uses DefaultLHMURL,
// "off"/"disabled" disables probing, and non-loopback URLs are rejected).
func NewLHMClient(rawURL string) *LHMClient {
	c := &LHMClient{
		httpClient: &http.Client{Timeout: lhmHTTPTimeout},
		nowFn:      time.Now,
	}
	c.SetURL(rawURL)
	return c
}

// SetURL updates the target LibreHardwareMonitor endpoint and clears any active backoff.
func (c *LHMClient) SetURL(rawURL string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	trimmed := strings.TrimSpace(rawURL)
	switch {
	case strings.EqualFold(trimmed, "off") || strings.EqualFold(trimmed, "disabled"):
		c.disabled = true
		c.targetURL = ""
	case trimmed == "":
		c.disabled = false
		c.targetURL = DefaultLHMURL
	case isLoopbackHTTPURL(trimmed):
		c.disabled = false
		c.targetURL = trimmed
	default:
		// Defense-in-depth: never probe non-loopback URLs even if config validation was bypassed.
		c.disabled = true
		c.targetURL = ""
	}
	c.nextTry = time.Time{}
	c.backoff = 0
	c.connected = false
	c.lastErr = ""
}

// Status returns the current LHM configuration and reachability status.
func (c *LHMClient) Status() LHMStatus {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.disabled || c.targetURL == "" {
		return LHMStatus{Enabled: false, Detail: "disabled"}
	}
	detail := c.targetURL
	if !c.connected && c.lastErr != "" {
		detail = c.targetURL + " (" + c.lastErr + ")"
	}
	return LHMStatus{
		URL:       c.targetURL,
		Enabled:   true,
		Connected: c.connected,
		Detail:    detail,
	}
}

// Reset clears failure backoff so the next Fetch immediately probes LibreHardwareMonitor.
func (c *LHMClient) Reset() {
	c.mu.Lock()
	c.nextTry = time.Time{}
	c.backoff = 0
	c.mu.Unlock()
}

// Fetch retrieves and parses a LibreHardwareMonitor snapshot unless disabled or in cooldown.
func (c *LHMClient) Fetch(ctx context.Context) (LHMReading, bool) {
	c.mu.Lock()
	if c.disabled || c.targetURL == "" {
		c.mu.Unlock()
		return LHMReading{}, false
	}
	now := c.nowFn()
	if !c.nextTry.IsZero() && now.Before(c.nextTry) {
		c.mu.Unlock()
		return LHMReading{}, false
	}
	targetURL := c.targetURL
	client := c.httpClient
	c.mu.Unlock()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, http.NoBody)
	if err != nil {
		c.recordFailure(err.Error())
		return LHMReading{}, false
	}

	resp, err := client.Do(req)
	if err != nil {
		c.recordFailure("unreachable")
		return LHMReading{}, false
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		c.recordFailure(fmt.Sprintf("HTTP %d", resp.StatusCode))
		return LHMReading{}, false
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, lhmMaxBodyBytes))
	if err != nil {
		c.recordFailure("read error")
		return LHMReading{}, false
	}

	reading, err := ParseLHMData(body)
	if err != nil {
		c.recordFailure("invalid json")
		return LHMReading{}, false
	}

	c.mu.Lock()
	c.nextTry = time.Time{}
	c.backoff = 0
	c.connected = true
	c.lastErr = ""
	c.mu.Unlock()
	return reading, true
}

func (c *LHMClient) recordFailure(reason string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.connected = false
	c.lastErr = reason
	if c.backoff < lhmMinBackoff {
		c.backoff = lhmMinBackoff
	} else {
		c.backoff = min(c.backoff*2, lhmMaxBackoff)
	}
	c.nextTry = c.nowFn().Add(c.backoff)
}

func isLoopbackHTTPURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return false
	}
	host := u.Hostname()
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

type lhmGPUCandidate struct {
	reading     GPUReading
	loadScore   int
	tempScore   int
	clockScore  int
	powerScore  int
	fanScore    int
	usedScore   int
	totalScore  int
	isDiscrete  bool
	vramTotalGB float64
}

// ParseLHMData decodes LibreHardwareMonitor's /data.json tree and extracts
// CPU temperature/clock/power, primary GPU metrics, and system/CPU fan RPM.
func ParseLHMData(data []byte) (LHMReading, error) {
	var root lhmNode
	if err := json.Unmarshal(data, &root); err != nil {
		return LHMReading{}, fmt.Errorf("decode lhm json: %w", err)
	}

	var (
		out           LHMReading
		bestCPUScore  int
		bestCPUTemp   float64
		bestCPUClk    float64
		bestCPUPwr    float64
		bestCPUPwrScr int
		bestFanRPM    float64
		bestFanScore  int
		gpus          []lhmGPUCandidate
	)

	var walk func(node *lhmNode)
	walk = func(node *lhmNode) {
		switch classifyLHMHardware(node) {
		case lhmHardwareCPU:
			if temp, score := extractLHMCPUTemp(node, ""); score > bestCPUScore {
				bestCPUScore = score
				bestCPUTemp = temp
			}
			if clk := extractLHMCPUClock(node, ""); clk > bestCPUClk {
				bestCPUClk = clk
			}
			if pwr, pScore := extractLHMCPUPower(node, ""); pScore > bestCPUPwrScr {
				bestCPUPwrScr = pScore
				bestCPUPwr = pwr
			}
			return
		case lhmHardwareGPU:
			cand := extractLHMGPU(node)
			if cand.reading.HasAny() {
				gpus = append(gpus, cand)
			}
			return
		default:
			if rpm, fScore := extractLHMFanLeaf(node); fScore > bestFanScore || (fScore == bestFanScore && fScore > 0 && rpm > bestFanRPM) {
				bestFanScore = fScore
				bestFanRPM = rpm
			}
		}
		for i := range node.Children {
			walk(&node.Children[i])
		}
	}
	walk(&root)

	if bestCPUScore > 0 {
		t := bestCPUTemp
		out.CPUTempC = &t
	}
	if bestCPUClk > 0 {
		clk := bestCPUClk
		out.CPUClockMHz = &clk
	}
	if bestCPUPwrScr > 0 {
		p := bestCPUPwr
		out.CPUPowerW = &p
	}
	if bestFanScore > 0 {
		f := bestFanRPM
		out.FanRPM = &f
	}
	if best, ok := selectBestLHMGPU(gpus); ok {
		out.GPU = best.reading
	}
	return out, nil
}

type lhmHardwareKind int

const (
	lhmHardwareNone lhmHardwareKind = iota
	lhmHardwareCPU
	lhmHardwareGPU
)

func classifyLHMHardware(node *lhmNode) lhmHardwareKind {
	img := strings.ToLower(node.ImageURL)
	switch {
	case strings.Contains(img, "cpu.png"):
		return lhmHardwareCPU
	case strings.Contains(img, "nvidia.png") || strings.Contains(img, "ati.png") ||
		strings.Contains(img, "amd.png") || strings.Contains(img, "gpu.png"):
		return lhmHardwareGPU
	case strings.Contains(img, "intel.png"):
		name := strings.ToLower(node.Text)
		if strings.Contains(name, "graphics") || strings.Contains(name, "arc") ||
			strings.Contains(name, "uhd") || strings.Contains(name, "iris") ||
			strings.Contains(name, "hd ") {
			return lhmHardwareGPU
		}
		if hasLHMSensorPrefix(node, "/gpu-intel/") {
			return lhmHardwareGPU
		}
		return lhmHardwareCPU
	}

	if hasLHMSensorPrefix(node, "/amdcpu/", "/intelcpu/") {
		return lhmHardwareCPU
	}
	if hasLHMSensorPrefix(node, "/gpu-nvidia/", "/gpu-amd/", "/gpu-intel/") {
		return lhmHardwareGPU
	}
	return lhmHardwareNone
}

// hasLHMSensorPrefix checks only the standard two-level Hardware -> Group -> Leaf
// hierarchy so ancestor nodes (root / computer) are never misclassified as hardware.
func hasLHMSensorPrefix(node *lhmNode, prefixes ...string) bool {
	for i := range node.Children {
		group := &node.Children[i]
		for j := range group.Children {
			leaf := &group.Children[j]
			if len(leaf.Children) > 0 {
				continue
			}
			sid := strings.ToLower(leaf.SensorID)
			for _, p := range prefixes {
				if strings.HasPrefix(sid, p) {
					return true
				}
			}
		}
	}
	return false
}

func extractLHMCPUTemp(node *lhmNode, group string) (bestVal float64, bestScore int) {
	curGroup := group
	if len(node.Children) > 0 && node.Text != "" {
		lowerText := strings.ToLower(node.Text)
		if lowerText == "temperatures" || lowerText == "temperature" {
			curGroup = "temperature"
		}
	}

	isTemp := curGroup == "temperature" ||
		strings.EqualFold(node.Type, "Temperature") ||
		strings.Contains(strings.ToLower(node.SensorID), "/temperature/")

	if len(node.Children) == 0 && isTemp {
		if val, _, ok := parseLHMSensorValue(node.Value); ok && isPlausibleTempC(val) {
			if score := scoreCPUTempLabel(node.Text); score > bestScore {
				bestScore = score
				bestVal = val
			}
		}
		return bestVal, bestScore
	}

	for i := range node.Children {
		v, s := extractLHMCPUTemp(&node.Children[i], curGroup)
		if s > bestScore {
			bestScore = s
			bestVal = v
		}
	}
	return bestVal, bestScore
}

func extractLHMGPU(node *lhmNode) lhmGPUCandidate {
	img := strings.ToLower(node.ImageURL)
	name := strings.ToLower(node.Text)
	cand := lhmGPUCandidate{
		reading: GPUReading{Model: strings.TrimSpace(node.Text)},
		isDiscrete: strings.Contains(img, "nvidia.png") ||
			strings.Contains(img, "ati.png") ||
			strings.Contains(img, "amd.png") ||
			strings.Contains(name, "nvidia") ||
			strings.Contains(name, "geforce") ||
			strings.Contains(name, "radeon") ||
			strings.Contains(name, "rtx") ||
			strings.Contains(name, "gtx"),
	}

	var walk func(n *lhmNode, group string)
	walk = func(n *lhmNode, group string) {
		curGroup := group
		if len(n.Children) > 0 {
			switch strings.ToLower(strings.TrimSpace(n.Text)) {
			case "load":
				curGroup = "load"
			case "temperatures", "temperature":
				curGroup = "temperature"
			case "clocks", "clock":
				curGroup = "clock"
			case "powers", "power":
				curGroup = "power"
			case "controls", "fans", "fan":
				curGroup = "fan"
			case "small data", "data":
				curGroup = "data"
			}
			for i := range n.Children {
				walk(&n.Children[i], curGroup)
			}
			return
		}

		val, unit, ok := parseLHMSensorValue(n.Value)
		if !ok {
			return
		}
		label := strings.ToLower(strings.TrimSpace(n.Text))
		sid := strings.ToLower(n.SensorID)

		isLoad := curGroup == "load" || strings.EqualFold(n.Type, "Load") || strings.Contains(sid, "/load/")
		isTemp := curGroup == "temperature" || strings.EqualFold(n.Type, "Temperature") || strings.Contains(sid, "/temperature/")
		isClock := curGroup == "clock" || strings.EqualFold(n.Type, "Clock") || strings.Contains(sid, "/clock/")
		isPower := curGroup == "power" || strings.EqualFold(n.Type, "Power") || strings.Contains(sid, "/power/")
		isFan := curGroup == "fan" || strings.EqualFold(n.Type, "Control") || strings.Contains(sid, "/control/")
		isData := curGroup == "data" || strings.EqualFold(n.Type, "SmallData") || strings.EqualFold(n.Type, "Data") ||
			strings.Contains(sid, "/smalldata/") || strings.Contains(sid, "/data/")

		switch {
		case isLoad && val >= 0 && val <= 100:
			score := scoreGPULoadLabel(label)
			if score > cand.loadScore {
				cand.loadScore = score
				v := clampPercent(val)
				cand.reading.UtilPct = &v
			}
		case isTemp && isPlausibleTempC(val):
			score := scoreGPUTempLabel(label)
			if score > cand.tempScore {
				cand.tempScore = score
				v := val
				cand.reading.TempC = &v
			}
		case isClock && val > 0:
			if mhz, okClk := lhmClockToMHz(val, unit); okClk {
				score := scoreGPUClockLabel(label)
				if score > cand.clockScore {
					cand.clockScore = score
					v := mhz
					cand.reading.ClockMHz = &v
				}
			}
		case isPower && val >= 0 && strings.EqualFold(strings.TrimSpace(unit), "W"):
			score := scoreGPUPowerLabel(label)
			if score > cand.powerScore {
				cand.powerScore = score
				v := val
				cand.reading.PowerW = &v
			}
		case isFan && val >= 0 && val <= 100 && strings.TrimSpace(unit) == "%":
			score := scoreGPUFanLabel(label)
			if score > cand.fanScore {
				cand.fanScore = score
				v := clampPercent(val)
				cand.reading.FanPct = &v
			}
		case isData && val >= 0:
			gb, validUnit := lhmSizeToGB(val, unit)
			if !validUnit {
				return
			}
			if usedScore := scoreVRAMUsedLabel(label); usedScore > cand.usedScore {
				cand.usedScore = usedScore
				v := gb
				cand.reading.VRAMUsedGB = &v
			}
			if totalScore := scoreVRAMTotalLabel(label); totalScore > cand.totalScore {
				cand.totalScore = totalScore
				v := gb
				cand.reading.VRAMTotalGB = &v
				cand.vramTotalGB = gb
				if gb >= 1.5 {
					cand.isDiscrete = true
				}
			}
		}
	}

	walk(node, "")
	return cand
}

func selectBestLHMGPU(cands []lhmGPUCandidate) (lhmGPUCandidate, bool) {
	if len(cands) == 0 {
		return lhmGPUCandidate{}, false
	}
	best := cands[0]
	for i := 1; i < len(cands); i++ {
		if betterLHMGPU(&cands[i], &best) {
			best = cands[i]
		}
	}
	return best, true
}

func betterLHMGPU(a, b *lhmGPUCandidate) bool {
	aHasUtil := a.reading.UtilPct != nil
	bHasUtil := b.reading.UtilPct != nil
	if aHasUtil != bHasUtil {
		return aHasUtil
	}
	if a.isDiscrete != b.isDiscrete {
		return a.isDiscrete
	}
	return a.vramTotalGB > b.vramTotalGB
}

func scoreCPUTempLabel(label string) int {
	l := strings.ToLower(strings.TrimSpace(label))
	switch {
	case l == "cpu package" || l == "package" || strings.Contains(l, "cpu package"):
		return 4
	case strings.Contains(l, "tctl/tdie") || strings.Contains(l, "tdie") || strings.Contains(l, "tctl"):
		return 3
	case strings.Contains(l, "core average") || strings.Contains(l, "core max") || l == "cpu core" || l == "cpu":
		return 2
	case strings.Contains(l, "distance to tjmax"):
		return 0
	default:
		return 1
	}
}

func scoreGPULoadLabel(label string) int {
	switch {
	case label == "gpu core":
		return 3
	case label == "d3d 3d":
		return 2
	case strings.HasPrefix(label, "gpu") && !strings.Contains(label, "memory") && !strings.Contains(label, "video"):
		return 1
	default:
		return 0
	}
}

func scoreGPUTempLabel(label string) int {
	switch {
	case label == "gpu core":
		return 3
	case label == "gpu" || strings.HasPrefix(label, "gpu temp"):
		return 2
	case strings.Contains(label, "hot spot") || strings.Contains(label, "hotspot") || strings.Contains(label, "memory"):
		return 0
	default:
		return 1
	}
}

func scoreVRAMUsedLabel(label string) int {
	switch {
	case label == "gpu memory used":
		return 3
	case label == "d3d dedicated memory used":
		return 2
	case strings.Contains(label, "memory used") && !strings.Contains(label, "shared"):
		return 1
	default:
		return 0
	}
}

func scoreVRAMTotalLabel(label string) int {
	switch {
	case label == "gpu memory total":
		return 3
	case strings.Contains(label, "memory total") && !strings.Contains(label, "shared"):
		return 1
	default:
		return 0
	}
}

func parseLHMSensorValue(raw string) (val float64, unit string, ok bool) {
	s := strings.TrimSpace(raw)
	if s == "" || s == "-" {
		return 0, "", false
	}

	numEnd := 0
	for numEnd < len(s) {
		ch := s[numEnd]
		if (ch >= '0' && ch <= '9') || ch == '.' || ch == ',' || ch == '-' || ch == '+' {
			numEnd++
			continue
		}
		break
	}
	if numEnd == 0 {
		return 0, "", false
	}
	numStr := s[:numEnd]
	unit = strings.TrimSpace(s[numEnd:])

	// Handle locale decimal commas (e.g. "58,4 °C") vs thousands separators (e.g. "4,128.0 MB").
	switch {
	case strings.Contains(numStr, ".") && strings.Contains(numStr, ","):
		numStr = strings.ReplaceAll(numStr, ",", "")
	case strings.Count(numStr, ",") == 1:
		numStr = strings.ReplaceAll(numStr, ",", ".")
	case strings.Count(numStr, ",") > 1:
		numStr = strings.ReplaceAll(numStr, ",", "")
	}

	parsed, err := strconv.ParseFloat(numStr, 64)
	if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) {
		return 0, "", false
	}
	return parsed, unit, true
}

func lhmSizeToGB(val float64, unit string) (float64, bool) {
	switch strings.ToUpper(strings.TrimSpace(unit)) {
	case "GB", "GIB":
		return val, true
	case "MB", "MIB":
		return val / 1024.0, true
	case "KB", "KIB":
		return val / (1024.0 * 1024.0), true
	default:
		return 0, false
	}
}

func isPlausibleTempC(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0 && v < 150
}

func clampPercent(v float64) float64 {
	return min(max(v, 0), 100)
}

func extractLHMCPUClock(node *lhmNode, group string) float64 {
	curGroup := group
	if len(node.Children) > 0 {
		lt := strings.ToLower(strings.TrimSpace(node.Text))
		if lt == "clocks" || lt == "clock" {
			curGroup = "clock"
		}
		var maxMHz float64
		for i := range node.Children {
			if v := extractLHMCPUClock(&node.Children[i], curGroup); v > maxMHz {
				maxMHz = v
			}
		}
		return maxMHz
	}
	isClock := curGroup == "clock" || strings.EqualFold(node.Type, "Clock") || strings.Contains(strings.ToLower(node.SensorID), "/clock/")
	if !isClock {
		return 0
	}
	label := strings.ToLower(strings.TrimSpace(node.Text))
	if strings.Contains(label, "bus") {
		return 0
	}
	val, unit, ok := parseLHMSensorValue(node.Value)
	if !ok || val <= 0 {
		return 0
	}
	mhz, okClk := lhmClockToMHz(val, unit)
	if !okClk || mhz < 200 || mhz > 10000 {
		return 0
	}
	return mhz
}

func extractLHMCPUPower(node *lhmNode, group string) (bestVal float64, bestScore int) {
	curGroup := group
	if len(node.Children) > 0 {
		lt := strings.ToLower(strings.TrimSpace(node.Text))
		if lt == "powers" || lt == "power" {
			curGroup = "power"
		}
		for i := range node.Children {
			v, s := extractLHMCPUPower(&node.Children[i], curGroup)
			if s > bestScore {
				bestScore = s
				bestVal = v
			}
		}
		return bestVal, bestScore
	}
	isPower := curGroup == "power" || strings.EqualFold(node.Type, "Power") || strings.Contains(strings.ToLower(node.SensorID), "/power/")
	if !isPower {
		return 0, 0
	}
	val, unit, ok := parseLHMSensorValue(node.Value)
	if !ok || val <= 0 || val > 1000 || !strings.EqualFold(strings.TrimSpace(unit), "W") {
		return 0, 0
	}
	label := strings.ToLower(strings.TrimSpace(node.Text))
	switch {
	case strings.Contains(label, "package"):
		return val, 3
	case strings.Contains(label, "cores") || label == "cpu":
		return val, 2
	default:
		return val, 1
	}
}

func extractLHMFanLeaf(node *lhmNode) (rpm float64, score int) {
	if len(node.Children) > 0 {
		return 0, 0
	}
	isFan := strings.EqualFold(node.Type, "Fan") || strings.Contains(strings.ToLower(node.SensorID), "/fan/")
	if !isFan {
		return 0, 0
	}
	val, unit, ok := parseLHMSensorValue(node.Value)
	if !ok || val <= 0 || val > 20000 || !strings.EqualFold(strings.TrimSpace(unit), "RPM") {
		return 0, 0
	}
	label := strings.ToLower(strings.TrimSpace(node.Text))
	if strings.Contains(label, "cpu") {
		return val, 3
	}
	return val, 1
}

func lhmClockToMHz(val float64, unit string) (float64, bool) {
	switch strings.ToUpper(strings.TrimSpace(unit)) {
	case "MHZ":
		return val, true
	case "GHZ":
		return val * 1000.0, true
	default:
		return 0, false
	}
}

func scoreGPUClockLabel(label string) int {
	switch {
	case label == "gpu core":
		return 3
	case strings.Contains(label, "core") && !strings.Contains(label, "memory"):
		return 2
	default:
		return 0
	}
}

func scoreGPUPowerLabel(label string) int {
	switch {
	case label == "gpu package" || label == "gpu power":
		return 3
	case strings.Contains(label, "gpu") || strings.Contains(label, "board"):
		return 2
	default:
		return 1
	}
}

func scoreGPUFanLabel(label string) int {
	if strings.Contains(label, "fan") {
		return 2
	}
	return 1
}
