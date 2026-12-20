package instance

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestAcquireLockAndMetadata(t *testing.T) {
	dir := t.TempDir()

	lock1, err := Acquire(dir)
	if err != nil {
		t.Fatalf("first Acquire failed: %v", err)
	}

	if err := lock1.WriteMetadata("http://127.0.0.1:9090"); err != nil {
		t.Fatalf("WriteMetadata failed: %v", err)
	}

	if _, err := Acquire(dir); !errors.Is(err, ErrAlreadyRunning) {
		t.Fatalf("expected ErrAlreadyRunning on second Acquire, got %v", err)
	}

	meta, err := ReadMetadata(dir)
	if err != nil {
		t.Fatalf("ReadMetadata failed: %v", err)
	}
	if meta.PID != os.Getpid() || meta.AdminURL != "http://127.0.0.1:9090" {
		t.Fatalf("unexpected metadata: %+v", meta)
	}

	if err := lock1.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}

	lock2, err := Acquire(dir)
	if err != nil {
		t.Fatalf("Acquire after Close failed: %v", err)
	}
	_ = lock2.Close()
}

func TestProbeRunning(t *testing.T) {
	okSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/admin/status" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"host_id": "test-host-123"})
	}))
	defer okSrv.Close()

	if !ProbeRunning(t.Context(), okSrv.URL) {
		t.Fatalf("expected ProbeRunning=true for healthy ondee server %s", okSrv.URL)
	}

	badSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"status":"other"}`))
	}))
	defer badSrv.Close()

	if ProbeRunning(t.Context(), badSrv.URL) {
		t.Fatal("expected ProbeRunning=false for non-ondee server")
	}

	if ProbeRunning(t.Context(), "http://192.168.1.50:9090") {
		t.Fatal("expected ProbeRunning=false for non-loopback address")
	}
}

func TestRotatingFileWriter(t *testing.T) {
	dir := t.TempDir()
	w, err := NewRotatingFileWriter(dir, "ondee.log", 64)
	if err != nil {
		t.Fatalf("NewRotatingFileWriter: %v", err)
	}
	defer w.Close()

	line := bytes.Repeat([]byte("a"), 40)
	if _, err := w.Write(line); err != nil {
		t.Fatalf("write 1: %v", err)
	}
	// Second write exceeds 64 bytes and triggers rotation.
	line2 := bytes.Repeat([]byte("b"), 40)
	if _, err := w.Write(line2); err != nil {
		t.Fatalf("write 2: %v", err)
	}

	active, err := os.ReadFile(filepath.Join(dir, "ondee.log"))
	if err != nil {
		t.Fatalf("read active log: %v", err)
	}
	backup, err := os.ReadFile(filepath.Join(dir, "ondee.log.1"))
	if err != nil {
		t.Fatalf("read backup log: %v", err)
	}
	if !bytes.Equal(active, line2) {
		t.Fatalf("unexpected active log contents: %q", active)
	}
	if !bytes.Equal(backup, line) {
		t.Fatalf("unexpected backup log contents: %q", backup)
	}
}
