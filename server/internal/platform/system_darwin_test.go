//go:build darwin

package platform

import (
	"errors"
	"testing"
)

func TestDarwinSystemControllerAudioReadAndValidation(t *testing.T) {
	sys := newDarwinSystemController(nil)
	st, err := sys.GetAudioState(t.Context())
	if err != nil {
		t.Fatalf("GetAudioState failed: %v", err)
	}
	if st.Available && (st.Volume < 0 || st.Volume > 100) {
		t.Fatalf("audio volume out of range: %+v", st)
	}

	err = sys.ExecuteSystemAction(t.Context(), "invalid_target")
	if !errors.Is(err, ErrInvalidActionTarget) {
		t.Fatalf("expected ErrInvalidActionTarget for invalid target, got %v", err)
	}
}
