package hub

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/aliaxy/ondee/server/internal/config"
	"github.com/aliaxy/ondee/server/internal/platform"
	"github.com/aliaxy/ondee/server/internal/protocol"
	"github.com/aliaxy/ondee/server/internal/push"
)

type fakeCollector struct {
	mu     sync.Mutex
	snap   platform.Snapshot
	calls  atomic.Int64
	resets atomic.Int64
}

func (f *fakeCollector) Collect(context.Context) (platform.Snapshot, error) {
	f.calls.Add(1)
	f.mu.Lock()
	s := f.snap
	f.mu.Unlock()
	return s, nil
}

func (f *fakeCollector) Reset() {
	f.resets.Add(1)
}

func TestHubZeroPollPageAwareDiffAndHotReload(t *testing.T) {
	cfg := config.Default()
	cfg.IntervalMS = 250
	fc := &fakeCollector{
		snap: platform.Snapshot{
			CPUPercent:   33.8,
			RAMUsedGB:    12.4,
			RAMTotalGB:   32.0,
			RAMPercent:   38.7,
			NetRxBytesPS: 2048,
			NetTxBytesPS: 512,
		},
	}

	var h *Hub
	pStore := push.NewStore(func() {
		if h != nil {
			h.NotifyPushChanged()
		}
	})
	defer pStore.Close()

	h = New("host-1", &cfg, fc, pStore, nil, nil, nil)
	defer h.Close()

	// 1. Zero clients -> strictly zero collector calls.
	time.Sleep(150 * time.Millisecond)
	if got := fc.calls.Load(); got != 0 {
		t.Fatalf("expected 0 collector calls when idle, got %d", got)
	}

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		h.ServeClient(r.Context(), conn, "dev-1")
	}))
	defer ts.Close()

	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http")
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	conn, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		t.Fatalf("Dial ws: %v", err)
	}
	defer conn.Close(websocket.StatusNormalClosure, "")

	msgCh := make(chan map[string]any, 16)
	readErrCh := make(chan error, 1)
	go func() {
		for {
			_, raw, readErr := conn.Read(ctx)
			if readErr != nil {
				readErrCh <- readErr
				return
			}
			var m map[string]any
			if unmarshalErr := json.Unmarshal(raw, &m); unmarshalErr != nil {
				readErrCh <- unmarshalErr
				return
			}
			msgCh <- m
		}
	}()

	readMsg := func() map[string]any {
		t.Helper()
		select {
		case m := <-msgCh:
			return m
		case err := <-readErrCh:
			t.Fatalf("conn.Read failed: %v", err)
			return nil
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for ws message")
			return nil
		}
	}

	// Expect initial layout then initial frame.
	m1 := readMsg()
	if m1["type"] != "layout" {
		t.Fatalf("expected layout first, got %v", m1)
	}
	m2 := readMsg()
	if m2["type"] != "frame" {
		t.Fatalf("expected frame second, got %v", m2)
	}

	// Diff-only check: wait >2 intervals with unchanged snapshot -> must NOT receive duplicate frame.
	select {
	case extra := <-msgCh:
		t.Fatalf("expected diff-only suppression, but received extra frame: %v", extra)
	case err := <-readErrCh:
		t.Fatalf("unexpected ws close during diff check: %v", err)
	case <-time.After(600 * time.Millisecond):
	}

	// Push widget change -> must emit updated frame immediately.
	if err := pStore.Upsert("weather", &protocol.Widget{
		Kind: protocol.WidgetKindText, Label: "Weather", Body: "22°C Clear",
	}, 0); err != nil {
		t.Fatalf("push Upsert: %v", err)
	}
	m3 := readMsg()
	if m3["type"] != "frame" {
		t.Fatalf("expected frame after push upsert, got %v", m3)
	}

	// Heartbeat ping -> pong.
	if err := conn.Write(ctx, websocket.MessageText, []byte(`{"type":"ping"}`)); err != nil {
		t.Fatalf("write ping: %v", err)
	}
	m4 := readMsg()
	if m4["type"] != "pong" {
		t.Fatalf("expected pong, got %v", m4)
	}

	// Switch client page to launcher -> collector must pause!
	if err := conn.Write(ctx, websocket.MessageText, []byte(`{"type":"client.state","page":"launcher"}`)); err != nil {
		t.Fatalf("write client.state: %v", err)
	}
	time.Sleep(150 * time.Millisecond)
	callsAfterPause := fc.calls.Load()
	time.Sleep(600 * time.Millisecond)
	if after := fc.calls.Load(); after != callsAfterPause {
		t.Fatalf("collector kept polling while client on launcher: before=%d after=%d", callsAfterPause, after)
	}

	// Hot reload config -> client receives layout rev 2 even while on launcher.
	updated := cfg.Clone()
	updated.HostName = "HOT-RELOADED"
	h.UpdateConfig(&updated)
	m5 := readMsg()
	if m5["type"] != "layout" || m5["rev"] != float64(2) {
		t.Fatalf("expected layout rev 2 after UpdateConfig, got %v", m5)
	}

	// Disconnect device via revoke -> WS closes.
	h.DisconnectDevice("dev-1")
	select {
	case err := <-readErrCh:
		if err == nil {
			t.Fatal("expected non-nil error after DisconnectDevice")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("expected WS connection to close after DisconnectDevice")
	}
}
