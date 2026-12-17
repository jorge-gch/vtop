//go:build windows

package collector

import (
	"context"
	"strings"
	"syscall"

	gopsnet "github.com/shirou/gopsutil/v4/net"
	"github.com/shirou/gopsutil/v4/process"
)

// NetworkInfo collects active TCP/UDP IPv4 and IPv6 sockets (with owning PID
// and process name) and per-interface RX/TX traffic rates on Windows.
func (c *WindowsCollector) NetworkInfo(ctx context.Context) NetworkInfo {
	if ctx.Err() != nil {
		return NetworkInfo{}
	}

	interfaces := c.netInterfaceStats(ctx)

	rawConns, err := gopsnet.ConnectionsWithContext(ctx, "inet")
	if err != nil {
		return NetworkInfo{
			Interfaces: interfaces,
			Error:      err.Error(),
		}
	}

	procNameCache := make(map[int]string)
	lookupName := func(pid int) string {
		if pid <= 0 {
			return ""
		}
		if name, ok := procNameCache[pid]; ok {
			return name
		}
		var name string
		if p, perr := process.NewProcessWithContext(ctx, int32(pid)); perr == nil && p != nil {
			if n, nerr := p.NameWithContext(ctx); nerr == nil {
				name = strings.TrimSpace(n)
			}
		}
		if name == "" && pid == 4 {
			name = "System"
		}
		procNameCache[pid] = name
		return name
	}

	connections := make([]NetworkConnection, 0, len(rawConns))
	for _, rc := range rawConns {
		if ctx.Err() != nil {
			break
		}

		proto := "tcp"
		if rc.Type == syscall.SOCK_DGRAM {
			proto = "udp"
		}
		family := "IPv4"
		if rc.Family == syscall.AF_INET6 {
			family = "IPv6"
		}

		localIP := rc.Laddr.IP
		if localIP == "" {
			if family == "IPv6" {
				localIP = "::"
			} else {
				localIP = "0.0.0.0"
			}
		}

		remoteIP := rc.Raddr.IP
		remotePort := uint16(rc.Raddr.Port)
		hasRemote := remoteIP != "" && !(remotePort == 0 && (remoteIP == "0.0.0.0" || remoteIP == "::"))

		conn := NetworkConnection{
			Protocol:  proto,
			Family:    family,
			LocalIP:   localIP,
			LocalPort: uint16(rc.Laddr.Port),
			Status:    normalizeWindowsNetStatus(proto, rc.Status),
		}
		if hasRemote {
			conn.RemoteIP = remoteIP
			conn.RemotePort = remotePort
			conn.HasRemote = true
		}
		if rc.Pid > 0 {
			pid := int(rc.Pid)
			conn.PID = &pid
			conn.ProcessName = lookupName(pid)
		}

		connections = append(connections, conn)
	}

	sortNetworkConnections(connections)

	return NetworkInfo{
		Connections: connections,
		Interfaces:  interfaces,
	}
}

func (c *WindowsCollector) netInterfaceStats(ctx context.Context) []NetInterfaceStats {
	if ctx.Err() != nil {
		return nil
	}

	stats, err := gopsnet.IOCountersWithContext(ctx, true)
	if err != nil || len(stats) == 0 {
		return nil
	}

	now := c.nowFunc()
	raw := make([]rawNetInterface, 0, len(stats))
	for _, st := range stats {
		name := strings.TrimSpace(st.Name)
		if name == "" {
			continue
		}
		raw = append(raw, rawNetInterface{
			name:       name,
			rxBytes:    st.BytesRecv,
			txBytes:    st.BytesSent,
			isLoopback: isWindowsLoopbackInterface(name),
		})
	}

	return c.netRates.update(raw, now)
}
