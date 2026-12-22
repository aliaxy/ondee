package protocol

import "testing"

func TestValidPageIncludesHome(t *testing.T) {
	for _, p := range []string{PageCanvas, PageHome, PageMetrics, PageLauncher, PageClock, PageAsleep} {
		if !ValidPage(p) {
			t.Fatalf("expected page %q to be valid", p)
		}
	}
	if ValidPage("unknown") {
		t.Fatal("expected unknown page to be invalid")
	}
}

func TestWidgetValidateV030Primitives(t *testing.T) {
	avail := true
	prog := 0.65
	valid := []Widget{
		{ID: "c1", Kind: WidgetKindClock, X: 0, Y: 0, W: 2, H: 1, ShowSeconds: true},
		{
			ID:   "sq1",
			Kind: WidgetKindStatsQuad,
			X:    0, Y: 1, W: 2, H: 1,
			Stats: []StatTile{
				{Label: "CPU", Value: "24%", Level: LevelOK},
				{Label: "RAM", Value: "52%", Level: LevelOK},
			},
		},
		{
			ID: "h1", Kind: WidgetKindHost, Label: "HOST", Value: "DEV-PC", Sub: "WINDOWS",
			ALabel: "UP", AValue: "3h 12m", BLabel: "BAT", BValue: "88%",
		},
		{
			ID: "v1", Kind: WidgetKindVolume, Label: "VOLUME", Value: "65", Unit: "%",
			Progress: &prog, Available: &avail,
		},
		{
			ID: "a1", Kind: WidgetKindActionGrid,
			Items: []LayoutAction{{ID: "sys:lock_screen", Label: "Lock", Icon: "sys:lock_screen"}},
		},
	}
	for _, w := range valid {
		if err := w.Validate(); err != nil {
			t.Fatalf("expected widget %+v to validate, got %v", w, err)
		}
	}

	invalid := []Widget{
		{ID: "sq_empty", Kind: WidgetKindStatsQuad},
		{ID: "h_noval", Kind: WidgetKindHost, Label: "HOST"},
		{ID: "v_noval", Kind: WidgetKindVolume, Label: "VOLUME"},
	}
	for _, w := range invalid {
		if err := w.Validate(); err == nil {
			t.Fatalf("expected widget %+v to fail validation", w)
		}
	}
}

func TestWidgetValidateV040Primitives(t *testing.T) {
	valid := []Widget{
		{
			ID: "sr1", Kind: WidgetKindStorageRAM, Label: "RAM & DISK", Meta: "UP 5h 12m",
			Bars: []CapacityBar{
				{Label: "RAM", Value: "14.2/32G", Progress: 0.44, Level: LevelOK, Color: "#A78BFA", Group: "mem"},
				{Label: "C:", Value: "68%", Progress: 0.68, Level: LevelOK, Color: "#94A3B8", Group: "disk"},
			},
		},
		{
			ID: "w1", Kind: WidgetKindWeather,
			Weather: &WeatherInfo{
				Temp: 22.5, Unit: "c", Code: 0, Icon: "sun", Condition: "Clear",
				Hi: 26, Lo: 17, FeelsLike: 23, City: "Shanghai", FetchedAt: 1735000000,
			},
		},
		{ID: "w_wait", Kind: WidgetKindWeather},
	}
	for _, w := range valid {
		if err := w.Validate(); err != nil {
			t.Fatalf("expected v0.4.0 widget %+v to validate, got %v", w, err)
		}
	}

	invalid := []Widget{
		{ID: "sr_empty", Kind: WidgetKindStorageRAM, Label: "RAM & DISK"},
		{
			ID: "sr_bad_prog", Kind: WidgetKindStorageRAM, Label: "RAM & DISK",
			Bars: []CapacityBar{{Label: "RAM", Value: "120%", Progress: 1.2}},
		},
		{
			ID: "sr_bad_lvl", Kind: WidgetKindStorageRAM, Label: "RAM & DISK",
			Bars: []CapacityBar{{Label: "RAM", Value: "50%", Progress: 0.5, Level: "panic"}},
		},
	}
	for _, w := range invalid {
		if err := w.Validate(); err == nil {
			t.Fatalf("expected invalid v0.4.0 widget %+v to fail validation", w)
		}
	}
}

func TestWidgetValidateV050CanvasPrimitives(t *testing.T) {
	valid := []Widget{
		{
			ID: "tile1", Kind: WidgetKindActionTile,
			Items: []LayoutAction{{ID: "sys:lock_screen", Label: "Lock", Icon: "sys:lock_screen"}},
		},
		{
			ID: "grid1", Kind: WidgetKindActionGrid, Density: "compact",
			Items: []LayoutAction{{ID: "app1", Label: "App 1"}},
		},
	}
	for _, w := range valid {
		if err := w.Validate(); err != nil {
			t.Fatalf("expected v0.5.0 widget %+v to validate, got %v", w, err)
		}
	}

	invalid := []Widget{
		{ID: "tile_empty", Kind: WidgetKindActionTile},
		{
			ID: "tile_two", Kind: WidgetKindActionTile,
			Items: []LayoutAction{{ID: "a", Label: "A"}, {ID: "b", Label: "B"}},
		},
		{
			ID: "grid_bad_density", Kind: WidgetKindActionGrid, Density: "turbo",
			Items: []LayoutAction{{ID: "a", Label: "A"}},
		},
	}
	for _, w := range invalid {
		if err := w.Validate(); err == nil {
			t.Fatalf("expected invalid v0.5.0 widget %+v to fail validation", w)
		}
	}
}

func TestWidgetValidateV060Primitives(t *testing.T) {
	valid := []Widget{
		{ID: "m1", Kind: WidgetKindMedia, Value: "Song", Sub: "Artist", Media: &MediaInfo{Playing: true, CanControl: true}},
		{ID: "p1", Kind: WidgetKindPomodoro, Pomodoro: &PomodoroInfo{FocusMin: 25, BreakMin: 5}},
		{ID: "n1", Kind: WidgetKindNote, Body: "- [ ] Ship v0.6.0", Align: "left", FontSize: "md"},
		{ID: "ph1", Kind: WidgetKindPhoto, Photo: &PhotoInfo{Items: []PhotoItem{{Hash: "abc", W: 400, H: 300}}, IntervalSec: 15, Fit: "cover"}},
		{ID: "nc1", Kind: WidgetKindNotificationCenter, UnreadCount: 1, Notifications: []NotificationItem{{ID: "1", Title: "Build Done", TS: 1735000000}}},
	}
	for _, w := range valid {
		if err := w.Validate(); err != nil {
			t.Fatalf("expected v0.6.0 widget %+v to validate, got %v", w, err)
		}
	}
}
