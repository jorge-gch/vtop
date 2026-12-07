package format

import (
	"math"
	"strings"
	"testing"
)

func floatPtr(v float64) *float64 { return &v }

func TestClampPercent(t *testing.T) {
	if got := ClampPercent(-10); got != 0 {
		t.Errorf("got %v, want 0", got)
	}
	if got := ClampPercent(150); got != 100 {
		t.Errorf("got %v, want 100", got)
	}
	if got := ClampPercent(math.NaN()); got != 0 {
		t.Errorf("got %v, want 0", got)
	}
	if got := ClampPercent(42.5); got != 42.5 {
		t.Errorf("got %v, want 42.5", got)
	}
}

func TestBytes(t *testing.T) {
	cases := []struct {
		in   uint64
		prec int
		want string
	}{
		{0, 1, "0 B"},
		{512, 1, "512 B"},
		{1024, 1, "1.0 KiB"},
		{1536, 1, "1.5 KiB"},
		{1024 * 1024, 1, "1.0 MiB"},
		{8 * 1024 * 1024 * 1024, 2, "8.00 GiB"},
	}
	for _, tc := range cases {
		if got := Bytes(tc.in, tc.prec); got != tc.want {
			t.Errorf("Bytes(%d, %d) = %q, want %q", tc.in, tc.prec, got, tc.want)
		}
	}
}

func TestBytesRate(t *testing.T) {
	if got := BytesRate(0); got != "0 B/s" {
		t.Errorf("got %q, want 0 B/s", got)
	}
	if got := BytesRate(-10); got != "0 B/s" {
		t.Errorf("got %q, want 0 B/s", got)
	}
	if got := BytesRate(2048); got != "2.0 KiB/s" {
		t.Errorf("got %q, want 2.0 KiB/s", got)
	}
}

func TestDuration(t *testing.T) {
	cases := []struct {
		in   *float64
		want string
	}{
		{nil, "N/A"},
		{floatPtr(-5), "0s"},
		{floatPtr(45), "45s"},
		{floatPtr(125), "2m 05s"},
		{floatPtr(3665), "1h 01m"},
		{floatPtr(90061), "1d 1h 1m"},
	}
	for _, tc := range cases {
		if got := Duration(tc.in); got != tc.want {
			t.Errorf("Duration(%v) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestPercentFrequencyTemperature(t *testing.T) {
	if got := Percent(nil, 1); got != "N/A" {
		t.Errorf("Percent(nil) = %q", got)
	}
	if got := Percent(floatPtr(12.34), 1); got != "12.3%" {
		t.Errorf("Percent = %q", got)
	}
	if got := Frequency(nil); got != "N/A" {
		t.Errorf("Frequency(nil) = %q", got)
	}
	if got := Frequency(floatPtr(800)); got != "800 MHz" {
		t.Errorf("Frequency(800) = %q", got)
	}
	if got := Frequency(floatPtr(3450)); got != "3.45 GHz" {
		t.Errorf("Frequency(3450) = %q", got)
	}
	if got := Temperature(nil); got != "N/A" {
		t.Errorf("Temperature(nil) = %q", got)
	}
	if got := Temperature(floatPtr(54.26)); got != "54.3 °C" {
		t.Errorf("Temperature = %q", got)
	}
}

func TestRenderBarsAndSparkline(t *testing.T) {
	if got := RenderBar(50, 10); got != "█████░░░░░" {
		t.Errorf("RenderBar(50, 10) = %q", got)
	}
	if got := RenderBar(50, 0); got != "" {
		t.Errorf("RenderBar(50, 0) = %q", got)
	}
	if got := len([]rune(RenderSmoothBar(37.5, 10))); got != 10 {
		t.Errorf("RenderSmoothBar rune len = %d, want 10", got)
	}
	spark := RenderSparkline([]float64{0, 50, 100}, 5)
	if len([]rune(spark)) != 5 {
		t.Errorf("RenderSparkline len = %d, want 5", len([]rune(spark)))
	}
	if !strings.HasPrefix(spark, "  ") || !strings.HasSuffix(spark, "█") {
		t.Errorf("unexpected sparkline: %q", spark)
	}
}

func TestEndpointAndTruncate(t *testing.T) {
	if got := Endpoint("", 0, false); got != "—" {
		t.Errorf("got %q", got)
	}
	if got := Endpoint("127.0.0.1", 8080, true); got != "127.0.0.1:8080" {
		t.Errorf("got %q", got)
	}
	if got := Endpoint("::1", 443, true); got != "[::1]:443" {
		t.Errorf("got %q", got)
	}
	if got := Truncate("hello-world", 5); got != "hell…" {
		t.Errorf("Truncate = %q", got)
	}
	if got := Truncate("short", 10); got != "short" {
		t.Errorf("Truncate = %q", got)
	}
}
