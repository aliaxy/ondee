package push

import (
	"errors"
	"testing"
	"time"

	"github.com/aliaxy/ondee/server/internal/protocol"
)

func TestStoreUpsertDeleteAndTTL(t *testing.T) {
	changed := make(chan struct{}, 8)
	store := NewStore(func() {
		select {
		case changed <- struct{}{}:
		default:
		}
	})
	defer store.Close()

	// Reserved built-in ID must fail.
	err := store.Upsert("cpu", &protocol.Widget{Kind: protocol.WidgetKindText, Label: "X", Body: "Y"}, 0)
	if !errors.Is(err, ErrReservedID) {
		t.Fatalf("expected ErrReservedID, got %v", err)
	}

	// Valid widgets sorted deterministically by ID.
	if err := store.Upsert("z-note", &protocol.Widget{
		Kind: protocol.WidgetKindText, Label: "Note", Body: "Hello",
	}, 0); err != nil {
		t.Fatalf("Upsert z-note: %v", err)
	}
	if err := store.Upsert("a-quota", &protocol.Widget{
		Kind: protocol.WidgetKindMetric, Label: "API", Value: "82", Unit: "%", Level: protocol.LevelOK,
	}, 120*time.Millisecond); err != nil {
		t.Fatalf("Upsert a-quota: %v", err)
	}

	snap := store.Snapshot()
	if len(snap) != 2 || snap[0].ID != "a-quota" || snap[1].ID != "z-note" {
		t.Fatalf("unexpected snapshot order: %+v", snap)
	}

	listed := store.List()
	if len(listed) != 2 || listed[0].ID != "a-quota" || listed[0].ExpiresAt == nil || listed[0].RemainingMS == nil || listed[1].ExpiresAt != nil {
		t.Fatalf("unexpected List() metadata: %+v", listed)
	}

	// Wait for TTL expiry of a-quota.
	deadline := time.After(2 * time.Second)
	for len(store.Snapshot()) != 1 {
		select {
		case <-changed:
		case <-deadline:
			t.Fatal("timed out waiting for TTL expiry")
		}
	}

	if err := store.Delete("z-note"); err != nil {
		t.Fatalf("Delete z-note: %v", err)
	}
	if len(store.Snapshot()) != 0 {
		t.Fatalf("expected empty store after delete, got %+v", store.Snapshot())
	}
	if err := store.Delete("z-note"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}
