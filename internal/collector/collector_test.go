package collector

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestNewFactoryReturnsProvider(t *testing.T) {
	p := New()
	if p == nil {
		t.Fatal("collector.New() returned nil")
	}
	// Verify sub-interface satisfaction at compile/runtime.
	var (
		_ SystemCollector  = p
		_ CPUCollector     = p
		_ MemoryCollector  = p
		_ DiskCollector    = p
		_ ProcessCollector = p
		_ NetworkCollector = p
		_ ProcessSignaler  = p
	)
}

func TestHistoryRingBuffer(t *testing.T) {
	h := NewHistory(3)
	h.Append(-10)
	h.Append(25)
	h.Append(150)
	h.Append(50)

	if h.Len() != 3 {
		t.Fatalf("Len() = %d, want 3", h.Len())
	}
	got := h.Samples()
	want := []float64{25, 100, 50}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("sample[%d] = %v, want %v", i, got[i], want[i])
		}
	}
}

func TestSignalNamesAndValidation(t *testing.T) {
	cases := []struct {
		sig  Signal
		want string
	}{
		{SigTERM, "SIGTERM"},
		{SigKILL, "SIGKILL"},
		{SigHUP, "SIGHUP"},
		{SigSTOP, "SIGSTOP"},
		{SigCONT, "SIGCONT"},
		{Signal(999), "SIGNAL"},
	}
	for _, tc := range cases {
		if got := tc.sig.Name(); got != tc.want {
			t.Errorf("Signal(%d).Name() = %q, want %q", tc.sig, got, tc.want)
		}
	}

	if res, ok := validateSignalTarget(0, SigTERM, 100); ok || res.Message != "Invalid PID" {
		t.Errorf("PID 0 validation = (%+v, %v)", res, ok)
	}
	if res, ok := validateSignalTarget(-5, SigKILL, 100); ok || res.Message != "Invalid PID" {
		t.Errorf("PID -5 validation = (%+v, %v)", res, ok)
	}
	if res, ok := validateSignalTarget(100, SigTERM, 100); ok || res.Message != "Refusing to signal vtop itself" {
		t.Errorf("self PID validation = (%+v, %v)", res, ok)
	}
	if _, ok := validateSignalTarget(42, SigTERM, 100); !ok {
		t.Errorf("expected PID 42 to pass validation")
	}
}

func TestProcessInfoIsDangerous(t *testing.T) {
	dangerous := []ProcessInfo{
		{PID: 1, Username: "alice"},
		{PID: 200, Username: "root"},
		{PID: 200, Username: "ROOT"},
		{PID: 200, Username: "SYSTEM"},
		{PID: 200, Username: `NT AUTHORITY\SYSTEM`},
		{PID: 200, Username: `NT AUTHORITY\LOCAL SERVICE`},
		{PID: 200, Username: `NT AUTHORITY\NETWORK SERVICE`},
		{PID: 200, Username: `WORKGROUP\SYSTEM`},
	}
	for _, p := range dangerous {
		if !p.IsDangerous() {
			t.Errorf("expected IsDangerous()=true for %+v", p)
		}
	}

	safe := ProcessInfo{PID: 1234, Username: "alice"}
	if safe.IsDangerous() {
		t.Errorf("expected IsDangerous()=false for %+v", safe)
	}
}

func TestNetRateTracker(t *testing.T) {
	tr := newNetRateTracker()
	t0 := time.Unix(1700000000, 0)

	first := tr.update([]rawNetInterface{
		{name: "lo", rxBytes: 100, txBytes: 100, isLoopback: true},
		{name: "Ethernet", rxBytes: 1000, txBytes: 2000, isLoopback: false},
	}, t0)
	if len(first) != 2 || first[0].Name != "Ethernet" || first[1].Name != "lo" {
		t.Fatalf("unexpected ordering: %+v", first)
	}
	if first[0].RxBytesPerSec != 0 || first[0].TxBytesPerSec != 0 {
		t.Errorf("first sample rates should be 0, got %+v", first[0])
	}

	second := tr.update([]rawNetInterface{
		{name: "lo", rxBytes: 500, txBytes: 500, isLoopback: true},
		{name: "Ethernet", rxBytes: 3000, txBytes: 6000, isLoopback: false},
	}, t0.Add(2*time.Second))
	if second[0].RxBytesPerSec != 1000 || second[0].TxBytesPerSec != 2000 {
		t.Errorf("unexpected Ethernet rates: %+v", second[0])
	}
	if second[1].RxBytesPerSec != 200 || second[1].TxBytesPerSec != 200 {
		t.Errorf("unexpected loopback rates: %+v", second[1])
	}
}

func TestSortDisksAndConnections(t *testing.T) {
	disks := []DiskUsage{
		{Mountpoint: `D:\`},
		{Mountpoint: `C:\`},
		{Mountpoint: `E:\`},
	}
	sortDisks(disks)
	if disks[0].Mountpoint != `C:\` || disks[1].Mountpoint != `D:\` || disks[2].Mountpoint != `E:\` {
		t.Errorf("unexpected Windows disk sort: %+v", disks)
	}

	unixDisks := []DiskUsage{
		{Mountpoint: "/var"},
		{Mountpoint: "/"},
		{Mountpoint: "/home"},
	}
	sortDisks(unixDisks)
	if unixDisks[0].Mountpoint != "/" || unixDisks[1].Mountpoint != "/home" {
		t.Errorf("unexpected Unix disk sort: %+v", unixDisks)
	}

	conns := []NetworkConnection{
		{Protocol: "udp", LocalPort: 53, LocalIP: "::1"},
		{Protocol: "tcp", LocalPort: 443, LocalIP: "0.0.0.0"},
		{Protocol: "tcp", LocalPort: 80, LocalIP: "0.0.0.0"},
	}
	sortNetworkConnections(conns)
	if conns[0].Protocol != "tcp" || conns[0].LocalPort != 80 || conns[2].Protocol != "udp" {
		t.Errorf("unexpected connection sort: %+v", conns)
	}
}

func TestUnsupportedCollectorGracefulFallback(t *testing.T) {
	u := NewUnsupportedCollector("plan9")
	ctx := context.Background()

	dash := u.Dashboard(ctx)
	if !strings.Contains(dash.System.Distribution.PrettyName, "unsupported") {
		t.Errorf("unexpected unsupported distro: %+v", dash.System.Distribution)
	}
	if dash.System.LoadAverage != nil || dash.CPU.Temperature != nil || !dash.CPU.Breakdown.IOWaitUnavailable {
		t.Errorf("unexpected unsupported metrics: %+v", dash)
	}
	if dash.Memory.RAM != nil || dash.Memory.Swap != nil {
		t.Errorf("expected nil memory on unsupported OS")
	}
	if netInfo := u.NetworkInfo(ctx); !strings.Contains(netInfo.Error, "not supported") {
		t.Errorf("expected unsupported network error, got %+v", netInfo)
	}
	if res := u.SendSignal(42, SigTERM); res.Success || !strings.Contains(res.Message, "not supported") {
		t.Errorf("expected unsupported signal message, got %+v", res)
	}
	if _, ok := u.ProcessDetails(ctx, 42); ok {
		t.Errorf("expected ProcessDetails false on unsupported OS")
	}
}

func TestWindowsHelpers(t *testing.T) {
	prev := winCPUSample{user: 10.0, system: 5.0, idle: 85.0, irq: 0.0}
	cur := winCPUSample{user: 15.0, system: 7.0, idle: 87.5, irq: 0.5}
	// Deltas: user=5, sys=2.5, idle=2.5 -> total=10 -> busy=75%, user=50%, sys=25%, idle=25%.
	busy, bd := computeWindowsCPUDelta(prev, cur)
	if busy < 74.9 || busy > 75.1 {
		t.Errorf("busy = %v, want 75.0", busy)
	}
	if bd.User < 49.9 || bd.User > 50.1 || bd.System < 24.9 || bd.System > 25.1 || bd.Idle < 24.9 || bd.Idle > 25.1 {
		t.Errorf("unexpected breakdown: %+v", bd)
	}
	if !bd.IOWaitUnavailable {
		t.Errorf("expected IOWaitUnavailable = true for Windows CPU breakdown")
	}

	if pct := computeWindowsProcCPUPercent(1.0, 2.5, 3.0); pct < 49.9 || pct > 50.1 {
		t.Errorf("proc CPU%% = %v, want 50.0", pct)
	}
	if pct := computeWindowsProcCPUPercent(5.0, 4.0, 2.0); pct != 0 {
		t.Errorf("expected 0 when counter decreases, got %v", pct)
	}

	dist := buildWindowsDistribution("Microsoft Windows 11 Pro", "23H2")
	if dist.PrettyName != "Microsoft Windows 11 Pro 23H2" {
		t.Errorf("PrettyName = %q", dist.PrettyName)
	}
	distDup := buildWindowsDistribution("Microsoft Windows 11 23H2", "23H2")
	if distDup.PrettyName != "Microsoft Windows 11 23H2" {
		t.Errorf("duplicate version should not repeat: %q", distDup.PrettyName)
	}

	if got := normalizeWindowsNetStatus("tcp", "FIN_WAIT_1"); got != "FIN_WAIT1" {
		t.Errorf("FIN_WAIT_1 -> %q", got)
	}
	if got := normalizeWindowsNetStatus("udp", ""); got != "NONE" {
		t.Errorf("udp empty -> %q", got)
	}
	if !isWindowsLoopbackInterface("Loopback Pseudo-Interface 1") || isWindowsLoopbackInterface("Wi-Fi") {
		t.Errorf("loopback detection failed")
	}

	sw := computeSwapFromTotals(2<<30, 6<<30)
	if sw.TotalBytes != 8<<30 || sw.Percent != 25.0 {
		t.Errorf("unexpected swap calculation: %+v", sw)
	}
}
