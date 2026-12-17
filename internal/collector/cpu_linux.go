//go:build linux

package collector

import (
	"bufio"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"github.com/jorge-gch/vtop/internal/format"
)

var preferredTempSensors = []string{
	"coretemp",
	"k10temp",
	"zenpower",
	"cpu_thermal",
	"cpu-thermal",
	"acpitz",
}

// CPUInfo gathers total and per-core CPU utilization (non-blocking delta),
// execution breakdown (user/sys/iowait/idle/steal), core topology, frequency,
// and temperature.
func (c *LinuxCollector) CPUInfo(ctx context.Context) CPUInfo {
	if ctx.Err() != nil {
		return CPUInfo{LogicalCores: max(1, runtime.NumCPU())}
	}

	totalPct, perCore, breakdown := c.readCPUUsage()
	physical, logical, modelName, cpuinfoMHz := c.readCPUInfo(len(perCore))
	freq := c.readCPUFrequency(cpuinfoMHz)
	temp := c.readCPUTemperature()

	return CPUInfo{
		TotalPercent:   totalPct,
		PerCorePercent: perCore,
		PhysicalCores:  physical,
		LogicalCores:   logical,
		Frequency:      freq,
		Temperature:    temp,
		Breakdown:      breakdown,
		ModelName:      modelName,
	}
}

func (c *LinuxCollector) readCPUUsage() (float64, []float64, CPUBreakdown) {
	totalSample, coreSamples, err := c.parseProcStatCPU()
	if err != nil {
		return 0, nil, CPUBreakdown{}
	}

	c.cpuMu.Lock()
	defer c.cpuMu.Unlock()

	var breakdown CPUBreakdown
	var totalPct float64

	if c.prevTotalCPU != nil {
		totalPct, breakdown = computeCPUDelta(*c.prevTotalCPU, totalSample)
	}
	tCopy := totalSample
	c.prevTotalCPU = &tCopy

	coreIDs := make([]int, 0, len(coreSamples))
	for id := range coreSamples {
		coreIDs = append(coreIDs, id)
	}
	sort.Ints(coreIDs)

	perCore := make([]float64, len(coreIDs))
	var sumCore float64
	hasPrevCore := false

	for i, id := range coreIDs {
		cur := coreSamples[id]
		if prev, ok := c.prevCoreCPU[id]; ok {
			pct, _ := computeCPUDelta(prev, cur)
			perCore[i] = pct
			sumCore += pct
			hasPrevCore = true
		}
		c.prevCoreCPU[id] = cur
	}

	// If total line was missing or zero while per-core had values, derive mean.
	if totalPct == 0 && hasPrevCore && len(perCore) > 0 {
		totalPct = format.ClampPercent(sumCore / float64(len(perCore)))
	}

	return totalPct, perCore, breakdown
}

func computeCPUDelta(prev, cur cpuTickSample) (float64, CPUBreakdown) {
	prevTotal := prev.total()
	curTotal := cur.total()
	if curTotal <= prevTotal {
		return 0, CPUBreakdown{}
	}
	deltaTotal := float64(curTotal - prevTotal)

	deltaIdle := float64(subUint64(cur.idleTotal(), prev.idleTotal()))
	busy := format.ClampPercent((deltaTotal - deltaIdle) / deltaTotal * 100.0)

	userDelta := float64(subUint64(cur.user+cur.nice, prev.user+prev.nice))
	sysDelta := float64(subUint64(cur.system+cur.irq+cur.softirq, prev.system+prev.irq+prev.softirq))
	ioDelta := float64(subUint64(cur.iowait, prev.iowait))
	idleDelta := float64(subUint64(cur.idle, prev.idle))
	stealDelta := float64(subUint64(cur.steal, prev.steal))

	return busy, CPUBreakdown{
		User:   format.ClampPercent(userDelta / deltaTotal * 100.0),
		System: format.ClampPercent(sysDelta / deltaTotal * 100.0),
		IOWait: format.ClampPercent(ioDelta / deltaTotal * 100.0),
		Idle:   format.ClampPercent(idleDelta / deltaTotal * 100.0),
		Steal:  format.ClampPercent(stealDelta / deltaTotal * 100.0),
	}
}

func subUint64(a, b uint64) uint64 {
	if a > b {
		return a - b
	}
	return 0
}

func (c *LinuxCollector) parseProcStatCPU() (cpuTickSample, map[int]cpuTickSample, error) {
	f, err := os.Open(filepath.Join(c.procRoot, "stat"))
	if err != nil {
		return cpuTickSample{}, nil, err
	}
	defer f.Close()

	var total cpuTickSample
	cores := make(map[int]cpuTickSample)

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "cpu") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}
		sample := parseCPUTickFields(fields[1:])
		if fields[0] == "cpu" {
			total = sample
			continue
		}
		idStr := strings.TrimPrefix(fields[0], "cpu")
		if id, err := strconv.Atoi(idStr); err == nil && id >= 0 {
			cores[id] = sample
		}
	}
	return total, cores, scanner.Err()
}

func parseCPUTickFields(fields []string) cpuTickSample {
	get := func(i int) uint64 {
		if i >= len(fields) {
			return 0
		}
		v, _ := strconv.ParseUint(fields[i], 10, 64)
		return v
	}
	return cpuTickSample{
		user:    get(0),
		nice:    get(1),
		system:  get(2),
		idle:    get(3),
		iowait:  get(4),
		irq:     get(5),
		softirq: get(6),
		steal:   get(7),
	}
}

func (c *LinuxCollector) readCPUInfo(perCoreCount int) (physical *int, logical int, modelName string, avgMHz float64) {
	f, err := os.Open(filepath.Join(c.procRoot, "cpuinfo"))
	if err != nil {
		logical = perCoreCount
		if logical <= 0 {
			logical = max(1, runtime.NumCPU())
		}
		return nil, logical, "", 0
	}
	defer f.Close()

	type coreKey struct {
		physID string
		coreID string
	}
	uniqueCores := make(map[coreKey]struct{})
	var curPhys, curCore string
	hasPhys, hasCore := false, false
	processors := 0
	var mhzSum float64
	mhzCount := 0

	flushBlock := func() {
		if hasPhys && hasCore {
			uniqueCores[coreKey{curPhys, curCore}] = struct{}{}
		}
		curPhys, curCore = "", ""
		hasPhys, hasCore = false, false
	}

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			flushBlock()
			continue
		}
		key, val, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)

		switch key {
		case "processor":
			processors++
		case "model name":
			if modelName == "" {
				modelName = val
			}
		case "physical id":
			curPhys = val
			hasPhys = true
		case "core id":
			curCore = val
			hasCore = true
		case "cpu MHz":
			if v, err := strconv.ParseFloat(val, 64); err == nil && v > 0 {
				mhzSum += v
				mhzCount++
			}
		}
	}
	flushBlock()

	if len(uniqueCores) > 0 {
		n := len(uniqueCores)
		physical = &n
	}
	logical = processors
	if logical <= 0 {
		logical = perCoreCount
	}
	if logical <= 0 {
		logical = max(1, runtime.NumCPU())
	}
	if mhzCount > 0 {
		avgMHz = mhzSum / float64(mhzCount)
	}
	return physical, logical, modelName, avgMHz
}

func (c *LinuxCollector) readCPUFrequency(cpuinfoMHz float64) *CPUFrequency {
	cpuDir := filepath.Join(c.sysRoot, "devices", "system", "cpu")
	entries, err := os.ReadDir(cpuDir)

	var curSum, minSum, maxSum float64
	var curN, minN, maxN int

	if err == nil {
		for _, entry := range entries {
			name := entry.Name()
			if !strings.HasPrefix(name, "cpu") || !isNumeric(strings.TrimPrefix(name, "cpu")) {
				continue
			}
			freqDir := filepath.Join(cpuDir, name, "cpufreq")
			if v, ok := readKHzAsMHz(filepath.Join(freqDir, "scaling_cur_freq")); ok {
				curSum += v
				curN++
			} else if v, ok := readKHzAsMHz(filepath.Join(freqDir, "cpuinfo_cur_freq")); ok {
				curSum += v
				curN++
			}
			if v, ok := readKHzAsMHz(filepath.Join(freqDir, "cpuinfo_min_freq")); ok {
				minSum += v
				minN++
			} else if v, ok := readKHzAsMHz(filepath.Join(freqDir, "scaling_min_freq")); ok {
				minSum += v
				minN++
			}
			if v, ok := readKHzAsMHz(filepath.Join(freqDir, "cpuinfo_max_freq")); ok {
				maxSum += v
				maxN++
			} else if v, ok := readKHzAsMHz(filepath.Join(freqDir, "scaling_max_freq")); ok {
				maxSum += v
				maxN++
			}
		}
	}

	var curPtr, minPtr, maxPtr *float64
	if curN > 0 {
		v := curSum / float64(curN)
		curPtr = &v
	} else if cpuinfoMHz > 0 {
		v := cpuinfoMHz
		curPtr = &v
	}
	if minN > 0 {
		v := minSum / float64(minN)
		minPtr = &v
	}
	if maxN > 0 {
		v := maxSum / float64(maxN)
		maxPtr = &v
	}

	if curPtr == nil && minPtr == nil && maxPtr == nil {
		return nil
	}
	return &CPUFrequency{
		CurrentMHz: curPtr,
		MinMHz:     minPtr,
		MaxMHz:     maxPtr,
	}
}

func readKHzAsMHz(path string) (float64, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	khz, err := strconv.ParseFloat(strings.TrimSpace(string(data)), 64)
	if err != nil || khz <= 0 {
		return 0, false
	}
	return khz / 1000.0, true
}

type tempReading struct {
	sensor   string
	label    string
	current  float64
	high     *float64
	critical *float64
}

func (c *LinuxCollector) readCPUTemperature() *CPUTemperature {
	sensors := make(map[string][]tempReading)

	// 1. Scan /sys/class/hwmon/hwmon*
	hwmonBase := filepath.Join(c.sysRoot, "class", "hwmon")
	if entries, err := os.ReadDir(hwmonBase); err == nil {
		for _, entry := range entries {
			dir := filepath.Join(hwmonBase, entry.Name())
			nameBytes, err := os.ReadFile(filepath.Join(dir, "name"))
			if err != nil {
				continue
			}
			sensorName := strings.TrimSpace(string(nameBytes))
			if sensorName == "" {
				continue
			}
			files, err := os.ReadDir(dir)
			if err != nil {
				continue
			}
			for _, f := range files {
				fn := f.Name()
				if !strings.HasPrefix(fn, "temp") || !strings.HasSuffix(fn, "_input") {
					continue
				}
				prefix := strings.TrimSuffix(fn, "_input")
				cur, ok := readMilliCelsius(filepath.Join(dir, fn))
				if !ok {
					continue
				}
				label := sensorName
				if lb, err := os.ReadFile(filepath.Join(dir, prefix+"_label")); err == nil {
					if s := strings.TrimSpace(string(lb)); s != "" {
						label = s
					}
				}
				var high, crit *float64
				if v, ok := readMilliCelsius(filepath.Join(dir, prefix+"_max")); ok {
					high = &v
				}
				if v, ok := readMilliCelsius(filepath.Join(dir, prefix+"_crit")); ok {
					crit = &v
				}
				sensors[sensorName] = append(sensors[sensorName], tempReading{
					sensor:   sensorName,
					label:    label,
					current:  cur,
					high:     high,
					critical: crit,
				})
			}
		}
	}

	// 2. Fallback: scan /sys/class/thermal/thermal_zone*
	thermalBase := filepath.Join(c.sysRoot, "class", "thermal")
	if entries, err := os.ReadDir(thermalBase); err == nil {
		for _, entry := range entries {
			if !strings.HasPrefix(entry.Name(), "thermal_zone") {
				continue
			}
			dir := filepath.Join(thermalBase, entry.Name())
			typeBytes, err := os.ReadFile(filepath.Join(dir, "type"))
			if err != nil {
				continue
			}
			zoneType := strings.TrimSpace(string(typeBytes))
			cur, ok := readMilliCelsius(filepath.Join(dir, "temp"))
			if !ok {
				continue
			}
			sensors[zoneType] = append(sensors[zoneType], tempReading{
				sensor:  zoneType,
				label:   zoneType,
				current: cur,
			})
		}
	}

	if len(sensors) == 0 {
		return nil
	}

	ordered := make([]string, 0, len(sensors))
	seen := make(map[string]struct{}, len(sensors))
	for _, pref := range preferredTempSensors {
		if _, ok := sensors[pref]; ok {
			ordered = append(ordered, pref)
			seen[pref] = struct{}{}
		}
	}
	rest := make([]string, 0, len(sensors))
	for name := range sensors {
		if _, ok := seen[name]; !ok {
			rest = append(rest, name)
		}
	}
	sort.Strings(rest)
	ordered = append(ordered, rest...)

	for _, name := range ordered {
		list := sensors[name]
		if len(list) == 0 {
			continue
		}
		chosen := list[0]
		for _, r := range list {
			if strings.Contains(strings.ToLower(r.label), "package") ||
				strings.Contains(strings.ToLower(r.label), "tctl") ||
				strings.Contains(strings.ToLower(r.label), "tdie") {
				chosen = r
				break
			}
		}
		return &CPUTemperature{
			CurrentCelsius:  chosen.current,
			HighCelsius:     chosen.high,
			CriticalCelsius: chosen.critical,
			Label:           chosen.label,
		}
	}
	return nil
}

func readMilliCelsius(path string) (float64, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	raw, err := strconv.ParseFloat(strings.TrimSpace(string(data)), 64)
	if err != nil {
		return 0, false
	}
	// Values > 200 are reported in millidegrees Celsius by Linux sysfs.
	if raw > 200 || raw < -200 {
		raw /= 1000.0
	}
	if raw < -100 || raw > 250 {
		return 0, false
	}
	return raw, true
}
