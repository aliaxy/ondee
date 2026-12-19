// Package config manages human-editable config.yaml, machine-managed state.json,
// and event-driven hot reload with zero idle polling.
package config

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

const (
	// ConfigFileName is the human-editable configuration file name.
	ConfigFileName = "config.yaml"
	// StateFileName is the machine-managed runtime state file name.
	StateFileName = "state.json"

	// DefaultAdminAddr is the default loopback-only admin UI & Push API address.
	DefaultAdminAddr = "127.0.0.1:9090"
	// DefaultTLSAddr is the default client HTTPS/WSS listen address.
	DefaultTLSAddr = "0.0.0.0:9091"
	// DefaultUDPPort is the default passive UDP discovery port.
	DefaultUDPPort = 9092
	// DefaultIntervalMS is the default telemetry refresh interval in milliseconds.
	DefaultIntervalMS = 1000

	minIntervalMS = 250
	maxIntervalMS = 10000
)

// ErrInvalidConfig indicates a configuration validation failure.
var ErrInvalidConfig = errors.New("invalid configuration")

// Threshold defines warn and crit percentages for a metric widget.
type Threshold struct {
	Warn float64 `yaml:"warn" json:"warn"`
	Crit float64 `yaml:"crit" json:"crit"`
}

// Thresholds groups metric alert levels.
type Thresholds struct {
	CPU Threshold `yaml:"cpu" json:"cpu"`
	GPU Threshold `yaml:"gpu" json:"gpu"`
	RAM Threshold `yaml:"ram" json:"ram"`
}

// Action configures an application launcher button.
type Action struct {
	ID     string `yaml:"id" json:"id"`
	Label  string `yaml:"label" json:"label"`
	Target string `yaml:"target" json:"target"`
	Icon   string `yaml:"icon,omitempty" json:"icon,omitempty"`
	Color  string `yaml:"color,omitempty" json:"color,omitempty"`
}

// WindowsConfig holds optional Windows-specific telemetry settings.
type WindowsConfig struct {
	LHMURL string `yaml:"lhm_url,omitempty" json:"lhm_url,omitempty"`
}

// Config is the user-editable server configuration persisted in config.yaml.
type Config struct {
	HostName   string        `yaml:"host_name" json:"host_name"`
	AdminAddr  string        `yaml:"admin_addr" json:"admin_addr"`
	TLSAddr    string        `yaml:"tls_addr" json:"tls_addr"`
	UDPPort    int           `yaml:"udp_port" json:"udp_port"`
	IntervalMS int           `yaml:"interval_ms" json:"interval_ms"`
	Thresholds Thresholds    `yaml:"thresholds" json:"thresholds"`
	Actions    []Action      `yaml:"actions" json:"actions"`
	Windows    WindowsConfig `yaml:"windows,omitempty" json:"windows,omitzero"`
}

// Default returns a Config populated with safe defaults.
func Default() Config {
	hostName, err := os.Hostname()
	if err != nil || strings.TrimSpace(hostName) == "" {
		hostName = "ondee-host"
	}
	return Config{
		HostName:   hostName,
		AdminAddr:  DefaultAdminAddr,
		TLSAddr:    DefaultTLSAddr,
		UDPPort:    DefaultUDPPort,
		IntervalMS: DefaultIntervalMS,
		Thresholds: Thresholds{
			CPU: Threshold{Warn: 75, Crit: 90},
			GPU: Threshold{Warn: 75, Crit: 90},
			RAM: Threshold{Warn: 80, Crit: 92},
		},
		Actions: []Action{},
	}
}

// ResolveDir resolves the configuration directory from flag override, environment
// variable ONDEE_CONFIG_DIR, or os.UserConfigDir()/ondee.
func ResolveDir(flagDir string) (string, error) {
	if dir := strings.TrimSpace(flagDir); dir != "" {
		return filepath.Abs(dir)
	}
	if dir := strings.TrimSpace(os.Getenv("ONDEE_CONFIG_DIR")); dir != "" {
		return filepath.Abs(dir)
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve user config dir: %w", err)
	}
	return filepath.Join(base, "ondee"), nil
}

// Normalize fills omitted optional fields with defaults and guarantees a non-nil Actions slice.
func (c *Config) Normalize() {
	def := Default()
	if strings.TrimSpace(c.HostName) == "" {
		c.HostName = def.HostName
	}
	if strings.TrimSpace(c.AdminAddr) == "" {
		c.AdminAddr = def.AdminAddr
	}
	if strings.TrimSpace(c.TLSAddr) == "" {
		c.TLSAddr = def.TLSAddr
	}
	if c.UDPPort == 0 {
		c.UDPPort = def.UDPPort
	}
	if c.IntervalMS == 0 {
		c.IntervalMS = def.IntervalMS
	}
	if c.Thresholds.CPU == (Threshold{}) {
		c.Thresholds.CPU = def.Thresholds.CPU
	}
	if c.Thresholds.GPU == (Threshold{}) {
		c.Thresholds.GPU = def.Thresholds.GPU
	}
	if c.Thresholds.RAM == (Threshold{}) {
		c.Thresholds.RAM = def.Thresholds.RAM
	}
	if c.Actions == nil {
		c.Actions = []Action{}
	}
}

// Validate checks security and structural invariants of Config.
func (c *Config) Validate() error {
	if strings.TrimSpace(c.HostName) == "" {
		return fmt.Errorf("%w: host_name must not be empty", ErrInvalidConfig)
	}
	if err := validateLoopbackAddr(c.AdminAddr); err != nil {
		return fmt.Errorf("%w: admin_addr: %w", ErrInvalidConfig, err)
	}
	if _, _, err := net.SplitHostPort(c.TLSAddr); err != nil {
		return fmt.Errorf("%w: tls_addr %q: %w", ErrInvalidConfig, c.TLSAddr, err)
	}
	if c.UDPPort < 0 || c.UDPPort > 65535 {
		return fmt.Errorf("%w: udp_port %d out of range", ErrInvalidConfig, c.UDPPort)
	}
	if c.IntervalMS < minIntervalMS || c.IntervalMS > maxIntervalMS {
		return fmt.Errorf("%w: interval_ms must be between %d and %d", ErrInvalidConfig, minIntervalMS, maxIntervalMS)
	}
	if err := validateThreshold("cpu", c.Thresholds.CPU); err != nil {
		return err
	}
	if err := validateThreshold("gpu", c.Thresholds.GPU); err != nil {
		return err
	}
	if err := validateThreshold("ram", c.Thresholds.RAM); err != nil {
		return err
	}
	if err := validateLHMURL(c.Windows.LHMURL); err != nil {
		return fmt.Errorf("%w: windows.lhm_url: %w", ErrInvalidConfig, err)
	}
	seenIDs := make(map[string]struct{}, len(c.Actions))
	for i := range c.Actions {
		a := &c.Actions[i]
		if strings.TrimSpace(a.ID) == "" {
			return fmt.Errorf("%w: action[%d] missing id", ErrInvalidConfig, i)
		}
		if _, dup := seenIDs[a.ID]; dup {
			return fmt.Errorf("%w: duplicate action id %q", ErrInvalidConfig, a.ID)
		}
		seenIDs[a.ID] = struct{}{}
		if strings.TrimSpace(a.Label) == "" {
			return fmt.Errorf("%w: action %q missing label", ErrInvalidConfig, a.ID)
		}
		if strings.TrimSpace(a.Target) == "" {
			return fmt.Errorf("%w: action %q missing target", ErrInvalidConfig, a.ID)
		}
	}
	return nil
}

// Clone returns a deep copy of Config.
func (c *Config) Clone() Config {
	out := *c
	out.Actions = slices.Clone(c.Actions)
	if out.Actions == nil {
		out.Actions = []Action{}
	}
	return out
}

// Equal reports whether two Config values are structurally identical.
func Equal(a, b *Config) bool {
	return reflect.DeepEqual(a, b)
}

// LoadOrCreate reads config.yaml inside dir, creating it with defaults if missing.
func LoadOrCreate(dir string) (Config, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Config{}, fmt.Errorf("create config dir: %w", err)
	}
	cfg, err := Load(dir)
	if errors.Is(err, os.ErrNotExist) {
		cfg = Default()
		if saveErr := SaveAtomic(dir, &cfg); saveErr != nil {
			return Config{}, saveErr
		}
		return cfg, nil
	}
	return cfg, err
}

// Load reads and validates config.yaml from dir.
func Load(dir string) (Config, error) {
	data, err := readFileInDir(dir, ConfigFileName)
	if err != nil {
		return Config{}, err
	}
	cfg := Default()
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse %s: %w", ConfigFileName, err)
	}
	cfg.Normalize()
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// SaveAtomic validates and atomically persists config.yaml inside dir.
func SaveAtomic(dir string, cfg *Config) error {
	cp := cfg.Clone()
	cp.Normalize()
	if err := cp.Validate(); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}
	data, err := yaml.Marshal(&cp)
	if err != nil {
		return fmt.Errorf("marshal %s: %w", ConfigFileName, err)
	}
	header := "# ondee server configuration (hot-reloaded on save)\n"
	return writeFileAtomic(dir, ConfigFileName, append([]byte(header), data...), 0o600)
}

// NewUUIDv4 generates a random RFC 4122 version 4 UUID using crypto/rand.
func NewUUIDv4() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate uuid: %w", err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

func validateLoopbackAddr(addr string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	return validateLoopbackHost(host)
}

func validateLoopbackHost(host string) error {
	if strings.EqualFold(host, "localhost") {
		return nil
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return fmt.Errorf("host %q must be loopback (127.0.0.1, ::1, or localhost)", host)
	}
	return nil
}

func validateLHMURL(raw string) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.EqualFold(trimmed, "off") || strings.EqualFold(trimmed, "disabled") {
		return nil
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return err
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("scheme %q must be http or https", u.Scheme)
	}
	if u.Host == "" {
		return errors.New("missing host")
	}
	return validateLoopbackHost(u.Hostname())
}

func validateThreshold(name string, t Threshold) error {
	if t.Warn <= 0 || t.Warn > 100 || t.Crit <= 0 || t.Crit > 100 || t.Warn >= t.Crit {
		return fmt.Errorf("%w: %s thresholds must satisfy 0 < warn < crit <= 100", ErrInvalidConfig, name)
	}
	return nil
}

func readFileInDir(dir, name string) ([]byte, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}

func writeFileAtomic(dir, name string, data []byte, perm os.FileMode) error {
	tmp, err := os.CreateTemp(dir, "."+name+".*.tmp")
	if err != nil {
		return fmt.Errorf("create temp %s: %w", name, err)
	}
	tmpPath := tmp.Name()
	success := false
	defer func() {
		if !success {
			_ = os.Remove(tmpPath)
		}
	}()
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temp %s: %w", name, err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp %s: %w", name, err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync temp %s: %w", name, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp %s: %w", name, err)
	}
	dst := filepath.Join(dir, name)
	if err := os.Rename(tmpPath, dst); err != nil {
		return fmt.Errorf("rename %s: %w", name, err)
	}
	success = true
	return nil
}
