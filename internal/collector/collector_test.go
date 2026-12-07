package collector

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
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

func TestSystemInfoSynthetic(t *testing.T) {
	root := t.TempDir()
	proc := filepath.Join(root, "proc")
	etc := filepath.Join(root, "etc")
	sys := filepath.Join(root, "sys")

	writeFile(t, filepath.Join(etc, "os-release"), "NAME=\"TestOS\"\nVERSION_ID=\"24.04\"\nPRETTY_NAME=\"TestOS 24.04 LTS\"\n")
	writeFile(t, filepath.Join(proc, "stat"), "cpu 1 2 3 4 5 0 0 0\nbtime 1700000000\n")
	writeFile(t, filepath.Join(proc, "uptime"), "3665.50 7000.00\n")
	writeFile(t, filepath.Join(proc, "loadavg"), "0.42 0.35 0.28 1/120 555\n")
	if err := os.MkdirAll(filepath.Join(proc, "1"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(proc, "42"), 0o755); err != nil {
		t.Fatal(err)
	}

	c := NewLinuxCollector(WithRoots(proc, sys, etc))
	info := c.SystemInfo(context.Background())

	if info.Distribution.PrettyName != "TestOS 24.04 LTS" {
		t.Errorf("PrettyName = %q", info.Distribution.PrettyName)
	}
	if info.BootTime == nil || info.BootTime.Unix() != 1700000000 {
		t.Errorf("BootTime = %v", info.BootTime)
	}
	if info.UptimeSeconds == nil || *info.UptimeSeconds != 3665.50 {
		t.Errorf("UptimeSeconds = %v", info.UptimeSeconds)
	}
	if info.LoadAverage == nil || info.LoadAverage.One != 0.42 || info.LoadAverage.Fifteen != 0.28 {
		t.Errorf("LoadAverage = %+v", info.LoadAverage)
	}
	if info.ProcessCount == nil || *info.ProcessCount != 2 {
		t.Errorf("ProcessCount = %v", info.ProcessCount)
	}
}

func TestCPUInfoDeltaFrequencyAndTemp(t *testing.T) {
	root := t.TempDir()
	proc := filepath.Join(root, "proc")
	sys := filepath.Join(root, "sys")
	etc := filepath.Join(root, "etc")

	writeFile(t, filepath.Join(proc, "stat"), ""+
		"cpu  100 0 50 850 0 0 0 0\n"+
		"cpu0 50 0 25 425 0 0 0 0\n"+
		"cpu1 50 0 25 425 0 0 0 0\n")
	writeFile(t, filepath.Join(proc, "cpuinfo"), ""+
		"processor\t: 0\nmodel name\t: Test CPU\nphysical id\t: 0\ncore id\t: 0\ncpu MHz\t: 2400.0\n\n"+
		"processor\t: 1\nmodel name\t: Test CPU\nphysical id\t: 0\ncore id\t: 0\ncpu MHz\t: 2400.0\n")
	writeFile(t, filepath.Join(sys, "devices/system/cpu/cpu0/cpufreq/scaling_cur_freq"), "2500000\n")
	writeFile(t, filepath.Join(sys, "devices/system/cpu/cpu0/cpufreq/cpuinfo_min_freq"), "800000\n")
	writeFile(t, filepath.Join(sys, "devices/system/cpu/cpu0/cpufreq/cpuinfo_max_freq"), "4200000\n")

	// Add two sensors: generic acpitz and preferred coretemp with Package label.
	writeFile(t, filepath.Join(sys, "class/hwmon/hwmon0/name"), "acpitz\n")
	writeFile(t, filepath.Join(sys, "class/hwmon/hwmon0/temp1_input"), "30000\n")
	writeFile(t, filepath.Join(sys, "class/hwmon/hwmon1/name"), "coretemp\n")
	writeFile(t, filepath.Join(sys, "class/hwmon/hwmon1/temp1_label"), "Core 0\n")
	writeFile(t, filepath.Join(sys, "class/hwmon/hwmon1/temp1_input"), "48000\n")
	writeFile(t, filepath.Join(sys, "class/hwmon/hwmon1/temp2_label"), "Package id 0\n")
	writeFile(t, filepath.Join(sys, "class/hwmon/hwmon1/temp2_input"), "55500\n")
	writeFile(t, filepath.Join(sys, "class/hwmon/hwmon1/temp2_max"), "85000\n")
	writeFile(t, filepath.Join(sys, "class/hwmon/hwmon1/temp2_crit"), "100000\n")

	c := NewLinuxCollector(WithRoots(proc, sys, etc))

	// First call primes counters.
	first := c.CPUInfo(context.Background())
	if first.LogicalCores != 2 {
		t.Errorf("LogicalCores = %d, want 2", first.LogicalCores)
	}
	if first.PhysicalCores == nil || *first.PhysicalCores != 1 {
		t.Errorf("PhysicalCores = %v, want 1", first.PhysicalCores)
	}
	if first.ModelName != "Test CPU" {
		t.Errorf("ModelName = %q", first.ModelName)
	}
	if first.Frequency == nil || first.Frequency.CurrentMHz == nil || *first.Frequency.CurrentMHz != 2500 {
		t.Errorf("Frequency = %+v", first.Frequency)
	}
	if first.Temperature == nil || first.Temperature.Label != "Package id 0" || first.Temperature.CurrentCelsius != 55.5 {
		t.Errorf("Temperature = %+v", first.Temperature)
	}

	// Second sample: +50 user, +25 system, +25 idle on total -> 75% busy.
	writeFile(t, filepath.Join(proc, "stat"), ""+
		"cpu  150 0 75 875 0 0 0 0\n"+
		"cpu0 90 0 35 425 0 0 0 0\n"+
		"cpu1 60 0 40 450 0 0 0 0\n")

	second := c.CPUInfo(context.Background())
	if second.TotalPercent < 74.9 || second.TotalPercent > 75.1 {
		t.Errorf("TotalPercent = %v, want 75.0", second.TotalPercent)
	}
	if second.Breakdown.User < 49.9 || second.Breakdown.User > 50.1 {
		t.Errorf("Breakdown.User = %v, want 50.0", second.Breakdown.User)
	}
	if len(second.PerCorePercent) != 2 || second.PerCorePercent[0] < 99.9 {
		t.Errorf("PerCorePercent = %v", second.PerCorePercent)
	}
}

func TestMemoryInfoSynthetic(t *testing.T) {
	root := t.TempDir()
	proc := filepath.Join(root, "proc")
	writeFile(t, filepath.Join(proc, "meminfo"), ""+
		"MemTotal:        8388608 kB\n"+
		"MemFree:         2097152 kB\n"+
		"MemAvailable:    4194304 kB\n"+
		"Buffers:          524288 kB\n"+
		"Cached:          1048576 kB\n"+
		"SReclaimable:     262144 kB\n"+
		"Shmem:            131072 kB\n"+
		"SwapTotal:       2097152 kB\n"+
		"SwapFree:        1048576 kB\n")

	c := NewLinuxCollector(WithRoots(proc, root, root))
	mem := c.MemoryInfo(context.Background())

	if mem.RAM == nil || mem.Swap == nil {
		t.Fatalf("expected RAM and Swap, got %+v", mem)
	}
	if mem.RAM.Percent != 50.0 {
		t.Errorf("RAM.Percent = %v, want 50.0", mem.RAM.Percent)
	}
	if mem.RAM.BuffersBytes != 524288*1024 {
		t.Errorf("BuffersBytes = %d", mem.RAM.BuffersBytes)
	}
	if mem.Swap.Percent != 50.0 {
		t.Errorf("Swap.Percent = %v, want 50.0", mem.Swap.Percent)
	}
}

func TestDiskUsageSynthetic(t *testing.T) {
	root := t.TempDir()
	proc := filepath.Join(root, "proc")
	writeFile(t, filepath.Join(proc, "mounts"), ""+
		"proc /proc proc rw 0 0\n"+
		"/dev/sda1 / ext4 rw 0 0\n"+
		"/dev/sda1 /duplicate ext4 rw 0 0\n"+
		"/dev/loop0 /snap/core squashfs ro 0 0\n"+
		"/dev/sdb1 /mnt/data\\040drive xfs rw 0 0\n")

	fakeStatfs := func(path string, buf *syscall.Statfs_t) error {
		buf.Bsize = 4096
		buf.Blocks = 1000
		buf.Bfree = 250
		buf.Bavail = 200
		return nil
	}

	c := NewLinuxCollector(WithRoots(proc, root, root), WithStatfsFunc(fakeStatfs))
	disks := c.DiskUsage(context.Background())
	if len(disks) != 2 {
		t.Fatalf("expected 2 disks, got %d: %+v", len(disks), disks)
	}
	if disks[0].Mountpoint != "/" || disks[0].Percent != 75.0 {
		t.Errorf("disks[0] = %+v", disks[0])
	}
	if disks[1].Mountpoint != "/mnt/data drive" {
		t.Errorf("unescaped mountpoint = %q", disks[1].Mountpoint)
	}
}

func TestProcessesAndDetailsSynthetic(t *testing.T) {
	root := t.TempDir()
	proc := filepath.Join(root, "proc")
	etc := filepath.Join(root, "etc")

	writeFile(t, filepath.Join(etc, "passwd"), "root:x:0:0:root:/root:/bin/bash\nalice:x:1000:1000::/home/alice:/bin/bash\n")
	writeFile(t, filepath.Join(proc, "stat"), "btime 1700000000\n")
	writeFile(t, filepath.Join(proc, "meminfo"), "MemTotal: 1048576 kB\n")

	// Process 42 with spaces and parentheses in comm.
	stat42 := "42 (my (app) worker) R 1 42 42 0 -1 4194304 0 0 0 0 100 50 0 0 20 0 4 0 1000 0 256 0 0\n"
	writeFile(t, filepath.Join(proc, "42/stat"), stat42)
	writeFile(t, filepath.Join(proc, "42/status"), "Name:\tworker\nUid:\t1000\t1000\t1000\t1000\n")
	writeFile(t, filepath.Join(proc, "42/cmdline"), "/usr/bin/worker\x00--port=8080\x00")
	writeFile(t, filepath.Join(proc, "42/io"), "read_bytes: 4096\nwrite_bytes: 8192\n")
	if err := os.MkdirAll(filepath.Join(proc, "42/fd"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/usr/bin/worker", filepath.Join(proc, "42/exe")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/srv/app", filepath.Join(proc, "42/cwd")); err != nil {
		t.Fatal(err)
	}

	now := time.Unix(1700000100, 0)
	c := NewLinuxCollector(
		WithRoots(proc, root, etc),
		WithNowFunc(func() time.Time { return now }),
	)

	list1 := c.Processes(context.Background())
	if len(list1) != 1 {
		t.Fatalf("expected 1 process, got %d", len(list1))
	}
	if list1[0].Name != "my (app) worker" || list1[0].Username != "alice" || list1[0].Status != "running" {
		t.Errorf("unexpected process: %+v", list1[0])
	}
	if list1[0].RuntimeSeconds == nil || *list1[0].RuntimeSeconds != 90.0 {
		t.Errorf("RuntimeSeconds = %v, want 90.0", list1[0].RuntimeSeconds)
	}

	// Second scan 2 seconds later with +100 ticks -> 50% CPU.
	now = now.Add(2 * time.Second)
	stat42Next := "42 (my (app) worker) R 1 42 42 0 -1 4194304 0 0 0 0 180 70 0 0 20 0 4 0 1000 0 256 0 0\n"
	writeFile(t, filepath.Join(proc, "42/stat"), stat42Next)
	list2 := c.Processes(context.Background())
	if list2[0].CPUPercent < 49.9 || list2[0].CPUPercent > 50.1 {
		t.Errorf("CPUPercent = %v, want 50.0", list2[0].CPUPercent)
	}

	details, ok := c.ProcessDetails(context.Background(), 42)
	if !ok || details == nil {
		t.Fatalf("expected ProcessDetails for PID 42")
	}
	if details.Executable != "/usr/bin/worker" || details.CWD != "/srv/app" {
		t.Errorf("exe/cwd = %q / %q", details.Executable, details.CWD)
	}
	if len(details.Cmdline) != 2 || details.Cmdline[1] != "--port=8080" {
		t.Errorf("cmdline = %v", details.Cmdline)
	}
	if details.ReadBytes == nil || *details.ReadBytes != 4096 || details.WriteBytes == nil || *details.WriteBytes != 8192 {
		t.Errorf("io = %v / %v", details.ReadBytes, details.WriteBytes)
	}
	if _, ok := c.ProcessDetails(context.Background(), 99999); ok {
		t.Errorf("expected missing PID to return false")
	}
}

func TestSendSignalGuardsAndErrors(t *testing.T) {
	var sentPID int
	var sentSig syscall.Signal
	var killErr error

	c := NewLinuxCollector(
		WithSelfPIDFunc(func() int { return 500 }),
		WithKillFunc(func(pid int, sig syscall.Signal) error {
			sentPID = pid
			sentSig = sig
			return killErr
		}),
	)

	if res := c.SendSignal(0, SigTERM); res.Success || res.Message != "Invalid PID" {
		t.Errorf("PID 0: %+v", res)
	}
	if res := c.SendSignal(500, SigKILL); res.Success || res.Message != "Refusing to signal vtop itself" {
		t.Errorf("self PID: %+v", res)
	}

	killErr = syscall.ESRCH
	if res := c.SendSignal(42, SigTERM); res.Success || res.Message != "PID 42 no longer exists" {
		t.Errorf("ESRCH: %+v", res)
	}

	killErr = syscall.EPERM
	if res := c.SendSignal(42, SigKILL); res.Success || res.Message != "Permission denied for PID 42" {
		t.Errorf("EPERM: %+v", res)
	}

	killErr = nil
	res := c.SendSignal(42, SigTERM)
	if !res.Success || sentPID != 42 || sentSig != syscall.SIGTERM {
		t.Errorf("success case: res=%+v sent=(%d,%v)", res, sentPID, sentSig)
	}
}

func TestNetworkInfoSynthetic(t *testing.T) {
	root := t.TempDir()
	proc := filepath.Join(root, "proc")

	// 127.0.0.1:8080 (0100007F:1F90) LISTEN inode 12345
	// 192.168.1.10:50000 (0A01A8C0:C350) -> 1.1.1.1:443 (01010101:01BB) ESTABLISHED inode 67890
	writeFile(t, filepath.Join(proc, "net/tcp"), ""+
		"  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode\n"+
		"   0: 0100007F:1F90 00000000:0000 0A 00000000:00000000 00:00000000 00000000  1000        0 12345 1\n"+
		"   1: 0A01A8C0:C350 01010101:01BB 01 00000000:00000000 00:00000000 00000000  1000        0 67890 1\n")
	// ::1:53 UDP inode 11111
	writeFile(t, filepath.Join(proc, "net/udp6"), ""+
		"  sl  local_address                         remote_address                        st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode\n"+
		"   0: 00000000000000000000000001000000:0035 00000000000000000000000000000000:0000 07 00000000:00000000 00:00000000 00000000     0        0 11111 2\n")
	writeFile(t, filepath.Join(proc, "net/dev"), ""+
		"Inter-|   Receive                                                |  Transmit\n"+
		" face |bytes    packets errs drop fifo frame compressed multicast|bytes    packets errs drop fifo colls carrier compressed\n"+
		"  eth0: 1000 10 0 0 0 0 0 0 2000 10 0 0 0 0 0 0\n"+
		"    lo: 500 5 0 0 0 0 0 0 500 5 0 0 0 0 0 0\n")

	writeFile(t, filepath.Join(proc, "77/comm"), "nginx\n")
	if err := os.MkdirAll(filepath.Join(proc, "77/fd"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("socket:[12345]", filepath.Join(proc, "77/fd/3")); err != nil {
		t.Fatal(err)
	}

	now := time.Unix(1700000000, 0)
	c := NewLinuxCollector(WithRoots(proc, root, root), WithNowFunc(func() time.Time { return now }))

	info := c.NetworkInfo(context.Background())
	if info.Error != "" {
		t.Fatalf("unexpected error: %s", info.Error)
	}
	if len(info.Connections) != 3 {
		t.Fatalf("expected 3 connections, got %d: %+v", len(info.Connections), info.Connections)
	}

	c0 := info.Connections[0]
	if c0.Protocol != "tcp" || c0.LocalIP != "127.0.0.1" || c0.LocalPort != 8080 || c0.Status != "LISTEN" || c0.HasRemote {
		t.Errorf("unexpected tcp listen conn: %+v", c0)
	}
	if c0.PID == nil || *c0.PID != 77 || c0.ProcessName != "nginx" {
		t.Errorf("expected PID 77 (nginx), got pid=%v name=%q", c0.PID, c0.ProcessName)
	}

	c1 := info.Connections[1]
	if c1.LocalIP != "192.168.1.10" || c1.RemoteIP != "1.1.1.1" || c1.RemotePort != 443 || c1.Status != "ESTABLISHED" {
		t.Errorf("unexpected tcp established conn: %+v", c1)
	}

	c2 := info.Connections[2]
	if c2.Protocol != "udp" || c2.Family != "IPv6" || c2.LocalIP != "::1" || c2.LocalPort != 53 {
		t.Errorf("unexpected udp6 conn: %+v", c2)
	}

	// Second call 2 seconds later to verify RX/TX rates.
	now = now.Add(2 * time.Second)
	writeFile(t, filepath.Join(proc, "net/dev"), ""+
		"Inter-|   Receive |  Transmit\n"+
		" face |bytes packets errs drop fifo frame compressed multicast|bytes packets errs drop fifo colls carrier compressed\n"+
		"  eth0: 3000 10 0 0 0 0 0 0 6000 10 0 0 0 0 0 0\n")
	info2 := c.NetworkInfo(context.Background())
	if len(info2.Interfaces) != 1 || info2.Interfaces[0].RxBytesPerSec != 1000 || info2.Interfaces[0].TxBytesPerSec != 2000 {
		t.Errorf("unexpected interface rates: %+v", info2.Interfaces)
	}
}

func TestDegradesGracefullyWhenPathsMissing(t *testing.T) {
	empty := t.TempDir()
	c := NewLinuxCollector(WithRoots(filepath.Join(empty, "no-proc"), filepath.Join(empty, "no-sys"), filepath.Join(empty, "no-etc")))
	ctx := context.Background()

	sys := c.SystemInfo(ctx)
	if sys.BootTime != nil || sys.UptimeSeconds != nil || sys.LoadAverage != nil || sys.ProcessCount != nil {
		t.Errorf("expected nil optional fields, got %+v", sys)
	}
	cpu := c.CPUInfo(ctx)
	if cpu.TotalPercent != 0 || cpu.Frequency != nil || cpu.Temperature != nil || cpu.LogicalCores < 1 {
		t.Errorf("unexpected cpu fallback: %+v", cpu)
	}
	mem := c.MemoryInfo(ctx)
	if mem.RAM != nil || mem.Swap != nil {
		t.Errorf("expected nil memory, got %+v", mem)
	}
	if procs := c.Processes(ctx); len(procs) != 0 {
		t.Errorf("expected 0 processes, got %d", len(procs))
	}
}

func TestRealLinuxSystemIntegration(t *testing.T) {
	c := NewLinuxCollector()
	ctx := context.Background()

	dash := c.Dashboard(ctx)
	if dash.System.Hostname == "" || dash.System.Kernel == "" {
		t.Errorf("expected real hostname and kernel, got %+v", dash.System)
	}
	if dash.CPU.LogicalCores < 1 {
		t.Errorf("expected >= 1 logical cores, got %d", dash.CPU.LogicalCores)
	}
	if dash.Memory.RAM == nil || dash.Memory.RAM.TotalBytes == 0 {
		t.Errorf("expected real RAM info, got %+v", dash.Memory.RAM)
	}

	procs := c.Processes(ctx)
	if len(procs) == 0 {
		t.Fatalf("expected at least one running process on Linux")
	}

	// Verify we can inspect our own test process.
	selfPID := os.Getpid()
	details, ok := c.ProcessDetails(ctx, selfPID)
	if !ok || details == nil || details.PID != selfPID {
		t.Errorf("expected ProcessDetails for self PID %d, got ok=%v details=%+v", selfPID, ok, details)
	}

	netInfo := c.NetworkInfo(ctx)
	if netInfo.Error != "" {
		t.Logf("network info reported: %s", netInfo.Error)
	}
}
