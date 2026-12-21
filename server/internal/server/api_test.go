package server

import (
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
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/aliaxy/ondee/server/internal/config"
	"github.com/aliaxy/ondee/server/internal/pairing"
	"github.com/aliaxy/ondee/server/internal/platform"
	"github.com/aliaxy/ondee/server/internal/protocol"
)

type stubTestCollector struct{}

func (stubTestCollector) Collect(context.Context) (platform.Snapshot, error) {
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

type stubTestLauncher struct {
	launched []string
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

func (l *stubTestLauncher) ExtractIcon(context.Context, string) (string, error) { return "", nil }

type stubTestAutostart struct{ enabled bool }

func (a *stubTestAutostart) Supported() bool        { return true }
func (a *stubTestAutostart) Enabled() (bool, error) { return a.enabled, nil }
func (a *stubTestAutostart) SetEnabled(v bool) error {
	a.enabled = v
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
	app, err := New(Options{
		ConfigDir:  cfgDir,
		DisableUDP: true,
		Platform: &platform.Provider{
			Collector: stubTestCollector{},
			Launcher:  launcher,
			Autostart: &stubTestAutostart{},
			Icons:     icons,
		},
		ConfigPatch: func(c *config.Config) {
			c.AdminAddr = "127.0.0.1:0"
			c.TLSAddr = "127.0.0.1:0"
			c.UDPPort = 0
			c.IntervalMS = 250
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

	// 7. Revoke device -> WS closes and token is rejected.
	revReq, _ := http.NewRequest(http.MethodDelete, app.AdminURL()+"/api/admin/devices/lx04-1", http.NoBody)
	revResp, err := adminClient.Do(revReq)
	if err != nil || revResp.StatusCode != http.StatusOK {
		t.Fatalf("DELETE device: err=%v status=%v", err, revResp)
	}
	_ = revResp.Body.Close()

	if _, _, err := wsConn.Read(ctx); err == nil {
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
