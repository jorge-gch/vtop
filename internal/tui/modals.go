package tui

import (
	"fmt"
	"runtime"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/jorge-gch/vtop/internal/collector"
	"github.com/jorge-gch/vtop/internal/format"
)

type modalKind int

const (
	modalNone modalKind = iota
	modalHelp
	modalProcessDetail
	modalConfirmSignal
)

type confirmModalState struct {
	pid       int
	name      string
	sig       collector.Signal
	dangerous bool
}

type detailModalState struct {
	pid     int
	loading bool
	found   bool
	details *collector.ProcessDetails
	scroll  int
}

func renderHelpModal(styles Styles, width, height int) string {
	boxW := min(72, max(44, width-6))

	lines := []string{
		styles.PanelTitle.Render("vtop — Keyboard shortcuts"),
		"",
		styles.KeyBadge.Render("1–5") + "         Switch section (Dashboard, CPU, Memory, Processes, Network)",
		styles.KeyBadge.Render("Tab / ← →") + "   Next / previous section",
		styles.KeyBadge.Render("R") + "           Refresh the active section in the background",
		styles.KeyBadge.Render("P") + "           Pause or resume automatic refresh",
		styles.KeyBadge.Render("F1 / ?") + "      Toggle this help overlay",
		styles.KeyBadge.Render("Q / Ctrl+C") + "  Quit",
		"",
		styles.PanelTitle.Render("Processes"),
		styles.KeyBadge.Render("/") + "           Search by name, user, or PID (from any section)",
		styles.KeyBadge.Render("S / Shift+S") + " Cycle sort (CPU, MEM, PID, NAME) / reverse order",
		styles.KeyBadge.Render("I / Enter") + "   Inspect the selected process",
		styles.KeyBadge.Render("T") + "           Send SIGTERM (asks confirmation)",
		styles.KeyBadge.Render("K") + "           Send SIGKILL (asks confirmation)",
		"",
		styles.PanelTitle.Render("Network"),
		styles.KeyBadge.Render("/") + "           Search sockets by IP, port, PID, process, or state",
		styles.KeyBadge.Render("F") + "           Cycle filter (ALL, LISTEN, ESTABLISHED, TCP, UDP)",
		"",
		styles.Muted.Render("Active sections refresh asynchronously and pause when unfocused, typing, or a modal is open."),
		styles.Muted.Render("Press Esc, Q, or F1 to close."),
	}

	dialog := styles.Modal.Width(boxW).Render(strings.Join(lines, "\n"))
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, dialog)
}

func renderProcessDetailModal(styles Styles, state detailModalState, width, height int) string {
	boxW := min(84, max(46, width-6))
	valW := max(20, boxW-18)

	var bodyLines []string
	if state.loading {
		bodyLines = []string{styles.Muted.Render(fmt.Sprintf("Loading details for PID %d...", state.pid))}
	} else if !state.found || state.details == nil {
		bodyLines = []string{styles.Warning.Render("Process is no longer available.")}
	} else {
		d := state.details
		ppid := "—"
		if d.PPID != nil {
			ppid = fmt.Sprintf("%d", *d.PPID)
		}
		user := d.Username
		if user == "" {
			user = "—"
		}
		threads := "—"
		if d.NumThreads != nil {
			threads = fmt.Sprintf("%d", *d.NumThreads)
		}
		nice := "—"
		if d.Nice != nil {
			nice = fmt.Sprintf("%d", *d.Nice)
		}
		fds := "—"
		if d.NumFDs != nil {
			fds = fmt.Sprintf("%d", *d.NumFDs)
		}
		ioStr := "—"
		if d.ReadBytes != nil && d.WriteBytes != nil {
			ioStr = fmt.Sprintf("read %s · write %s", format.Bytes(*d.ReadBytes, 1), format.Bytes(*d.WriteBytes, 1))
		}
		exe := d.Executable
		if exe == "" {
			exe = "—"
		}
		cwd := d.CWD
		if cwd == "" {
			cwd = "—"
		}
		cmd := strings.Join(d.Cmdline, " ")
		if cmd == "" {
			cmd = "—"
		}

		fdLabel := "OPEN FDS"
		if runtime.GOOS == "windows" {
			fdLabel = "HANDLES"
		}

		rows := [][2]string{
			{"PID", fmt.Sprintf("%d", d.PID)},
			{"PPID", ppid},
			{"NAME", d.Name},
			{"USER", user},
			{"STATE", d.Status},
			{"CPU", format.PercentValue(d.CPUPercent, 1)},
			{"MEMORY", fmt.Sprintf("%s (%s)", format.Bytes(d.MemoryRSSBytes, 1), format.PercentValue(d.MemoryPercent, 1))},
			{"RUNTIME", format.Duration(d.RuntimeSeconds)},
			{"THREADS", threads},
			{"NICE", nice},
			{fdLabel, fds},
			{"DISK I/O", ioStr},
			{"EXE", exe},
			{"CWD", cwd},
		}
		for _, pair := range rows {
			bodyLines = append(bodyLines, styles.RenderKV(pair[0], 9, styles.Value.Render(format.Truncate(pair[1], valW))))
		}

		// Wrap long command line cleanly.
		wrappedCmd := wrapText(cmd, valW)
		for i, chunk := range wrappedCmd {
			label := ""
			if i == 0 {
				label = "CMD"
			}
			bodyLines = append(bodyLines, styles.RenderKV(label, 9, styles.Value.Render(chunk)))
		}
	}

	maxLines := max(6, height-10)
	scroll := state.scroll
	if scroll > max(0, len(bodyLines)-maxLines) {
		scroll = max(0, len(bodyLines)-maxLines)
	}
	if scroll < 0 {
		scroll = 0
	}
	end := min(len(bodyLines), scroll+maxLines)
	visibleBody := strings.Join(bodyLines[scroll:end], "\n")

	hint := "Esc or Q to close"
	if len(bodyLines) > maxLines {
		hint = "↑/↓ scroll · Esc or Q to close"
	}

	content := strings.Join([]string{
		styles.PanelTitle.Render(fmt.Sprintf("Process details — PID %d", state.pid)),
		"",
		visibleBody,
		"",
		styles.Muted.Render(hint),
	}, "\n")

	dialog := styles.Modal.Width(boxW).Render(content)
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, dialog)
}

func renderConfirmSignalModal(styles Styles, state confirmModalState, width, height int) string {
	boxW := min(64, max(44, width-6))

	lines := []string{
		styles.Danger.Bold(true).Render("Confirm signal"),
		"",
		fmt.Sprintf("Send %s to %s (PID %d)?",
			styles.Warning.Bold(true).Render(state.sig.Name()),
			styles.Value.Bold(true).Render(state.name),
			state.pid,
		),
	}
	if state.dangerous {
		lines = append(lines, styles.Danger.Render("Warning: system or privileged process."))
	}
	if state.sig == collector.SigKILL {
		lines = append(lines, styles.Danger.Render("SIGKILL cannot be caught; unsaved data will be lost."))
	} else {
		lines = append(lines, styles.Muted.Render("The process will be asked to terminate gracefully."))
	}
	lines = append(lines,
		styles.Muted.Render("This action cannot be undone."),
		"",
		styles.KeyBadge.Render("Y / Enter")+" confirm  ·  "+styles.KeyBadge.Render("N / Esc")+" cancel",
	)

	dialog := styles.ModalDanger.Width(boxW).Render(strings.Join(lines, "\n"))
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, dialog)
}

func wrapText(s string, width int) []string {
	if width <= 0 || len([]rune(s)) <= width {
		return []string{s}
	}
	runes := []rune(s)
	var out []string
	for len(runes) > width {
		out = append(out, string(runes[:width]))
		runes = runes[width:]
	}
	if len(runes) > 0 {
		out = append(out, string(runes))
	}
	return out
}
