package pairing

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/aliaxy/ondee/server/internal/config"
	"github.com/aliaxy/ondee/server/internal/protocol"
)

func TestDeriveCodeDeterministic(t *testing.T) {
	const (
		fp          = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
		clientNonce = "Y2xpZW50LW5vbmNlLTE2Yg"
		serverNonce = "c2VydmVyLW5vbmNlLTE2Yg"
	)
	sum := sha256.Sum256([]byte(fp + "|" + clientNonce + "|" + serverNonce))
	want := fmt.Sprintf("%06d", binary.BigEndian.Uint32(sum[:4])%1_000_000)

	got := DeriveCode(fp, clientNonce, serverNonce)
	if got != want || len(got) != 6 {
		t.Fatalf("DeriveCode mismatch: got %q want %q", got, want)
	}
}

func TestPairingApproveSingleUseAndReject(t *testing.T) {
	state, err := config.LoadOrCreateState(t.TempDir())
	if err != nil {
		t.Fatalf("LoadOrCreateState: %v", err)
	}

	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	changes := 0
	mgr := NewManager("fp-hex", state, func() string { return "ALIAXY-MAC" }, func() { changes++ })
	mgr.nowFn = func() time.Time { return now }

	resp, err := mgr.CreateRequest(protocol.PairRequest{
		DeviceID:    "dev-lx04",
		DeviceName:  "Xiaomi LX04",
		ClientNonce: "client-nonce-1234",
	})
	if err != nil {
		t.Fatalf("CreateRequest: %v", err)
	}

	pending := mgr.ListPending()
	if len(pending) != 1 || pending[0].RequestID != resp.RequestID {
		t.Fatalf("unexpected pending list: %+v", pending)
	}
	wantCode := DeriveCode("fp-hex", "client-nonce-1234", resp.ServerNonce)
	if pending[0].Code != wantCode {
		t.Fatalf("code mismatch: got %q want %q", pending[0].Code, wantCode)
	}

	if st := mgr.PollStatus(resp.RequestID); st.Status != protocol.PairStatusPending {
		t.Fatalf("expected pending, got %+v", st)
	}

	if err := mgr.Approve(resp.RequestID); err != nil {
		t.Fatalf("Approve: %v", err)
	}

	approved := mgr.PollStatus(resp.RequestID)
	if approved.Status != protocol.PairStatusApproved || approved.Token == "" || approved.HostName != "ALIAXY-MAC" {
		t.Fatalf("unexpected approved response: %+v", approved)
	}

	// Token must verify in StateStore.
	if dev, ok := state.VerifyToken(approved.Token); !ok || dev.DeviceID != "dev-lx04" {
		t.Fatalf("approved token failed StateStore verification: ok=%v dev=%+v", ok, dev)
	}

	// Second poll must not return token again (single-use).
	replay := mgr.PollStatus(resp.RequestID)
	if replay.Status != protocol.PairStatusExpired || replay.Token != "" {
		t.Fatalf("expected replay poll to be expired with no token, got %+v", replay)
	}

	// Reject flow.
	resp2, err := mgr.CreateRequest(protocol.PairRequest{
		DeviceID:    "dev-other",
		DeviceName:  "Phone",
		ClientNonce: "other-nonce-1234",
	})
	if err != nil {
		t.Fatalf("CreateRequest(2): %v", err)
	}
	if err := mgr.Reject(resp2.RequestID); err != nil {
		t.Fatalf("Reject: %v", err)
	}
	if st := mgr.PollStatus(resp2.RequestID); st.Status != protocol.PairStatusRejected {
		t.Fatalf("expected rejected, got %+v", st)
	}

	// Expiration flow.
	resp3, err := mgr.CreateRequest(protocol.PairRequest{
		DeviceID:    "dev-exp",
		DeviceName:  "Tablet",
		ClientNonce: "exp-nonce-123456",
	})
	if err != nil {
		t.Fatalf("CreateRequest(3): %v", err)
	}
	now = now.Add(SessionTTL + time.Second)
	if st := mgr.PollStatus(resp3.RequestID); st.Status != protocol.PairStatusExpired {
		t.Fatalf("expected expired after TTL, got %+v", st)
	}
	if err := mgr.Approve(resp3.RequestID); !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("expected ErrSessionNotFound for expired approve, got %v", err)
	}
	if changes == 0 {
		t.Fatal("expected onChange notifications")
	}
}
