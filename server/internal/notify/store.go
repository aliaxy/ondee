// Package notify manages persistent Notification Center entries pushed via
// POST /api/notify (127.0.0.1 loopback) and read/cleared from connected panels.
package notify

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/aliaxy/ondee/server/internal/protocol"
)

const (
	// FileName is the persisted JSON file inside the server config directory,
	// intentionally isolated from state.json (which stores device token hashes).
	FileName = "notifications.json"
	// MaxItems bounds the in-memory and persisted ring buffer to keep memory flat.
	MaxItems = 30

	maxTitleRunes  = 120
	maxBodyRunes   = 400
	maxSourceRunes = 40
	maxIDRunes     = 64
)

// ErrInvalidNotification indicates a malformed POST /api/notify payload.
var ErrInvalidNotification = errors.New("invalid notification")

type persistedFile struct {
	Items []protocol.NotificationItem `json:"items"`
}

// Store holds recent notifications in reverse-chronological order with atomic
// persistence to notifications.json only when mutated (zero idle I/O).
type Store struct {
	dir      string
	onChange func()

	mu    sync.RWMutex
	items []protocol.NotificationItem
}

// LoadOrCreate opens or initializes notifications.json in dir.
func LoadOrCreate(dir string, onChange func()) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create notify dir: %w", err)
	}
	s := &Store{
		dir:      dir,
		onChange: onChange,
		items:    []protocol.NotificationItem{},
	}

	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("open notify dir: %w", err)
	}
	defer root.Close()

	data, err := root.ReadFile(FileName)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return s, nil
		}
		return nil, fmt.Errorf("read %s: %w", FileName, err)
	}

	var doc persistedFile
	if err := json.Unmarshal(data, &doc); err != nil {
		// Corrupt file should not prevent server boot; start cleanly.
		return s, nil
	}
	if len(doc.Items) > MaxItems {
		doc.Items = doc.Items[:MaxItems]
	}
	if doc.Items != nil {
		s.items = doc.Items
	}
	return s, nil
}

// Add inserts or updates a notification at the head of the feed and persists it.
func (s *Store) Add(req *protocol.NotifyRequest) (protocol.NotificationItem, error) {
	if req == nil {
		return protocol.NotificationItem{}, fmt.Errorf("%w: empty request", ErrInvalidNotification)
	}
	title := truncateRunes(strings.TrimSpace(req.Title), maxTitleRunes)
	if title == "" {
		return protocol.NotificationItem{}, fmt.Errorf("%w: title is required", ErrInvalidNotification)
	}
	body := truncateRunes(strings.TrimSpace(req.Body), maxBodyRunes)
	source := truncateRunes(strings.TrimSpace(req.Source), maxSourceRunes)
	level := normalizeLevel(req.Level)
	id := truncateRunes(strings.TrimSpace(req.ID), maxIDRunes)
	if id == "" {
		id = randomID()
	}

	item := protocol.NotificationItem{
		ID:     id,
		Title:  title,
		Body:   body,
		Source: source,
		Level:  level,
		TS:     time.Now().Unix(),
		Read:   false,
	}

	s.mu.Lock()
	if idx := slices.IndexFunc(s.items, func(it protocol.NotificationItem) bool {
		return it.ID == id
	}); idx >= 0 {
		s.items = slices.Delete(s.items, idx, idx+1)
	}
	s.items = append([]protocol.NotificationItem{item}, s.items...)
	if len(s.items) > MaxItems {
		s.items = s.items[:MaxItems]
	}
	saveErr := s.saveLocked()
	s.mu.Unlock()

	if saveErr != nil {
		return protocol.NotificationItem{}, saveErr
	}
	s.notifyChange()
	return item, nil
}

// MarkRead marks a single notification (or all notifications when all is true) as read.
// Returns true if any item changed state.
func (s *Store) MarkRead(id string, all bool) (bool, error) {
	id = strings.TrimSpace(id)
	s.mu.Lock()
	changed := false
	for i := range s.items {
		if all || (id != "" && s.items[i].ID == id) {
			if !s.items[i].Read {
				s.items[i].Read = true
				changed = true
			}
		}
	}
	var saveErr error
	if changed {
		saveErr = s.saveLocked()
	}
	s.mu.Unlock()

	if saveErr != nil {
		return false, saveErr
	}
	if changed {
		s.notifyChange()
	}
	return changed, nil
}

// Clear removes a single notification when id is non-empty, or removes all items when id is empty.
func (s *Store) Clear(id string) (bool, error) {
	id = strings.TrimSpace(id)
	s.mu.Lock()
	changed := false
	if id == "" {
		if len(s.items) > 0 {
			s.items = []protocol.NotificationItem{}
			changed = true
		}
	} else if idx := slices.IndexFunc(s.items, func(it protocol.NotificationItem) bool {
		return it.ID == id
	}); idx >= 0 {
		s.items = slices.Delete(s.items, idx, idx+1)
		changed = true
	}
	var saveErr error
	if changed {
		saveErr = s.saveLocked()
	}
	s.mu.Unlock()

	if saveErr != nil {
		return false, saveErr
	}
	if changed {
		s.notifyChange()
	}
	return changed, nil
}

// Snapshot returns up to limit newest notifications and the total unread count.
func (s *Store) Snapshot(limit int) ([]protocol.NotificationItem, int) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	unread := 0
	for i := range s.items {
		if !s.items[i].Read {
			unread++
		}
	}
	if len(s.items) == 0 {
		return []protocol.NotificationItem{}, 0
	}
	n := len(s.items)
	if limit > 0 && limit < n {
		n = limit
	}
	out := make([]protocol.NotificationItem, n)
	copy(out, s.items[:n])
	return out, unread
}

// UnreadCount returns the number of unread notifications.
func (s *Store) UnreadCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	unread := 0
	for i := range s.items {
		if !s.items[i].Read {
			unread++
		}
	}
	return unread
}

func (s *Store) saveLocked() error {
	payload, err := json.MarshalIndent(persistedFile{Items: s.items}, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal %s: %w", FileName, err)
	}
	payload = append(payload, '\n')

	tmp, err := os.CreateTemp(s.dir, FileName+".tmp-*")
	if err != nil {
		return fmt.Errorf("create temp %s: %w", FileName, err)
	}
	tmpPath := tmp.Name()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return fmt.Errorf("chmod temp %s: %w", FileName, err)
	}
	if _, err := tmp.Write(payload); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return fmt.Errorf("write temp %s: %w", FileName, err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("close temp %s: %w", FileName, err)
	}
	if err := os.Rename(tmpPath, filepath.Join(s.dir, FileName)); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("rename %s: %w", FileName, err)
	}
	return nil
}

func (s *Store) notifyChange() {
	if s.onChange != nil {
		s.onChange()
	}
}

func normalizeLevel(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case protocol.NotifyLevelWarn, "warning":
		return protocol.NotifyLevelWarn
	case protocol.NotifyLevelCrit, "critical", "error":
		return protocol.NotifyLevelCrit
	default:
		return protocol.NotifyLevelInfo
	}
}

func truncateRunes(s string, maxLen int) string {
	if maxLen <= 0 || utf8.RuneCountInString(s) <= maxLen {
		return s
	}
	r := []rune(s)
	return string(r[:maxLen])
}

func randomID() string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("n%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}
