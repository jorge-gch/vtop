package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/jorge-gch/vtop/internal/collector"
	"github.com/jorge-gch/vtop/internal/format"
)

func renderCPUView(
	styles Styles,
	info *collector.CPUInfo,
	samples []float64,
	width int,
) string {
	if width < 40 {
		width = 40
	}
	if info == nil {
		return styles.Muted.Render("  Collecting CPU metrics...")
	}

	heading := styles.SectionTitle.Render("CPU monitor")

	// Top row: Overview + Usage history side-by-side on wide terminals.
	var top string
	if width >= 82 {
		leftW := (width - 1) / 2
		rightW := width - 1 - leftW
		overview := renderCPUOverviewCard(styles, *info, leftW)
		history := renderCPUHistoryCard(styles, *info, samples, rightW)
		top = lipgloss.JoinHorizontal(lipgloss.Top, overview, " ", history)
	} else {
		top = lipgloss.JoinVertical(lipgloss.Left,
			renderCPUOverviewCard(styles, *info, width),
			renderCPUHistoryCard(styles, *info, samples, width),
		)
	}

	cores := renderCPUCoresCard(styles, *info, width)

	return lipgloss.JoinVertical(lipgloss.Left, heading, top, cores)
}

func renderCPUOverviewCard(styles Styles, info collector.CPUInfo, width int) string {
	lines := make([]string, 0, 8)
	if info.ModelName != "" {
		lines = append(lines, styles.Muted.Render(format.Truncate(info.ModelName, max(16, width-6))))
	}
	lines = append(lines, renderCPUSummaryLines(styles, info, width)...)

	if info.Temperature != nil && (info.Temperature.HighCelsius != nil || info.Temperature.CriticalCelsius != nil) {
		var limits []string
		if info.Temperature.HighCelsius != nil {
			limits = append(limits, "high "+format.Temperature(info.Temperature.HighCelsius))
		}
		if info.Temperature.CriticalCelsius != nil {
			limits = append(limits, "crit "+format.Temperature(info.Temperature.CriticalCelsius))
		}
		lines = append(lines, styles.RenderKV("Limits", 6, styles.Muted.Render(strings.Join(limits, " · "))))
	}

	b := info.Breakdown
	ioVal := format.PercentValue(b.IOWait, 1)
	if b.IOWaitUnavailable {
		ioVal = "N/A"
	}
	breakdown := fmt.Sprintf("%s %s  %s %s  %s %s  %s %s",
		styles.Success.Render("usr"), format.PercentValue(b.User, 1),
		styles.Danger.Render("sys"), format.PercentValue(b.System, 1),
		styles.Warning.Render("io"), ioVal,
		styles.Muted.Render("idle"), format.PercentValue(b.Idle, 1),
	)
	lines = append(lines, "", styles.Label.Render("States")+" "+breakdown)

	return styles.RenderPanel("Overview", strings.Join(lines, "\n"), width)
}

func renderCPUHistoryCard(styles Styles, info collector.CPUInfo, samples []float64, width int) string {
	innerW := max(12, width-6)
	gauge := styles.RenderGauge(info.TotalPercent, max(10, innerW-8)) + " " +
		styles.UsageStyle(info.TotalPercent).Bold(true).Render(format.PercentValue(info.TotalPercent, 1))
	body := strings.Join([]string{
		styles.Label.Render("Current load"),
		gauge,
		"",
		styles.Label.Render("Usage history"),
		styles.RenderSparklineSummary(samples, innerW),
	}, "\n")
	return styles.RenderPanel("History", body, width)
}

func renderCPUCoresCard(styles Styles, info collector.CPUInfo, width int) string {
	if len(info.PerCorePercent) == 0 {
		return styles.RenderPanel("Per-core usage", styles.Danger.Render("No per-core data available"), width)
	}

	innerW := max(24, width-4)
	cols := 1
	switch {
	case len(info.PerCorePercent) >= 8 && innerW >= 104:
		cols = 4
	case len(info.PerCorePercent) >= 4 && innerW >= 78:
		cols = 3
	case len(info.PerCorePercent) >= 2 && innerW >= 50:
		cols = 2
	}

	cellW := (innerW - (cols-1)*2) / cols
	barW := max(6, cellW-16)

	rows := (len(info.PerCorePercent) + cols - 1) / cols
	lines := make([]string, 0, rows)
	for r := 0; r < rows; r++ {
		var rowCells []string
		for col := 0; col < cols; col++ {
			idx := col*rows + r
			if idx >= len(info.PerCorePercent) {
				rowCells = append(rowCells, strings.Repeat(" ", cellW))
				continue
			}
			pct := info.PerCorePercent[idx]
			label := styles.Label.Render(fmt.Sprintf("Core %-2d", idx))
			bar := styles.RenderGauge(pct, barW)
			val := styles.UsageStyle(pct).Render(fmt.Sprintf("%6s", format.PercentValue(pct, 1)))
			cell := label + " " + bar + " " + val
			rowCells = append(rowCells, cell)
		}
		lines = append(lines, strings.Join(rowCells, "  "))
	}

	return styles.RenderPanel(
		fmt.Sprintf("Per-core usage (%d logical)", len(info.PerCorePercent)),
		strings.Join(lines, "\n"),
		width,
	)
}
