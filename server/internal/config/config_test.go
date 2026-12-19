package config

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestConfigLoadSaveAndValidate(t *testing.T) {
	dir := t.TempDir()
	cfg, err := LoadOrCreate(dir)
	if err != nil {
		t.Fatalf("LoadOrCreate: %v", err)
	}
	if cfg.AdminAddr != DefaultAdminAddr || cfg.TLSAddr != DefaultTLSAddr || cfg.UDPPort != DefaultUDPPort {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}

	// Reload should match.
	reloaded, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !Equal(&cfg, &reloaded) {
		t.Fatalf("reloaded config mismatch: got %+v want %+v", reloaded, cfg)
	}

	// Non-loopback admin_addr must fail validation.
	bad := cfg.Clone()
	bad.AdminAddr = "0.0.0.0:9090"
	if err := bad.Validate(); err == nil {
		t.Fatal("expected non-loopback admin_addr to fail validation")
	}

	// Duplicate action IDs must fail validation.
	dup := cfg.Clone()
	dup.Actions = []Action{
		{ID: "app1", Label: "App 1", Target: "/Applications/App1.app"},
		{ID: "app1", Label: "App 1 Dup", Target: "/Applications/App2.app"},
	}
	if err := dup.Validate(); err == nil {
		t.Fatal("expected duplicate action id to fail validation")
	}
}

func TestStateStoreAuthAndRevoke(t *testing.T) {
	dir := t.TempDir()
	store, err := LoadOrCreateState(dir)
	if err != nil {
		t.Fatalf("LoadOrCreateState: %v", err)
	}
	hostID := store.HostID()
	if hostID == "" {
		t.Fatal("expected non-empty host_id")
	}

	now := time.Now().UTC()
	if err := store.UpsertDevice("dev-1", "Xiaomi LX04", "secret-token-123", now); err != nil {
		t.Fatalf("UpsertDevice: %v", err)
	}

	// Reload from disk to verify persistence and hash-only storage.
	raw, err := os.ReadFile(filepath.Join(dir, StateFileName))
	if err != nil {
		t.Fatalf("read state.json: %v", err)
	}
	if len(raw) == 0 || bytes.Contains(raw, []byte("secret-token-123")) {
		t.Fatal("plaintext token must not be written to state.json")
	}

	store2, err := LoadOrCreateState(dir)
	if err != nil {
		t.Fatalf("reload StateStore: %v", err)
	}
	if store2.HostID() != hostID {
		t.Fatalf("host_id changed across reload: got %q want %q", store2.HostID(), hostID)
	}
	dev, ok := store2.VerifyToken("secret-token-123")
	if !ok || dev.DeviceID != "dev-1" {
		t.Fatalf("VerifyToken failed: ok=%v dev=%+v", ok, dev)
	}
	if _, ok := store2.VerifyToken("wrong-token"); ok {
		t.Fatal("expected wrong token to be rejected")
	}

	if err := store2.RevokeDevice("dev-1"); err != nil {
		t.Fatalf("RevokeDevice: %v", err)
	}
	if _, ok := store2.VerifyToken("secret-token-123"); ok {
		t.Fatal("expected revoked token to be rejected")
	}
}

func TestWatcherHotReload(t *testing.T) {
	dir := t.TempDir()
	initial, err := LoadOrCreate(dir)
	if err != nil {
		t.Fatalf("LoadOrCreate: %v", err)
	}

	reloadedCh := make(chan Config, 1)
	w := NewWatcher(dir, &initial, nil, func(c *Config) {
		select {
		case reloadedCh <- c.Clone():
		default:
		}
	})

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		done <- w.Run(ctx)
	}()

	time.Sleep(100 * time.Millisecond)
	updated := initial.Clone()
	updated.HostName = "Renamed-Host"
	if err := SaveAtomic(dir, &updated); err != nil {
		t.Fatalf("SaveAtomic: %v", err)
	}

	select {
	case got := <-reloadedCh:
		if got.HostName != "Renamed-Host" {
			t.Fatalf("unexpected reloaded host_name: %q", got.HostName)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for config hot reload")
	}

	cancel()
	if err := <-done; err != nil {
		t.Fatalf("Watcher.Run returned error: %v", err)
	}
}
