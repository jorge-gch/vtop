// Package tui implements the interactive terminal user interface for vtop
// using Charmbracelet Bubble Tea and Lip Gloss.
package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/jorge-gch/vtop/internal/format"
)

// Palette defines the semantic color tokens for a UI theme.
type Palette struct {
	Bg        lipgloss.TerminalColor
	Surface   lipgloss.TerminalColor
	Border    lipgloss.TerminalColor
	Accent    lipgloss.TerminalColor
	AccentDim lipgloss.TerminalColor
	Text      lipgloss.TerminalColor
	Muted     lipgloss.TerminalColor
	Success   lipgloss.TerminalColor
	Warning   lipgloss.TerminalColor
	Danger    lipgloss.TerminalColor
	SelectBg  lipgloss.TerminalColor
	SelectFg  lipgloss.TerminalColor
	HeaderBg  lipgloss.TerminalColor
	SparkLow  lipgloss.TerminalColor
	SparkHigh lipgloss.TerminalColor
}

// Styles holds pre-built Lip Gloss styles derived from a Palette.
type Styles struct {
	Palette Palette
	NoColor bool

	Header       lipgloss.Style
	Title        lipgloss.Style
	Subtitle     lipgloss.Style
	TabBar       lipgloss.Style
	TabInactive  lipgloss.Style
	TabActive    lipgloss.Style
	Panel        lipgloss.Style
	PanelTitle   lipgloss.Style
	SectionTitle lipgloss.Style
	Label        lipgloss.Style
	Value        lipgloss.Style
	Muted        lipgloss.Style
	Accent       lipgloss.Style
	Success      lipgloss.Style
	Warning      lipgloss.Style
	Danger       lipgloss.Style
	TableHeader  lipgloss.Style
	TableRow     lipgloss.Style
	TableRowAlt  lipgloss.Style
	TableCursor  lipgloss.Style
	StatusBar    lipgloss.Style
	FooterBar    lipgloss.Style
	KeyBadge     lipgloss.Style
	SearchBox    lipgloss.Style
	Modal        lipgloss.Style
	ModalDanger  lipgloss.Style
}

// NewStyles constructs a Styles bundle for the named theme.
func NewStyles(theme string, noColor bool) Styles {
	p := paletteForTheme(theme, noColor)

	s := Styles{
		Palette: p,
		NoColor: noColor,
	}

	s.Header = lipgloss.NewStyle().
		Background(p.Surface).
		Foreground(p.Text).
		Padding(0, 1)

	s.Title = lipgloss.NewStyle().
		Foreground(p.Accent).
		Bold(true)

	s.Subtitle = lipgloss.NewStyle().
		Foreground(p.Muted)

	s.TabBar = lipgloss.NewStyle().
		Background(p.Bg).
		Padding(0, 1)

	s.TabInactive = lipgloss.NewStyle().
		Foreground(p.Muted).
		Padding(0, 1)

	s.TabActive = lipgloss.NewStyle().
		Foreground(p.Accent).
		Background(p.Surface).
		Bold(true).
		Padding(0, 1)

	s.Panel = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(p.Border).
		Padding(0, 1)

	s.PanelTitle = lipgloss.NewStyle().
		Foreground(p.Accent).
		Bold(true)

	s.SectionTitle = lipgloss.NewStyle().
		Foreground(p.Text).
		Bold(true)

	s.Label = lipgloss.NewStyle().
		Foreground(p.Muted)

	s.Value = lipgloss.NewStyle().
		Foreground(p.Text)

	s.Muted = lipgloss.NewStyle().
		Foreground(p.Muted)

	s.Accent = lipgloss.NewStyle().
		Foreground(p.Accent).
		Bold(true)

	s.Success = lipgloss.NewStyle().
		Foreground(p.Success)

	s.Warning = lipgloss.NewStyle().
		Foreground(p.Warning)

	s.Danger = lipgloss.NewStyle().
		Foreground(p.Danger)

	s.TableHeader = lipgloss.NewStyle().
		Background(p.HeaderBg).
		Foreground(p.Accent).
		Bold(true)

	s.TableRow = lipgloss.NewStyle().
		Foreground(p.Text)

	s.TableRowAlt = lipgloss.NewStyle().
		Foreground(p.Text)

	s.TableCursor = lipgloss.NewStyle().
		Background(p.SelectBg).
		Foreground(p.SelectFg).
		Bold(true)

	s.StatusBar = lipgloss.NewStyle().
		Background(p.Surface).
		Foreground(p.Muted).
		Padding(0, 1)

	s.FooterBar = lipgloss.NewStyle().
		Background(p.Bg).
		Foreground(p.Muted).
		Padding(0, 1)

	s.KeyBadge = lipgloss.NewStyle().
		Foreground(p.Accent).
		Bold(true)

	s.SearchBox = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(p.Accent).
		Padding(0, 1)

	s.Modal = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(p.Accent).
		Background(p.Surface).
		Foreground(p.Text).
		Padding(1, 2)

	s.ModalDanger = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(p.Danger).
		Background(p.Surface).
		Foreground(p.Text).
		Padding(1, 2)

	return s
}

func paletteForTheme(theme string, noColor bool) Palette {
	if noColor {
		nc := lipgloss.NoColor{}
		return Palette{
			Bg: nc, Surface: nc, Border: nc, Accent: nc, AccentDim: nc,
			Text: nc, Muted: nc, Success: nc, Warning: nc, Danger: nc,
			SelectBg: nc, SelectFg: nc, HeaderBg: nc, SparkLow: nc, SparkHigh: nc,
		}
	}

	switch strings.ToLower(theme) {
	case "ocean":
		return Palette{
			Bg:        lipgloss.Color("#07131c"),
			Surface:   lipgloss.Color("#0e2230"),
			Border:    lipgloss.Color("#1f4056"),
			Accent:    lipgloss.Color("#2dd4bf"),
			AccentDim: lipgloss.Color("#0f766e"),
			Text:      lipgloss.Color("#e2f1f8"),
			Muted:     lipgloss.Color("#7ea1b7"),
			Success:   lipgloss.Color("#34d399"),
			Warning:   lipgloss.Color("#fbbf24"),
			Danger:    lipgloss.Color("#f87171"),
			SelectBg:  lipgloss.Color("#164e63"),
			SelectFg:  lipgloss.Color("#ffffff"),
			HeaderBg:  lipgloss.Color("#0e2230"),
			SparkLow:  lipgloss.Color("#0d9488"),
			SparkHigh: lipgloss.Color("#5eead4"),
		}
	case "high-contrast":
		return Palette{
			Bg:        lipgloss.Color("#000000"),
			Surface:   lipgloss.Color("#121212"),
			Border:    lipgloss.Color("#666666"),
			Accent:    lipgloss.Color("#00e5ff"),
			AccentDim: lipgloss.Color("#0099cc"),
			Text:      lipgloss.Color("#ffffff"),
			Muted:     lipgloss.Color("#cccccc"),
			Success:   lipgloss.Color("#00ff66"),
			Warning:   lipgloss.Color("#ffdd00"),
			Danger:    lipgloss.Color("#ff3333"),
			SelectBg:  lipgloss.Color("#005f87"),
			SelectFg:  lipgloss.Color("#ffffff"),
			HeaderBg:  lipgloss.Color("#1f1f1f"),
			SparkLow:  lipgloss.Color("#00aaff"),
			SparkHigh: lipgloss.Color("#00ffff"),
		}
	default: // "dark" — matches original vtop Slate + Sky palette
		return Palette{
			Bg:        lipgloss.Color("#0b1120"),
			Surface:   lipgloss.Color("#111827"),
			Border:    lipgloss.Color("#1f2937"),
			Accent:    lipgloss.Color("#38bdf8"),
			AccentDim: lipgloss.Color("#1d4ed8"),
			Text:      lipgloss.Color("#e5e7eb"),
			Muted:     lipgloss.Color("#94a3b8"),
			Success:   lipgloss.Color("#22c55e"),
			Warning:   lipgloss.Color("#f59e0b"),
			Danger:    lipgloss.Color("#ef4444"),
			SelectBg:  lipgloss.Color("#1e3a5f"),
			SelectFg:  lipgloss.Color("#ffffff"),
			HeaderBg:  lipgloss.Color("#111827"),
			SparkLow:  lipgloss.Color("#1d4ed8"),
			SparkHigh: lipgloss.Color("#38bdf8"),
		}
	}
}

// UsageStyle returns green (<60%), amber (60–84%), or red (>=85%).
func (s Styles) UsageStyle(percent float64) lipgloss.Style {
	switch {
	case percent >= 85:
		return s.Danger
	case percent >= 60:
		return s.Warning
	default:
		return s.Success
	}
}

// RenderGauge draws a color-coded smooth progress bar of the requested width.
func (s Styles) RenderGauge(percent float64, width int) string {
	if width <= 0 {
		return ""
	}
	bar := format.RenderSmoothBar(percent, width)
	return s.UsageStyle(percent).Render(bar)
}

// RenderPanel wraps a title and body inside a consistently styled rounded card.
func (s Styles) RenderPanel(title, body string, width int) string {
	innerWidth := width - 4 // border (2) + horizontal padding (2)
	if innerWidth < 10 {
		innerWidth = 10
	}
	content := s.PanelTitle.Render(title) + "\n" + body
	return s.Panel.Width(width - 2).Render(content)
}

// RenderKV formats a left-aligned label and value pair.
func (s Styles) RenderKV(label string, labelWidth int, value string) string {
	padded := fmt.Sprintf("%-*s", labelWidth, label)
	return s.Label.Render(padded) + " " + value
}

// RenderSparklineSummary renders a sparkline plus min/avg/max statistics.
func (s Styles) RenderSparklineSummary(samples []float64, width int) string {
	if width < 8 {
		width = 8
	}
	spark := format.RenderSparkline(samples, width)
	styled := lipgloss.NewStyle().Foreground(s.Palette.SparkHigh).Render(spark)
	if len(samples) == 0 {
		return styled + "\n" + s.Muted.Render("collecting samples...")
	}
	minV, maxV, sum := samples[0], samples[0], 0.0
	for _, v := range samples {
		if v < minV {
			minV = v
		}
		if v > maxV {
			maxV = v
		}
		sum += v
	}
	avg := sum / float64(len(samples))
	stats := fmt.Sprintf("min %s  ·  avg %s  ·  max %s  (%d samples)",
		format.PercentValue(minV, 1),
		format.PercentValue(avg, 1),
		format.PercentValue(maxV, 1),
		len(samples),
	)
	return styled + "\n" + s.Muted.Render(stats)
}
