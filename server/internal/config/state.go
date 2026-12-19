package config

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"sync"
	"time"
)

// ErrDeviceNotFound indicates that no paired device matches the given ID.
var ErrDeviceNotFound = errors.New("device not found")

// PairedDevice stores metadata and the SHA-256 bearer token hash for an approved client.
type PairedDevice struct {
	DeviceID   string    `json:"device_id"`
	DeviceName string    `json:"device_name"`
	TokenHash  string    `json:"token_hash"`
	PairedAt   time.Time `json:"paired_at"`
	LastSeen   time.Time `json:"last_seen"`
}

// PublicDevice is the credential-free view of a PairedDevice exposed to the Admin UI.
type PublicDevice struct {
	DeviceID   string    `json:"device_id"`
	DeviceName string    `json:"device_name"`
	PairedAt   time.Time `json:"paired_at"`
	LastSeen   time.Time `json:"last_seen"`
}

type runtimeState struct {
	HostID  string         `json:"host_id"`
	Devices []PairedDevice `json:"devices"`
}

// StateStore persists machine-managed server identity and paired devices in state.json.
type StateStore struct {
	mu    sync.RWMutex
	dir   string
	state runtimeState
}

// LoadOrCreateState loads state.json from dir or initializes a new host_id if absent.
func LoadOrCreateState(dir string) (*StateStore, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create state dir: %w", err)
	}
	s := &StateStore{dir: dir}
	data, err := readFileInDir(dir, StateFileName)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("read %s: %w", StateFileName, err)
		}
		hostID, idErr := NewUUIDv4()
		if idErr != nil {
			return nil, idErr
		}
		s.state = runtimeState{
			HostID:  hostID,
			Devices: []PairedDevice{},
		}
		if saveErr := s.saveLocked(); saveErr != nil {
			return nil, saveErr
		}
		return s, nil
	}
	if err := json.Unmarshal(data, &s.state); err != nil {
		return nil, fmt.Errorf("parse %s: %w", StateFileName, err)
	}
	changed := false
	if s.state.HostID == "" {
		hostID, idErr := NewUUIDv4()
		if idErr != nil {
			return nil, idErr
		}
		s.state.HostID = hostID
		changed = true
	}
	if s.state.Devices == nil {
		s.state.Devices = []PairedDevice{}
	}
	if changed {
		if saveErr := s.saveLocked(); saveErr != nil {
			return nil, saveErr
		}
	}
	return s, nil
}

// HostID returns the stable UUIDv4 identifying this host.
func (s *StateStore) HostID() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state.HostID
}

// UpsertDevice adds or replaces a paired device entry with the hashed bearer token.
func (s *StateStore) UpsertDevice(deviceID, deviceName, rawToken string, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	hash := hashToken(rawToken)
	entry := PairedDevice{
		DeviceID:   deviceID,
		DeviceName: deviceName,
		TokenHash:  hash,
		PairedAt:   now.UTC(),
		LastSeen:   now.UTC(),
	}

	replaced := false
	for i := range s.state.Devices {
		if s.state.Devices[i].DeviceID == deviceID {
			s.state.Devices[i] = entry
			replaced = true
			break
		}
	}
	if !replaced {
		s.state.Devices = append(s.state.Devices, entry)
	}
	return s.saveLocked()
}

// VerifyToken checks rawToken against stored device token hashes in constant time.
func (s *StateStore) VerifyToken(rawToken string) (PublicDevice, bool) {
	if rawToken == "" {
		return PublicDevice{}, false
	}
	want := []byte(hashToken(rawToken))

	s.mu.RLock()
	defer s.mu.RUnlock()
	for i := range s.state.Devices {
		d := &s.state.Devices[i]
		if subtle.ConstantTimeCompare([]byte(d.TokenHash), want) == 1 {
			return PublicDevice{
				DeviceID:   d.DeviceID,
				DeviceName: d.DeviceName,
				PairedAt:   d.PairedAt,
				LastSeen:   d.LastSeen,
			}, true
		}
	}
	return PublicDevice{}, false
}

// TouchLastSeen updates LastSeen in memory and persists it only if stale by >= 1 minute.
func (s *StateStore) TouchLastSeen(deviceID string, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.state.Devices {
		if s.state.Devices[i].DeviceID == deviceID {
			if now.Sub(s.state.Devices[i].LastSeen) >= time.Minute {
				s.state.Devices[i].LastSeen = now.UTC()
				_ = s.saveLocked()
			}
			return
		}
	}
}

// RevokeDevice removes the paired device with deviceID and persists state.json.
func (s *StateStore) RevokeDevice(deviceID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	idx := slices.IndexFunc(s.state.Devices, func(d PairedDevice) bool {
		return d.DeviceID == deviceID
	})
	if idx < 0 {
		return ErrDeviceNotFound
	}
	s.state.Devices = slices.Delete(s.state.Devices, idx, idx+1)
	return s.saveLocked()
}

// ListDevices returns credential-free metadata for all paired devices.
func (s *StateStore) ListDevices() []PublicDevice {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]PublicDevice, len(s.state.Devices))
	for i := range s.state.Devices {
		d := &s.state.Devices[i]
		out[i] = PublicDevice{
			DeviceID:   d.DeviceID,
			DeviceName: d.DeviceName,
			PairedAt:   d.PairedAt,
			LastSeen:   d.LastSeen,
		}
	}
	return out
}

func (s *StateStore) saveLocked() error {
	data, err := json.MarshalIndent(&s.state, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal %s: %w", StateFileName, err)
	}
	data = append(data, '\n')
	return writeFileAtomic(s.dir, StateFileName, data, 0o600)
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
