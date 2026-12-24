package platform

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/aliaxy/ondee/server/internal/config"
)

const maxHotkeyMacroTimeout = 5 * time.Second

var (
	hotkeyExecMu sync.Mutex
	// hotkeySendChordFn is overridden in unit tests to verify macro sequencing without OS input injection.
	hotkeySendChordFn = sendHotkeyChord
)

// ExecuteHotkeySteps validates and runs a single chord or sequential 2..5 step hotkey macro.
// Execution is serialized via a process-wide mutex and capped at 5s so rapid taps never interleave modifiers.
func ExecuteHotkeySteps(ctx context.Context, steps []config.HotkeyStep) error {
	if err := config.ValidateHotkeySteps(steps); err != nil {
		return err
	}
	type resolvedStep struct {
		chord   config.ParsedHotkeyChord
		delayMS int
	}
	resolved := make([]resolvedStep, len(steps))
	for i := range steps {
		p, err := config.ParseHotkeyChord(steps[i].Keys)
		if err != nil {
			return fmt.Errorf("step[%d]: %w", i, err)
		}
		resolved[i] = resolvedStep{chord: p, delayMS: steps[i].DelayMS}
	}

	macroCtx, cancel := context.WithTimeout(ctx, maxHotkeyMacroTimeout)
	defer cancel()

	hotkeyExecMu.Lock()
	defer hotkeyExecMu.Unlock()

	for i, step := range resolved {
		if err := macroCtx.Err(); err != nil {
			return err
		}
		if err := hotkeySendChordFn(step.chord); err != nil {
			return fmt.Errorf("hotkey step %d (%s): %w", i+1, step.chord.String(), err)
		}
		if i < len(resolved)-1 {
			delayMS := step.delayMS
			if delayMS <= 0 {
				delayMS = config.DefaultHotkeyDelayMS
			}
			timer := time.NewTimer(time.Duration(delayMS) * time.Millisecond)
			select {
			case <-macroCtx.Done():
				timer.Stop()
				return macroCtx.Err()
			case <-timer.C:
			}
		}
	}
	return nil
}
