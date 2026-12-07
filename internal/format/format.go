// Package format provides pure, UI-independent formatting helpers for system
// metrics, progress bars, sparklines, and network endpoints.
package format

import (
	"fmt"
	"math"
	"strings"
)

var (
	byteUnits = []string{"B", "KiB", "MiB", "GiB", "TiB", "PiB"}
	sparkBars = []rune("▁▂▃▄▅▆▇█")
	fracBars  = []rune(" ▏▎▍▌▋▊▉█")
)

// ClampPercent constrains a percentage value into [0, 100], converting NaN/Inf safely.
func ClampPercent(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, -1) || v < 0 {
		return 0
	}
	if math.IsInf(v, 1) || v > 100 {
		return 100
	}
	return v
}

// Bytes formats a byte count using binary IEC units (B, KiB, MiB, GiB, TiB, PiB).
func Bytes(value uint64, precision int) string {
	if precision < 0 {
		precision = 1
	}
	size := float64(value)
	for i, unit := range byteUnits {
		if size < 1024 || i == len(byteUnits)-1 {
			if unit == "B" {
				return fmt.Sprintf("%.0f B", size)
			}
			return fmt.Sprintf("%.*f %s", precision, size, unit)
		}
		size /= 1024
	}
	return fmt.Sprintf("%.*f PiB", precision, size)
}

// BytesRate formats a throughput in bytes per second (e.g., "1.4 MiB/s").
func BytesRate(bytesPerSec float64) string {
	if math.IsNaN(bytesPerSec) || math.IsInf(bytesPerSec, 0) || bytesPerSec <= 0 {
		return "0 B/s"
	}
	return Bytes(uint64(math.Round(bytesPerSec)), 1) + "/s"
}

// Duration formats a duration in seconds using the most useful units.
// Returns "N/A" when seconds is nil.
func Duration(seconds *float64) string {
	if seconds == nil || math.IsNaN(*seconds) || math.IsInf(*seconds, 0) {
		return "N/A"
	}
	secs := *seconds
	if secs < 0 {
		secs = 0
	}
	total := int64(secs)
	days := total / 86400
	rem := total % 86400
	hours := rem / 3600
	rem %= 3600
	minutes := rem / 60
	s := rem % 60

	switch {
	case days > 0:
		return fmt.Sprintf("%dd %dh %dm", days, hours, minutes)
	case hours > 0:
		return fmt.Sprintf("%dh %02dm", hours, minutes)
	case minutes > 0:
		return fmt.Sprintf("%dm %02ds", minutes, s)
	default:
		return fmt.Sprintf("%ds", s)
	}
}

// Percent formats a percentage value, or "N/A" when nil.
func Percent(value *float64, precision int) string {
	if value == nil || math.IsNaN(*value) || math.IsInf(*value, 0) {
		return "N/A"
	}
	if precision < 0 {
		precision = 1
	}
	return fmt.Sprintf("%.*f%%", precision, *value)
}

// PercentValue formats a non-optional percentage value.
func PercentValue(value float64, precision int) string {
	return Percent(&value, precision)
}

// Frequency formats a CPU frequency in MHz (switching to GHz at >= 1000 MHz).
func Frequency(mhz *float64) string {
	if mhz == nil || math.IsNaN(*mhz) || math.IsInf(*mhz, 0) || *mhz <= 0 {
		return "N/A"
	}
	if *mhz >= 1000 {
		return fmt.Sprintf("%.2f GHz", *mhz/1000.0)
	}
	return fmt.Sprintf("%.0f MHz", *mhz)
}

// Temperature formats a Celsius temperature, or "N/A" when nil.
func Temperature(celsius *float64) string {
	if celsius == nil || math.IsNaN(*celsius) || math.IsInf(*celsius, 0) {
		return "N/A"
	}
	return fmt.Sprintf("%.1f °C", *celsius)
}

// RenderBar renders a crisp Unicode usage bar of the given character width.
func RenderBar(percent float64, width int) string {
	if width <= 0 {
		return ""
	}
	v := ClampPercent(percent)
	filled := int(math.Round(v / 100.0 * float64(width)))
	if filled > width {
		filled = width
	}
	return strings.Repeat("█", filled) + strings.Repeat("░", width-filled)
}

// RenderSmoothBar renders a higher-resolution progress bar using 1/8th Unicode blocks.
func RenderSmoothBar(percent float64, width int) string {
	if width <= 0 {
		return ""
	}
	v := ClampPercent(percent)
	totalEighths := int(math.Round(v / 100.0 * float64(width*8)))
	full := totalEighths / 8
	rem := totalEighths % 8
	if full >= width {
		return strings.Repeat("█", width)
	}
	var b strings.Builder
	b.Grow(width * 3)
	b.WriteString(strings.Repeat("█", full))
	if rem > 0 {
		b.WriteRune(fracBars[rem])
		full++
	}
	if width > full {
		b.WriteString(strings.Repeat("░", width-full))
	}
	return b.String()
}

// RenderSparkline renders a slice of 0..100 values as a fixed-width Unicode sparkline.
// If there are fewer samples than width, the left side is padded with spaces;
// if there are more, the most recent `width` samples are shown.
func RenderSparkline(samples []float64, width int) string {
	if width <= 0 {
		return ""
	}
	if len(samples) == 0 {
		return strings.Repeat("▁", width)
	}
	if len(samples) > width {
		samples = samples[len(samples)-width:]
	}
	var b strings.Builder
	b.Grow(width * 3)
	if pad := width - len(samples); pad > 0 {
		b.WriteString(strings.Repeat(" ", pad))
	}
	levels := len(sparkBars) - 1
	for _, s := range samples {
		v := ClampPercent(s)
		idx := int(math.Round(v / 100.0 * float64(levels)))
		if idx < 0 {
			idx = 0
		} else if idx > levels {
			idx = levels
		}
		b.WriteRune(sparkBars[idx])
	}
	return b.String()
}

// Endpoint formats an IP address and port, bracketing IPv6 addresses.
func Endpoint(ip string, port uint16, present bool) string {
	if !present || ip == "" {
		return "—"
	}
	if strings.Contains(ip, ":") {
		return fmt.Sprintf("[%s]:%d", ip, port)
	}
	return fmt.Sprintf("%s:%d", ip, port)
}

// Truncate safely shortens s to at most maxRunes display characters, appending "…" if truncated.
func Truncate(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	if maxRunes == 1 {
		return "…"
	}
	return string(runes[:maxRunes-1]) + "…"
}
