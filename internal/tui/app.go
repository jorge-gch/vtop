package tui

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/jorge-gch/vtop/internal/collector"
	"github.com/jorge-gch/vtop/internal/config"
)

// Section identifies one of the five main navigable tabs.
type Section int

const (
	SectionDashboard Section = iota
	SectionCPU
	SectionMemory
	SectionProcesses
	SectionNetwork
)

const sectionCount = 5

func (s Section) id() string {
	switch s {
	case SectionDashboard:
		return "dashboard"
	case SectionCPU:
		return "cpu"
	case SectionMemory:
		return "memory"
	case SectionProcesses:
		return "processes"
	case SectionNetwork:
		return "network"
	default:
		return "dashboard"
	}
}

func (s Section) title() string {
	switch s {
	case SectionDashboard:
		return "Dashboard"
	case SectionCPU:
		return "CPU"
	case SectionMemory:
		return "Memory"
	case SectionProcesses:
		return "Processes"
	case SectionNetwork:
		return "Network"
	default:
		return "Dashboard"
	}
}

func (s Section) tabLabel() string {
	return fmt.Sprintf("%d %s", int(s)+1, s.title())
}

func (s Section) actionHint() string {
	switch s {
	case SectionProcesses:
		return "/ search · s/S sort · i inspect · t TERM · k KILL"
	case SectionNetwork:
		return "/ search · f filter"
	default:
		return ""
	}
}

func sectionFromName(name string) Section {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "cpu":
		return SectionCPU
	case "memory", "mem":
		return SectionMemory
	case "processes", "proc", "procs":
		return SectionProcesses
	case "network", "net":
		return SectionNetwork
	default:
		return SectionDashboard
	}
}

// Messages used by Bubble Tea's Elm update loop.
type (
	tickMsg   struct{ at time.Time }
	warmupMsg struct{ section Section }

	snapshotMsg struct {
		reqID   uint64
		section Section
		manual  bool
		at      time.Time
		data    any
		err     error
	}

	processDetailMsg struct {
		pid     int
		found   bool
		details *collector.ProcessDetails
	}

	signalResultMsg struct {
		result collector.ActionResult
	}
)

type statusTone int

const (
	toneMuted statusTone = iota
	toneAccent
	toneSuccess
	toneWarning
	toneDanger
)

// Model is the root Bubble Tea model for vtop.
type Model struct {
	provider collector.Provider
	cfg      config.Config
	logger   *slog.Logger
	styles   Styles

	width   int
	height  int
	focused bool

	active Section
	loaded [sectionCount]bool

	autoRefresh    bool
	paused         bool
	refreshPending bool
	reqSeq         uint64
	activeReqID    uint64
	activeCancel   context.CancelFunc

	lastUpdated  time.Time
	statusPrefix string
	statusTone   statusTone

	// Section state & rolling histories
	dashboardSnap *collector.DashboardSnapshot
	cpuSnap       *collector.CPUInfo
	memSnap       *collector.MemoryInfo
	cpuHistory    *collector.History
	ramHistory    *collector.History
	cpuWarmedUp   bool
	procs         processState
	net           networkState

	// Active modal overlay
	modal         modalKind
	detailModal   detailModalState
	confirmModal  confirmModalState
	nowFunc       func() time.Time
	collectTimout time.Duration
}

// NewModel builds the root TUI model using the provided collector and config.
func NewModel(provider collector.Provider, cfg config.Config, logger *slog.Logger) Model {
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	return Model{
		provider:      provider,
		cfg:           cfg,
		logger:        logger,
		styles:        NewStyles(cfg.Theme, cfg.NoColor),
		width:         100,
		height:        30,
		focused:       true,
		active:        sectionFromName(cfg.InitialSection),
		autoRefresh:   cfg.RefreshInterval > 0,
		cpuHistory:    collector.NewHistory(cfg.HistorySize),
		ramHistory:    collector.NewHistory(cfg.HistorySize),
		procs:         newProcessState(cfg.MaxProcessRows),
		net:           newNetworkState(cfg.MaxConnectionRows),
		nowFunc:       time.Now,
		collectTimout: 5 * time.Second,
	}
}

// Init kicks off the initial asynchronous load and starts the periodic tick.
func (m Model) Init() tea.Cmd {
	cmds := []tea.Cmd{m.startCollect(m.active, false)}
	if m.autoRefresh {
		cmds = append(cmds, m.scheduleTick())
	}
	return tea.Batch(cmds...)
}

func (m Model) scheduleTick() tea.Cmd {
	d := m.cfg.RefreshDuration()
	if d <= 0 {
		return nil
	}
	return tea.Tick(d, func(t time.Time) tea.Msg {
		return tickMsg{at: t}
	})
}

func (m *Model) startCollect(section Section, manual bool) tea.Cmd {
	if m.activeCancel != nil {
		m.activeCancel()
		m.activeCancel = nil
	}

	m.reqSeq++
	reqID := m.reqSeq
	m.activeReqID = reqID
	m.refreshPending = true
	if manual {
		m.setStatus("Refreshing...", toneAccent)
	}

	ctx, cancel := context.WithTimeout(context.Background(), m.collectTimout)
	m.activeCancel = cancel

	provider := m.provider
	nowFn := m.nowFunc

	return func() tea.Msg {
		defer cancel()
		var data any
		switch section {
		case SectionDashboard:
			data = provider.Dashboard(ctx)
		case SectionCPU:
			data = provider.CPUInfo(ctx)
		case SectionMemory:
			data = provider.MemoryInfo(ctx)
		case SectionProcesses:
			data = provider.Processes(ctx)
		case SectionNetwork:
			data = provider.NetworkInfo(ctx)
		}
		return snapshotMsg{
			reqID:   reqID,
			section: section,
			manual:  manual,
			at:      nowFn(),
			data:    data,
			err:     ctx.Err(),
		}
	}
}

func (m *Model) setStatus(msg string, tone statusTone) {
	m.statusPrefix = msg
	m.statusTone = tone
}

func (m Model) isTypingSearch() bool {
	return (m.active == SectionProcesses && m.procs.searchOpen) ||
		(m.active == SectionNetwork && m.net.searchOpen)
}

func (m Model) tablePageSize() int {
	h := m.height - 10
	if h < 4 {
		return 4
	}
	return h
}

// Update handles all terminal events, keyboard/mouse input, and async snapshots.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case tea.BlurMsg:
		m.focused = false
		return m, nil

	case tea.FocusMsg:
		m.focused = true
		return m, nil

	case tickMsg:
		if !m.autoRefresh {
			return m, nil
		}
		nextTick := m.scheduleTick()
		if m.paused || !m.focused || m.modal != modalNone || m.isTypingSearch() || m.refreshPending {
			return m, nextTick
		}
		return m, tea.Batch(nextTick, m.startCollect(m.active, false))

	case warmupMsg:
		if m.refreshPending || m.active != msg.section || m.modal != modalNone {
			return m, nil
		}
		return m, m.startCollect(msg.section, false)

	case snapshotMsg:
		return m.handleSnapshot(msg)

	case processDetailMsg:
		if m.modal == modalProcessDetail && m.detailModal.pid == msg.pid {
			m.detailModal.loading = false
			m.detailModal.found = msg.found
			m.detailModal.details = msg.details
		}
		return m, nil

	case signalResultMsg:
		tone := toneDanger
		if msg.result.Success {
			tone = toneSuccess
		}
		m.setStatus(msg.result.Message, tone)
		m.logger.Info("process signal executed",
			"pid", msg.result.PID,
			"signal", msg.result.Signal.Name(),
			"success", msg.result.Success,
			"message", msg.result.Message,
		)
		if m.active == SectionProcesses {
			return m, m.startCollect(SectionProcesses, false)
		}
		return m, nil

	case tea.MouseMsg:
		return m.handleMouse(msg)

	case tea.KeyMsg:
		return m.handleKey(msg)
	}

	return m, nil
}

func (m Model) handleSnapshot(msg snapshotMsg) (tea.Model, tea.Cmd) {
	if msg.reqID == m.activeReqID {
		m.refreshPending = false
		m.activeCancel = nil
	}
	if msg.section != m.active {
		return m, nil
	}
	if msg.err != nil {
		m.logger.Warn("section collection failed", "section", msg.section.id(), "error", msg.err)
		m.setStatus("Refresh failed: "+msg.err.Error(), toneDanger)
		return m, nil
	}

	var followup tea.Cmd

	switch msg.section {
	case SectionDashboard:
		if snap, ok := msg.data.(collector.DashboardSnapshot); ok {
			copySnap := snap
			m.dashboardSnap = &copySnap
			m.cpuHistory.Append(snap.CPU.TotalPercent)
			if snap.Memory.RAM != nil {
				m.ramHistory.Append(snap.Memory.RAM.Percent)
			}
			if !m.cpuWarmedUp {
				m.cpuWarmedUp = true
				followup = tea.Tick(500*time.Millisecond, func(time.Time) tea.Msg {
					return warmupMsg{section: SectionDashboard}
				})
			}
		}
	case SectionCPU:
		if snap, ok := msg.data.(collector.CPUInfo); ok {
			copySnap := snap
			m.cpuSnap = &copySnap
			m.cpuHistory.Append(snap.TotalPercent)
			if !m.cpuWarmedUp {
				m.cpuWarmedUp = true
				followup = tea.Tick(500*time.Millisecond, func(time.Time) tea.Msg {
					return warmupMsg{section: SectionCPU}
				})
			}
		}
	case SectionMemory:
		if snap, ok := msg.data.(collector.MemoryInfo); ok {
			copySnap := snap
			m.memSnap = &copySnap
			if snap.RAM != nil {
				m.ramHistory.Append(snap.RAM.Percent)
			}
		}
	case SectionProcesses:
		if list, ok := msg.data.([]collector.ProcessInfo); ok {
			m.procs.setData(list)
		}
	case SectionNetwork:
		if snap, ok := msg.data.(collector.NetworkInfo); ok {
			m.net.setData(snap)
		}
	}

	m.loaded[msg.section] = true
	m.lastUpdated = msg.at
	if msg.manual {
		m.setStatus("Refreshed "+msg.at.Format("15:04:05"), toneSuccess)
	} else if m.statusPrefix == "Refreshing..." {
		m.setStatus("", toneMuted)
	}

	return m, followup
}

func (m Model) handleMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if m.modal != modalNone {
		return m, nil
	}
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		if m.active == SectionProcesses {
			m.procs.moveCursor(-3, m.tablePageSize())
		} else if m.active == SectionNetwork {
			m.net.moveCursor(-3, m.tablePageSize())
		}
	case tea.MouseButtonWheelDown:
		if m.active == SectionProcesses {
			m.procs.moveCursor(3, m.tablePageSize())
		} else if m.active == SectionNetwork {
			m.net.moveCursor(3, m.tablePageSize())
		}
	}
	return m, nil
}

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()

	// Ctrl+C always exits cleanly.
	if key == "ctrl+c" {
		if m.activeCancel != nil {
			m.activeCancel()
		}
		return m, tea.Quit
	}

	// 1. Modal input takes absolute priority.
	if m.modal != modalNone {
		return m.handleModalKey(key)
	}

	// 2. Search input mode takes priority over global shortcuts.
	if m.isTypingSearch() {
		return m.handleSearchKey(msg)
	}

	// 3. Global & section shortcuts.
	switch key {
	case "q", "Q":
		if m.activeCancel != nil {
			m.activeCancel()
		}
		return m, tea.Quit

	case "1":
		return m.switchSection(SectionDashboard)
	case "2":
		return m.switchSection(SectionCPU)
	case "3":
		return m.switchSection(SectionMemory)
	case "4":
		return m.switchSection(SectionProcesses)
	case "5":
		return m.switchSection(SectionNetwork)

	case "tab", "right":
		next := Section((int(m.active) + 1) % sectionCount)
		return m.switchSection(next)
	case "shift+tab", "left":
		prev := Section((int(m.active) + sectionCount - 1) % sectionCount)
		return m.switchSection(prev)

	case "r", "R":
		if m.refreshPending {
			m.setStatus("Refresh already running", toneWarning)
			return m, nil
		}
		return m, m.startCollect(m.active, true)

	case "p", "P":
		if !m.autoRefresh {
			m.setStatus("Automatic refresh is disabled", toneMuted)
			return m, nil
		}
		m.paused = !m.paused
		if m.paused {
			m.setStatus("Automatic refresh paused", toneWarning)
		} else {
			m.setStatus("Automatic refresh resumed", toneSuccess)
		}
		return m, nil

	case "f1", "?":
		m.modal = modalHelp
		return m, nil

	case "/":
		if m.active == SectionNetwork {
			m.net.searchOpen = true
			return m, nil
		}
		// From any other section, '/' jumps to Processes and opens search (matching Python vtop).
		var cmd tea.Cmd
		if m.active != SectionProcesses {
			var next tea.Model
			next, cmd = m.switchSection(SectionProcesses)
			m = next.(Model)
		}
		m.procs.searchOpen = true
		return m, cmd

	case "esc":
		if m.active == SectionProcesses && m.procs.query != "" {
			m.procs.setQuery("")
			m.setStatus("Search cleared", toneMuted)
		} else if m.active == SectionNetwork && m.net.query != "" {
			m.net.setQuery("")
			m.setStatus("Search cleared", toneMuted)
		}
		return m, nil
	}

	// Section-specific keys.
	switch m.active {
	case SectionProcesses:
		return m.handleProcessKey(key)
	case SectionNetwork:
		return m.handleNetworkKey(key)
	}

	return m, nil
}

func (m Model) handleModalKey(key string) (tea.Model, tea.Cmd) {
	switch m.modal {
	case modalHelp:
		switch key {
		case "esc", "q", "Q", "f1", "?":
			m.modal = modalNone
		}
		return m, nil

	case modalProcessDetail:
		switch key {
		case "esc", "q", "Q":
			m.modal = modalNone
		case "up":
			if m.detailModal.scroll > 0 {
				m.detailModal.scroll--
			}
		case "down":
			m.detailModal.scroll++
		case "pgup":
			m.detailModal.scroll = max(0, m.detailModal.scroll-5)
		case "pgdown":
			m.detailModal.scroll += 5
		}
		return m, nil

	case modalConfirmSignal:
		switch key {
		case "y", "Y", "enter":
			pid := m.confirmModal.pid
			sig := m.confirmModal.sig
			m.modal = modalNone
			provider := m.provider
			return m, func() tea.Msg {
				return signalResultMsg{result: provider.SendSignal(pid, sig)}
			}
		case "n", "N", "esc":
			m.modal = modalNone
			m.setStatus("Cancelled", toneMuted)
		}
		return m, nil
	}
	return m, nil
}

func (m Model) handleSearchKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	isNet := m.active == SectionNetwork

	switch key {
	case "enter":
		if isNet {
			m.net.searchOpen = false
		} else {
			m.procs.searchOpen = false
		}
		return m, nil

	case "esc":
		if isNet {
			m.net.searchOpen = false
			m.net.setQuery("")
		} else {
			m.procs.searchOpen = false
			m.procs.setQuery("")
		}
		m.setStatus("Search cleared", toneMuted)
		return m, nil

	case "backspace":
		if isNet {
			runes := []rune(m.net.query)
			if len(runes) > 0 {
				m.net.setQuery(string(runes[:len(runes)-1]))
			}
		} else {
			runes := []rune(m.procs.query)
			if len(runes) > 0 {
				m.procs.setQuery(string(runes[:len(runes)-1]))
			}
		}
		return m, nil

	case "ctrl+u":
		if isNet {
			m.net.setQuery("")
		} else {
			m.procs.setQuery("")
		}
		return m, nil
	}

	if msg.Type == tea.KeyRunes || msg.Type == tea.KeySpace {
		text := string(msg.Runes)
		if msg.Type == tea.KeySpace {
			text = " "
		}
		if isNet {
			m.net.setQuery(m.net.query + text)
		} else {
			m.procs.setQuery(m.procs.query + text)
		}
	}
	return m, nil
}

func (m Model) handleProcessKey(key string) (tea.Model, tea.Cmd) {
	page := m.tablePageSize()
	switch key {
	case "up":
		m.procs.moveCursor(-1, page)
	case "down":
		m.procs.moveCursor(1, page)
	case "pgup":
		m.procs.moveCursor(-page, page)
	case "pgdown":
		m.procs.moveCursor(page, page)
	case "home":
		m.procs.jumpHome()
	case "end":
		m.procs.jumpEnd(page)
	case "s":
		m.procs.cycleSort()
		m.setStatus("Sort: "+m.procs.sortDisplay(), toneAccent)
	case "S":
		m.procs.toggleSortDirection()
		m.setStatus("Sort: "+m.procs.sortDisplay(), toneAccent)
	case "i", "I", "enter":
		proc, ok := m.procs.selectedProcess()
		if !ok {
			m.setStatus("No process selected", toneWarning)
			return m, nil
		}
		m.modal = modalProcessDetail
		m.detailModal = detailModalState{pid: proc.PID, loading: true}
		provider := m.provider
		pid := proc.PID
		timeout := m.collectTimout
		return m, func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), timeout)
			defer cancel()
			details, found := provider.ProcessDetails(ctx, pid)
			return processDetailMsg{pid: pid, found: found, details: details}
		}
	case "t", "T":
		return m.openSignalConfirm(collector.SigTERM), nil
	case "k", "K":
		return m.openSignalConfirm(collector.SigKILL), nil
	}
	return m, nil
}

func (m Model) openSignalConfirm(sig collector.Signal) Model {
	proc, ok := m.procs.selectedProcess()
	if !ok {
		m.setStatus("No process selected", toneWarning)
		return m
	}
	m.modal = modalConfirmSignal
	m.confirmModal = confirmModalState{
		pid:       proc.PID,
		name:      proc.Name,
		sig:       sig,
		dangerous: proc.IsDangerous(),
	}
	return m
}

func (m Model) handleNetworkKey(key string) (tea.Model, tea.Cmd) {
	page := m.tablePageSize()
	switch key {
	case "up":
		m.net.moveCursor(-1, page)
	case "down":
		m.net.moveCursor(1, page)
	case "pgup":
		m.net.moveCursor(-page, page)
	case "pgdown":
		m.net.moveCursor(page, page)
	case "home":
		m.net.jumpHome()
	case "end":
		m.net.jumpEnd(page)
	case "f", "F":
		m.net.cycleFilter()
		m.setStatus("Network filter: "+m.net.filter.label(), toneAccent)
	}
	return m, nil
}

func (m Model) switchSection(target Section) (tea.Model, tea.Cmd) {
	if target == m.active && m.loaded[target] {
		return m, nil
	}
	m.active = target
	m.setStatus("", toneMuted)
	if !m.loaded[target] {
		return m, m.startCollect(target, false)
	}
	return m, nil
}

// View renders the complete terminal frame.
func (m Model) View() string {
	w := m.width
	h := m.height
	if w < 40 {
		w = 40
	}
	if h < 14 {
		h = 14
	}

	if m.modal == modalHelp {
		return renderHelpModal(m.styles, w, h)
	}
	if m.modal == modalProcessDetail {
		return renderProcessDetailModal(m.styles, m.detailModal, w, h)
	}
	if m.modal == modalConfirmSignal {
		return renderConfirmSignalModal(m.styles, m.confirmModal, w, h)
	}

	header := m.renderHeader(w)
	tabBar := m.renderTabBar(w)
	statusBar := m.renderStatusBar(w)
	footer := m.renderFooter(w)

	bodyHeight := h - 4
	if bodyHeight < 6 {
		bodyHeight = 6
	}

	var body string
	switch m.active {
	case SectionDashboard:
		body = renderDashboardView(m.styles, m.dashboardSnap, m.cpuHistory.Samples(), w)
	case SectionCPU:
		body = renderCPUView(m.styles, m.cpuSnap, m.cpuHistory.Samples(), w)
	case SectionMemory:
		body = renderMemoryView(m.styles, m.memSnap, m.ramHistory.Samples(), w)
	case SectionProcesses:
		body = m.procs.render(m.styles, w, bodyHeight)
	case SectionNetwork:
		body = m.net.render(m.styles, w, bodyHeight)
	}

	bodyBox := lipgloss.NewStyle().Height(bodyHeight).MaxHeight(bodyHeight).Width(w).Render(body)

	return lipgloss.JoinVertical(lipgloss.Left,
		header,
		tabBar,
		bodyBox,
		statusBar,
		footer,
	)
}

func (m Model) renderHeader(width int) string {
	left := m.styles.Title.Render("vtop") + " " + m.styles.Subtitle.Render("— Vital Top v"+config.Version)
	right := m.styles.Subtitle.Render(m.nowFunc().Format("15:04:05"))
	gap := max(1, width-lipgloss.Width(left)-lipgloss.Width(right)-2)
	return m.styles.Header.Width(width).Render(left + strings.Repeat(" ", gap) + right)
}

func (m Model) renderTabBar(width int) string {
	tabs := make([]string, 0, sectionCount)
	for s := Section(0); s < sectionCount; s++ {
		if s == m.active {
			tabs = append(tabs, m.styles.TabActive.Render(s.tabLabel()))
		} else {
			tabs = append(tabs, m.styles.TabInactive.Render(s.tabLabel()))
		}
	}
	return m.styles.TabBar.Width(width).Render(strings.Join(tabs, " "))
}

func (m Model) renderStatusBar(width int) string {
	var parts []string

	if m.statusPrefix != "" {
		var styled string
		switch m.statusTone {
		case toneAccent:
			styled = m.styles.Accent.Render(m.statusPrefix)
		case toneSuccess:
			styled = m.styles.Success.Render(m.statusPrefix)
		case toneWarning:
			styled = m.styles.Warning.Render(m.statusPrefix)
		case toneDanger:
			styled = m.styles.Danger.Render(m.statusPrefix)
		default:
			styled = m.styles.Muted.Render(m.statusPrefix)
		}
		parts = append(parts, styled)
	}

	parts = append(parts, m.styles.Value.Bold(true).Render(m.active.title()))
	if hint := m.active.actionHint(); hint != "" {
		parts = append(parts, hint)
	}
	parts = append(parts, m.autoRefreshBadge())
	if !m.lastUpdated.IsZero() {
		parts = append(parts, "updated "+m.lastUpdated.Format("15:04:05"))
	}

	return m.styles.StatusBar.Width(width).Render(strings.Join(parts, "  ·  "))
}

func (m Model) autoRefreshBadge() string {
	if !m.autoRefresh {
		return m.styles.Muted.Render("auto off")
	}
	if m.paused {
		return m.styles.Warning.Render("paused")
	}
	if !m.focused {
		return m.styles.Muted.Render("idle")
	}
	return m.styles.Success.Render(fmt.Sprintf("live %.1fs", m.cfg.RefreshInterval))
}

func (m Model) renderFooter(width int) string {
	badge := func(k, label string) string {
		return m.styles.KeyBadge.Render(k) + " " + m.styles.Muted.Render(label)
	}
	items := []string{
		badge("1-5", "Sections"),
		badge("R", "Refresh"),
		badge("P", "Pause"),
		badge("/", "Search"),
	}
	if m.active == SectionProcesses {
		items = append(items, badge("S", "Sort"), badge("I", "Inspect"), badge("T/K", "Signal"))
	} else if m.active == SectionNetwork {
		items = append(items, badge("F", "Filter"))
	}
	items = append(items, badge("F1", "Help"), badge("Q", "Quit"))
	return m.styles.FooterBar.Width(width).Render(strings.Join(items, "  "))
}
