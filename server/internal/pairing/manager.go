// Package pairing implements camera-free, MITM-safe 6-digit pairing sessions
// with lazy expiration (zero idle goroutines) and single-use bearer token handoff.
package pairing

import (
	"cmp"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/aliaxy/ondee/server/internal/config"
	"github.com/aliaxy/ondee/server/internal/protocol"
)

const (
	// SessionTTL is how long a pairing request remains valid before expiring.
	SessionTTL = 120 * time.Second

	maxPendingSessions = 16
	nonceBytes         = 16
	tokenBytes         = 32
)

var (
	// ErrInvalidRequest indicates missing or malformed pairing request fields.
	ErrInvalidRequest = errors.New("invalid pairing request")
	// ErrTooManyPending indicates too many concurrent pending pairing requests.
	ErrTooManyPending = errors.New("too many pending pairing requests")
	// ErrSessionNotFound indicates the request_id does not exist or has expired.
	ErrSessionNotFound = errors.New("pairing session not found or expired")
	// ErrSessionNotPending indicates an approve/reject attempt on a finalized session.
	ErrSessionNotPending = errors.New("pairing session is no longer pending")
)

// PendingView describes a pending pairing request shown in the Admin UI.
type PendingView struct {
	RequestID  string    `json:"request_id"`
	DeviceID   string    `json:"device_id"`
	DeviceName string    `json:"device_name"`
	Code       string    `json:"code"`
	CreatedAt  time.Time `json:"created_at"`
	ExpiresAt  time.Time `json:"expires_at"`
}

type session struct {
	requestID   string
	deviceID    string
	deviceName  string
	clientNonce string
	serverNonce string
	code        string
	status      string
	token       string
	createdAt   time.Time
	expiresAt   time.Time
}

// Manager coordinates pairing requests, 6-digit code derivation, and token issuance.
type Manager struct {
	fingerprint string
	state       *config.StateStore
	hostNameFn  func() string
	onChange    func()
	nowFn       func() time.Time

	mu       sync.Mutex
	sessions map[string]*session
}

// NewManager creates a Manager bound to the server's TLS fingerprint and StateStore.
func NewManager(
	fingerprint string,
	state *config.StateStore,
	hostNameFn func() string,
	onChange func(),
) *Manager {
	return &Manager{
		fingerprint: fingerprint,
		state:       state,
		hostNameFn:  hostNameFn,
		onChange:    onChange,
		nowFn:       time.Now,
		sessions:    make(map[string]*session),
	}
}

// DeriveCode computes the 6-digit confirmation code specified in PROTOCOL.md §3.
func DeriveCode(fp, clientNonce, serverNonce string) string {
	sum := sha256.Sum256([]byte(fp + "|" + clientNonce + "|" + serverNonce))
	num := binary.BigEndian.Uint32(sum[:4]) % 1_000_000
	return fmt.Sprintf("%06d", num)
}

// CreateRequest registers a new pending pairing session with a 120-second TTL.
func (m *Manager) CreateRequest(req protocol.PairRequest) (protocol.PairResponse, error) {
	deviceID := strings.TrimSpace(req.DeviceID)
	deviceName := strings.TrimSpace(req.DeviceName)
	clientNonce := strings.TrimSpace(req.ClientNonce)
	if deviceID == "" || deviceName == "" || len(clientNonce) < 8 || len(clientNonce) > 128 {
		return protocol.PairResponse{}, ErrInvalidRequest
	}

	reqID, err := config.NewUUIDv4()
	if err != nil {
		return protocol.PairResponse{}, err
	}
	serverNonce, err := randomBase64URL(nonceBytes)
	if err != nil {
		return protocol.PairResponse{}, err
	}

	now := m.nowFn().UTC()
	code := DeriveCode(m.fingerprint, clientNonce, serverNonce)

	m.mu.Lock()
	m.evictExpiredLocked(now)
	if len(m.sessions) >= maxPendingSessions {
		m.mu.Unlock()
		return protocol.PairResponse{}, ErrTooManyPending
	}
	m.sessions[reqID] = &session{
		requestID:   reqID,
		deviceID:    deviceID,
		deviceName:  deviceName,
		clientNonce: clientNonce,
		serverNonce: serverNonce,
		code:        code,
		status:      protocol.PairStatusPending,
		createdAt:   now,
		expiresAt:   now.Add(SessionTTL),
	}
	m.mu.Unlock()

	m.notifyChange()
	return protocol.PairResponse{
		RequestID:   reqID,
		ServerNonce: serverNonce,
	}, nil
}

// ListPending returns all active pending pairing requests ordered oldest first.
func (m *Manager) ListPending() []PendingView {
	now := m.nowFn().UTC()

	m.mu.Lock()
	m.evictExpiredLocked(now)
	out := make([]PendingView, 0, len(m.sessions))
	for _, s := range m.sessions {
		if s.status != protocol.PairStatusPending {
			continue
		}
		out = append(out, PendingView{
			RequestID:  s.requestID,
			DeviceID:   s.deviceID,
			DeviceName: s.deviceName,
			Code:       s.code,
			CreatedAt:  s.createdAt,
			ExpiresAt:  s.expiresAt,
		})
	}
	m.mu.Unlock()

	slices.SortFunc(out, func(a, b PendingView) int {
		if c := a.CreatedAt.Compare(b.CreatedAt); c != 0 {
			return c
		}
		return cmp.Compare(a.RequestID, b.RequestID)
	})
	return out
}

// Approve approves a pending pairing request, persists the hashed bearer token,
// and stages the raw token for single-use delivery via PollStatus.
func (m *Manager) Approve(requestID string) error {
	now := m.nowFn().UTC()

	m.mu.Lock()
	m.evictExpiredLocked(now)
	s, ok := m.sessions[requestID]
	if !ok {
		m.mu.Unlock()
		return ErrSessionNotFound
	}
	if s.status != protocol.PairStatusPending {
		m.mu.Unlock()
		return ErrSessionNotPending
	}
	rawToken, err := randomBase64URL(tokenBytes)
	if err != nil {
		m.mu.Unlock()
		return err
	}
	deviceID := s.deviceID
	deviceName := s.deviceName
	m.mu.Unlock()

	if err := m.state.UpsertDevice(deviceID, deviceName, rawToken, now); err != nil {
		return err
	}

	m.mu.Lock()
	if cur, exists := m.sessions[requestID]; exists && cur.status == protocol.PairStatusPending {
		cur.status = protocol.PairStatusApproved
		cur.token = rawToken
	}
	m.mu.Unlock()

	m.notifyChange()
	return nil
}

// Reject marks a pending pairing request as rejected.
func (m *Manager) Reject(requestID string) error {
	now := m.nowFn().UTC()

	m.mu.Lock()
	m.evictExpiredLocked(now)
	s, ok := m.sessions[requestID]
	if !ok {
		m.mu.Unlock()
		return ErrSessionNotFound
	}
	if s.status != protocol.PairStatusPending {
		m.mu.Unlock()
		return ErrSessionNotPending
	}
	s.status = protocol.PairStatusRejected
	m.mu.Unlock()

	m.notifyChange()
	return nil
}

// PollStatus returns the current pairing status for requestID. When approved,
// the single-use bearer token is returned once and the session is consumed.
func (m *Manager) PollStatus(requestID string) protocol.PairStatusResponse {
	now := m.nowFn().UTC()

	m.mu.Lock()
	m.evictExpiredLocked(now)
	s, ok := m.sessions[requestID]
	if !ok {
		m.mu.Unlock()
		return protocol.PairStatusResponse{Status: protocol.PairStatusExpired}
	}

	switch s.status {
	case protocol.PairStatusPending:
		m.mu.Unlock()
		return protocol.PairStatusResponse{Status: protocol.PairStatusPending}
	case protocol.PairStatusApproved:
		token := s.token
		delete(m.sessions, requestID)
		m.mu.Unlock()
		hostName := ""
		if m.hostNameFn != nil {
			hostName = m.hostNameFn()
		}
		return protocol.PairStatusResponse{
			Status:   protocol.PairStatusApproved,
			HostID:   m.state.HostID(),
			HostName: hostName,
			OS:       runtime.GOOS,
			Token:    token,
		}
	case protocol.PairStatusRejected:
		delete(m.sessions, requestID)
		m.mu.Unlock()
		return protocol.PairStatusResponse{Status: protocol.PairStatusRejected}
	default:
		delete(m.sessions, requestID)
		m.mu.Unlock()
		return protocol.PairStatusResponse{Status: protocol.PairStatusExpired}
	}
}

func (m *Manager) evictExpiredLocked(now time.Time) {
	for id, s := range m.sessions {
		if !now.Before(s.expiresAt) {
			delete(m.sessions, id)
		}
	}
}

func (m *Manager) notifyChange() {
	if m.onChange != nil {
		m.onChange()
	}
}

func randomBase64URL(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("read random bytes: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
