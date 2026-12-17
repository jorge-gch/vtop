package tui

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/jorge-gch/vtop/internal/collector"
	"github.com/jorge-gch/vtop/internal/config"
)

type fakeProvider struct {
	mu sync.Mutex

	dashCalls int
	cpuCalls  int
	memCalls  int
	procCalls int
	netCalls  int

	dashSnap  collector.DashboardSnapshot
	cpuSnap   collector.CPUInfo
	memSnap   collector.MemoryInfo
	procs     []collector.ProcessInfo
	details   map[int]*collector.ProcessDetails
	netSnap   collector.NetworkInfo
	signals   []signalCall
	sigResult func(pid int, sig collector.Signal) collector.ActionResult
}

type signalCall struct {
	pid int
	sig collector.Signal
}

func newFakeProvider() *fakeProvider {
	phys := 2
	uptime := 7200.0
	procCount := 42
	curFreq := 2400.0
	maxFreq := 4000.0
	highTemp := 85.0
	critTemp := 100.0
	ppid := 1
	threads := 4
	nice := 0
	fds := 12
	readB := uint64(4096)
	writeB := uint64(8192)
	runtimeSec := 120.0
	pid20 := 20

	cpu := collector.CPUInfo{
		TotalPercent:   34.5,
		PerCorePercent: []float64{20, 40, 30, 48},
		PhysicalCores:  &phys,
		LogicalCores:   4,
		Frequency:      &collector.CPUFrequency{CurrentMHz: &curFreq, MaxMHz: &maxFreq},
		Temperature:    &collector.CPUTemperature{CurrentCelsius: 52.0, HighCelsius: &highTemp, CriticalCelsius: &critTemp, Label: "Package id 0"},
		Breakdown:      collector.CPUBreakdown{User: 24, System: 8, IOWait: 2.5, Idle: 65.5},
		ModelName:      "Fake Core i7",
	}
	mem := collector.MemoryInfo{
		RAM: &collector.RAMInfo{
			TotalBytes:     8 << 30,
			UsedBytes:      4 << 30,
			AvailableBytes: 4 << 30,
			FreeBytes:      2 << 30,
			CachedBytes:    1 << 30,
			BuffersBytes:   256 << 20,
			Percent:        50.0,
		},
		Swap: &collector.SwapInfo{
			TotalBytes: 2 << 30,
			UsedBytes:  512 << 20,
			FreeBytes:  1536 << 20,
			Percent:    25.0,
		},
	}
	sys := collector.SystemInfo{
		Hostname:      "vtop-test",
		Distribution:  collector.Distribution{Name: "Ubuntu", Version: "24.04", PrettyName: "Ubuntu 24.04 LTS"},
		Kernel:        "6.8.0-test",
		Architecture:  "x86_64",
		UptimeSeconds: &uptime,
		LoadAverage:   &collector.LoadAverage{One: 0.5, Five: 0.4, Fifteen: 0.3},
		ProcessCount:  &procCount,
	}
	ifaces := []collector.NetInterfaceStats{
		{Name: "eth0", RxBytes: 100000, TxBytes: 50000, RxBytesPerSec: 12000, TxBytesPerSec: 4000},
	}

	return &fakeProvider{
		dashSnap: collector.DashboardSnapshot{
			System: sys,
			CPU:    cpu,
			Memory: mem,
			Disks: []collector.DiskUsage{
				{Device: "/dev/sda1", Mountpoint: "/", FSType: "ext4", TotalBytes: 100 << 30, UsedBytes: 45 << 30, FreeBytes: 55 << 30, Percent: 45},
			},
			Interfaces: ifaces,
		},
		cpuSnap: cpu,
		memSnap: mem,
		procs: []collector.ProcessInfo{
			{PID: 1, Name: "systemd", Username: "root", CPUPercent: 0.5, MemoryRSSBytes: 10 << 20, MemoryPercent: 0.1, Status: "sleeping", RuntimeSeconds: &uptime},
			{PID: 20, Name: "worker", Username: "alice", CPUPercent: 62.0, MemoryRSSBytes: 200 << 20, MemoryPercent: 2.5, Status: "running", RuntimeSeconds: &runtimeSec},
			{PID: 30, Name: "db-server", Username: "postgres", CPUPercent: 15.0, MemoryRSSBytes: 500 << 20, MemoryPercent: 6.0, Status: "sleeping", RuntimeSeconds: &runtimeSec},
		},
		details: map[int]*collector.ProcessDetails{
			20: {
				PID: 20, PPID: &ppid, Name: "worker", Username: "alice", Status: "running",
				CPUPercent: 62.0, MemoryRSSBytes: 200 << 20, MemoryPercent: 2.5,
				RuntimeSeconds: &runtimeSec, Cmdline: []string{"/usr/bin/worker", "--jobs=4"},
				Executable: "/usr/bin/worker", CWD: "/srv/worker", NumThreads: &threads, Nice: &nice,
				NumFDs: &fds, ReadBytes: &readB, WriteBytes: &writeB,
			},
		},
		netSnap: collector.NetworkInfo{
			Interfaces: ifaces,
			Connections: []collector.NetworkConnection{
				{Protocol: "tcp", Family: "IPv4", LocalIP: "0.0.0.0", LocalPort: 22, Status: "LISTEN", PID: &pid20, ProcessName: "worker"},
				{Protocol: "tcp", Family: "IPv4", LocalIP: "192.168.1.5", LocalPort: 50000, RemoteIP: "1.1.1.1", RemotePort: 443, HasRemote: true, Status: "ESTABLISHED", PID: &pid20, ProcessName: "worker"},
				{Protocol: "udp", Family: "IPv6", LocalIP: "::1", LocalPort: 53, Status: "NONE"},
			},
		},
	}
}

func (f *fakeProvider) SystemInfo(context.Context) collector.SystemInfo { return f.dashSnap.System }
func (f *fakeProvider) DiskUsage(context.Context) []collector.DiskUsage { return f.dashSnap.Disks }

func (f *fakeProvider) Dashboard(context.Context) collector.DashboardSnapshot {
	f.mu.Lock()
	f.dashCalls++
	snap := f.dashSnap
	f.mu.Unlock()
	return snap
}

func (f *fakeProvider) CPUInfo(context.Context) collector.CPUInfo {
	f.mu.Lock()
	f.cpuCalls++
	snap := f.cpuSnap
	f.mu.Unlock()
	return snap
}

func (f *fakeProvider) MemoryInfo(context.Context) collector.MemoryInfo {
	f.mu.Lock()
	f.memCalls++
	snap := f.memSnap
	f.mu.Unlock()
	return snap
}

func (f *fakeProvider) Processes(context.Context) []collector.ProcessInfo {
	f.mu.Lock()
	f.procCalls++
	out := make([]collector.ProcessInfo, len(f.procs))
	copy(out, f.procs)
	f.mu.Unlock()
	return out
}

func (f *fakeProvider) ProcessDetails(_ context.Context, pid int) (*collector.ProcessDetails, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	d, ok := f.details[pid]
	return d, ok
}

func (f *fakeProvider) NetworkInfo(context.Context) collector.NetworkInfo {
	f.mu.Lock()
	f.netCalls++
	snap := f.netSnap
	f.mu.Unlock()
	return snap
}

func (f *fakeProvider) SendSignal(pid int, sig collector.Signal) collector.ActionResult {
	f.mu.Lock()
	f.signals = append(f.signals, signalCall{pid: pid, sig: sig})
	fn := f.sigResult
	f.mu.Unlock()
	if fn != nil {
		return fn(pid, sig)
	}
	return collector.ActionResult{PID: pid, Signal: sig, Success: true, Message: "Sent " + sig.Name() + " to PID 20"}
}

func execCmd(m Model, cmd tea.Cmd) Model {
	if cmd == nil {
		return m
	}
	msg := cmd()
	if msg == nil {
		return m
	}
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, sub := range batch {
			if sub == nil {
				continue
			}
			// Skip timer ticks in synchronous helper.
			m = execCmdNonTick(m, sub)
		}
		return m
	}
	next, _ := m.Update(msg)
	return next.(Model)
}

func execCmdNonTick(m Model, cmd tea.Cmd) Model {
	ch := make(chan tea.Msg, 1)
	go func() { ch <- cmd() }()
	select {
	case msg := <-ch:
		if msg == nil {
			return m
		}
		if _, isTick := msg.(tickMsg); isTick {
			return m
		}
		if _, isWarm := msg.(warmupMsg); isWarm {
			return m
		}
		next, _ := m.Update(msg)
		return next.(Model)
	case <-time.After(100 * time.Millisecond):
		return m
	}
}

func sendKey(m Model, key string) (Model, tea.Cmd) {
	var msg tea.KeyMsg
	switch key {
	case "enter":
		msg = tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		msg = tea.KeyMsg{Type: tea.KeyEsc}
	case "tab":
		msg = tea.KeyMsg{Type: tea.KeyTab}
	case "shift+tab":
		msg = tea.KeyMsg{Type: tea.KeyShiftTab}
	case "f1":
		msg = tea.KeyMsg{Type: tea.KeyF1}
	case "up":
		msg = tea.KeyMsg{Type: tea.KeyUp}
	case "down":
		msg = tea.KeyMsg{Type: tea.KeyDown}
	case "backspace":
		msg = tea.KeyMsg{Type: tea.KeyBackspace}
	default:
		msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)}
	}
	next, cmd := m.Update(msg)
	return next.(Model), cmd
}

func TestLazyLoadingAndSectionNavigation(t *testing.T) {
	fp := newFakeProvider()
	cfg := config.Default()
	cfg.RefreshInterval = 0 // disable auto-refresh for deterministic counts
	m := NewModel(fp, cfg, nil)

	// Initial load fetches Dashboard only.
	m = execCmd(m, m.Init())
	if fp.dashCalls != 1 || fp.procCalls != 0 || fp.netCalls != 0 {
		t.Fatalf("unexpected initial calls: dash=%d proc=%d net=%d", fp.dashCalls, fp.procCalls, fp.netCalls)
	}
	view := m.View()
	if !strings.Contains(view, "vtop-test") || !strings.Contains(view, "Ubuntu 24.04 LTS") {
		t.Errorf("dashboard missing host/OS info:\n%s", view)
	}

	// Switch to CPU (2) -> loads CPU.
	var cmd tea.Cmd
	m, cmd = sendKey(m, "2")
	m = execCmd(m, cmd)
	if fp.cpuCalls != 1 || !strings.Contains(m.View(), "Fake Core i7") {
		t.Errorf("CPU view failed: calls=%d", fp.cpuCalls)
	}

	// Switch to Memory (3) -> loads Memory.
	m, cmd = sendKey(m, "3")
	m = execCmd(m, cmd)
	if fp.memCalls != 1 || !strings.Contains(m.View(), "Cached") {
		t.Errorf("Memory view failed: calls=%d", fp.memCalls)
	}

	// Switch to Processes (4) -> loads Processes, Network still 0.
	m, cmd = sendKey(m, "4")
	m = execCmd(m, cmd)
	if fp.procCalls != 1 || fp.netCalls != 0 {
		t.Fatalf("lazy load violated: proc=%d net=%d", fp.procCalls, fp.netCalls)
	}

	// Switch to Network (5) -> loads Network.
	m, cmd = sendKey(m, "5")
	m = execCmd(m, cmd)
	if fp.netCalls != 1 || !strings.Contains(m.View(), "LISTEN") {
		t.Errorf("Network view failed: calls=%d", fp.netCalls)
	}
}

func TestPauseFocusAndAutoOffStates(t *testing.T) {
	fp := newFakeProvider()
	cfg := config.Default()
	m := NewModel(fp, cfg, nil)
	m = execCmd(m, m.Init())

	if !strings.Contains(m.View(), "live 2.0s") {
		t.Errorf("expected live status")
	}

	// Pause with 'p'.
	m, _ = sendKey(m, "p")
	if !strings.Contains(m.View(), "paused") {
		t.Errorf("expected paused status")
	}
	// Tick while paused must NOT trigger collection.
	before := fp.dashCalls
	next, _ := m.Update(tickMsg{at: time.Now()})
	m = next.(Model)
	if fp.dashCalls != before {
		t.Errorf("collected while paused")
	}

	// Resume with 'p', then Blur -> idle.
	m, _ = sendKey(m, "p")
	next, _ = m.Update(tea.BlurMsg{})
	m = next.(Model)
	if !strings.Contains(m.View(), "idle") {
		t.Errorf("expected idle status when blurred")
	}
	next, _ = m.Update(tea.FocusMsg{})
	m = next.(Model)
	if !strings.Contains(m.View(), "live 2.0s") {
		t.Errorf("expected live status after focus")
	}

	// Auto-refresh disabled mode.
	cfgOff := config.Default()
	cfgOff.RefreshInterval = 0
	mOff := NewModel(fp, cfgOff, nil)
	if !strings.Contains(mOff.View(), "auto off") {
		t.Errorf("expected auto off badge")
	}
	mOff, _ = sendKey(mOff, "p")
	if !strings.Contains(mOff.View(), "Automatic refresh is disabled") {
		t.Errorf("expected disabled message on pause")
	}
}

func TestProcessSearchSortInspectAndSignal(t *testing.T) {
	fp := newFakeProvider()
	cfg := config.Default()
	cfg.RefreshInterval = 0
	m := NewModel(fp, cfg, nil)
	m = execCmd(m, m.Init())

	// '/' from Dashboard jumps straight to Processes and opens search.
	var cmd tea.Cmd
	m, cmd = sendKey(m, "/")
	m = execCmd(m, cmd)
	if m.active != SectionProcesses || !m.procs.searchOpen {
		t.Fatalf("expected Processes with search open")
	}
	callsAfterLoad := fp.procCalls

	// Type "db" -> filters cached snapshot with ZERO extra collector calls.
	for _, ch := range "db" {
		m, _ = sendKey(m, string(ch))
	}
	if fp.procCalls != callsAfterLoad {
		t.Errorf("filtering should use cached snapshot, calls=%d -> %d", callsAfterLoad, fp.procCalls)
	}
	if len(m.procs.visible) != 1 || m.procs.visible[0].PID != 30 {
		t.Fatalf("expected only PID 30 matched, got %+v", m.procs.visible)
	}

	// Enter keeps filter and closes search box.
	m, _ = sendKey(m, "enter")
	if m.procs.searchOpen || len(m.procs.visible) != 1 {
		t.Fatalf("Enter should keep filter and close input")
	}

	// Esc clears filter.
	m, _ = sendKey(m, "esc")
	if len(m.procs.visible) != 3 {
		t.Fatalf("Esc should clear filter, got %d visible", len(m.procs.visible))
	}

	// Default sort is CPU desc -> PID 20 (worker, 62%) first.
	if m.procs.visible[0].PID != 20 {
		t.Fatalf("expected PID 20 first by CPU, got %d", m.procs.visible[0].PID)
	}

	// Cycle sort to MEM -> PID 30 (500 MiB) first.
	m, _ = sendKey(m, "s")
	if m.procs.visible[0].PID != 30 {
		t.Fatalf("expected PID 30 first by MEM, got %d", m.procs.visible[0].PID)
	}
	// Reverse sort with Shift+S -> PID 1 (10 MiB) first.
	m, _ = sendKey(m, "S")
	if m.procs.visible[0].PID != 1 {
		t.Fatalf("expected PID 1 first after reverse MEM sort, got %d", m.procs.visible[0].PID)
	}

	// Reset to CPU sort -> select PID 20 and inspect.
	m, _ = sendKey(m, "s") // PID
	m, _ = sendKey(m, "s") // NAME
	m, _ = sendKey(m, "s") // CPU
	m.procs.jumpHome()     // cursor on PID 20

	m, cmd = sendKey(m, "i")
	m = execCmd(m, cmd)
	if m.modal != modalProcessDetail {
		t.Fatalf("expected detail modal")
	}
	detailView := m.View()
	if !strings.Contains(detailView, "/usr/bin/worker --jobs=4") || !strings.Contains(detailView, "/srv/worker") {
		t.Errorf("detail modal missing expected fields:\n%s", detailView)
	}
	m, _ = sendKey(m, "esc")
	if m.modal != modalNone {
		t.Fatalf("expected modal closed")
	}

	// SIGTERM cancel with 'n'.
	m, _ = sendKey(m, "t")
	if m.modal != modalConfirmSignal || m.confirmModal.sig != collector.SigTERM {
		t.Fatalf("expected SIGTERM confirm modal")
	}
	// 'q' must NOT quit while confirm modal is open.
	var qCmd tea.Cmd
	m, qCmd = sendKey(m, "q")
	if qCmd != nil || m.modal != modalConfirmSignal {
		t.Fatalf("'q' should not dismiss or quit confirm modal")
	}
	m, _ = sendKey(m, "n")
	if m.modal != modalNone || len(fp.signals) != 0 {
		t.Fatalf("cancel should not deliver signal")
	}

	// SIGKILL confirm with 'y'.
	m, _ = sendKey(m, "k")
	if !strings.Contains(m.View(), "SIGKILL") {
		t.Errorf("confirm modal missing SIGKILL warning")
	}
	m, cmd = sendKey(m, "y")
	m = execCmd(m, cmd)
	if len(fp.signals) != 1 || fp.signals[0].pid != 20 || fp.signals[0].sig != collector.SigKILL {
		t.Fatalf("expected SIGKILL sent to PID 20, got %+v", fp.signals)
	}

	// Dangerous warning for root process (PID 1).
	m.procs.cursor = 2 // PID 1 (lowest CPU)
	m, _ = sendKey(m, "t")
	if !strings.Contains(m.View(), "Warning: system or privileged process") {
		t.Errorf("expected privileged process warning for PID 1")
	}
	m, _ = sendKey(m, "esc")
}

func TestNetworkFilterAndSearch(t *testing.T) {
	fp := newFakeProvider()
	cfg := config.Default()
	cfg.RefreshInterval = 0
	m := NewModel(fp, cfg, nil)

	var cmd tea.Cmd
	m, cmd = sendKey(m, "5")
	m = execCmd(m, cmd)
	if len(m.net.visible) != 3 {
		t.Fatalf("expected 3 connections, got %d", len(m.net.visible))
	}

	// 'f' cycles to LISTEN -> 1 row.
	m, _ = sendKey(m, "f")
	if len(m.net.visible) != 1 || m.net.visible[0].Status != "LISTEN" {
		t.Fatalf("expected 1 LISTEN connection, got %+v", m.net.visible)
	}
	// Cycle to ESTABLISHED -> 1 row.
	m, _ = sendKey(m, "f")
	if len(m.net.visible) != 1 || m.net.visible[0].Status != "ESTABLISHED" {
		t.Fatalf("expected 1 ESTABLISHED connection")
	}
	// Cycle to TCP (2), UDP (1), ALL (3).
	m, _ = sendKey(m, "f")
	if len(m.net.visible) != 2 {
		t.Fatalf("expected 2 TCP connections")
	}
	m, _ = sendKey(m, "f")
	if len(m.net.visible) != 1 {
		t.Fatalf("expected 1 UDP connection")
	}
	m, _ = sendKey(m, "f")
	if len(m.net.visible) != 3 {
		t.Fatalf("expected 3 ALL connections")
	}

	// Search in network view.
	m, _ = sendKey(m, "/")
	for _, ch := range "443" {
		m, _ = sendKey(m, string(ch))
	}
	if len(m.net.visible) != 1 || m.net.visible[0].RemotePort != 443 {
		t.Fatalf("expected port 443 match, got %+v", m.net.visible)
	}
}

func TestHelpModalAndResponsiveThemes(t *testing.T) {
	fp := newFakeProvider()
	for _, theme := range config.ValidThemes {
		cfg := config.Default()
		cfg.Theme = theme
		cfg.RefreshInterval = 0
		m := NewModel(fp, cfg, nil)
		m = execCmd(m, m.Init())

		// Resize to narrow and wide terminals to ensure zero panics.
		for _, sz := range [][2]int{{50, 18}, {100, 30}, {160, 45}} {
			next, _ := m.Update(tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
			m = next.(Model)
			_ = m.View()
		}

		// Open & close Help modal.
		m, _ = sendKey(m, "f1")
		if m.modal != modalHelp || !strings.Contains(m.View(), "Keyboard shortcuts") {
			t.Errorf("help modal failed for theme %s", theme)
		}
		m, _ = sendKey(m, "esc")
		if m.modal != modalNone {
			t.Errorf("help modal did not close")
		}
	}
}

func TestUnavailablePlatformMetricsRenderNA(t *testing.T) {
	fp := newFakeProvider()
	fp.dashSnap.System.LoadAverage = nil
	fp.dashSnap.CPU.Temperature = nil
	fp.dashSnap.CPU.Breakdown.IOWaitUnavailable = true
	fp.dashSnap.Memory.RAM.FreeUnavailable = true
	fp.dashSnap.Memory.RAM.BuffersUnavailable = true
	fp.dashSnap.Memory.RAM.CachedUnavailable = true
	fp.cpuSnap = fp.dashSnap.CPU
	fp.memSnap = fp.dashSnap.Memory

	cfg := config.Default()
	cfg.RefreshInterval = 0
	m := NewModel(fp, cfg, nil)
	m = execCmd(m, m.Init())

	dashView := m.View()
	if !strings.Contains(dashView, "N/A cached") || !strings.Contains(dashView, "N/A buffers") {
		t.Errorf("expected N/A for unavailable cached/buffers on dashboard:\n%s", dashView)
	}

	var cmd tea.Cmd
	m, cmd = sendKey(m, "2")
	m = execCmd(m, cmd)
	cpuView := m.View()
	if !strings.Contains(cpuView, "io") || !strings.Contains(cpuView, "N/A") {
		t.Errorf("expected io N/A on CPU view:\n%s", cpuView)
	}

	m, cmd = sendKey(m, "3")
	m = execCmd(m, cmd)
	memView := m.View()
	if strings.Count(memView, "N/A") < 3 {
		t.Errorf("expected N/A for Free, Cached, and Buffers on Memory view:\n%s", memView)
	}
}
