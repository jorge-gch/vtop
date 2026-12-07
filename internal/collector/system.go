package collector

import (
	"bufio"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// SystemInfo collects general host, OS distribution, kernel, uptime, load
// average, and process count metrics.
func (c *LinuxCollector) SystemInfo(ctx context.Context) SystemInfo {
	if ctx.Err() != nil {
		return SystemInfo{Hostname: "unknown", Kernel: "unknown", Architecture: runtime.GOARCH}
	}

	hostname, err := os.Hostname()
	if err != nil || hostname == "" {
		hostname = "unknown"
	}

	kernel, arch := readUname()
	bootTime := c.readBootTime()
	uptime := c.readUptime(bootTime)

	return SystemInfo{
		Hostname:      hostname,
		Distribution:  c.readDistribution(),
		Kernel:        kernel,
		Architecture:  arch,
		BootTime:      bootTime,
		UptimeSeconds: uptime,
		LoadAverage:   c.readLoadAverage(),
		ProcessCount:  c.readProcessCount(),
	}
}

func readUname() (kernel, arch string) {
	kernel = "unknown"
	arch = runtime.GOARCH

	var uts syscall.Utsname
	if err := syscall.Uname(&uts); err != nil {
		return kernel, arch
	}
	if s := int8SliceToString(uts.Release[:]); s != "" {
		kernel = s
	}
	if s := int8SliceToString(uts.Machine[:]); s != "" {
		arch = s
	}
	return kernel, arch
}

func int8SliceToString(buf []int8) string {
	b := make([]byte, 0, len(buf))
	for _, v := range buf {
		if v == 0 {
			break
		}
		b = append(b, byte(v))
	}
	return string(b)
}

func (c *LinuxCollector) readDistribution() Distribution {
	values := parseOSRelease(filepath.Join(c.etcRoot, "os-release"))
	if len(values) == 0 {
		values = parseOSRelease("/usr/lib/os-release")
	}

	name := values["NAME"]
	if name == "" {
		name = "Linux"
	}
	version := values["VERSION_ID"]
	if version == "" {
		version = values["VERSION"]
	}
	pretty := values["PRETTY_NAME"]
	if pretty == "" {
		if version != "" {
			pretty = name + " " + version
		} else {
			pretty = name
		}
	}
	return Distribution{
		Name:       name,
		Version:    version,
		PrettyName: pretty,
	}
}

func parseOSRelease(path string) map[string]string {
	out := make(map[string]string)
	f, err := os.Open(path)
	if err != nil {
		return out
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
			val = val[1 : len(val)-1]
		}
		out[key] = val
	}
	return out
}

func (c *LinuxCollector) readBootTime() *time.Time {
	f, err := os.Open(filepath.Join(c.procRoot, "stat"))
	if err != nil {
		return nil
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "btime ") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				sec, err := strconv.ParseInt(fields[1], 10, 64)
				if err == nil && sec > 0 {
					t := time.Unix(sec, 0).Local()
					return &t
				}
			}
			break
		}
	}
	return nil
}

func (c *LinuxCollector) readUptime(bootTime *time.Time) *float64 {
	if data, err := os.ReadFile(filepath.Join(c.procRoot, "uptime")); err == nil {
		fields := strings.Fields(string(data))
		if len(fields) >= 1 {
			if sec, err := strconv.ParseFloat(fields[0], 64); err == nil && sec >= 0 {
				return &sec
			}
		}
	}
	if bootTime != nil {
		sec := c.nowFunc().Sub(*bootTime).Seconds()
		if sec < 0 {
			sec = 0
		}
		return &sec
	}
	return nil
}

func (c *LinuxCollector) readLoadAverage() *LoadAverage {
	data, err := os.ReadFile(filepath.Join(c.procRoot, "loadavg"))
	if err != nil {
		return nil
	}
	fields := strings.Fields(string(data))
	if len(fields) < 3 {
		return nil
	}
	one, err1 := strconv.ParseFloat(fields[0], 64)
	five, err2 := strconv.ParseFloat(fields[1], 64)
	fifteen, err3 := strconv.ParseFloat(fields[2], 64)
	if err1 != nil || err2 != nil || err3 != nil {
		return nil
	}
	return &LoadAverage{One: one, Five: five, Fifteen: fifteen}
}

func (c *LinuxCollector) readProcessCount() *int {
	entries, err := os.ReadDir(c.procRoot)
	if err != nil {
		return nil
	}
	count := 0
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if isNumeric(entry.Name()) {
			count++
		}
	}
	return &count
}

func isNumeric(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
