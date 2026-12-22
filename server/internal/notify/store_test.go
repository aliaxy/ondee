package notify

import (
	"fmt"
	"sync/atomic"
	"testing"

	"github.com/aliaxy/ondee/server/internal/protocol"
)

func TestStoreAddPersistReadClearAndRingCap(t *testing.T) {
	dir := t.TempDir()
	var changes atomic.Int32
	s, err := LoadOrCreate(dir, func() { changes.Add(1) })
	if err != nil {
		t.Fatalf("LoadOrCreate: %v", err)
	}

	if _, err := s.Add(&protocol.NotifyRequest{Title: "   "}); err == nil {
		t.Fatal("expected blank title to fail")
	}

	item1, err := s.Add(&protocol.NotifyRequest{
		Title:  "Build Finished",
		Body:   "All 5 CI jobs passed",
		Source: "GitHub",
		Level:  "info",
	})
	if err != nil {
		t.Fatalf("Add 1: %v", err)
	}
	item2, err := s.Add(&protocol.NotifyRequest{
		ID:     "disk-warn",
		Title:  "Disk Space Low",
		Body:   "C: is at 92%",
		Source: "Monitor",
		Level:  "warning",
	})
	if err != nil {
		t.Fatalf("Add 2: %v", err)
	}
	if item2.Level != protocol.NotifyLevelWarn {
		t.Fatalf("expected normalized warn level, got %q", item2.Level)
	}

	// Order is reverse-chronological (newest first).
	items, unread := s.Snapshot(10)
	if len(items) != 2 || unread != 2 || items[0].ID != "disk-warn" || items[1].ID != item1.ID {
		t.Fatalf("unexpected snapshot: items=%+v unread=%d", items, unread)
	}

	// Mark single item read.
	changed, err := s.MarkRead(item1.ID, false)
	if err != nil || !changed {
		t.Fatalf("MarkRead: changed=%v err=%v", changed, err)
	}
	if got := s.UnreadCount(); got != 1 {
		t.Fatalf("expected 1 unread, got %d", got)
	}

	// Reload from disk verifies persistence.
	reloaded, err := LoadOrCreate(dir, nil)
	if err != nil {
		t.Fatalf("LoadOrCreate reload: %v", err)
	}
	rItems, rUnread := reloaded.Snapshot(10)
	if len(rItems) != 2 || rUnread != 1 || !rItems[1].Read {
		t.Fatalf("persisted state mismatch: items=%+v unread=%d", rItems, rUnread)
	}

	// Upsert with same ID moves to front and marks unread again.
	if _, err := reloaded.MarkRead("", true); err != nil {
		t.Fatalf("MarkRead all: %v", err)
	}
	if reloaded.UnreadCount() != 0 {
		t.Fatalf("expected 0 unread after MarkRead all")
	}
	if _, err := reloaded.Add(&protocol.NotifyRequest{ID: item1.ID, Title: "Build Retried"}); err != nil {
		t.Fatalf("Add upsert: %v", err)
	}
	rItems, rUnread = reloaded.Snapshot(10)
	if rItems[0].ID != item1.ID || rItems[0].Read || rUnread != 1 {
		t.Fatalf("expected upserted item at head unread, got %+v unread=%d", rItems, rUnread)
	}

	// Ring buffer caps at MaxItems (30).
	for i := range MaxItems + 5 {
		if _, err := reloaded.Add(&protocol.NotifyRequest{Title: fmt.Sprintf("Msg %d", i)}); err != nil {
			t.Fatalf("Add %d: %v", i, err)
		}
	}
	allItems, _ := reloaded.Snapshot(100)
	if len(allItems) != MaxItems {
		t.Fatalf("expected ring cap %d, got %d", MaxItems, len(allItems))
	}

	// Single delete and full clear.
	if ok, err := reloaded.Clear(allItems[0].ID); err != nil || !ok {
		t.Fatalf("single Clear failed: ok=%v err=%v", ok, err)
	}
	if ok, err := reloaded.Clear(""); err != nil || !ok {
		t.Fatalf("full Clear failed: ok=%v err=%v", ok, err)
	}
	if itemsAfter, unreadAfter := reloaded.Snapshot(10); len(itemsAfter) != 0 || unreadAfter != 0 {
		t.Fatalf("expected empty store after clear, got %+v", itemsAfter)
	}
	if changes.Load() < 3 {
		t.Fatalf("expected onChange notifications, got %d", changes.Load())
	}
}
