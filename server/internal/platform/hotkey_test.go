package platform

import (
	"context"
	"testing"
	"time"

	"github.com/aliaxy/ondee/server/internal/config"
)

func TestExecuteHotkeyStepsSequenceAndValidation(t *testing.T) {
	orig := hotkeySendChordFn
	t.Cleanup(func() { hotkeySendChordFn = orig })

	var sent []string
	hotkeySendChordFn = func(chord config.ParsedHotkeyChord) error {
		sent = append(sent, chord.String())
		return nil
	}

	steps := []config.HotkeyStep{
		{Keys: "Ctrl+Shift+M", DelayMS: 10},
		{Keys: "Meta+D", DelayMS: 10},
	}
	start := time.Now()
	if err := ExecuteHotkeySteps(context.Background(), steps); err != nil {
		t.Fatalf("ExecuteHotkeySteps valid: %v", err)
	}
	if len(sent) != 2 || sent[0] != "ctrl+shift+m" || sent[1] != "meta+d" {
		t.Fatalf("unexpected executed sequence: %v", sent)
	}
	if time.Since(start) < 8*time.Millisecond {
		t.Fatalf("expected inter-step delay to be honored")
	}

	if err := ExecuteHotkeySteps(context.Background(), []config.HotkeyStep{{Keys: "ctrl+alt+delete"}}); err == nil {
		t.Fatal("expected blocked chord ctrl+alt+delete to fail")
	}
	if err := ExecuteHotkeySteps(context.Background(), []config.HotkeyStep{{Keys: "ctrl"}}); err == nil {
		t.Fatal("expected bare modifier to fail")
	}
}
