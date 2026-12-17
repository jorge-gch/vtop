// Package config provides centralized application configuration with support
// for defaults, JSON configuration files, environment variables, and validation.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Build metadata injected at compile time via -ldflags.
var (
	Version   = "1.0.0"
	Commit    = "dev"
	BuildDate = "unknown"
)

const (
	// DefaultRefreshInterval is the default seconds between automatic refreshes.
	DefaultRefreshInterval = 2.0
	// MinRefreshInterval is the fastest automatic refresh interval accepted.
	MinRefreshInterval = 0.5
	// MaxRefreshInterval is the slowest automatic refresh interval accepted.
	MaxRefreshInterval = 30.0

	// DefaultMaxProcessRows is the default cap on rendered process table rows.
	DefaultMaxProcessRows = 500
	// DefaultMaxConnectionRows is the default cap on rendered network rows.
	DefaultMaxConnectionRows = 500
	// DefaultHistorySize is the default rolling sample count for sparklines.
	DefaultHistorySize = 60
)

// ValidSections lists all supported initial section identifiers.
var ValidSections = []string{"dashboard", "cpu", "memory", "processes", "network"}

// ValidThemes lists all supported UI themes.
var ValidThemes = []string{"dark", "ocean", "high-contrast"}

// ValidLogLevels lists all supported structured log levels.
var ValidLogLevels = []string{"debug", "info", "warn", "error"}

// Config holds the runtime configuration for vtop.
type Config struct {
	RefreshInterval   float64 `json:"refresh_interval"`
	MaxProcessRows    int     `json:"max_process_rows"`
	MaxConnectionRows int     `json:"max_connection_rows"`
	HistorySize       int     `json:"history_size"`
	InitialSection    string  `json:"initial_section"`
	Theme             string  `json:"theme"`
	NoColor           bool    `json:"no_color"`
	LogFile           string  `json:"log_file"`
	LogLevel          string  `json:"log_level"`
}

// Default returns a Config populated with sensible defaults.
func Default() Config {
	return Config{
		RefreshInterval:   DefaultRefreshInterval,
		MaxProcessRows:    DefaultMaxProcessRows,
		MaxConnectionRows: DefaultMaxConnectionRows,
		HistorySize:       DefaultHistorySize,
		InitialSection:    "dashboard",
		Theme:             "dark",
		NoColor:           false,
		LogFile:           "",
		LogLevel:          "warn",
	}
}

// ClampRefreshInterval clamps a refresh interval (in seconds) to the supported
// range [MinRefreshInterval, MaxRefreshInterval]. Values <= 0 disable automatic
// refreshing by returning 0.
func ClampRefreshInterval(seconds float64) float64 {
	if math.IsNaN(seconds) || math.IsInf(seconds, 0) {
		return DefaultRefreshInterval
	}
	if seconds <= 0 {
		return 0
	}
	if seconds < MinRefreshInterval {
		return MinRefreshInterval
	}
	if seconds > MaxRefreshInterval {
		return MaxRefreshInterval
	}
	return seconds
}

// RefreshDuration returns the refresh interval as a time.Duration (0 when disabled).
func (c Config) RefreshDuration() time.Duration {
	if c.RefreshInterval <= 0 {
		return 0
	}
	return time.Duration(c.RefreshInterval * float64(time.Second))
}

// DefaultConfigPath returns the platform-appropriate config file path for vtop
// ($XDG_CONFIG_HOME/vtop/config.json if set, otherwise os.UserConfigDir(),
// e.g. ~/.config/vtop/config.json on Linux or %AppData%\vtop\config.json on Windows).
func DefaultConfigPath() string {
	if dir := os.Getenv("XDG_CONFIG_HOME"); dir != "" {
		return filepath.Join(dir, "vtop", "config.json")
	}
	if dir, err := os.UserConfigDir(); err == nil && dir != "" {
		return filepath.Join(dir, "vtop", "config.json")
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".config", "vtop", "config.json")
}

// LoadFile merges settings from a JSON configuration file into c.
// If the file does not exist and optional is true, no error is returned.
func (c *Config) LoadFile(path string, optional bool) error {
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if optional && errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("read config %q: %w", path, err)
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return nil
	}
	if err := json.Unmarshal(data, c); err != nil {
		return fmt.Errorf("parse config %q: %w", path, err)
	}
	return nil
}

// ApplyEnv overlays VTOP_* environment variables and NO_COLOR onto c.
func (c *Config) ApplyEnv() error {
	if raw := strings.TrimSpace(os.Getenv("VTOP_INTERVAL")); raw != "" {
		val, err := strconv.ParseFloat(raw, 64)
		if err != nil || val < 0 || math.IsNaN(val) || math.IsInf(val, 0) {
			return fmt.Errorf("invalid VTOP_INTERVAL %q: must be a non-negative number", raw)
		}
		c.RefreshInterval = ClampRefreshInterval(val)
	}
	if raw := strings.TrimSpace(os.Getenv("VTOP_SECTION")); raw != "" {
		c.InitialSection = strings.ToLower(raw)
	}
	if raw := strings.TrimSpace(os.Getenv("VTOP_THEME")); raw != "" {
		c.Theme = strings.ToLower(raw)
	}
	if raw := strings.TrimSpace(os.Getenv("VTOP_LOG_FILE")); raw != "" {
		c.LogFile = raw
	}
	if raw := strings.TrimSpace(os.Getenv("VTOP_LOG_LEVEL")); raw != "" {
		c.LogLevel = strings.ToLower(raw)
	}
	if raw := strings.TrimSpace(os.Getenv("VTOP_MAX_ROWS")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			return fmt.Errorf("invalid VTOP_MAX_ROWS %q: must be >= 1", raw)
		}
		c.MaxProcessRows = n
		c.MaxConnectionRows = n
	}
	if _, ok := os.LookupEnv("NO_COLOR"); ok {
		c.NoColor = true
	}
	return nil
}

// Validate normalizes and validates every field in c.
func (c *Config) Validate() error {
	if math.IsNaN(c.RefreshInterval) || math.IsInf(c.RefreshInterval, 0) || c.RefreshInterval < 0 {
		return fmt.Errorf("refresh_interval must be zero or greater (got %v)", c.RefreshInterval)
	}
	c.RefreshInterval = ClampRefreshInterval(c.RefreshInterval)

	if c.MaxProcessRows < 1 {
		return fmt.Errorf("max_process_rows must be >= 1 (got %d)", c.MaxProcessRows)
	}
	if c.MaxConnectionRows < 1 {
		return fmt.Errorf("max_connection_rows must be >= 1 (got %d)", c.MaxConnectionRows)
	}
	if c.HistorySize < 2 {
		return fmt.Errorf("history_size must be >= 2 (got %d)", c.HistorySize)
	}

	c.InitialSection = strings.ToLower(strings.TrimSpace(c.InitialSection))
	if !contains(ValidSections, c.InitialSection) {
		return fmt.Errorf("invalid section %q (valid: %s)", c.InitialSection, strings.Join(ValidSections, ", "))
	}

	c.Theme = strings.ToLower(strings.TrimSpace(c.Theme))
	if !contains(ValidThemes, c.Theme) {
		return fmt.Errorf("invalid theme %q (valid: %s)", c.Theme, strings.Join(ValidThemes, ", "))
	}

	c.LogLevel = strings.ToLower(strings.TrimSpace(c.LogLevel))
	if !contains(ValidLogLevels, c.LogLevel) {
		return fmt.Errorf("invalid log_level %q (valid: %s)", c.LogLevel, strings.Join(ValidLogLevels, ", "))
	}

	return nil
}

func contains(list []string, target string) bool {
	for _, item := range list {
		if item == target {
			return true
		}
	}
	return false
}
