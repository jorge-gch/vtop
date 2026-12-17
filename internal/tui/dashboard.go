package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/jorge-gch/vtop/internal/collector"
	"github.com/jorge-gch/vtop/internal/format"
)

func renderDashboardView(
	styles Styles,
	snap *collector.DashboardSnapshot,
	cpuSamples []float64,
	width int,
) string {
	if width < 40 {
		width = 40
	}
	if snap == nil {
		return styles.Muted.Render("  Collecting system snapshot...")
	}

	heading := styles.SectionTitle.Render("System overview")

	// Top row: System + CPU side-by-side when wide enough.
	var topRow string
	if width >= 78 {
		leftW := (width - 1) / 2
		rightW := width - 1 - leftW
		sysPanel := renderSystemCard(styles, snap.System, leftW)
		cpuPanel := renderDashboardCPUCard(styles, snap.CPU, cpuSamples, rightW)
		topRow = lipgloss.JoinHorizontal(lipgloss.Top, sysPanel, " ", cpuPanel)
	} else {
		topRow = lipgloss.JoinVertical(lipgloss.Left,
			renderSystemCard(styles, snap.System, width),
			renderDashboardCPUCard(styles, snap.CPU, cpuSamples, width),
		)
	}

	memPanel := renderDashboardMemoryCard(styles, snap.Memory, width)

	parts := []string{heading, topRow, memPanel}

	// Bottom row: Disks & Network I/O throughput when available.
	hasDisks := len(snap.Disks) > 0
	hasNet := len(snap.Interfaces) > 0
	if hasDisks || hasNet {
		if width >= 78 && hasDisks && hasNet {
			leftW := (width - 1) / 2
			rightW := width - 1 - leftW
			dPanel := renderDisksCard(styles, snap.Disks, leftW)
			nPanel := renderNetIOCard(styles, snap.Interfaces, rightW)
			parts = append(parts, lipgloss.JoinHorizontal(lipgloss.Top, dPanel, " ", nPanel))
		} else {
			if hasDisks {
				parts = append(parts, renderDisksCard(styles, snap.Disks, width))
			}
			if hasNet {
				parts = append(parts, renderNetIOCard(styles, snap.Interfaces, width))
			}
		}
	}

	return lipgloss.JoinVertical(lipgloss.Left, parts...)
}

func renderSystemCard(styles Styles, info collector.SystemInfo, width int) string {
	maxVal := max(12, width-16)
	load := "N/A"
	if info.LoadAverage != nil {
		load = fmt.Sprintf("%.2f  %.2f  %.2f", info.LoadAverage.One, info.LoadAverage.Five, info.LoadAverage.Fifteen)
	}
	procs := "N/A"
	if info.ProcessCount != nil {
		procs = fmt.Sprintf("%d", *info.ProcessCount)
	}
	kernel := info.Kernel
	if info.Architecture != "" {
		kernel = fmt.Sprintf("%s (%s)", info.Kernel, info.Architecture)
	}

	lines := []string{
		styles.RenderKV("Host", 9, styles.Value.Render(format.Truncate(info.Hostname, maxVal))),
		styles.RenderKV("OS", 9, styles.Value.Render(format.Truncate(info.Distribution.PrettyName, maxVal))),
		styles.RenderKV("Kernel", 9, styles.Value.Render(format.Truncate(kernel, maxVal))),
		styles.RenderKV("Uptime", 9, styles.Value.Render(format.Duration(info.UptimeSeconds))),
		styles.RenderKV("Load", 9, styles.Value.Render(load)),
		styles.RenderKV("Processes", 9, styles.Value.Render(procs)),
	}
	return styles.RenderPanel("System", strings.Join(lines, "\n"), width)
}

func renderDashboardCPUCard(styles Styles, info collector.CPUInfo, samples []float64, width int) string {
	barW := max(10, width-18)
	lines := renderCPUSummaryLines(styles, info, width)
	gauge := styles.RenderGauge(info.TotalPercent, barW)
	lines = append(lines, gauge+" "+styles.UsageStyle(info.TotalPercent).Bold(true).Render(format.PercentValue(info.TotalPercent, 1)))
	if len(samples) > 0 {
		sparkW := max(10, width-12)
		spark := lipgloss.NewStyle().Foreground(styles.Palette.SparkHigh).Render(format.RenderSparkline(samples, sparkW))
		lines = append(lines, styles.Label.Render("Trend")+" "+spark)
	}
	return styles.RenderPanel("CPU", strings.Join(lines, "\n"), width)
}

func renderCPUSummaryLines(styles Styles, info collector.CPUInfo, width int) []string {
	phys := "?"
	if info.PhysicalCores != nil {
		phys = fmt.Sprintf("%d", *info.PhysicalCores)
	}
	temp := "N/A"
	if info.Temperature != nil {
		c := info.Temperature.CurrentCelsius
		temp = format.Temperature(&c)
	}
	freq := "N/A"
	if info.Frequency != nil {
		freq = fmt.Sprintf("%s / %s",
			format.Frequency(info.Frequency.CurrentMHz),
			format.Frequency(info.Frequency.MaxMHz),
		)
	}
	usageStyle := styles.UsageStyle(info.TotalPercent).Bold(true)
	lines := []string{
		styles.RenderKV("Usage", 6, usageStyle.Render(format.PercentValue(info.TotalPercent, 1))),
		styles.RenderKV("Cores", 6, styles.Value.Render(fmt.Sprintf("%s physical / %d logical", phys, info.LogicalCores))),
		styles.RenderKV("Temp", 6, styles.Value.Render(temp)),
		styles.RenderKV("Freq", 6, styles.Value.Render(format.Truncate(freq, max(12, width-13)))),
	}
	return lines
}

func renderDashboardMemoryCard(styles Styles, info collector.MemoryInfo, width int) string {
	barW := max(12, min(36, width-46))
	var lines []string

	if info.RAM == nil {
		lines = append(lines, styles.RenderKV("RAM", 5, styles.Danger.Render("unavailable")))
	} else {
		r := info.RAM
		bar := styles.RenderGauge(r.Percent, barW)
		detail := fmt.Sprintf("%s / %s (%s)",
			styles.Value.Bold(true).Render(format.Bytes(r.UsedBytes, 1)),
			format.Bytes(r.TotalBytes, 1),
			format.PercentValue(r.Percent, 1),
		)
		cachedStr := format.Bytes(r.CachedBytes, 1)
		if r.CachedUnavailable {
			cachedStr = "N/A"
		}
		buffersStr := format.Bytes(r.BuffersBytes, 1)
		if r.BuffersUnavailable {
			buffersStr = "N/A"
		}
		sub := styles.Muted.Render(fmt.Sprintf("      %s available  ·  %s cached  ·  %s buffers",
			format.Bytes(r.AvailableBytes, 1),
			cachedStr,
			buffersStr,
		))
		lines = append(lines, styles.RenderKV("RAM", 5, bar+"  "+detail), sub)
	}

	if info.Swap == nil {
		lines = append(lines, styles.RenderKV("SWAP", 5, styles.Danger.Render("unavailable")))
	} else if info.Swap.TotalBytes == 0 {
		lines = append(lines, styles.RenderKV("SWAP", 5, styles.Muted.Render("not configured")))
	} else {
		sw := info.Swap
		bar := styles.RenderGauge(sw.Percent, barW)
		detail := fmt.Sprintf("%s / %s (%s)  %s",
			styles.Value.Bold(true).Render(format.Bytes(sw.UsedBytes, 1)),
			format.Bytes(sw.TotalBytes, 1),
			format.PercentValue(sw.Percent, 1),
			styles.Muted.Render(format.Bytes(sw.FreeBytes, 1)+" free"),
		)
		lines = append(lines, styles.RenderKV("SWAP", 5, bar+"  "+detail))
	}

	return styles.RenderPanel("Memory", strings.Join(lines, "\n"), width)
}

func renderDisksCard(styles Styles, disks []collector.DiskUsage, width int) string {
	maxShow := 4
	barW := max(8, min(16, width-36))
	lines := make([]string, 0, min(len(disks), maxShow))
	for i, d := range disks {
		if i >= maxShow {
			lines = append(lines, styles.Muted.Render(fmt.Sprintf("+%d more filesystems", len(disks)-maxShow)))
			break
		}
		mp := fmt.Sprintf("%-10s", format.Truncate(d.Mountpoint, 10))
		bar := styles.RenderGauge(d.Percent, barW)
		info := fmt.Sprintf("%s/%s (%s)",
			format.Bytes(d.UsedBytes, 1),
			format.Bytes(d.TotalBytes, 1),
			format.PercentValue(d.Percent, 0),
		)
		lines = append(lines, styles.Label.Render(mp)+" "+bar+" "+styles.Value.Render(info))
	}
	return styles.RenderPanel("Disks", strings.Join(lines, "\n"), width)
}

func renderNetIOCard(styles Styles, ifaces []collector.NetInterfaceStats, width int) string {
	maxShow := 4
	lines := make([]string, 0, min(len(ifaces), maxShow))
	for i, iface := range ifaces {
		if i >= maxShow {
			lines = append(lines, styles.Muted.Render(fmt.Sprintf("+%d more interfaces", len(ifaces)-maxShow)))
			break
		}
		name := fmt.Sprintf("%-10s", format.Truncate(iface.Name, 10))
		rx := styles.Success.Render("↓ " + fmt.Sprintf("%-11s", format.BytesRate(iface.RxBytesPerSec)))
		tx := styles.Accent.Render("↑ " + fmt.Sprintf("%-11s", format.BytesRate(iface.TxBytesPerSec)))
		lines = append(lines, styles.Label.Render(name)+" "+rx+" "+tx)
	}
	return styles.RenderPanel("Network I/O", strings.Join(lines, "\n"), width)
}
