<div align="center">

# vtop — Vital Top

**A fast, keyboard-driven, cross-platform system monitor for Linux and Windows terminals — written in Go.**

[![Go 1.22+](https://img.shields.io/badge/Go-1.22%2B-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Platforms: Linux & Windows](https://img.shields.io/badge/platforms-Linux%20%7C%20Windows-blue)](#supported-operating-systems)
[![License: MIT](https://img.shields.io/badge/license-MIT-22c55e)](https://github.com/jorge-gch/vtop/blob/main/LICENSE)
[![Built with Bubble Tea](https://img.shields.io/badge/TUI-Bubble%20Tea-ff69b4)](https://github.com/charmbracelet/bubbletea)

[Features](#features) · [Supported OS & Compatibility](#supported-operating-systems) · [Architecture](#architecture) · [Installation](#installation) · [Configuration](#configuration) · [Usage](#usage) · [Keyboard Shortcuts](#keyboard-shortcuts) · [Known Limitations](#known-limitations) · [Development](#development)

</div>

---

**vtop (Vital Top)** is a lightweight, real-time system monitor that runs inside your terminal as a single native Go binary (no CGo, no external runtime). Built with [Bubble Tea](https://github.com/charmbracelet/bubbletea) and [Lip Gloss](https://github.com/charmbracelet/lipgloss), `vtop` automatically selects the right platform collector at compile/runtime:

- **Linux**: native `/proc` and `/sys` collectors using the Go standard library directly.
- **Windows**: Windows collector powered by [`gopsutil/v4`](https://github.com/shirou/gopsutil) and native Win32 APIs (`powrprof.dll`, `psapi.dll`, `user32.dll`).
- **Extensible design**: modular build-tag architecture ready to add **macOS (`darwin`)** in the future without touching the TUI or existing OS collectors.

Every metric snapshot is collected asynchronously with `context.Context` cancellation, sections load lazily on demand, and read-only monitoring never requires elevated privileges.

## Features

- **Live Dashboard** — host, OS/distribution, kernel & architecture, uptime, load averages (Linux), process count, CPU summary + trend sparkline, RAM/SWAP (or Pagefile) gauges, mounted **physical disks/volumes**, and real-time **network interface I/O (RX/TX B/s)**.
- **CPU Monitor** — non-blocking delta usage (total & per-core), execution breakdown (`usr`, `sys`, `io`, `idle`), physical/logical core counts, model name, current/max frequency, hardware temperature (Linux `hwmon`/`thermal_zone`), and a rolling history sparkline with min/avg/max statistics.
- **Memory Monitor** — RAM (`Total`, `Used`, `Available`, `Free`, `Cached`, `Buffers`) and SWAP/Pagefile gauges, plus a live RAM usage history sparkline. Unavailable OS-specific fields explicitly render `N/A`.
- **Process Manager** — responsive full-width table with PID, name, user, CPU%, memory RSS & %, state, and runtime. Live search (`/`) across cached snapshots, deterministic multi-column sorting (`CPU`, `MEM`, `PID`, `NAME`) with direction reversal (`Shift+S`), async **Process Inspector** (PPID, threads, nice, open FDs/handles, process disk I/O, executable, CWD, wrapped command line), and safe termination/control actions with explicit confirmation and root/system warnings.
- **Network Monitor** — live per-interface RX/TX throughput, IPv4 & IPv6 TCP/UDP socket table with owning PID/process resolution, quick protocol/state filters (`ALL`, `LISTEN`, `ESTABLISHED`, `TCP`, `UDP`), and live search (`/`).
- **Non-Interactive JSON Export** — `--json` outputs a complete structured snapshot for scripts, pipelines, and diagnostics.
- **Themes & Accessibility** — built-in `dark`, `ocean`, and `high-contrast` themes plus full `--no-color` / `NO_COLOR` support.
- **Low Overhead & Focus-Aware** — lazy section loading, bounded table rows, asynchronous background refreshes, and automatic pausing when the terminal loses focus (`idle`), while typing, or while a dialog is open.

## Supported Operating Systems

| Operating System | Status | Collector Backend |
| --- | --- | --- |
| **Linux** (`amd64`, `arm64`, etc.) | Fully supported | Native `/proc`, `/sys`, `/etc`, POSIX syscalls (`*_linux.go`) |
| **Windows** (`amd64`, `arm64`, etc.) | Supported | `gopsutil/v4` + Win32 APIs (`*_windows.go`) |
| **macOS / Other OS** | Architecture ready (graceful fallback) | `UnsupportedCollector` (`factory_other.go`); ready for `*_darwin.go` |

### Feature Availability by Platform

| Feature / Metric | Linux | Windows | Notes |
| --- | :---: | :---: | --- |
| Hostname, OS version, Kernel, Arch, Uptime, Process count | Full | Full | Windows uses `RtlGetVersion` & Registry (correctly detects Windows 11 via build >= 22000). |
| Load Average (1 / 5 / 15 min) | Full | `N/A` | Windows does not maintain Unix-style load averages. |
| CPU Total & Per-Core Usage (non-blocking delta) | Full | Full | Linux: `/proc/stat`. Windows: `NtQuerySystemInformation` / `GetSystemTimes`. |
| CPU Breakdown (`usr`, `sys`, `idle`, `io`) | Full | Partial (`io` → `N/A`) | Windows does not expose a separate I/O wait counter. |
| CPU Model, Physical/Logical Cores & Frequency | Full | Full | Windows queries `CallNtPowerInformation` for live/max MHz. |
| CPU Temperature & Thermal Limits | Full (when exposed by `hwmon`/`thermal`) | `N/A` | Windows has no unprivileged Win32 API for CPU temperatures without WMI/Admin or third-party drivers. |
| RAM (Total, Used, Available, Cached) | Full | Full | Windows reads `GlobalMemoryStatusEx` + `GetPerformanceInfo` (`SystemCache`). |
| RAM `Buffers` & separate `Free` | Full | `N/A` | Windows does not separate Linux-style `Buffers` or raw zero/free from `Available` standby memory. |
| Swap / Pagefile | Full | Full | Windows queries active pagefiles via `EnumPageFilesW` (with PDH fallback). |
| Disk / Volume Usage | Full | Full | Linux: `/proc/mounts` + `statfs`. Windows: logical drives & mounted volumes (`NTFS`, `exFAT`, `ReFS`, etc.). |
| Process List & Resource Usage (CPU%, RSS, MEM%, Runtime, User) | Full | Full | Non-blocking per-PID CPU% deltas via bounded worker pool on both platforms. |
| Process Inspector (PPID, Threads, FDs/Handles, Disk I/O, Exe, CWD, Cmdline) | Full | Partial | Windows displays `HANDLES` (`GetProcessHandleCount`) and process Read/Write bytes (`GetProcessIoCounters`); POSIX `NICE` is `—`; protected system processes degrade gracefully. |
| Process Control (`T` / `K`) | `SIGTERM` / `SIGKILL` | `WM_CLOSE` / `TerminateProcess` | On Windows, `T` requests graceful close via `WM_CLOSE` for windowed apps; `K` forces termination via `TerminateProcess`. |
| Network Interface RX/TX Throughput & TCP/UDP Sockets + PID | Full | Full | Windows resolves socket owning PIDs via `GetExtendedTcpTable`/`GetExtendedUdpTable` even without Administrator rights. |

### Differences Between Collectors

- **Linux Collector (`*_linux.go`)** reads kernel pseudo-filesystems (`/proc` and `/sys`) directly with zero external libraries for monitoring, keeping syscall count and memory allocations minimal. All root paths and syscalls are injectable for deterministic synthetic unit tests.
- **Windows Collector (`*_windows.go`)** uses `github.com/shirou/gopsutil/v4` for reliable cross-version Windows API handling (registry, `NtQuerySystemInformation`, `GlobalMemoryStatusEx`, `EnumPageFilesW`, `GetDiskFreeSpaceExW`, Toolhelp32/PEB process inspection, IP Helper tables) supplemented with lightweight Win32 calls (`CallNtPowerInformation` for live CPU MHz, `GetPerformanceInfo` for `SystemCache`, and `user32.dll` `EnumWindows`+`PostMessageW` for graceful `WM_CLOSE`).
- **Shared Core (`collector.go`, `common.go`)** provides the `Provider` interface (composed from per-domain sub-interfaces), automatic OS selection via `collector.New()`, concurrent `Dashboard()` fan-out, interface throughput rate tracking, deterministic sorting, and PID safety guards.

## Architecture

```text
cmd/vtop/
└── main.go                   # CLI flags, config precedence, slog logging, --json mode, collector.New()

internal/
├── config/                   # Centralized Config (defaults, OS-aware config path, VTOP_* env, validation)
├── format/                   # Pure formatters (IEC bytes, rates, durations, gauges, sparklines)
├── collector/                # UI-independent multiplatform collectors
│   ├── collector.go          # Provider & sub-collector interfaces, domain snapshots, portable Signal, History
│   ├── common.go             # Shared Dashboard() fan-out, netRateTracker, sorting, PID guards, UnsupportedCollector
│   ├── factory_linux.go      # //go:build linux   -> New() returns NewLinuxCollector()
│   ├── factory_windows.go    # //go:build windows -> New() returns NewWindowsCollector()
│   ├── factory_other.go      # //go:build !linux && !windows -> New() returns UnsupportedCollector
│   ├── *_linux.go            # Native Linux /proc, /sys, /etc & POSIX signal collectors
│   ├── *_windows.go          # Windows gopsutil/v4 + Win32 API collectors
│   └── windows_helpers.go    # Pure Windows conversion/delta helpers (unit-testable on any OS)
└── tui/                      # Elm-architecture (MVU) Bubble Tea + Lip Gloss interface
    ├── app.go                # Root Model, async tea.Cmd refresh loop, focus/blur, key & mouse routing
    ├── styles.go             # Themes (dark, ocean, high-contrast) & shared gauge/panel components
    ├── dashboard.go          # Overview layout (System, CPU, Memory, Disks, Network I/O)
    ├── cpu_view.go           # CPU summary, breakdown, history sparkline & multi-column core grid
    ├── memory_view.go        # RAM, Cached/Buffers, SWAP/Pagefile & memory history
    ├── process_view.go       # Responsive virtual-scrolled process table, search & sorting
    ├── network_view.go       # Interface throughput banner, filterable socket table
    └── modals.go             # Help overlay, async Process Inspector & Signal Confirmation dialogs
```

## Requirements

- **Runtime**:
  - **Linux** exposing `/proc` and `/sys`, or **Windows 10 / 11 / Server** (64-bit recommended).
  - No external runtime dependencies once compiled (single static Go binary, `CGO_ENABLED=0`).
  - A terminal emulator with ANSI color and Unicode support (on Windows, **Windows Terminal** with PowerShell or CMD is recommended; minimum `80x24`, optimal `100x30+`).
- **Build from source**:
  - **Go 1.22+** (project currently targets Go 1.27 toolchain in `go.mod`).

## Installation

### Install with `go install` (Linux & Windows)

```bash
go install github.com/jorge-gch/vtop/cmd/vtop@latest
```

### Build from source on Linux

```bash
git clone https://github.com/jorge-gch/vtop.git
cd vtop
make build
./bin/vtop
```

Or install directly into `$GOPATH/bin`:

```bash
make install
```

### Build from source on Windows (PowerShell / CMD)

```powershell
git clone https://github.com/jorge-gch/vtop.git
cd vtop
go build -trimpath -ldflags "-s -w" -o bin\vtop.exe .\cmd\vtop
.\bin\vtop.exe
```

### Cross-compilation (from Linux or Windows)

```bash
# Build Linux amd64 binary
GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o bin/vtop-linux-amd64 ./cmd/vtop

# Build Windows amd64 binary
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o bin/vtop-windows-amd64.exe ./cmd/vtop

# Or using Make:
make build-linux
make build-windows
```

## Configuration

Configuration is resolved in ascending precedence:
**Defaults** → **JSON config file** → **Environment variables** → **CLI flags**.

### Config file

By default, `vtop` checks `$XDG_CONFIG_HOME/vtop/config.json` if set, and otherwise uses the standard OS user config directory (`os.UserConfigDir()`):
- **Linux**: `~/.config/vtop/config.json`
- **Windows**: `%AppData%\vtop\config.json`

You can also pass a custom path via `--config`:

```json
{
  "refresh_interval": 1.5,
  "max_process_rows": 500,
  "max_connection_rows": 500,
  "history_size": 60,
  "initial_section": "dashboard",
  "theme": "dark",
  "no_color": false,
  "log_file": "",
  "log_level": "warn"
}
```

### Environment variables

| Variable | Description |
| --- | --- |
| `VTOP_INTERVAL` | Automatic refresh interval in seconds (`0.5`–`30`; `0` disables). |
| `VTOP_SECTION` | Initial section (`dashboard`, `cpu`, `memory`, `processes`, `network`). |
| `VTOP_THEME` | Color theme (`dark`, `ocean`, `high-contrast`). |
| `VTOP_MAX_ROWS` | Maximum rows rendered in Processes and Network tables. |
| `VTOP_LOG_FILE` | Path for structured logs (`slog`). |
| `VTOP_LOG_LEVEL` | Log verbosity (`debug`, `info`, `warn`, `error`). |
| `NO_COLOR` | When set, disables ANSI colors. |

## Usage

```bash
vtop                             # default 2s refresh on Dashboard
vtop -i 1                        # 1-second refresh interval
vtop -i 0                        # disable automatic refresh (manual only)
vtop -s processes -t ocean       # open directly on Processes with the ocean theme
vtop --json                      # print one-shot JSON system snapshot and exit
vtop --log-file vtop.log --log-level debug
vtop --version
vtop --help
```

### CLI Options

| Flag | Description |
| --- | --- |
| `-i, --interval SECONDS` | Refresh interval (`0.5`–`30`; `0` disables auto-refresh). Default: `2.0`. |
| `-s, --section NAME` | Starting section: `dashboard`, `cpu`, `memory`, `processes`, `network`. |
| `-t, --theme NAME` | Color palette: `dark`, `ocean`, `high-contrast`. |
| `--no-color` | Disable ANSI color output. |
| `--config PATH` | Load configuration from a specific JSON file. |
| `--log-file PATH` | Write structured logs to the specified file. |
| `--log-level LEVEL` | Structured log level (`debug`, `info`, `warn`, `error`). |
| `--json` | Emit a single complete JSON system snapshot to stdout and exit. |
| `-V, --version` | Print version and exit. |
| `-h, --help` | Show help and exit. |

## Keyboard Shortcuts

| Key | Action |
| --- | --- |
| `1` – `5` | Switch to Dashboard, CPU, Memory, Processes, or Network |
| `Tab` / `Shift+Tab` / `←` / `→` | Cycle between sections |
| `↑` / `↓` / `PgUp` / `PgDn` / `Home` / `End` | Navigate tables and scrollable dialogs (mouse wheel supported) |
| `/` | Search processes (from any section) or search sockets (in Network) |
| `Enter` | Keep active search filter, or inspect highlighted process |
| `Esc` | Clear search filter or close active modal |
| `S` / `Shift+S` | Cycle process sort (`CPU`, `MEM`, `PID`, `NAME`) / reverse sort order |
| `I` | Inspect selected process (detailed modal) |
| `T` | Send `SIGTERM` (Linux) / graceful `WM_CLOSE` (Windows) with confirmation |
| `K` | Send `SIGKILL` (Linux) / `TerminateProcess` (Windows) with confirmation |
| `F` | Cycle Network filter (`ALL`, `LISTEN`, `ESTABLISHED`, `TCP`, `UDP`) |
| `R` | Trigger an immediate background refresh |
| `P` | Pause or resume automatic refreshing |
| `F1` / `?` | Toggle keyboard help overlay |
| `Q` / `Ctrl+C` | Quit |

## Known Limitations

### Linux
- **CPU temperature** requires kernel `hwmon` or `thermal_zone` exposure (often absent inside VMs or containers); otherwise `N/A`.
- **Network socket ownership**: all sockets are shown, but mapping PIDs/process names belonging to other users requires `CAP_DAC_READ_SEARCH` or `root`.

### Windows
- **CPU temperature** is always reported as `N/A` because Windows does not provide an unprivileged Win32 API for CPU sensors (avoiding slow WMI polling, elevated privileges, or third-party kernel drivers).
- **Load average**, **CPU I/O wait (`io`)**, **RAM `Buffers`**, separate **RAM `Free`**, and POSIX **`Nice`** are not natively exposed by Windows and display `N/A` or `—` instead of fabricated values.
- **Process state**: Windows tracks execution state per thread rather than per process; active processes are listed as `running`.
- **Protected/system processes (PPL / PID 4 / elevated services)**: without Administrator privileges, Windows restricts reading `CWD`, `Cmdline`, `Exe`, or `I/O` counters on elevated/protected processes; `vtop` degrades gracefully and displays `—` for restricted fields.
- **Graceful termination (`T`)**: Windows has no universal POSIX `SIGTERM`. `vtop` sends `WM_CLOSE` to top-level windows owned by the target PID; for console or background services with no windows, `vtop` reports that graceful close is unavailable and suggests using `K` (`TerminateProcess`) instead of force-killing unexpectedly.

## Development

### Run from source

```bash
go run ./cmd/vtop
```

### Run tests, race detector, static analysis, and cross-compile checks

```bash
go test -v -race ./...
go vet ./...
GOOS=linux GOARCH=amd64 go build ./...
GOOS=windows GOARCH=amd64 go build ./...
GOOS=windows GOARCH=amd64 go vet ./...
gofmt -l cmd internal
# or run all checks at once:
make check
```

## Contributing

Issues and pull requests are welcome. Before submitting changes, please run `make check` (`go vet`, `go test -race ./...`, cross-platform builds/vets for Linux and Windows, and `gofmt`) and preserve the clean boundary between `internal/collector` and `internal/tui`.

## License

Released under the [MIT License](https://github.com/jorge-gch/vtop/blob/main/LICENSE).

## Author

**Jorge Alejandro González Chaparro** — [jorgitox3264@gmail.com](mailto:jorgitox3264@gmail.com)
