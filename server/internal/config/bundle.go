package config

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"
)

// Bundle schema constants for sanitized canvas/config export and import.
const (
	BundleSchemaVersion = 1
	BundleModeFull      = "full"
	BundleModePage      = "page"
)

// ExportBundle is a portable, sanitized JSON snapshot of either a single canvas page
// template or a full canvas & settings backup. Secrets (tokens, certs, keys, device IDs)
// and host network bindings are strictly excluded.
type ExportBundle struct {
	SchemaVersion int            `json:"schema_version"`
	Mode          string         `json:"mode"`
	SourceOS      string         `json:"source_os,omitempty"`
	ExportedAt    string         `json:"exported_at,omitempty"`
	Pages         []CanvasPage   `json:"pages"`
	Actions       []Action       `json:"actions"`
	Thresholds    *Thresholds    `json:"thresholds,omitempty"`
	UI            *UIConfig      `json:"ui,omitempty"`
	Standby       *StandbyConfig `json:"standby,omitempty"`
	Weather       *WeatherConfig `json:"weather,omitempty"`
	Media         *MediaConfig   `json:"media,omitempty"`
}

// ImportWarning describes a non-blocking compatibility notice detected while inspecting a bundle.
type ImportWarning struct {
	Kind     string `json:"kind"`
	ActionID string `json:"action_id,omitempty"`
	Label    string `json:"label,omitempty"`
	Target   string `json:"target,omitempty"`
	Message  string `json:"message"`
}

// ImportPreview summarizes what an import will change and lists any non-blocking warnings.
type ImportPreview struct {
	Mode         string          `json:"mode"`
	SourceOS     string          `json:"source_os,omitempty"`
	TargetOS     string          `json:"target_os"`
	PagesCount   int             `json:"pages_count"`
	ActionsCount int             `json:"actions_count"`
	WillBackup   bool            `json:"will_backup"`
	Warnings     []ImportWarning `json:"warnings"`
}

// BuildExportBundle creates a sanitized single-page template or full-canvas backup bundle.
func BuildExportBundle(cfg *Config, mode, pageID, sourceOS string) (*ExportBundle, error) {
	if cfg == nil {
		return nil, fmt.Errorf("%w: nil config", ErrInvalidConfig)
	}
	cp := cfg.Clone()
	cp.Normalize()

	m := strings.ToLower(strings.TrimSpace(mode))
	if m == "" {
		m = BundleModeFull
	}
	switch m {
	case BundleModePage:
		var targetPage *CanvasPage
		if strings.TrimSpace(pageID) != "" {
			targetPage = cp.PageByID(strings.TrimSpace(pageID))
		} else if len(cp.Pages) > 0 {
			targetPage = &cp.Pages[0]
		}
		if targetPage == nil {
			return nil, fmt.Errorf("%w: page %q not found", ErrInvalidConfig, pageID)
		}
		referenced := collectPageActionIDs(targetPage)
		actions := make([]Action, 0, len(referenced))
		for i := range cp.Actions {
			if _, used := referenced[cp.Actions[i].ID]; used {
				actions = append(actions, sanitizeExportAction(&cp.Actions[i]))
			}
		}
		return &ExportBundle{
			SchemaVersion: BundleSchemaVersion,
			Mode:          BundleModePage,
			SourceOS:      sourceOS,
			ExportedAt:    time.Now().UTC().Format(time.RFC3339),
			Pages:         cloneCanvasPages([]CanvasPage{*targetPage}),
			Actions:       actions,
		}, nil

	case BundleModeFull:
		actions := make([]Action, len(cp.Actions))
		for i := range cp.Actions {
			actions[i] = sanitizeExportAction(&cp.Actions[i])
		}
		th := cp.Thresholds
		ui := cp.UI
		sb := cp.Standby
		wx := cp.Weather
		med := cp.Media
		return &ExportBundle{
			SchemaVersion: BundleSchemaVersion,
			Mode:          BundleModeFull,
			SourceOS:      sourceOS,
			ExportedAt:    time.Now().UTC().Format(time.RFC3339),
			Pages:         cloneCanvasPages(cp.Pages),
			Actions:       actions,
			Thresholds:    &th,
			UI:            &ui,
			Standby:       &sb,
			Weather:       &wx,
			Media:         &med,
		}, nil

	default:
		return nil, fmt.Errorf("%w: unsupported export mode %q", ErrInvalidConfig, mode)
	}
}

// AnalyzeImportBundle validates bundle against current, produces the resulting Config, and collects
// non-blocking cross-OS warnings (missing app/folder targets and cross-OS hotkey meta mappings).
func AnalyzeImportBundle(
	current *Config,
	bundle *ExportBundle,
	targetOS string,
	pathExists func(string) bool,
) (Config, ImportPreview, error) {
	if current == nil || bundle == nil {
		return Config{}, ImportPreview{}, fmt.Errorf("%w: missing import payload", ErrInvalidConfig)
	}
	if bundle.SchemaVersion != BundleSchemaVersion {
		return Config{}, ImportPreview{}, fmt.Errorf(
			"%w: unsupported bundle schema_version %d",
			ErrInvalidConfig,
			bundle.SchemaVersion,
		)
	}
	if pathExists == nil {
		pathExists = defaultPathExists
	}

	mode := strings.ToLower(strings.TrimSpace(bundle.Mode))
	if mode != BundleModeFull && mode != BundleModePage {
		return Config{}, ImportPreview{}, fmt.Errorf("%w: invalid import mode %q", ErrInvalidConfig, bundle.Mode)
	}
	if len(bundle.Pages) == 0 {
		return Config{}, ImportPreview{}, fmt.Errorf("%w: bundle contains no pages", ErrInvalidConfig)
	}

	next := current.Clone()
	warnings := make([]ImportWarning, 0)

	importedActions := make([]Action, len(bundle.Actions))
	for i := range bundle.Actions {
		a := bundle.Actions[i]
		a.Steps = slices.Clone(a.Steps)
		importedActions[i] = a
	}

	if mode == BundleModePage {
		if len(next.Pages)+len(bundle.Pages) > maxCanvasPages {
			return Config{}, ImportPreview{}, fmt.Errorf(
				"%w: importing %d page(s) would exceed max %d pages",
				ErrInvalidConfig,
				len(bundle.Pages),
				maxCanvasPages,
			)
		}
		usedPageIDs := make(map[string]struct{}, len(next.Pages))
		for i := range next.Pages {
			usedPageIDs[next.Pages[i].ID] = struct{}{}
		}
		for _, p := range cloneCanvasPages(bundle.Pages) {
			p.ID = uniquePageID(p.ID, usedPageIDs)
			usedPageIDs[p.ID] = struct{}{}
			next.Pages = append(next.Pages, p)
		}
		existingActionIDs := make(map[string]struct{}, len(next.Actions))
		for i := range next.Actions {
			existingActionIDs[next.Actions[i].ID] = struct{}{}
		}
		for i := range importedActions {
			if _, exists := existingActionIDs[importedActions[i].ID]; !exists {
				next.Actions = append(next.Actions, importedActions[i])
				existingActionIDs[importedActions[i].ID] = struct{}{}
			}
		}
	} else {
		next.Pages = cloneCanvasPages(bundle.Pages)
		next.Actions = importedActions
		if bundle.Thresholds != nil {
			next.Thresholds = *bundle.Thresholds
		}
		if bundle.UI != nil {
			next.UI = *bundle.UI
		}
		if bundle.Standby != nil {
			sb := *bundle.Standby
			if sb.Night.Brightness != nil {
				v := *sb.Night.Brightness
				sb.Night.Brightness = &v
			}
			next.Standby = sb
		}
		if bundle.Weather != nil {
			next.Weather = *bundle.Weather
		}
		if bundle.Media != nil {
			med := *bundle.Media
			if med.LyricsEnabled != nil {
				v := *med.LyricsEnabled
				med.LyricsEnabled = &v
			}
			next.Media = med
		}
	}

	next.Normalize()
	if err := next.Validate(); err != nil {
		return Config{}, ImportPreview{}, err
	}

	// Collect non-blocking warnings for imported actions.
	for i := range importedActions {
		a := importedActions[i]
		kind := strings.TrimSpace(a.Kind)
		if kind == "" {
			kind = ActionKindApp
		}
		switch kind {
		case ActionKindApp, ActionKindFolder:
			cleanTarget := StripWrappingQuotes(a.Target)
			if cleanTarget != "" && !pathExists(cleanTarget) {
				warnings = append(warnings, ImportWarning{
					Kind:     "missing_target",
					ActionID: a.ID,
					Label:    a.Label,
					Target:   cleanTarget,
					Message:  fmt.Sprintf("Target not found on %s: %s", targetOS, cleanTarget),
				})
			}
		case ActionKindHotkey:
			if bundle.SourceOS != "" && bundle.SourceOS != targetOS {
				steps, _ := NormalizeHotkeySteps(a.Steps, a.Target)
				if hotkeyStepsUseMeta(steps) {
					warnings = append(warnings, ImportWarning{
						Kind:     "cross_os_hotkey",
						ActionID: a.ID,
						Label:    a.Label,
						Target:   a.Target,
						Message:  fmt.Sprintf("Imported from %s: meta key maps to Win on Windows and ⌘ on macOS", bundle.SourceOS),
					})
				}
			}
		}
	}

	preview := ImportPreview{
		Mode:         mode,
		SourceOS:     bundle.SourceOS,
		TargetOS:     targetOS,
		PagesCount:   len(bundle.Pages),
		ActionsCount: len(importedActions),
		WillBackup:   mode == BundleModeFull,
		Warnings:     warnings,
	}
	return next, preview, nil
}

// BackupConfigFile copies existing config.yaml verbatim to config.yaml.bak inside dir.
func BackupConfigFile(dir string) error {
	existing, err := readFileInDir(dir, ConfigFileName)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("read %s for backup: %w", ConfigFileName, err)
	}
	if err := writeFileAtomic(dir, ConfigBackupFileName, existing); err != nil {
		return fmt.Errorf("write %s: %w", ConfigBackupFileName, err)
	}
	return nil
}

// FindMissingActionIDs returns IDs of app/folder actions whose target does not exist locally.
func FindMissingActionIDs(actions []Action, pathExists func(string) bool) []string {
	if pathExists == nil {
		pathExists = defaultPathExists
	}
	out := make([]string, 0)
	for i := range actions {
		a := &actions[i]
		kind := a.Kind
		if kind == "" {
			kind = ActionKindApp
		}
		if kind != ActionKindApp && kind != ActionKindFolder {
			continue
		}
		target := StripWrappingQuotes(a.Target)
		if target != "" && !pathExists(target) {
			out = append(out, a.ID)
		}
	}
	return out
}

func defaultPathExists(p string) bool {
	if strings.TrimSpace(p) == "" {
		return false
	}
	_, err := os.Stat(p)
	return err == nil
}

func sanitizeExportAction(a *Action) Action {
	out := *a
	out.Steps = slices.Clone(a.Steps)
	// Strip host-local cached PNG hash; preserve built-in sys: icon tokens.
	if out.Icon != "" && !strings.HasPrefix(out.Icon, SystemActionIDPrefix) {
		out.Icon = ""
	}
	return out
}

func collectPageActionIDs(p *CanvasPage) map[string]struct{} {
	ids := make(map[string]struct{})
	for i := range p.Cards {
		c := &p.Cards[i]
		if c.Type == CanvasCardActionTile && c.ActionID != "" {
			ids[c.ActionID] = struct{}{}
		}
		if c.Type == CanvasCardActionGrid {
			for _, id := range c.ActionIDs {
				if id != "" {
					ids[id] = struct{}{}
				}
			}
		}
	}
	return ids
}

func uniquePageID(raw string, used map[string]struct{}) string {
	base := strings.TrimSpace(raw)
	if base == "" {
		base = "imported"
	}
	if _, exists := used[base]; !exists {
		return base
	}
	for i := 2; i < 100; i++ {
		cand := fmt.Sprintf("%s-%d", base, i)
		if _, exists := used[cand]; !exists {
			return cand
		}
	}
	return base + "-copy"
}

func hotkeyStepsUseMeta(steps []HotkeyStep) bool {
	for i := range steps {
		if parsed, err := ParseHotkeyChord(steps[i].Keys); err == nil && parsed.Meta {
			return true
		}
	}
	return false
}
