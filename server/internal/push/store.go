// Package push manages ephemeral custom widgets published via the loopback
// Push API (POST/DELETE /api/push/{id}) without spawning idle background loops.
package push

import (
	"cmp"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sync"
	"time"

	"github.com/aliaxy/ondee/server/internal/protocol"
)

var (
	// ErrInvalidID indicates a disallowed or malformed pushed widget ID.
	ErrInvalidID = errors.New("invalid push widget id")
	// ErrReservedID indicates an attempt to overwrite a built-in telemetry widget ID.
	ErrReservedID = errors.New("reserved built-in widget id")
	// ErrNotFound indicates no pushed widget exists for the given ID.
	ErrNotFound = errors.New("pushed widget not found")

	validIDPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`)
)

type entry struct {
	widget    protocol.Widget
	gen       uint64
	timer     *time.Timer
	updatedAt time.Time
	expiresAt *time.Time
	ttlSec    int
}

// EntryInfo exposes one active pushed widget with timing metadata for the Web Console.
type EntryInfo struct {
	ID          string          `json:"id"`
	Widget      protocol.Widget `json:"widget"`
	UpdatedAt   int64           `json:"updated_at"`
	ExpiresAt   *int64          `json:"expires_at,omitempty"`
	TTLSec      int             `json:"ttl_sec,omitempty"`
	RemainingMS *int64          `json:"remaining_ms,omitempty"`
}

// Store holds active custom widgets pushed by local integrations.
type Store struct {
	onChange func()

	mu      sync.Mutex
	nextGen uint64
	items   map[string]*entry
}

// NewStore creates an empty push widget store.
func NewStore(onChange func()) *Store {
	return &Store{
		onChange: onChange,
		items:    make(map[string]*entry),
	}
}

// Upsert validates and stores a custom widget under id with an optional TTL.
func (s *Store) Upsert(id string, w *protocol.Widget, ttl time.Duration) error {
	if err := validateID(id); err != nil {
		return err
	}
	cp := *w
	cp.ID = id
	if err := cp.Validate(); err != nil {
		return err
	}

	s.mu.Lock()
	if old, ok := s.items[id]; ok && old.timer != nil {
		old.timer.Stop()
	}
	s.nextGen++
	gen := s.nextGen
	now := time.Now()
	e := &entry{
		widget:    cp,
		gen:       gen,
		updatedAt: now,
	}
	if ttl > 0 {
		exp := now.Add(ttl)
		e.expiresAt = &exp
		e.ttlSec = int(ttl / time.Second)
		e.timer = time.AfterFunc(ttl, func() {
			s.expire(id, gen)
		})
	}
	s.items[id] = e
	s.mu.Unlock()

	s.notifyChange()
	return nil
}

// Delete removes the pushed widget with id.
func (s *Store) Delete(id string) error {
	if err := validateID(id); err != nil {
		return err
	}

	s.mu.Lock()
	old, ok := s.items[id]
	if !ok {
		s.mu.Unlock()
		return ErrNotFound
	}
	if old.timer != nil {
		old.timer.Stop()
	}
	delete(s.items, id)
	s.mu.Unlock()

	s.notifyChange()
	return nil
}

// Snapshot returns all active pushed widgets ordered deterministically by ID.
func (s *Store) Snapshot() []protocol.Widget {
	s.mu.Lock()
	if len(s.items) == 0 {
		s.mu.Unlock()
		return nil
	}
	out := make([]protocol.Widget, 0, len(s.items))
	for _, e := range s.items {
		out = append(out, e.widget)
	}
	s.mu.Unlock()

	slices.SortFunc(out, func(a, b protocol.Widget) int {
		return cmp.Compare(a.ID, b.ID)
	})
	return out
}

// List returns all active pushed widgets with updated/expiry metadata ordered by ID.
func (s *Store) List() []EntryInfo {
	now := time.Now()
	s.mu.Lock()
	if len(s.items) == 0 {
		s.mu.Unlock()
		return []EntryInfo{}
	}
	out := make([]EntryInfo, 0, len(s.items))
	for id, e := range s.items {
		info := EntryInfo{
			ID:        id,
			Widget:    e.widget,
			UpdatedAt: e.updatedAt.Unix(),
			TTLSec:    e.ttlSec,
		}
		if e.expiresAt != nil {
			expUnix := e.expiresAt.Unix()
			info.ExpiresAt = &expUnix
			rem := max(e.expiresAt.Sub(now).Milliseconds(), int64(0))
			info.RemainingMS = &rem
		}
		out = append(out, info)
	}
	s.mu.Unlock()

	slices.SortFunc(out, func(a, b EntryInfo) int {
		return cmp.Compare(a.ID, b.ID)
	})
	return out
}

// Close cancels all active TTL timers and clears the store.
func (s *Store) Close() {
	s.mu.Lock()
	for id, e := range s.items {
		if e.timer != nil {
			e.timer.Stop()
		}
		delete(s.items, id)
	}
	s.mu.Unlock()
}

func (s *Store) expire(id string, gen uint64) {
	s.mu.Lock()
	cur, ok := s.items[id]
	if !ok || cur.gen != gen {
		s.mu.Unlock()
		return
	}
	delete(s.items, id)
	s.mu.Unlock()

	s.notifyChange()
}

func (s *Store) notifyChange() {
	if s.onChange != nil {
		s.onChange()
	}
}

func validateID(id string) error {
	if !validIDPattern.MatchString(id) {
		return fmt.Errorf("%w: %q", ErrInvalidID, id)
	}
	switch id {
	case "cpu", "gpu", "ram", "net":
		return fmt.Errorf("%w: %q", ErrReservedID, id)
	}
	return nil
}
