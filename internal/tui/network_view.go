package tui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/jorge-gch/vtop/internal/collector"
	"github.com/jorge-gch/vtop/internal/format"
)

type netFilterMode int

const (
	netFilterAll netFilterMode = iota
	netFilterListen
	netFilterEstablished
	netFilterTCP
	netFilterUDP
)

func (m netFilterMode) label() string {
	switch m {
	case netFilterListen:
		return "LISTEN"
	case netFilterEstablished:
		return "ESTABLISHED"
	case netFilterTCP:
		return "TCP"
	case netFilterUDP:
		return "UDP"
	default:
		return "ALL"
	}
}

type networkState struct {
	info         *collector.NetworkInfo
	visible      []collector.NetworkConnection
	matchedCount int
	maxRows      int
	loaded       bool

	query      string
	searchOpen bool
	filter     netFilterMode

	cursor int
	offset int
}

func newNetworkState(maxRows int) networkState {
	if maxRows < 1 {
		maxRows = 500
	}
	return networkState{
		maxRows: maxRows,
		filter:  netFilterAll,
	}
}

func (n *networkState) setData(info collector.NetworkInfo) {
	copyInfo := info
	n.info = &copyInfo
	n.loaded = true
	n.rebuild()
}

func (n *networkState) cycleFilter() {
	n.filter = (n.filter + 1) % 5
	n.rebuild()
}

func (n *networkState) setQuery(q string) {
	n.query = q
	n.rebuild()
}

func (n *networkState) moveCursor(delta, pageSize int) {
	if len(n.visible) == 0 {
		n.cursor = 0
		n.offset = 0
		return
	}
	n.cursor += delta
	if n.cursor < 0 {
		n.cursor = 0
	}
	if n.cursor >= len(n.visible) {
		n.cursor = len(n.visible) - 1
	}
	n.ensureVisible(pageSize)
}

func (n *networkState) jumpHome() {
	n.cursor = 0
	n.offset = 0
}

func (n *networkState) jumpEnd(pageSize int) {
	if len(n.visible) == 0 {
		n.cursor = 0
		n.offset = 0
		return
	}
	n.cursor = len(n.visible) - 1
	n.ensureVisible(pageSize)
}

func (n *networkState) ensureVisible(pageSize int) {
	if pageSize < 1 {
		pageSize = 1
	}
	if n.cursor < n.offset {
		n.offset = n.cursor
	}
	if n.cursor >= n.offset+pageSize {
		n.offset = n.cursor - pageSize + 1
	}
	if n.offset < 0 {
		n.offset = 0
	}
}

func (n *networkState) rebuild() {
	if n.info == nil {
		n.visible = nil
		n.matchedCount = 0
		return
	}

	needle := strings.ToLower(strings.TrimSpace(n.query))
	matched := make([]collector.NetworkConnection, 0, len(n.info.Connections))
	for _, conn := range n.info.Connections {
		switch n.filter {
		case netFilterListen:
			if conn.Status != "LISTEN" {
				continue
			}
		case netFilterEstablished:
			if conn.Status != "ESTABLISHED" {
				continue
			}
		case netFilterTCP:
			if conn.Protocol != "tcp" {
				continue
			}
		case netFilterUDP:
			if conn.Protocol != "udp" {
				continue
			}
		}

		if needle != "" {
			localStr := format.Endpoint(conn.LocalIP, conn.LocalPort, true)
			remoteStr := format.Endpoint(conn.RemoteIP, conn.RemotePort, conn.HasRemote)
			pidStr := ""
			if conn.PID != nil {
				pidStr = strconv.Itoa(*conn.PID)
			}
			if !strings.Contains(strings.ToLower(localStr), needle) &&
				!strings.Contains(strings.ToLower(remoteStr), needle) &&
				!strings.Contains(strings.ToLower(conn.ProcessName), needle) &&
				!strings.Contains(strings.ToLower(conn.Status), needle) &&
				!strings.Contains(strings.ToLower(conn.Protocol), needle) &&
				!strings.Contains(pidStr, needle) {
				continue
			}
		}
		matched = append(matched, conn)
	}

	n.matchedCount = len(matched)
	if len(matched) > n.maxRows {
		n.visible = matched[:n.maxRows]
	} else {
		n.visible = matched
	}

	if len(n.visible) == 0 {
		n.cursor = 0
		n.offset = 0
		return
	}
	if n.cursor >= len(n.visible) {
		n.cursor = len(n.visible) - 1
	}
	if n.cursor < 0 {
		n.cursor = 0
	}
}

func (n *networkState) render(styles Styles, width, height int) string {
	if width < 40 {
		width = 40
	}
	innerW := width - 4

	var headerParts []string
	extraLines := 0

	if !n.loaded || n.info == nil {
		headerParts = append(headerParts, styles.Muted.Render("Loading network connections..."))
	} else {
		if len(n.info.Interfaces) > 0 {
			var ifaceBadges []string
			for i, iface := range n.info.Interfaces {
				if i >= 4 {
					break
				}
				badge := fmt.Sprintf("%s %s %s",
					styles.Value.Bold(true).Render(iface.Name),
					styles.Success.Render("↓"+format.BytesRate(iface.RxBytesPerSec)),
					styles.Accent.Render("↑"+format.BytesRate(iface.TxBytesPerSec)),
				)
				ifaceBadges = append(ifaceBadges, badge)
			}
			headerParts = append(headerParts, strings.Join(ifaceBadges, "  ·  "))
			extraLines++
		}

		if n.info.Error != "" {
			headerParts = append(headerParts, styles.Danger.Render(n.info.Error))
		} else {
			tcp, udp, listening := 0, 0, 0
			for _, c := range n.info.Connections {
				if c.Protocol == "tcp" {
					tcp++
				} else if c.Protocol == "udp" {
					udp++
				}
				if c.Status == "LISTEN" {
					listening++
				}
			}
			parts := []string{
				fmt.Sprintf("%d connections", len(n.info.Connections)),
				fmt.Sprintf("%d TCP", tcp),
				fmt.Sprintf("%d UDP", udp),
				fmt.Sprintf("%d listening", listening),
				"view: " + n.filter.label(),
			}
			if q := strings.TrimSpace(n.query); q != "" {
				parts = append(parts, fmt.Sprintf("matched %d (filter: %s)", n.matchedCount, q))
			}
			if n.matchedCount > len(n.visible) {
				parts = append(parts, fmt.Sprintf("table limited to %d rows", n.maxRows))
			}
			headerParts = append(headerParts, styles.Muted.Render(strings.Join(parts, " · ")))
		}
	}

	if n.searchOpen {
		extraLines++
		prompt := styles.Accent.Render("/") + " " + n.query + styles.Accent.Render("▌")
		hint := styles.Muted.Render("  (Enter keeps · Esc clears)")
		headerParts = append(headerParts, prompt+hint)
	}

	protoW := 6
	stateW := 12
	pidW := 7
	gaps := 5
	flex := innerW - (protoW + stateW + pidW + gaps)
	if flex < 30 {
		flex = 30
	}
	localW := flex * 38 / 100
	remoteW := flex * 38 / 100
	procW := flex - localW - remoteW

	colHeader := fmt.Sprintf("%-*s %-*s %-*s %-*s %*s %-*s",
		protoW, "PROTO",
		localW, "LOCAL",
		remoteW, "REMOTE",
		stateW, "STATE",
		pidW, "PID",
		procW, "PROCESS",
	)
	headerLine := styles.TableHeader.Width(innerW).Render(format.Truncate(colHeader, innerW))

	bodyRows := height - 5 - extraLines
	if bodyRows < 3 {
		bodyRows = 3
	}
	n.ensureVisible(bodyRows)

	rows := make([]string, 0, bodyRows)
	end := min(len(n.visible), n.offset+bodyRows)
	for i := n.offset; i < end; i++ {
		conn := n.visible[i]
		state := conn.Status
		if state == "" || state == "NONE" {
			state = "—"
		}
		pidStr := "—"
		if conn.PID != nil {
			pidStr = strconv.Itoa(*conn.PID)
		}
		procName := conn.ProcessName
		if procName == "" {
			procName = "—"
		}
		protoLabel := strings.ToUpper(conn.Protocol)
		if conn.Family == "IPv6" {
			protoLabel += "6"
		}
		local := format.Endpoint(conn.LocalIP, conn.LocalPort, true)
		remote := format.Endpoint(conn.RemoteIP, conn.RemotePort, conn.HasRemote)

		line := fmt.Sprintf("%-*s %-*s %-*s %-*s %*s %-*s",
			protoW, format.Truncate(protoLabel, protoW),
			localW, format.Truncate(local, localW),
			remoteW, format.Truncate(remote, remoteW),
			stateW, format.Truncate(state, stateW),
			pidW, pidStr,
			procW, format.Truncate(procName, procW),
		)
		line = format.Truncate(line, innerW)
		if i == n.cursor {
			rows = append(rows, styles.TableCursor.Width(innerW).Render(line))
		} else if conn.Status == "LISTEN" {
			rows = append(rows, styles.Success.Width(innerW).Render(line))
		} else {
			rows = append(rows, styles.TableRow.Width(innerW).Render(line))
		}
	}

	if len(rows) == 0 && n.loaded && (n.info == nil || n.info.Error == "") {
		rows = append(rows, styles.Muted.Render("  No matching network connections."))
	}
	for len(rows) < bodyRows {
		rows = append(rows, "")
	}

	content := lipgloss.JoinVertical(lipgloss.Left,
		strings.Join(headerParts, "\n"),
		headerLine,
		strings.Join(rows, "\n"),
	)
	return styles.RenderPanel("Network & ports", content, width)
}
