package discovery

import (
	"context"
	"encoding/json"
	"net"
	"runtime"
	"testing"
	"time"

	"github.com/aliaxy/ondee/server/internal/protocol"
)

func TestPassiveUDPProbeResponse(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	srv := NewServer("127.0.0.1:0", "host-uuid-1", "deadbeef", 9091, func() string { return "TEST-MAC" }, nil)
	pc, err := srv.Listen(ctx)
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}

	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.Serve(ctx, pc)
	}()

	conn, err := net.Dial("udp4", pc.LocalAddr().String())
	if err != nil {
		t.Fatalf("Dial udp4: %v", err)
	}
	defer conn.Close()

	// Send garbage first to verify server ignores malformed packets cleanly.
	_, _ = conn.Write([]byte("not-json"))

	// Send valid discovery probe.
	probe, _ := json.Marshal(protocol.DiscoverMessage{Type: "ondee.discover", V: 1})
	if _, err := conn.Write(probe); err != nil {
		t.Fatalf("Write probe: %v", err)
	}

	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 512)
	n, err := conn.Read(buf)
	if err != nil {
		t.Fatalf("Read announce: %v", err)
	}

	var ann protocol.AnnounceMessage
	if err := json.Unmarshal(buf[:n], &ann); err != nil {
		t.Fatalf("Unmarshal announce: %v", err)
	}
	if ann.Type != "ondee.announce" || ann.V != 1 || ann.HostID != "host-uuid-1" ||
		ann.Name != "TEST-MAC" || ann.OS != runtime.GOOS || ann.Port != 9091 || ann.FP != "deadbeef" {
		t.Fatalf("unexpected announce: %+v", ann)
	}

	cancel()
	if err := <-errCh; err != nil {
		t.Fatalf("Serve returned error: %v", err)
	}
}
