//go:build linux

package collector

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type socketOwner struct {
	pid  int
	name string
}

// NetworkInfo collects TCP/UDP IPv4 and IPv6 sockets from /proc/net/*, maps
// accessible socket inodes to owning PIDs/process names, and measures per-interface
// RX/TX traffic rates from /proc/net/dev.
func (c *LinuxCollector) NetworkInfo(ctx context.Context) NetworkInfo {
	if ctx.Err() != nil {
		return NetworkInfo{}
	}

	interfaces := c.netInterfaceStats(ctx)

	type netFile struct {
		name     string
		protocol string
		family   string
		ipv6     bool
	}
	files := []netFile{
		{"tcp", "tcp", "IPv4", false},
		{"tcp6", "tcp", "IPv6", true},
		{"udp", "udp", "IPv4", false},
		{"udp6", "udp", "IPv6", true},
	}

	type rawConn struct {
		conn  NetworkConnection
		inode string
	}

	var (
		rawList  []rawConn
		readAny  bool
		firstErr error
	)

	for _, nf := range files {
		if ctx.Err() != nil {
			break
		}
		path := filepath.Join(c.procRoot, "net", nf.name)
		conns, inodes, err := parseProcNetFile(path, nf.protocol, nf.family, nf.ipv6)
		if err != nil {
			if firstErr == nil && !errors.Is(err, os.ErrNotExist) {
				firstErr = err
			}
			continue
		}
		readAny = true
		for i := range conns {
			rawList = append(rawList, rawConn{conn: conns[i], inode: inodes[i]})
		}
	}

	if !readAny && firstErr != nil {
		msg := firstErr.Error()
		if errors.Is(firstErr, os.ErrPermission) {
			msg = "permission denied while reading network connections"
		}
		return NetworkInfo{Interfaces: interfaces, Error: msg}
	}

	inodeOwners := c.buildSocketInodeMap(ctx)

	connections := make([]NetworkConnection, 0, len(rawList))
	for _, item := range rawList {
		conn := item.conn
		if item.inode != "" && item.inode != "0" {
			if owner, ok := inodeOwners[item.inode]; ok {
				pid := owner.pid
				conn.PID = &pid
				conn.ProcessName = owner.name
			}
		}
		connections = append(connections, conn)
	}

	sortNetworkConnections(connections)

	return NetworkInfo{
		Connections: connections,
		Interfaces:  interfaces,
	}
}

func parseProcNetFile(path, protocol, family string, ipv6 bool) ([]NetworkConnection, []string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()

	var (
		conns  []NetworkConnection
		inodes []string
	)

	scanner := bufio.NewScanner(f)
	firstLine := true
	for scanner.Scan() {
		if firstLine {
			firstLine = false
			continue
		}
		fields := strings.Fields(scanner.Text())
		if len(fields) < 10 {
			continue
		}

		localIP, localPort, ok := parseHexAddr(fields[1], ipv6)
		if !ok {
			continue
		}
		remoteIP, remotePort, okRemote := parseHexAddr(fields[2], ipv6)
		hasRemote := okRemote && !(remotePort == 0 && (remoteIP == "0.0.0.0" || remoteIP == "::"))

		status := mapSocketState(protocol, fields[3])
		inode := fields[9]

		conn := NetworkConnection{
			Protocol:  protocol,
			Family:    family,
			LocalIP:   localIP,
			LocalPort: localPort,
			Status:    status,
		}
		if hasRemote {
			conn.RemoteIP = remoteIP
			conn.RemotePort = remotePort
			conn.HasRemote = true
		}

		conns = append(conns, conn)
		inodes = append(inodes, inode)
	}
	return conns, inodes, scanner.Err()
}

func parseHexAddr(raw string, ipv6 bool) (string, uint16, bool) {
	ipHex, portHex, ok := strings.Cut(raw, ":")
	if !ok {
		return "", 0, false
	}
	portVal, err := strconv.ParseUint(portHex, 16, 16)
	if err != nil {
		return "", 0, false
	}
	ipBytes, err := hex.DecodeString(ipHex)
	if err != nil {
		return "", 0, false
	}

	if !ipv6 {
		if len(ipBytes) != 4 {
			return "", 0, false
		}
		ip := net.IPv4(ipBytes[3], ipBytes[2], ipBytes[1], ipBytes[0])
		return ip.String(), uint16(portVal), true
	}

	if len(ipBytes) != 16 {
		return "", 0, false
	}
	ip := make(net.IP, 16)
	for i := 0; i < 16; i += 4 {
		w := binary.LittleEndian.Uint32(ipBytes[i : i+4])
		binary.BigEndian.PutUint32(ip[i:i+4], w)
	}
	return ip.String(), uint16(portVal), true
}

func mapSocketState(protocol, hexCode string) string {
	code := strings.ToUpper(hexCode)
	if protocol == "udp" {
		if code == "01" {
			return "ESTABLISHED"
		}
		return "NONE"
	}
	switch code {
	case "01":
		return "ESTABLISHED"
	case "02":
		return "SYN_SENT"
	case "03":
		return "SYN_RECV"
	case "04":
		return "FIN_WAIT1"
	case "05":
		return "FIN_WAIT2"
	case "06":
		return "TIME_WAIT"
	case "07":
		return "CLOSE"
	case "08":
		return "CLOSE_WAIT"
	case "09":
		return "LAST_ACK"
	case "0A":
		return "LISTEN"
	case "0B":
		return "CLOSING"
	default:
		return "NONE"
	}
}

func (c *LinuxCollector) buildSocketInodeMap(ctx context.Context) map[string]socketOwner {
	owners := make(map[string]socketOwner)
	entries, err := os.ReadDir(c.procRoot)
	if err != nil {
		return owners
	}

	for _, entry := range entries {
		if ctx.Err() != nil {
			break
		}
		if !entry.IsDir() || !isNumeric(entry.Name()) {
			continue
		}
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid <= 0 {
			continue
		}
		fdDir := filepath.Join(c.procRoot, entry.Name(), "fd")
		fds, err := os.ReadDir(fdDir)
		if err != nil {
			continue
		}

		var procName string
		nameLoaded := false

		for _, fd := range fds {
			target, err := os.Readlink(filepath.Join(fdDir, fd.Name()))
			if err != nil {
				continue
			}
			if !strings.HasPrefix(target, "socket:[") || !strings.HasSuffix(target, "]") {
				continue
			}
			inode := target[len("socket:[") : len(target)-1]
			if !nameLoaded {
				procName = c.readProcessComm(entry.Name())
				nameLoaded = true
			}
			if _, exists := owners[inode]; !exists {
				owners[inode] = socketOwner{pid: pid, name: procName}
			}
		}
	}
	return owners
}

func (c *LinuxCollector) readProcessComm(pidStr string) string {
	if data, err := os.ReadFile(filepath.Join(c.procRoot, pidStr, "comm")); err == nil {
		if name := strings.TrimSpace(string(data)); name != "" {
			return name
		}
	}
	if data, err := os.ReadFile(filepath.Join(c.procRoot, pidStr, "stat")); err == nil {
		if st, ok := parseProcStatLine(string(data), 0); ok {
			return st.name
		}
	}
	return ""
}

func (c *LinuxCollector) netInterfaceStats(ctx context.Context) []NetInterfaceStats {
	if ctx.Err() != nil {
		return nil
	}
	f, err := os.Open(filepath.Join(c.procRoot, "net", "dev"))
	if err != nil {
		return nil
	}
	defer f.Close()

	now := c.nowFunc()
	var parsed []rawNetInterface

	scanner := bufio.NewScanner(f)
	lineNum := 0
	for scanner.Scan() {
		lineNum++
		if lineNum <= 2 {
			continue
		}
		name, rest, ok := strings.Cut(scanner.Text(), ":")
		if !ok {
			continue
		}
		name = strings.TrimSpace(name)
		fields := strings.Fields(rest)
		if len(fields) < 9 {
			continue
		}
		rx, err1 := strconv.ParseUint(fields[0], 10, 64)
		tx, err2 := strconv.ParseUint(fields[8], 10, 64)
		if err1 != nil || err2 != nil {
			continue
		}
		parsed = append(parsed, rawNetInterface{
			name:       name,
			rxBytes:    rx,
			txBytes:    tx,
			isLoopback: name == "lo",
		})
	}

	return c.netRates.update(parsed, now)
}
