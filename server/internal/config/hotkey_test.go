package config

import "testing"

func TestThemeNormalizationAndValidation(t *testing.T) {
	cases := map[string]string{
		"":            ThemeLueur,
		"dark":        ThemeLueur,
		"system":      ThemeLueur,
		"moonlight":   ThemeLueur,
		"lueur":       ThemeLueur,
		"light":       ThemeAube,
		"dawn":        ThemeAube,
		"aube":        ThemeAube,
		"after_rain":  ThemeBruine,
		"bruine":      ThemeBruine,
		"dusk_rain":   ThemeCrepuscule,
		"crepuscule":  ThemeCrepuscule,
		"blue_hour":   ThemeHeureBleue,
		"starlight":   ThemeHeureBleue,
		"heure_bleue": ThemeHeureBleue,
		"ink_rain":    ThemeSerein,
		"serein":      ThemeSerein,
	}
	for raw, want := range cases {
		if got := NormalizeTheme(raw); got != want {
			t.Errorf("NormalizeTheme(%q) = %q, want %q", raw, got, want)
		}
		if !IsValidTheme(want) {
			t.Errorf("IsValidTheme(%q) = false", want)
		}
	}

	cfg := Default()
	if cfg.UI.Theme != ThemeLueur || cfg.UI.EffectivePanelTheme() != ThemeLueur {
		t.Fatalf("unexpected default theme: %+v", cfg.UI)
	}
	cfg.UI.Theme = ThemeAube
	if cfg.UI.EffectivePanelTheme() != ThemeAube {
		t.Fatalf("expected synced panel theme %q, got %q", ThemeAube, cfg.UI.EffectivePanelTheme())
	}
	cfg.UI.PanelTheme = ThemeBruine
	if cfg.UI.EffectivePanelTheme() != ThemeBruine {
		t.Fatalf("expected decoupled panel theme %q, got %q", ThemeBruine, cfg.UI.EffectivePanelTheme())
	}
	cfg.Standby.Night.Theme = ThemeSerein
	cfg.Normalize()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("expected valid decoupled + night theme config: %v", err)
	}

	badTheme := cfg.Clone()
	badTheme.UI.Theme = "neon_cyberpunk"
	if err := badTheme.Validate(); err == nil {
		t.Fatal("expected unknown ui.theme to fail validation")
	}
	badNight := cfg.Clone()
	badNight.Standby.Night.Theme = "unknown_night"
	if err := badNight.Validate(); err == nil {
		t.Fatal("expected unknown standby.night.theme to fail validation")
	}
}

func TestHotkeyChordAndActionValidation(t *testing.T) {
	parsed, err := ParseHotkeyChord("  Shift + Cmd + M ")
	if err != nil {
		t.Fatalf("ParseHotkeyChord valid: %v", err)
	}
	if got := parsed.String(); got != "shift+meta+m" {
		t.Fatalf("canonical chord = %q, want %q", got, "shift+meta+m")
	}

	for _, invalid := range []string{
		"",
		"ctrl",
		"ctrl+shift",
		"meta",
		"ctrl+alt+delete",
		"ctrl+a+b",
		"ctrl+unknownkey",
		"ctrl++a",
	} {
		if _, parseErr := ParseHotkeyChord(invalid); parseErr == nil {
			t.Errorf("expected ParseHotkeyChord(%q) to fail", invalid)
		}
	}

	cfg := Default()
	cfg.Actions = []Action{
		{
			ID:    "mute_call",
			Kind:  ActionKindHotkey,
			Label: "Mute Call",
			Steps: []HotkeyStep{
				{Keys: "Ctrl+Shift+M", DelayMS: 80},
				{Keys: "Alt+Tab", DelayMS: 120},
			},
		},
	}
	cfg.Normalize()
	if cfg.Actions[0].Steps[0].Keys != "ctrl+shift+m" {
		t.Fatalf("expected canonical step[0], got %+v", cfg.Actions[0].Steps[0])
	}
	if cfg.Actions[0].Target != "ctrl+shift+m → alt+tab" {
		t.Fatalf("unexpected hotkey summary target: %q", cfg.Actions[0].Target)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("valid hotkey action failed validation: %v", err)
	}

	tooMany := cfg.Clone()
	tooMany.Actions[0].Steps = make([]HotkeyStep, MaxHotkeySteps+1)
	for i := range tooMany.Actions[0].Steps {
		tooMany.Actions[0].Steps[i] = HotkeyStep{Keys: "ctrl+a"}
	}
	if err := tooMany.Validate(); err == nil {
		t.Fatal("expected >MaxHotkeySteps to fail validation")
	}

	badDelay := cfg.Clone()
	badDelay.Actions[0].Steps = []HotkeyStep{{Keys: "ctrl+a", DelayMS: MaxHotkeyDelayMS + 1}}
	if err := badDelay.Validate(); err == nil {
		t.Fatal("expected excessive delay_ms to fail validation")
	}
}

func TestMediaLyricsConfigAndPageNeeds(t *testing.T) {
	cfg := Default()
	if !cfg.Media.LyricsEnabledValue() {
		t.Fatal("expected lyrics enabled by default")
	}
	if cfg.AnyPageNeedsLyrics() {
		t.Fatal("default canvas pages have no media card; should not need lyrics")
	}

	cfg.Pages = []CanvasPage{
		{
			ID:    "media",
			Title: "Media",
			Cols:  CanvasGridCols,
			Rows:  CanvasGridRows,
			Cards: []CanvasCard{
				{ID: "m1", Type: CanvasCardMedia, X: 0, Y: 0, W: 8, H: 4, ShowLyrics: true},
			},
		},
	}
	cfg.Normalize()
	if !cfg.Pages[0].NeedsLyrics() || !cfg.AnyPageNeedsLyrics() {
		t.Fatal("expected lyrics-enabled media page to report NeedsLyrics() == true")
	}

	off := false
	cfg.Media.LyricsEnabled = &off
	if cfg.AnyPageNeedsLyrics() {
		t.Fatal("global media.lyrics_enabled=false must suppress AnyPageNeedsLyrics()")
	}
}
