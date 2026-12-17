package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/jorge-gch/vtop/internal/collector"
	"github.com/jorge-gch/vtop/internal/format"
)

func renderMemoryView(
	styles Styles,
	info *collector.MemoryInfo,
	ramSamples []float64,
	width int,
) string {
	if width < 40 {
		width = 40
	}
	if info == nil {
		return styles.Muted.Render("  Collecting memory metrics...")
	}

	heading := styles.SectionTitle.Render("Memory monitor")

	var top string
	if width >= 78 {
		leftW := (width - 1) / 2
		rightW := width - 1 - leftW
		top = lipgloss.JoinHorizontal(lipgloss.Top,
			renderRAMCard(styles, info.RAM, leftW),
			" ",
			renderSwapCard(styles, info.Swap, rightW),
		)
	} else {
		top = lipgloss.JoinVertical(lipgloss.Left,
			renderRAMCard(styles, info.RAM, width),
			renderSwapCard(styles, info.Swap, width),
		)
	}

	histPanel := styles.RenderPanel(
		"RAM usage history",
		styles.RenderSparklineSummary(ramSamples, max(12, width-6)),
		width,
	)

	return lipgloss.JoinVertical(lipgloss.Left, heading, top, histPanel)
}

func renderRAMCard(styles Styles, ram *collector.RAMInfo, width int) string {
	if ram == nil {
		return styles.RenderPanel("RAM", styles.Danger.Render("unavailable"), width)
	}
	barW := max(12, width-14)
	gauge := styles.RenderGauge(ram.Percent, barW) + " " +
		styles.UsageStyle(ram.Percent).Bold(true).Render(format.PercentValue(ram.Percent, 1))

	freeStr := format.Bytes(ram.FreeBytes, 1)
	if ram.FreeUnavailable {
		freeStr = "N/A"
	}
	cachedStr := format.Bytes(ram.CachedBytes, 1)
	if ram.CachedUnavailable {
		cachedStr = "N/A"
	}
	buffersStr := format.Bytes(ram.BuffersBytes, 1)
	if ram.BuffersUnavailable {
		buffersStr = "N/A"
	}

	lines := []string{
		gauge,
		"",
		styles.RenderKV("Total", 10, styles.Value.Render(format.Bytes(ram.TotalBytes, 1))),
		styles.RenderKV("Used", 10, styles.Value.Bold(true).Render(format.Bytes(ram.UsedBytes, 1))),
		styles.RenderKV("Available", 10, styles.Success.Render(format.Bytes(ram.AvailableBytes, 1))),
		styles.RenderKV("Free", 10, styles.Value.Render(freeStr)),
		styles.RenderKV("Cached", 10, styles.Muted.Render(cachedStr)),
		styles.RenderKV("Buffers", 10, styles.Muted.Render(buffersStr)),
		styles.RenderKV("Usage", 10, styles.Accent.Render(format.PercentValue(ram.Percent, 1))),
	}
	return styles.RenderPanel("RAM", strings.Join(lines, "\n"), width)
}

func renderSwapCard(styles Styles, swap *collector.SwapInfo, width int) string {
	if swap == nil {
		return styles.RenderPanel("SWAP", styles.Danger.Render("unavailable"), width)
	}
	if swap.TotalBytes == 0 {
		return styles.RenderPanel("SWAP", styles.Muted.Render("not configured"), width)
	}
	barW := max(12, width-14)
	gauge := styles.RenderGauge(swap.Percent, barW) + " " +
		styles.UsageStyle(swap.Percent).Bold(true).Render(format.PercentValue(swap.Percent, 1))

	lines := []string{
		gauge,
		"",
		styles.RenderKV("Total", 10, styles.Value.Render(format.Bytes(swap.TotalBytes, 1))),
		styles.RenderKV("Used", 10, styles.Value.Bold(true).Render(format.Bytes(swap.UsedBytes, 1))),
		styles.RenderKV("Free", 10, styles.Success.Render(format.Bytes(swap.FreeBytes, 1))),
		styles.RenderKV("Usage", 10, styles.Accent.Render(format.PercentValue(swap.Percent, 1))),
	}
	return styles.RenderPanel("SWAP", strings.Join(lines, "\n"), width)
}
