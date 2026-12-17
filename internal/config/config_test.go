package config

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestClampRefreshInterval(t *testing.T) {
	tests := []struct {
		name string
		in   float64
		want float64
	}{
		{"zero disables", 0, 0},
		{"negative disables", -5, 0},
		{"below minimum clamps", 0.01, MinRefreshInterval},
		{"within range", 2.5, 2.5},
		{"above maximum clamps", 120, MaxRefreshInterval},
		{"NaN falls back", math.NaN(), DefaultRefreshInterval},
		{"Inf falls back", math.Inf(1), DefaultRefreshInterval},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := ClampRefreshInterval(tc.in); got != tc.want {
				t.Fatalf("ClampRefreshInterval(%v) = %v, want %v", tc.in, got, tc.want)
			}
		})
	}
}

func TestDefaultConfigIsValid(t *testing.T) {
	cfg := Default()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Default().Validate() unexpected error: %v", err)
	}
	if cfg.RefreshDuration() != 2*time.Second {
		t.Fatalf("RefreshDuration() = %v, want 2s", cfg.RefreshDuration())
	}
}

func TestLoadFileAndValidation(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	content := `{
		"refresh_interval": 0.1,
		"max_process_rows": 250,
		"initial_section": "CPU",
		"theme": "ocean",
		"log_level": "debug"
	}`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg := Default()
	if err := cfg.LoadFile(path, false); err != nil {
		t.Fatalf("LoadFile() error = %v", err)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}

	if cfg.RefreshInterval != MinRefreshInterval {
		t.Errorf("RefreshInterval = %v, want %v", cfg.RefreshInterval, MinRefreshInterval)
	}
	if cfg.MaxProcessRows != 250 {
		t.Errorf("MaxProcessRows = %d, want 250", cfg.MaxProcessRows)
	}
	if cfg.InitialSection != "cpu" {
		t.Errorf("InitialSection = %q, want %q", cfg.InitialSection, "cpu")
	}
	if cfg.Theme != "ocean" {
		t.Errorf("Theme = %q, want %q", cfg.Theme, "ocean")
	}
	if cfg.LogLevel != "debug" {
		t.Errorf("LogLevel = %q, want %q", cfg.LogLevel, "debug")
	}
}

func TestLoadOptionalMissingFile(t *testing.T) {
	cfg := Default()
	if err := cfg.LoadFile(filepath.Join(t.TempDir(), "missing.json"), true); err != nil {
		t.Fatalf("optional LoadFile() returned error: %v", err)
	}
	if err := cfg.LoadFile(filepath.Join(t.TempDir(), "missing.json"), false); err == nil {
		t.Fatalf("required LoadFile() expected error, got nil")
	}
}

func TestApplyEnv(t *testing.T) {
	t.Setenv("VTOP_INTERVAL", "5")
	t.Setenv("VTOP_SECTION", "network")
	t.Setenv("VTOP_THEME", "high-contrast")
	t.Setenv("VTOP_MAX_ROWS", "100")
	t.Setenv("NO_COLOR", "1")

	cfg := Default()
	if err := cfg.ApplyEnv(); err != nil {
		t.Fatalf("ApplyEnv() error = %v", err)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
	if cfg.RefreshInterval != 5 {
		t.Errorf("RefreshInterval = %v, want 5", cfg.RefreshInterval)
	}
	if cfg.InitialSection != "network" {
		t.Errorf("InitialSection = %q, want network", cfg.InitialSection)
	}
	if cfg.Theme != "high-contrast" {
		t.Errorf("Theme = %q, want high-contrast", cfg.Theme)
	}
	if cfg.MaxProcessRows != 100 || cfg.MaxConnectionRows != 100 {
		t.Errorf("Max rows = (%d, %d), want (100, 100)", cfg.MaxProcessRows, cfg.MaxConnectionRows)
	}
	if !cfg.NoColor {
		t.Error("expected NoColor = true when NO_COLOR is set")
	}
}

func TestValidateRejectsInvalidValues(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Config)
	}{
		{"negative interval", func(c *Config) { c.RefreshInterval = -1 }},
		{"bad section", func(c *Config) { c.InitialSection = "unknown" }},
		{"bad theme", func(c *Config) { c.Theme = "neon" }},
		{"bad log level", func(c *Config) { c.LogLevel = "trace" }},
		{"zero process rows", func(c *Config) { c.MaxProcessRows = 0 }},
		{"small history", func(c *Config) { c.HistorySize = 1 }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := Default()
			tc.mutate(&cfg)
			if err := cfg.Validate(); err == nil {
				t.Fatalf("expected validation error for %s", tc.name)
			}
		})
	}
}

func TestDefaultConfigPath(t *testing.T) {
	customXDG := filepath.Join(t.TempDir(), "xdg")
	t.Setenv("XDG_CONFIG_HOME", customXDG)
	want := filepath.Join(customXDG, "vtop", "config.json")
	if got := DefaultConfigPath(); got != want {
		t.Errorf("DefaultConfigPath() with XDG_CONFIG_HOME = %q, want %q", got, want)
	}

	t.Setenv("XDG_CONFIG_HOME", "")
	if got := DefaultConfigPath(); got == "" || filepath.Base(got) != "config.json" {
		t.Errorf("DefaultConfigPath() fallback = %q, expected .../vtop/config.json", got)
	}
}
