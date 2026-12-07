// Command vtop is a fast, keyboard-driven interactive real-time system monitor
// for Linux terminals, written in Go.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/jorge-gch/vtop/internal/collector"
	"github.com/jorge-gch/vtop/internal/config"
	"github.com/jorge-gch/vtop/internal/tui"
)

func main() {
	provider := collector.NewLinuxCollector()
	code := run(os.Args[1:], os.Stdout, os.Stderr, provider, runTUI)
	os.Exit(code)
}

func runTUI(model tui.Model) error {
	p := tea.NewProgram(
		model,
		tea.WithAltScreen(),
		tea.WithMouseCellMotion(),
		tea.WithReportFocus(),
	)
	_, err := p.Run()
	return err
}

func run(
	args []string,
	stdout, stderr io.Writer,
	provider collector.Provider,
	launch func(tui.Model) error,
) int {
	cfg := config.Default()

	fs := flag.NewFlagSet("vtop", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var (
		showVersion bool
		jsonMode    bool
		configPath  string
		intervalRaw string
		sectionFlag string
		themeFlag   string
		noColorFlag bool
		logFileFlag string
		logLvlFlag  string
	)

	fs.BoolVar(&showVersion, "version", false, "print version and exit")
	fs.BoolVar(&showVersion, "V", false, "print version and exit (shorthand)")
	fs.StringVar(&intervalRaw, "interval", "", fmt.Sprintf("automatic refresh interval in seconds (%g-%g; 0 disables, default %g)", config.MinRefreshInterval, config.MaxRefreshInterval, config.DefaultRefreshInterval))
	fs.StringVar(&intervalRaw, "i", "", "refresh interval shorthand")
	fs.StringVar(&sectionFlag, "section", "", "initial section (dashboard, cpu, memory, processes, network)")
	fs.StringVar(&sectionFlag, "s", "", "initial section shorthand")
	fs.StringVar(&themeFlag, "theme", "", "color theme (dark, ocean, high-contrast)")
	fs.StringVar(&themeFlag, "t", "", "color theme shorthand")
	fs.BoolVar(&noColorFlag, "no-color", false, "disable ANSI colors")
	fs.StringVar(&configPath, "config", "", "path to JSON configuration file")
	fs.StringVar(&logFileFlag, "log-file", "", "write structured logs to file")
	fs.StringVar(&logLvlFlag, "log-level", "", "log level (debug, info, warn, error)")
	fs.BoolVar(&jsonMode, "json", false, "collect a single system snapshot as JSON and exit")

	fs.Usage = func() {
		fmt.Fprintf(stderr, "vtop (Vital Top) — interactive real-time system monitor for the terminal.\n\n")
		fmt.Fprintf(stderr, "Usage:\n  vtop [options]\n\nOptions:\n")
		fmt.Fprintf(stderr, "  -i, --interval SECONDS   Automatic refresh interval (%g-%g; 0 disables, default %g)\n",
			config.MinRefreshInterval, config.MaxRefreshInterval, config.DefaultRefreshInterval)
		fmt.Fprintf(stderr, "  -s, --section NAME       Initial section (dashboard, cpu, memory, processes, network)\n")
		fmt.Fprintf(stderr, "  -t, --theme NAME         Color theme (dark, ocean, high-contrast)\n")
		fmt.Fprintf(stderr, "      --no-color           Disable ANSI color output (also honors NO_COLOR)\n")
		fmt.Fprintf(stderr, "      --config PATH        Path to JSON configuration file\n")
		fmt.Fprintf(stderr, "      --log-file PATH      Write structured logs to file\n")
		fmt.Fprintf(stderr, "      --log-level LEVEL    Log level (debug, info, warn, error)\n")
		fmt.Fprintf(stderr, "      --json               Print one-shot JSON system snapshot and exit\n")
		fmt.Fprintf(stderr, "  -V, --version            Print version and exit\n")
		fmt.Fprintf(stderr, "  -h, --help               Show this help and exit\n")
	}

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	if showVersion {
		fmt.Fprintf(stdout, "vtop %s\n", config.Version)
		return 0
	}

	// Precedence: Defaults < Config File < Env Vars < CLI Flags.
	if configPath != "" {
		if err := cfg.LoadFile(configPath, false); err != nil {
			fmt.Fprintf(stderr, "vtop: %v\n", err)
			return 2
		}
	} else {
		if err := cfg.LoadFile(config.DefaultConfigPath(), true); err != nil {
			fmt.Fprintf(stderr, "vtop: %v\n", err)
			return 2
		}
	}

	if err := cfg.ApplyEnv(); err != nil {
		fmt.Fprintf(stderr, "vtop: %v\n", err)
		return 2
	}

	if intervalRaw != "" {
		secs, err := strconv.ParseFloat(strings.TrimSpace(intervalRaw), 64)
		if err != nil || math.IsNaN(secs) || math.IsInf(secs, 0) {
			fmt.Fprintf(stderr, "vtop: invalid interval %q\n", intervalRaw)
			return 2
		}
		if secs < 0 {
			fmt.Fprintf(stderr, "vtop: interval must be zero or greater\n")
			return 2
		}
		cfg.RefreshInterval = config.ClampRefreshInterval(secs)
	}
	if sectionFlag != "" {
		cfg.InitialSection = sectionFlag
	}
	if themeFlag != "" {
		cfg.Theme = themeFlag
	}
	if noColorFlag {
		cfg.NoColor = true
	}
	if logFileFlag != "" {
		cfg.LogFile = logFileFlag
	}
	if logLvlFlag != "" {
		cfg.LogLevel = logLvlFlag
	}

	if err := cfg.Validate(); err != nil {
		fmt.Fprintf(stderr, "vtop: %v\n", err)
		return 2
	}

	logger, closeLog, err := buildLogger(cfg)
	if err != nil {
		fmt.Fprintf(stderr, "vtop: %v\n", err)
		return 1
	}
	defer closeLog()

	if jsonMode {
		return runJSONSnapshot(stdout, stderr, provider)
	}

	logger.Info("starting vtop",
		"version", config.Version,
		"interval", cfg.RefreshInterval,
		"section", cfg.InitialSection,
		"theme", cfg.Theme,
	)

	model := tui.NewModel(provider, cfg, logger)
	if err := launch(model); err != nil {
		logger.Error("tui exited with error", "error", err)
		fmt.Fprintf(stderr, "vtop: %v\n", err)
		return 1
	}
	return 0
}

func runJSONSnapshot(stdout, stderr io.Writer, provider collector.Provider) int {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Prime CPU counters with a short non-blocking initial read before taking snapshot.
	_ = provider.CPUInfo(ctx)
	time.Sleep(150 * time.Millisecond)

	dash := provider.Dashboard(ctx)
	snap := collector.FullSnapshot{
		Timestamp: time.Now().UTC(),
		System:    dash.System,
		CPU:       dash.CPU,
		Memory:    dash.Memory,
		Disks:     dash.Disks,
		Processes: provider.Processes(ctx),
		Network:   provider.NetworkInfo(ctx),
	}

	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(snap); err != nil {
		fmt.Fprintf(stderr, "vtop: encode json: %v\n", err)
		return 1
	}
	return 0
}

func buildLogger(cfg config.Config) (*slog.Logger, func(), error) {
	if cfg.LogFile == "" {
		return slog.New(slog.NewTextHandler(io.Discard, nil)), func() {}, nil
	}
	f, err := os.OpenFile(cfg.LogFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, func() {}, fmt.Errorf("open log file %q: %w", cfg.LogFile, err)
	}
	var level slog.Level
	switch cfg.LogLevel {
	case "debug":
		level = slog.LevelDebug
	case "info":
		level = slog.LevelInfo
	case "error":
		level = slog.LevelError
	default:
		level = slog.LevelWarn
	}
	handler := slog.NewTextHandler(f, &slog.HandlerOptions{Level: level})
	return slog.New(handler), func() { _ = f.Close() }, nil
}
