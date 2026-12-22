package server

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/aliaxy/ondee/server/internal/config"
	"github.com/aliaxy/ondee/server/internal/instance"
	"github.com/aliaxy/ondee/server/internal/pairing"
	"github.com/aliaxy/ondee/server/internal/platform"
	"github.com/aliaxy/ondee/server/internal/protocol"
	"github.com/aliaxy/ondee/server/internal/weather"
)

type stubTestCollector struct {
	calls *atomic.Int64
}

func (s stubTestCollector) Collect(context.Context) (platform.Snapshot, error) {
	if s.calls != nil {
		s.calls.Add(1)
	}
	gpu := 42.0
	return platform.Snapshot{
		CPUPercent:   25.0,
		GPUPercent:   &gpu,
		RAMUsedGB:    8.0,
		RAMTotalGB:   16.0,
		RAMPercent:   50.0,
		NetRxBytesPS: 1024 * 50,
		NetTxBytesPS: 1024 * 10,
	}, nil
}
func (stubTestCollector) Reset() {}
func (stubTestCollector) Diagnostics() []platform.SensorSourceStatus {
	return []platform.SensorSourceStatus{
		{Key: "cpu", Source: "stub", Available: true},
	}
}

type stubTestLauncher struct {
	launched     []string
	iconByTarget map[string]string
}

func (l *stubTestLauncher) ScanApps(context.Context) ([]platform.AppInfo, error) {
	return []platform.AppInfo{
		{ID: "demo", Label: "Demo", Target: "/Applications/Demo.app"},
	}, nil
}

func (l *stubTestLauncher) LaunchOrFocus(ctx context.Context, target string) (platform.LaunchMode, error) {
	return l.LaunchAction(ctx, "app", target)
}

func (l *stubTestLauncher) LaunchAction(_ context.Context, kind, target string) (platform.LaunchMode, error) {
	l.launched = append(l.launched, kind+":"+target)
	return platform.LaunchModeFocused, nil
}

func (l *stubTestLauncher) ExtractIcon(_ context.Context, target string) (string, error) {
	if l.iconByTarget != nil {
		return l.iconByTarget[target], nil
	}
	return "", nil
}

type stubTestAutostart struct{ enabled bool }

func (a *stubTestAutostart) Supported() bool        { return true }
func (a *stubTestAutostart) Enabled() (bool, error) { return a.enabled, nil }
func (a *stubTestAutostart) SetEnabled(v bool) error {
	a.enabled = v
	return nil
}

type stubTestSystem struct {
	vol     int
	muted   bool
	actions []string
}

func (s *stubTestSystem) GetAudioState(context.Context) (platform.AudioState, error) {
	return platform.AudioState{Volume: s.vol, Muted: s.muted, Available: true}, nil
}

func (s *stubTestSystem) AdjustVolume(_ context.Context, delta int) (platform.AudioState, error) {
	s.vol = min(max(s.vol+delta, 0), 100)
	return platform.AudioState{Volume: s.vol, Muted: s.muted, Available: true}, nil
}

func (s *stubTestSystem) SetVolume(_ context.Context, level int) (platform.AudioState, error) {
	s.vol = min(max(level, 0), 100)
	return platform.AudioState{Volume: s.vol, Muted: s.muted, Available: true}, nil
}

func (s *stubTestSystem) ToggleMute(context.Context) (platform.AudioState, error) {
	s.muted = !s.muted
	return platform.AudioState{Volume: s.vol, Muted: s.muted, Available: true}, nil
}

func (s *stubTestSystem) ExecuteSystemAction(_ context.Context, target string) error {
	s.actions = append(s.actions, target)
	return nil
}

func TestEndToEndPairingWSPushActionAndRevoke(t *testing.T) {
	cfgDir := t.TempDir()
	icons, err := platform.NewIconCache(filepath.Join(cfgDir, "cache", "icons"))
	if err != nil {
		t.Fatalf("NewIconCache: %v", err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.Set(0, 0, color.RGBA{R: 56, G: 189, B: 248, A: 255})
	var pngBuf bytes.Buffer
	_ = png.Encode(&pngBuf, img)
	iconHash, err := icons.PutPNG(pngBuf.Bytes())
	if err != nil {
		t.Fatalf("PutPNG: %v", err)
	}

	launcher := &stubTestLauncher{}
	sysCtrl := &stubTestSystem{vol: 50, muted: false}
	app, err := New(Options{
		ConfigDir:  cfgDir,
		DisableUDP: true,
		Platform: &platform.Provider{
			Collector: stubTestCollector{},
			Launcher:  launcher,
			System:    sysCtrl,
			Autostart: &stubTestAutostart{},
			Icons:     icons,
		},
		ConfigPatch: func(c *config.Config) {
			c.AdminAddr = "127.0.0.1:0"
			c.TLSAddr = "127.0.0.1:0"
			c.UDPPort = 0
			c.IntervalMS = 250
			c.PingTarget = "off"
			c.Actions = []config.Action{
				{ID: "demo", Label: "Demo", Target: "/Applications/Demo.app", Icon: iconHash, Color: "#38BDF8"},
			}
		},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := app.Start(t.Context(), true); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer app.Close()

	// Verify embedded Admin UI serves HTML.
	adminClient := &http.Client{Timeout: 3 * time.Second}
	resp, err := adminClient.Get(app.AdminURL() + "/")
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("GET Admin UI /: err=%v status=%v", err, resp)
	}
	_ = resp.Body.Close()

	// TLS client that verifies pinned leaf SHA-256 fingerprint.
	pinnedTransport := &http.Transport{
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: true, // Custom VerifyPeerCertificate checks exact leaf SHA-256 below.
			VerifyConnection: func(cs tls.ConnectionState) error {
				sum := sha256.Sum256(cs.PeerCertificates[0].Raw)
				if hex.EncodeToString(sum[:]) != app.Fingerprint() {
					return io.ErrUnexpectedEOF
				}
				return nil
			},
		},
	}
	defer pinnedTransport.CloseIdleConnections()
	tlsClient := &http.Client{Transport: pinnedTransport, Timeout: 3 * time.Second}
	tlsBase := "https://" + app.TLSAddr()

	// 1. Initiate pairing.
	pairBody := `{"device_id":"lx04-1","device_name":"Xiaomi LX04","client_nonce":"client-nonce-abcdef"}`
	pairResp, err := tlsClient.Post(tlsBase+"/api/v1/pair/request", "application/json", strings.NewReader(pairBody))
	if err != nil || pairResp.StatusCode != http.StatusOK {
		t.Fatalf("POST pair/request: err=%v status=%v", err, pairResp)
	}
	var pr protocol.PairResponse
	_ = json.NewDecoder(pairResp.Body).Decode(&pr)
	_ = pairResp.Body.Close()

	// 2. Verify Admin UI sees matching 6-digit code.
	pendResp, err := adminClient.Get(app.AdminURL() + "/api/admin/pairing")
	if err != nil {
		t.Fatalf("GET admin/pairing: %v", err)
	}
	var pending []pairing.PendingView
	_ = json.NewDecoder(pendResp.Body).Decode(&pending)
	_ = pendResp.Body.Close()
	wantCode := pairing.DeriveCode(app.Fingerprint(), "client-nonce-abcdef", pr.ServerNonce)
	if len(pending) != 1 || pending[0].Code != wantCode {
		t.Fatalf("pending mismatch: got %+v want code %s", pending, wantCode)
	}

	// 3. Approve on Admin UI and poll single-use token.
	appReq, _ := http.NewRequest(http.MethodPost, app.AdminURL()+"/api/admin/pairing/"+pr.RequestID+"/approve", http.NoBody)
	appResp, err := adminClient.Do(appReq)
	if err != nil || appResp.StatusCode != http.StatusOK {
		t.Fatalf("POST approve: err=%v status=%v", err, appResp)
	}
	_ = appResp.Body.Close()

	stResp, err := tlsClient.Get(tlsBase + "/api/v1/pair/status?request_id=" + pr.RequestID)
	if err != nil {
		t.Fatalf("GET pair/status: %v", err)
	}
	var st protocol.PairStatusResponse
	_ = json.NewDecoder(stResp.Body).Decode(&st)
	_ = stResp.Body.Close()
	if st.Status != protocol.PairStatusApproved || st.Token == "" {
		t.Fatalf("unexpected pair status: %+v", st)
	}

	// 4. Connect authenticated WSS and receive layout + frame.
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	wsConn, _, err := websocket.Dial(ctx, "wss://"+app.TLSAddr()+"/api/v1/ws", &websocket.DialOptions{
		HTTPClient: tlsClient,
		HTTPHeader: http.Header{"Authorization": []string{"Bearer " + st.Token}},
	})
	if err != nil {
		t.Fatalf("WSS Dial: %v", err)
	}
	defer wsConn.Close(websocket.StatusNormalClosure, "")

	_, raw1, err := wsConn.Read(ctx)
	if err != nil || !bytes.Contains(raw1, []byte(`"type":"layout"`)) {
		t.Fatalf("expected layout frame, got err=%v body=%s", err, raw1)
	}
	_, raw2, err := wsConn.Read(ctx)
	if err != nil || !bytes.Contains(raw2, []byte(`"type":"frame"`)) {
		t.Fatalf("expected telemetry frame, got err=%v body=%s", err, raw2)
	}

	// 5. Push custom widget via loopback Push API -> delivered over WSS.
	pushPayload := `{"kind":"text","label":"Build","body":"Passing","level":"ok"}`
	pushResp, err := adminClient.Post(app.AdminURL()+"/api/push/ci?ttl=30", "application/json", strings.NewReader(pushPayload))
	if err != nil || pushResp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/push/ci: err=%v status=%v", err, pushResp)
	}
	_ = pushResp.Body.Close()

	_, raw3, err := wsConn.Read(ctx)
	if err != nil || !bytes.Contains(raw3, []byte(`"id":"ci"`)) {
		t.Fatalf("expected pushed widget in frame, got err=%v body=%s", err, raw3)
	}

	// 6. Execute action & fetch cached icon via authenticated TLS API.
	execReq, _ := http.NewRequest(http.MethodPost, tlsBase+"/api/v1/actions/exec", strings.NewReader(`{"action_id":"demo"}`))
	execReq.Header.Set("Authorization", "Bearer "+st.Token)
	execResp, err := tlsClient.Do(execReq)
	if err != nil || execResp.StatusCode != http.StatusOK {
		t.Fatalf("POST actions/exec: err=%v status=%v", err, execResp)
	}
	var execOut protocol.ActionExecResponse
	_ = json.NewDecoder(execResp.Body).Decode(&execOut)
	_ = execResp.Body.Close()
	if !execOut.OK || execOut.Mode != string(platform.LaunchModeFocused) {
		t.Fatalf("unexpected action exec response: %+v", execOut)
	}

	// 6b. Execute configured Home inline system action ("sys:lock_screen") vs unconfigured ("sys:volume_up").
	sysReq, _ := http.NewRequest(http.MethodPost, tlsBase+"/api/v1/actions/exec", strings.NewReader(`{"action_id":"sys:lock_screen"}`))
	sysReq.Header.Set("Authorization", "Bearer "+st.Token)
	sysResp, err := tlsClient.Do(sysReq)
	if err != nil || sysResp.StatusCode != http.StatusOK {
		t.Fatalf("POST sys:lock_screen: err=%v status=%v", err, sysResp)
	}
	_ = sysResp.Body.Close()

	unconfReq, _ := http.NewRequest(http.MethodPost, tlsBase+"/api/v1/actions/exec", strings.NewReader(`{"action_id":"sys:volume_up"}`))
	unconfReq.Header.Set("Authorization", "Bearer "+st.Token)
	unconfResp, err := tlsClient.Do(unconfReq)
	if err != nil || unconfResp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for unconfigured sys:volume_up, got err=%v status=%v", err, unconfResp)
	}
	_ = unconfResp.Body.Close()

	// 6c. Volume control endpoint via authenticated TLS API.
	volReq, _ := http.NewRequest(http.MethodPost, tlsBase+"/api/v1/system/volume", strings.NewReader(`{"op":"up","step":10}`))
	volReq.Header.Set("Authorization", "Bearer "+st.Token)
	volResp, err := tlsClient.Do(volReq)
	if err != nil || volResp.StatusCode != http.StatusOK {
		t.Fatalf("POST system/volume: err=%v status=%v", err, volResp)
	}
	var volOut protocol.VolumeControlResponse
	_ = json.NewDecoder(volResp.Body).Decode(&volOut)
	_ = volResp.Body.Close()
	if !volOut.OK || volOut.Volume != 60 || volOut.Muted {
		t.Fatalf("unexpected volume response: %+v", volOut)
	}

	// Console loopback volume control endpoint.
	adminVolResp, err := adminClient.Post(app.AdminURL()+"/api/console/volume", "application/json", strings.NewReader(`{"op":"mute_toggle"}`))
	if err != nil || adminVolResp.StatusCode != http.StatusOK {
		t.Fatalf("POST console/volume: err=%v status=%v", err, adminVolResp)
	}
	var adminVolOut protocol.VolumeControlResponse
	_ = json.NewDecoder(adminVolResp.Body).Decode(&adminVolOut)
	_ = adminVolResp.Body.Close()
	if !adminVolOut.OK || !adminVolOut.Muted {
		t.Fatalf("expected muted=true after console mute_toggle, got %+v", adminVolOut)
	}

	iconReq, _ := http.NewRequest(http.MethodGet, tlsBase+"/api/v1/icons/"+iconHash+".png", http.NoBody)
	iconReq.Header.Set("Authorization", "Bearer "+st.Token)
	iconResp, err := tlsClient.Do(iconReq)
	if err != nil || iconResp.StatusCode != http.StatusOK {
		t.Fatalf("GET icon: err=%v status=%v", err, iconResp)
	}
	iconBytes, _ := io.ReadAll(iconResp.Body)
	_ = iconResp.Body.Close()
	if !bytes.Equal(iconBytes, pngBuf.Bytes()) {
		t.Fatal("fetched icon PNG mismatch")
	}

	// 7. Revoke device -> WS closes (after draining any frames queued before revoke) and token is rejected.
	revReq, _ := http.NewRequest(http.MethodDelete, app.AdminURL()+"/api/admin/devices/lx04-1", http.NoBody)
	revResp, err := adminClient.Do(revReq)
	if err != nil || revResp.StatusCode != http.StatusOK {
		t.Fatalf("DELETE device: err=%v status=%v", err, revResp)
	}
	_ = revResp.Body.Close()

	wsClosed := false
	for range 8 {
		if _, _, readErr := wsConn.Read(ctx); readErr != nil {
			wsClosed = true
			break
		}
	}
	if !wsClosed {
		t.Fatal("expected WS closed after device revoke")
	}
	unauthReq, _ := http.NewRequest(http.MethodGet, tlsBase+"/api/v1/icons/"+iconHash+".png", http.NoBody)
	unauthReq.Header.Set("Authorization", "Bearer "+st.Token)
	unauthResp, err := tlsClient.Do(unauthReq)
	if err != nil || unauthResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 after revoke, got err=%v status=%v", err, unauthResp)
	}
	_ = unauthResp.Body.Close()
}

func TestConsolePreviewZeroPollDiagnosticsAndLogs(t *testing.T) {
	cfgDir := t.TempDir()
	icons, err := platform.NewIconCache(filepath.Join(cfgDir, "cache", "icons"))
	if err != nil {
		t.Fatalf("NewIconCache: %v", err)
	}
	var calls atomic.Int64
	launcher := &stubTestLauncher{}
	app, err := New(Options{
		ConfigDir:  cfgDir,
		DisableUDP: true,
		Platform: &platform.Provider{
			Collector: stubTestCollector{calls: &calls},
			Launcher:  launcher,
			Autostart: &stubTestAutostart{},
			Icons:     icons,
		},
		ConfigPatch: func(c *config.Config) {
			c.AdminAddr = "127.0.0.1:0"
			c.TLSAddr = "127.0.0.1:0"
			c.UDPPort = 0
			c.IntervalMS = 250
			c.PingTarget = "off"
		},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := app.Start(t.Context(), true); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer app.Close()

	client := &http.Client{Timeout: 5 * time.Second}

	// Idle with zero clients & zero preview tabs -> strictly 0 collector calls.
	time.Sleep(150 * time.Millisecond)
	if got := calls.Load(); got != 0 {
		t.Fatalf("expected 0 calls when idle, got %d", got)
	}

	// Open /api/console/preview SSE -> collector starts and streams preview payload.
	prevCtx, prevCancel := context.WithCancel(t.Context())
	req, _ := http.NewRequestWithContext(prevCtx, http.MethodGet, app.AdminURL()+"/api/console/preview", http.NoBody)
	resp, err := client.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		prevCancel()
		t.Fatalf("GET /api/console/preview: err=%v resp=%v", err, resp)
	}
	scanner := bufio.NewScanner(resp.Body)
	gotData := ""
	for scanner.Scan() {
		line := scanner.Text()
		if after, ok := strings.CutPrefix(line, "data: "); ok {
			gotData = after
			break
		}
	}
	prevCancel()
	_ = resp.Body.Close()

	if !strings.Contains(gotData, `"snapshot"`) || !strings.Contains(gotData, `"history"`) {
		t.Fatalf("expected preview JSON payload, got %q", gotData)
	}

	// After closing preview SSE -> collector MUST stop polling (0.0% idle CPU invariant).
	time.Sleep(120 * time.Millisecond)
	afterClose := calls.Load()
	time.Sleep(450 * time.Millisecond)
	if later := calls.Load(); later != afterClose {
		t.Fatalf("collector kept polling after preview SSE closed: before=%d after=%d", afterClose, later)
	}

	// Verify diagnostics endpoint.
	diagResp, err := client.Get(app.AdminURL() + "/api/console/diagnostics")
	if err != nil || diagResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/console/diagnostics: err=%v resp=%v", err, diagResp)
	}
	var diag map[string]any
	_ = json.NewDecoder(diagResp.Body).Decode(&diag)
	_ = diagResp.Body.Close()
	if sources, ok := diag["sources"].([]any); !ok || len(sources) != 1 {
		t.Fatalf("unexpected diagnostics payload: %+v", diag)
	}

	// Verify bounded log tail endpoint.
	logContent := "line1\nline2\nline3\nline4\n"
	if err := os.WriteFile(filepath.Join(cfgDir, instance.DefaultLogFileName), []byte(logContent), 0o600); err != nil {
		t.Fatalf("write ondee.log: %v", err)
	}
	logResp, err := client.Get(app.AdminURL() + "/api/console/logs?lines=2")
	if err != nil || logResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/console/logs: err=%v resp=%v", err, logResp)
	}
	var logPayload struct {
		Exists bool     `json:"exists"`
		Lines  []string `json:"lines"`
	}
	_ = json.NewDecoder(logResp.Body).Decode(&logPayload)
	_ = logResp.Body.Close()
	if !logPayload.Exists || len(logPayload.Lines) != 2 || logPayload.Lines[0] != "line3" || logPayload.Lines[1] != "line4" {
		t.Fatalf("unexpected log tail: %+v", logPayload)
	}

	// Verify /api/console/actions/test forwards custom kind.
	testResp, err := client.Post(app.AdminURL()+"/api/console/actions/test", "application/json", strings.NewReader(`{"kind":"url","target":"https://example.com"}`))
	if err != nil || testResp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/console/actions/test: err=%v resp=%v", err, testResp)
	}
	_ = testResp.Body.Close()
	if len(launcher.launched) != 1 || launcher.launched[0] != "url:https://example.com" {
		t.Fatalf("unexpected launched actions: %+v", launcher.launched)
	}
}

func TestConsolePushListAndWeatherSearchRefreshWhenDisabled(t *testing.T) {
	mockWeatherSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("name") != "" {
			_, _ = w.Write([]byte(`{"results":[{"name":"Beijing","admin1":"Beijing","country":"China","country_code":"CN","latitude":39.9042,"longitude":116.4074}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"current":{"temperature_2m":18.5,"apparent_temperature":17.9,"is_day":1,"weather_code":2},"daily":{"temperature_2m_max":[22.0],"temperature_2m_min":[11.0]}}`))
	}))
	defer mockWeatherSrv.Close()

	cfgDir := t.TempDir()
	icons, err := platform.NewIconCache(filepath.Join(cfgDir, "cache", "icons"))
	if err != nil {
		t.Fatalf("NewIconCache: %v", err)
	}
	app, err := New(Options{
		ConfigDir:     cfgDir,
		DisableUDP:    true,
		WeatherClient: weather.NewClientWithBaseURLs(mockWeatherSrv.URL, mockWeatherSrv.URL, mockWeatherSrv.Client()),
		Platform: &platform.Provider{
			Collector: stubTestCollector{},
			Launcher:  &stubTestLauncher{},
			System:    &stubTestSystem{vol: 50},
			Autostart: &stubTestAutostart{},
			Icons:     icons,
		},
		ConfigPatch: func(c *config.Config) {
			c.AdminAddr = "127.0.0.1:0"
			c.TLSAddr = "127.0.0.1:0"
			c.UDPPort = 0
			c.PingTarget = "off"
			c.Weather.Enabled = false
		},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := app.Start(t.Context(), true); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer app.Close()

	client := &http.Client{Timeout: 3 * time.Second}

	// Push one widget with TTL and verify GET /api/console/push returns metadata.
	pushReq := `{"kind":"metric","label":"AI","value":"80","unit":"%"}`
	resp, err := client.Post(app.AdminURL()+"/api/push/ai_quota?ttl=120", "application/json", strings.NewReader(pushReq))
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/push/ai_quota: err=%v resp=%v", err, resp)
	}
	_ = resp.Body.Close()

	listResp, err := client.Get(app.AdminURL() + "/api/console/push")
	if err != nil || listResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/console/push: err=%v resp=%v", err, listResp)
	}
	var items []map[string]any
	_ = json.NewDecoder(listResp.Body).Decode(&items)
	_ = listResp.Body.Close()
	if len(items) != 1 || items[0]["id"] != "ai_quota" || items[0]["ttl_sec"] != float64(120) {
		t.Fatalf("unexpected console push list: %+v", items)
	}

	// Geocoding search & test refresh MUST work even while weather.enabled == false.
	searchResp, err := client.Get(app.AdminURL() + "/api/console/weather/search?q=Beijing")
	if err != nil || searchResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/console/weather/search: err=%v resp=%v", err, searchResp)
	}
	var geos []weather.GeoResult
	_ = json.NewDecoder(searchResp.Body).Decode(&geos)
	_ = searchResp.Body.Close()
	if len(geos) != 1 || geos[0].Name != "Beijing" {
		t.Fatalf("unexpected geocoding response: %+v", geos)
	}

	refResp, err := client.Post(
		app.AdminURL()+"/api/console/weather/refresh",
		"application/json",
		strings.NewReader(`{"lat":39.9042,"lon":116.4074,"unit":"c","city":"Beijing"}`),
	)
	if err != nil || refResp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/console/weather/refresh: err=%v resp=%v", err, refResp)
	}
	var wInfo protocol.WeatherInfo
	_ = json.NewDecoder(refResp.Body).Decode(&wInfo)
	_ = refResp.Body.Close()
	if wInfo.City != "Beijing" || wInfo.Icon != "partly_cloudy" || wInfo.Temp != 18.5 {
		t.Fatalf("unexpected refresh weather response: %+v", wInfo)
	}
}

func TestClassifyReachableIPv4FiltersVirtualAndProxyRanges(t *testing.T) {
	cases := []struct {
		iface string
		ip    string
		want  string
		keep  bool
	}{
		{"en0", "192.168.8.208", "LAN", true},
		{"utun4", "198.18.0.1", "", false},
		{"en0", "198.19.255.1", "", false},
		{"utun5", "100.100.12.34", "Tailscale", true},
		{"bridge100", "192.168.64.1", "", false},
		{"vEthernet (WSL)", "172.24.0.1", "", false},
		{"lo0", "127.0.0.1", "", false},
	}
	for _, tc := range cases {
		lbl, ok := classifyReachableIPv4(tc.iface, net.ParseIP(tc.ip).To4())
		if ok != tc.keep || lbl != tc.want {
			t.Errorf("classifyReachableIPv4(%q, %q) = (%q, %v), want (%q, %v)", tc.iface, tc.ip, lbl, ok, tc.want, tc.keep)
		}
	}
}

func TestHydrateActionIconsOnAdminSave(t *testing.T) {
	cfgDir := t.TempDir()
	icons, err := platform.NewIconCache(filepath.Join(cfgDir, "cache", "icons"))
	if err != nil {
		t.Fatalf("NewIconCache: %v", err)
	}
	launcher := &stubTestLauncher{
		iconByTarget: map[string]string{
			`C:\Program Files\Demo\demo.exe`: "deadbeef1234",
			`C:\Program Files\Next\next.exe`: "cafebabe5678",
		},
	}
	app, err := New(Options{
		ConfigDir:  cfgDir,
		DisableUDP: true,
		Platform: &platform.Provider{
			Collector: stubTestCollector{},
			Launcher:  launcher,
			System:    &stubTestSystem{vol: 50},
			Autostart: &stubTestAutostart{},
			Icons:     icons,
		},
		ConfigPatch: func(c *config.Config) {
			c.AdminAddr = "127.0.0.1:0"
			c.TLSAddr = "127.0.0.1:0"
			c.UDPPort = 0
			c.PingTarget = "off"
		},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := app.Start(context.Background(), true); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer app.Close()

	next := app.getConfig()
	next.Actions = []config.Action{
		{
			ID:     "demo",
			Kind:   config.ActionKindApp,
			Label:  "Demo",
			Target: ` "C:\Program Files\Demo\demo.exe" `,
		},
	}
	saved, err := app.updateConfigFromAdmin(&next)
	if err != nil {
		t.Fatalf("updateConfigFromAdmin: %v", err)
	}
	if saved.Actions[0].Target != `C:\Program Files\Demo\demo.exe` {
		t.Fatalf("target not unquoted: %q", saved.Actions[0].Target)
	}
	if saved.Actions[0].Icon != "deadbeef1234" {
		t.Fatalf("expected auto-extracted icon hash, got %q", saved.Actions[0].Icon)
	}

	// Retargeting should replace stale icon hash.
	retarget := saved.Clone()
	retarget.Actions[0].Target = `C:\Program Files\Next\next.exe`
	saved2, err := app.updateConfigFromAdmin(&retarget)
	if err != nil {
		t.Fatalf("updateConfigFromAdmin retarget: %v", err)
	}
	if saved2.Actions[0].Icon != "cafebabe5678" {
		t.Fatalf("expected refreshed icon hash on retarget, got %q", saved2.Actions[0].Icon)
	}
}

func TestNotificationCenterAPIAndClientReadClear(t *testing.T) {
	cfgDir := t.TempDir()
	icons, err := platform.NewIconCache(filepath.Join(cfgDir, "cache", "icons"))
	if err != nil {
		t.Fatalf("NewIconCache: %v", err)
	}
	app, err := New(Options{
		ConfigDir:  cfgDir,
		DisableUDP: true,
		Platform: &platform.Provider{
			Collector: stubTestCollector{},
			Launcher:  &stubTestLauncher{},
			System:    &stubTestSystem{vol: 50},
			Autostart: &stubTestAutostart{},
			Icons:     icons,
		},
		ConfigPatch: func(c *config.Config) {
			c.AdminAddr = "127.0.0.1:0"
			c.TLSAddr = "127.0.0.1:0"
			c.UDPPort = 0
			c.PingTarget = "off"
		},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := app.Start(context.Background(), true); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer app.Close()

	// Seed a paired device token directly in StateStore for client TLS endpoint verification.
	const rawTok = "test-notify-bearer-token"
	if err := app.state.UpsertDevice("dev-1", "LX04", rawTok, time.Now()); err != nil {
		t.Fatalf("UpsertDevice: %v", err)
	}

	httpClient := &http.Client{Timeout: 5 * time.Second}
	resp, err := httpClient.Post(
		app.AdminURL()+"/api/notify",
		"application/json",
		strings.NewReader(`{"id":"ci-1","title":"CI Passed","body":"All green","source":"GitHub","level":"info"}`),
	)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/notify: err=%v resp=%v", err, resp)
	}
	_ = resp.Body.Close()

	listResp, err := httpClient.Get(app.AdminURL() + "/api/console/notifications")
	if err != nil || listResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/console/notifications: err=%v resp=%v", err, listResp)
	}
	var listBody struct {
		Notifications []protocol.NotificationItem `json:"notifications"`
		UnreadCount   int                         `json:"unread_count"`
	}
	_ = json.NewDecoder(listResp.Body).Decode(&listBody)
	_ = listResp.Body.Close()
	if len(listBody.Notifications) != 1 || listBody.UnreadCount != 1 {
		t.Fatalf("unexpected notification list: %+v", listBody)
	}

	tlsClient := &http.Client{
		Timeout:   5 * time.Second,
		Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}},
	}
	readReq, _ := http.NewRequest(http.MethodPost, "https://"+app.TLSAddr()+"/api/v1/notifications/read", strings.NewReader(`{"id":"ci-1"}`))
	readReq.Header.Set("Authorization", "Bearer "+rawTok)
	readReq.Header.Set("Content-Type", "application/json")
	readResp, err := tlsClient.Do(readReq)
	if err != nil || readResp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/v1/notifications/read: err=%v resp=%v", err, readResp)
	}
	_ = readResp.Body.Close()
	if app.notifyStore.UnreadCount() != 0 {
		t.Fatalf("expected 0 unread after client mark-read, got %d", app.notifyStore.UnreadCount())
	}

	clearReq, _ := http.NewRequest(http.MethodPost, "https://"+app.TLSAddr()+"/api/v1/notifications/clear", strings.NewReader(`{}`))
	clearReq.Header.Set("Authorization", "Bearer "+rawTok)
	clearReq.Header.Set("Content-Type", "application/json")
	clearResp, err := tlsClient.Do(clearReq)
	if err != nil || clearResp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/v1/notifications/clear: err=%v resp=%v", err, clearResp)
	}
	_ = clearResp.Body.Close()
	if items, _ := app.notifyStore.Snapshot(10); len(items) != 0 {
		t.Fatalf("expected empty notifications after clear, got %+v", items)
	}
}

func TestNoteChecklistToggleEndpoint(t *testing.T) {
	cfgDir := t.TempDir()
	icons, err := platform.NewIconCache(filepath.Join(cfgDir, "icons"))
	if err != nil {
		t.Fatalf("NewIconCache: %v", err)
	}
	app, err := New(Options{
		ConfigDir: cfgDir,
		Platform: &platform.Provider{
			Collector: stubTestCollector{},
			Launcher:  &stubTestLauncher{},
			System:    &stubTestSystem{vol: 50},
			Autostart: &stubTestAutostart{},
			Icons:     icons,
		},
		ConfigPatch: func(c *config.Config) {
			c.AdminAddr = "127.0.0.1:0"
			c.TLSAddr = "127.0.0.1:0"
			c.UDPPort = 0
			c.PingTarget = "off"
		},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := app.Start(context.Background(), true); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer app.Close()

	const rawTok = "tok-note-toggle"
	if err := app.state.UpsertDevice("dev-note", "LX04", rawTok, time.Now()); err != nil {
		t.Fatalf("UpsertDevice: %v", err)
	}

	cfg := app.getConfig()
	cfg.Pages = []config.CanvasPage{{
		ID:    "desk",
		Title: "Desk",
		Cols:  12,
		Rows:  4,
		Cards: []config.CanvasCard{{
			ID:    "note-1",
			Type:  config.CanvasCardNote,
			X:     0,
			Y:     0,
			W:     6,
			H:     2,
			Title: "TODO",
			Body:  "- [ ] Ship v0.6.0\n- [x] Fix icons",
		}},
	}}
	if _, err := app.updateConfigFromAdmin(&cfg); err != nil {
		t.Fatalf("updateConfigFromAdmin: %v", err)
	}

	tlsClient := &http.Client{
		Timeout:   5 * time.Second,
		Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}},
	}
	req, _ := http.NewRequest(http.MethodPost, "https://"+app.TLSAddr()+"/api/v1/notes/toggle", strings.NewReader(`{"card_id":"note-1","line_index":0}`))
	req.Header.Set("Authorization", "Bearer "+rawTok)
	req.Header.Set("Content-Type", "application/json")
	resp, err := tlsClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/v1/notes/toggle: err=%v resp=%v", err, resp)
	}
	var out protocol.NoteToggleResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode note toggle resp: %v", err)
	}
	_ = resp.Body.Close()
	if !out.OK || !out.Checked || !strings.Contains(out.Body, "- [x] Ship v0.6.0") {
		t.Fatalf("unexpected toggle response: %+v", out)
	}
	reloaded := app.getConfig()
	if got := reloaded.Pages[0].Cards[0].Body; got != "- [x] Ship v0.6.0\n- [x] Fix icons" {
		t.Fatalf("expected persisted toggled body, got %q", got)
	}
}
