package tui

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/jorge-gch/vtop/internal/collector"
	"github.com/jorge-gch/vtop/internal/format"
)

type procSortMode int

const (
	procSortCPU procSortMode = iota
	procSortMEM
	procSortPID
	procSortNAME
)

func (m procSortMode) label() string {
	switch m {
	case procSortCPU:
		return "CPU"
	case procSortMEM:
		return "MEM"
	case procSortPID:
		return "PID"
	case procSortNAME:
		return "NAME"
	default:
		return "CPU"
	}
}

func (m procSortMode) defaultDesc() bool {
	return m == procSortCPU || m == procSortMEM
}

type processState struct {
	all          []collector.ProcessInfo
	visible      []collector.ProcessInfo
	matchedCount int
	maxRows      int
	loaded       bool

	query      string
	searchOpen bool
	sortMode   procSortMode
	sortDesc   bool

	cursor int
	offset int
}

func newProcessState(maxRows int) processState {
	if maxRows < 1 {
		maxRows = 500
	}
	return processState{
		maxRows:  maxRows,
		sortMode: procSortCPU,
		sortDesc: true,
	}
}

func (p *processState) sortDisplay() string {
	arrow := "↑"
	if p.sortDesc {
		arrow = "↓"
	}
	return fmt.Sprintf("%s %s", p.sortMode.label(), arrow)
}

func (p *processState) setData(list []collector.ProcessInfo) {
	p.all = list
	p.loaded = true
	p.rebuild()
}

func (p *processState) cycleSort() {
	p.sortMode = (p.sortMode + 1) % 4
	p.sortDesc = p.sortMode.defaultDesc()
	p.rebuild()
}

func (p *processState) toggleSortDirection() {
	p.sortDesc = !p.sortDesc
	p.rebuild()
}

func (p *processState) setQuery(q string) {
	p.query = q
	p.rebuild()
}

func (p *processState) selectedProcess() (*collector.ProcessInfo, bool) {
	if p.cursor < 0 || p.cursor >= len(p.visible) {
		return nil, false
	}
	proc := p.visible[p.cursor]
	return &proc, true
}

func (p *processState) moveCursor(delta, pageSize int) {
	if len(p.visible) == 0 {
		p.cursor = 0
		p.offset = 0
		return
	}
	p.cursor += delta
	if p.cursor < 0 {
		p.cursor = 0
	}
	if p.cursor >= len(p.visible) {
		p.cursor = len(p.visible) - 1
	}
	p.ensureVisible(pageSize)
}

func (p *processState) jumpHome() {
	p.cursor = 0
	p.offset = 0
}

func (p *processState) jumpEnd(pageSize int) {
	if len(p.visible) == 0 {
		p.cursor = 0
		p.offset = 0
		return
	}
	p.cursor = len(p.visible) - 1
	p.ensureVisible(pageSize)
}

func (p *processState) ensureVisible(pageSize int) {
	if pageSize < 1 {
		pageSize = 1
	}
	if p.cursor < p.offset {
		p.offset = p.cursor
	}
	if p.cursor >= p.offset+pageSize {
		p.offset = p.cursor - pageSize + 1
	}
	if p.offset < 0 {
		p.offset = 0
	}
}

func (p *processState) rebuild() {
	prevPID := -1
	if sel, ok := p.selectedProcess(); ok {
		prevPID = sel.PID
	}

	needle := strings.ToLower(strings.TrimSpace(p.query))
	matched := make([]collector.ProcessInfo, 0, len(p.all))
	for _, proc := range p.all {
		if needle == "" ||
			strings.Contains(strings.ToLower(proc.Name), needle) ||
			strings.Contains(strings.ToLower(proc.Username), needle) ||
			strings.Contains(strconv.Itoa(proc.PID), needle) {
			matched = append(matched, proc)
		}
	}

	sort.Slice(matched, func(i, j int) bool {
		a, b := matched[i], matched[j]
		var cmp int
		switch p.sortMode {
		case procSortCPU:
			if a.CPUPercent < b.CPUPercent {
				cmp = -1
			} else if a.CPUPercent > b.CPUPercent {
				cmp = 1
			}
		case procSortMEM:
			if a.MemoryRSSBytes < b.MemoryRSSBytes {
				cmp = -1
			} else if a.MemoryRSSBytes > b.MemoryRSSBytes {
				cmp = 1
			}
		case procSortPID:
			if a.PID < b.PID {
				cmp = -1
			} else if a.PID > b.PID {
				cmp = 1
			}
		case procSortNAME:
			an, bn := strings.ToLower(a.Name), strings.ToLower(b.Name)
			if an < bn {
				cmp = -1
			} else if an > bn {
				cmp = 1
			}
		}
		if cmp == 0 {
			return a.PID < b.PID
		}
		if p.sortDesc {
			return cmp > 0
		}
		return cmp < 0
	})

	p.matchedCount = len(matched)
	if len(matched) > p.maxRows {
		p.visible = matched[:p.maxRows]
	} else {
		p.visible = matched
	}

	if len(p.visible) == 0 {
		p.cursor = 0
		p.offset = 0
		return
	}

	if prevPID >= 0 {
		for i, proc := range p.visible {
			if proc.PID == prevPID {
				p.cursor = i
				return
			}
		}
	}
	if p.cursor >= len(p.visible) {
		p.cursor = len(p.visible) - 1
	}
	if p.cursor < 0 {
		p.cursor = 0
	}
}

func (p *processState) render(styles Styles, width, height int) string {
	if width < 40 {
		width = 40
	}
	innerW := width - 4

	var headerParts []string
	if !p.loaded {
		headerParts = append(headerParts, styles.Muted.Render("Loading processes..."))
	} else if len(p.all) == 0 {
		headerParts = append(headerParts, styles.Warning.Render("No processes visible"))
	} else {
		trimmedQuery := strings.TrimSpace(p.query)
		count := fmt.Sprintf("%d processes", len(p.visible))
		if trimmedQuery != "" {
			count = fmt.Sprintf("%d of %d processes", len(p.visible), len(p.all))
		}
		summary := []string{count}
		if p.matchedCount > len(p.visible) {
			summary = append(summary, fmt.Sprintf("table limited to %d rows", p.maxRows))
		}
		summary = append(summary, "sorted by "+p.sortDisplay())
		if trimmedQuery != "" {
			summary = append(summary, "filter: "+trimmedQuery)
		}
		headerParts = append(headerParts, styles.Muted.Render(strings.Join(summary, " · ")))
	}

	searchLines := 0
	if p.searchOpen {
		searchLines = 1
		cursorGlyph := styles.Accent.Render("▌")
		prompt := styles.Accent.Render("/") + " " + p.query + cursorGlyph
		hint := styles.Muted.Render("  (Enter keeps · Esc clears)")
		headerParts = append(headerParts, prompt+hint)
	}

	// Calculate responsive column widths.
	pidW := 7
	userW := 10
	cpuW := 6
	memW := 9
	memPctW := 5
	stateW := 10
	timeW := 8
	gaps := 7
	fixed := pidW + userW + cpuW + memW + memPctW + stateW + timeW + gaps
	nameW := innerW - fixed
	if nameW < 12 {
		nameW = 12
	}

	colHeader := fmt.Sprintf("%*s %-*s %-*s %*s %*s %*s %-*s %*s",
		pidW, "PID",
		nameW, "NAME",
		userW, "USER",
		cpuW, "CPU%",
		memW, "MEM",
		memPctW, "MEM%",
		stateW, "STATE",
		timeW, "TIME",
	)
	headerLine := styles.TableHeader.Width(innerW).Render(format.Truncate(colHeader, innerW))

	// Available rows inside panel.
	bodyRows := height - 5 - searchLines
	if bodyRows < 3 {
		bodyRows = 3
	}
	p.ensureVisible(bodyRows)

	rows := make([]string, 0, bodyRows)
	end := min(len(p.visible), p.offset+bodyRows)
	for i := p.offset; i < end; i++ {
		proc := p.visible[i]
		user := proc.Username
		if user == "" {
			user = "—"
		}
		line := fmt.Sprintf("%*d %-*s %-*s %*.1f %*s %*.1f %-*s %*s",
			pidW, proc.PID,
			nameW, format.Truncate(proc.Name, nameW),
			userW, format.Truncate(user, userW),
			cpuW, proc.CPUPercent,
			memW, format.Truncate(format.Bytes(proc.MemoryRSSBytes, 1), memW),
			memPctW, proc.MemoryPercent,
			stateW, format.Truncate(proc.Status, stateW),
			timeW, format.Truncate(format.Duration(proc.RuntimeSeconds), timeW),
		)
		line = format.Truncate(line, innerW)
		if i == p.cursor {
			rows = append(rows, styles.TableCursor.Width(innerW).Render(line))
		} else if proc.CPUPercent >= 85 {
			rows = append(rows, styles.Danger.Width(innerW).Render(line))
		} else if proc.CPUPercent >= 60 {
			rows = append(rows, styles.Warning.Width(innerW).Render(line))
		} else {
			rows = append(rows, styles.TableRow.Width(innerW).Render(line))
		}
	}

	if len(rows) == 0 && p.loaded {
		rows = append(rows, styles.Muted.Render("  No matching processes."))
	}
	for len(rows) < bodyRows {
		rows = append(rows, "")
	}

	content := lipgloss.JoinVertical(lipgloss.Left,
		strings.Join(headerParts, "\n"),
		headerLine,
		strings.Join(rows, "\n"),
	)
	return styles.RenderPanel("Processes", content, width)
}
