package protocol

import "testing"

func TestValidPageIncludesHome(t *testing.T) {
	for _, p := range []string{PageHome, PageMetrics, PageLauncher, PageClock, PageAsleep} {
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
