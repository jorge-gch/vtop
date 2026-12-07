<div align="center">

# vtop — Vital Top

**A fast, keyboard-driven, zero-runtime-dependency system monitor for Linux terminals — written in Go.**

[![Go 1.22+](https://img.shields.io/badge/Go-1.22%2B-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![License: MIT](https://img.shields.io/badge/license-MIT-22c55e)](https://github.com/jorge-gch/vtop/blob/main/LICENSE)
[![Built with Bubble Tea](https://img.shields.io/badge/TUI-Bubble%20Tea-ff69b4)](https://github.com/charmbracelet/bubbletea)

[Features](#features) · [Architecture](#architecture) · [Installation](#installation) · [Configuration](#configuration) · [Usage](#usage) · [Keyboard Shortcuts](#keyboard-shortcuts) · [Development](#development)

</div>

---

**vtop (Vital Top)** is a lightweight, real-time system monitor that runs inside your terminal as a single native Go binary. Built with [Bubble Tea](https://github.com/charmbracelet/bubbletea) and [Lip Gloss](https://github.com/charmbracelet/lipgloss), it reads Linux `/proc` and `/sys` directly using the Go standard library — no CGo, no external runtime, and minimal CPU/RAM overhead.

Every metric snapshot is collected asynchronously with `context.Context` cancellation, sections load lazily on demand, and read-only monitoring never requires root privileges.

## Features

- **Live Dashboard** — host, Linux distribution, kernel & architecture, uptime, load averages, process count, CPU summary + trend sparkline, RAM/SWAP gauges, mounted **physical disks**, and real-time **network interface I/O (RX/TX B/s)**.
- **CPU Monitor** — non-blocking delta usage (total & per-core), execution breakdown (`usr`, `sys`, `io`, `idle`), physical/logical core counts, model name, current/max frequency (`cpufreq`), hardware temperature (`coretemp`, `k10temp`, `zenpower`, `cpu_thermal`, `acpitz`, `hwmon`), and a rolling history sparkline with min/avg/max statistics.
- **Memory Monitor** — RAM (`Total`, `Used`, `Available`, `Free`, `Cached`, `Buffers`) and SWAP gauges, plus a live RAM usage history sparkline.
- **Process Manager** — responsive full-width table with PID, name, user, CPU%, memory RSS & %, state, and runtime. Live search (`/`) across cached snapshots, deterministic multi-column sorting (`CPU`, `MEM`, `PID`, `NAME`) with direction reversal (`Shift+S`), async **Process Inspector** (PPID, threads, nice, open FDs, disk I/O, executable, CWD, wrapped command line), and safe `SIGTERM`/`SIGKILL` delivery with explicit confirmation and root/system warnings.
- **Network Monitor** — live per-interface RX/TX throughput, IPv4 & IPv6 TCP/UDP socket table with inode-to-PID/process resolution, quick protocol/state filters (`ALL`, `LISTEN`, `ESTABLISHED`, `TCP`, `UDP`), and live search (`/`).
- **Non-Interactive JSON Export** — `--json` outputs a complete structured snapshot for scripts, pipelines, and diagnostics.
- **Themes & Accessibility** — built-in `dark`, `ocean`, and `high-contrast` themes plus full `--no-color` / `NO_COLOR` support.
- **Low Overhead & Focus-Aware** — lazy section loading, bounded table rows, asynchronous background refreshes, and automatic pausing when the terminal loses focus (`idle`), while typing, or while a dialog is open.

## Architecture

```text
cmd/vtop/
└── main.go                   # CLI flags, config precedence, slog logging, --json mode, TUI launch

internal/
├── config/                   # Centralized Config (defaults, JSON file, VTOP_* env, validation)
├── format/                   # Pure formatters (IEC bytes, rates, durations, gauges, sparklines)
├── collector/                # UI-independent native Linux /proc & /sys collectors
│   ├── collector.go          # Provider interface, domain snapshots, thread-safe History buffer
│   ├── linux.go              # LinuxCollector with injectable roots & concurrent Dashboard()
│   ├── system.go             # Hostname, /etc/os-release, uname, uptime, loadavg, PID count
│   ├── cpu.go                # /proc/stat deltas, breakdown, /proc/cpuinfo, cpufreq, hwmon/thermal
│   ├── memory.go             # /proc/meminfo (RAM + Cached/Buffers + SWAP)
│   ├── disk.go               # /proc/mounts + syscall.Statfs
│   ├── processes.go          # Concurrent /proc/<pid> worker pool, CPU% deltas, inspector details
│   ├── signals.go            # Guarded syscall.Kill (rejects PID <= 0 and self-PID)
│   └── network.go            # /proc/net/{tcp,tcp6,udp,udp6}, inode→PID map, /proc/net/dev rates
└── tui/                      # Elm-architecture (MVU) Bubble Tea + Lip Gloss interface
    ├── app.go                # Root Model, async tea.Cmd refresh loop, focus/blur, key & mouse routing
    ├── styles.go             # Themes (dark, ocean, high-contrast) & shared gauge/panel components
    ├── dashboard.go          # Overview layout (System, CPU, Memory, Disks, Network I/O)
    ├── cpu_view.go           # CPU summary, breakdown, history sparkline & multi-column core grid
    ├── memory_view.go        # RAM, Cached/Buffers, SWAP & memory history
    ├── process_view.go       # Responsive virtual-scrolled process table, search & sorting
    ├── network_view.go       # Interface throughput banner, filterable socket table
    └── modals.go             # Help overlay, async Process Inspector & Signal Confirmation dialogs
```

- **Strict separation of concerns**: `internal/collector` has zero TUI dependencies and exposes the `Provider` interface, enabling deterministic unit testing with synthetic `/proc` and `/sys` fixtures.
- **Concurrency with `context.Context`**: Dashboard subsections collect concurrently via goroutines; process scanning uses a bounded worker pool; every UI refresh runs asynchronously with timeout cancellation and request generation tracking so stale snapshots never overwrite active views.

## Requirements

- **Linux** (exposing `/proc` and `/sys`).
- **Go 1.22+** to build from source (no runtime dependencies once compiled).
- A modern terminal emulator with Unicode support (recommended minimum `80x24`, optimal `100x30+`).

### Permissions & Optional Hardware Data

- **CPU temperature** is shown when exposed via `hwmon` or `thermal_zone` (`coretemp`, `k10temp`, `zenpower`, `cpu_thermal`, `acpitz`, etc.); otherwise `N/A`.
- **CPU frequency** reads `cpufreq` sysfs and falls back to `/proc/cpuinfo`.
- **Network socket ownership**: all TCP/UDP sockets are always displayed; resolving PIDs/names owned by other users requires elevated privileges (`CAP_DAC_READ_SEARCH` or `root`).
- **Process signals**: subject to OS permissions; `vtop` always requires confirmation, warns about `root`/PID 1 processes, and refuses to signal itself.

## Installation

### Install with `go install`

```bash
go install github.com/jorge-gch/vtop/cmd/vtop@latest
```

### Build from source

```bash
git clone https://github.com/jorge-gch/vtop.git
cd vtop
make build
./bin/vtop
```

Or install directly into your `$GOPATH/bin`:

```bash
make install
```

## Configuration

Configuration is resolved in ascending precedence:
**Defaults** → **JSON config file** → **Environment variables** → **CLI flags**.

### Config file

By default, `vtop` loads `$XDG_CONFIG_HOME/vtop/config.json` (or `~/.config/vtop/config.json`) if present, or a custom file passed via `--config`:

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
| `T` | Send `SIGTERM` to selected process (with confirmation) |
| `K` | Send `SIGKILL` to selected process (with confirmation) |
| `F` | Cycle Network filter (`ALL`, `LISTEN`, `ESTABLISHED`, `TCP`, `UDP`) |
| `R` | Trigger an immediate background refresh |
| `P` | Pause or resume automatic refreshing |
| `F1` / `?` | Toggle keyboard help overlay |
| `Q` / `Ctrl+C` | Quit |

## Development

### Run from source

```bash
go run ./cmd/vtop
```

### Compile an optimized binary

```bash
make build
# or directly:
go build -trimpath -ldflags "-s -w" -o bin/vtop ./cmd/vtop
```

### Run tests, race detector, and static analysis

```bash
go test -v -race ./...
go vet ./...
gofmt -l cmd internal
# or run all checks at once:
make check
```

> **Note:** The original Python implementation is preserved untouched under `src/vtop/` and `tests/` for reference.

## Contributing

Issues and pull requests are welcome. Before submitting changes, please run `make check` (`go vet`, `go test -race ./...`, and `gofmt`) and preserve the clean boundary between `internal/collector` and `internal/tui`.

## License

Released under the [MIT License](https://github.com/jorge-gch/vtop/blob/main/LICENSE).

## Author

**Jorge Alejandro González Chaparro** — [jorgitox3264@gmail.com](mailto:jorgitox3264@gmail.com)
