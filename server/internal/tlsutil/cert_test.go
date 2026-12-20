package tlsutil

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestLoadOrGenerateIdempotent(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "tls")
	id1, err := LoadOrGenerate(dir, "test-host")
	if err != nil {
		t.Fatalf("LoadOrGenerate(1): %v", err)
	}
	if len(id1.Fingerprint) != 64 {
		t.Fatalf("expected 64-char sha256 hex fingerprint, got %q", id1.Fingerprint)
	}

	info, err := os.Stat(filepath.Join(dir, "key.pem"))
	if err != nil {
		t.Fatalf("stat key.pem: %v", err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("expected 0600 permissions on key.pem, got %o", info.Mode().Perm())
	}

	id2, err := LoadOrGenerate(dir, "test-host")
	if err != nil {
		t.Fatalf("LoadOrGenerate(2): %v", err)
	}
	if id1.Fingerprint != id2.Fingerprint {
		t.Fatalf("fingerprint changed across reload: %q != %q", id1.Fingerprint, id2.Fingerprint)
	}
}
