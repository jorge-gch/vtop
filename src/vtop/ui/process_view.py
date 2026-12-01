"""Process section with search, sorting, inspection and signal actions."""

from __future__ import annotations

from rich.text import Text
from textual.app import ComposeResult
from textual.containers import Vertical
from textual.coordinate import Coordinate
from textual.widgets import DataTable, Input, Static

from vtop.config import MAX_PROCESS_ROWS
from vtop.core.processes import ProcessInfo, get_processes
from vtop.ui.base import SectionView
from vtop.utils.helpers import format_bytes, format_duration

__all__ = ["ProcessView"]

# (label, sort key). Sorting is deterministic: ties fall back to the PID.
_SORT_MODES = (
    ("CPU", lambda process: (-process.cpu_percent, process.pid)),
    ("MEM", lambda process: (-process.memory_rss_bytes, process.pid)),
    ("PID", lambda process: process.pid),
    ("NAME", lambda process: (process.name.casefold(), process.pid)),
)


class ProcessView(SectionView[tuple[ProcessInfo, ...]]):
    """Interactive process table used by the process management actions."""

    SECTION_ID = "processes"
    SECTION_TITLE = "Processes"
    SECTION_ACTIONS = "/ search · s sort · i inspect · t TERM · k KILL"

    def __init__(self) -> None:
        super().__init__()
        self._query = ""
        self._sort_index = 0
        self._processes: tuple[ProcessInfo, ...] = ()
        self._visible_pids: tuple[int, ...] = ()

    @property
    def sort_label(self) -> str:
        """Human-readable name of the active sort mode."""
        return _SORT_MODES[self._sort_index][0]

    @property
    def is_search_open(self) -> bool:
        """Whether the search box is currently visible."""
        return bool(self.query_one("#process-search", Input).display)

    def compose(self) -> ComposeResult:
        with Vertical(classes="panel table-panel", id="process-content"):
            yield Static("Processes", classes="panel-title")
            yield Static("Loading...", id="process-summary", classes="panel-body")
            yield Input(
                placeholder="Filter by name or PID · Enter keeps · Esc clears",
                id="process-search",
            )
            yield DataTable(
                id="process-table",
                zebra_stripes=True,
                cursor_type="row",
                show_row_labels=False,
            )

    def on_mount(self) -> None:
        """Create the empty table. Data is collected lazily when visible."""
        table = self.query_one("#process-table", DataTable)
        table.add_column("PID", width=6)
        table.add_column("NAME", width=16)
        table.add_column("USER", width=9)
        table.add_column("CPU%", width=5)
        table.add_column("MEM", width=8)
        table.add_column("STATE", width=8)
        table.add_column("TIME", width=7)

    # -- search and sorting -------------------------------------------------

    def open_search(self) -> None:
        """Show the search box and move keyboard focus to it."""
        search = self.query_one("#process-search", Input)
        search.display = True
        search.focus()

    def close_search(self, *, clear: bool = False) -> None:
        """Hide the search box, optionally dropping the active filter."""
        search = self.query_one("#process-search", Input)
        search.display = False
        if clear:
            search.value = ""
            self._query = ""
        self._redraw()
        self.query_one("#process-table", DataTable).focus()

    def cycle_sort(self) -> None:
        """Switch to the next sort mode and redraw the table."""
        self._sort_index = (self._sort_index + 1) % len(_SORT_MODES)
        self._redraw()

    def on_input_changed(self, event: Input.Changed) -> None:
        """Apply the filter as the user types, using the cached snapshot."""
        query = event.value.strip()
        if query == self._query:
            return
        self._query = query
        self._redraw()

    def on_input_submitted(self, event: Input.Submitted) -> None:
        """Keep the filter and return focus to the table on Enter."""
        event.stop()
        self.close_search()

    # -- selection ----------------------------------------------------------

    def selected_pid(self) -> int | None:
        """PID highlighted in the table, if any."""
        row = self.query_one("#process-table", DataTable).cursor_row
        if row is None or row >= len(self._visible_pids):
            return None
        return self._visible_pids[row]

    def selected_process(self) -> ProcessInfo | None:
        """Snapshot of the highlighted process, if it is still visible."""
        pid = self.selected_pid()
        if pid is None:
            return None
        return next((item for item in self._processes if item.pid == pid), None)

    @staticmethod
    def is_dangerous(process: ProcessInfo) -> bool:
        """Whether a process deserves an extra warning before signaling it."""
        return process.pid <= 1 or (process.username or "").casefold() in {"root", "system"}

    # -- data collection and rendering --------------------------------------

    def collect(self) -> tuple[ProcessInfo, ...]:
        """Collect the process list off the UI thread."""
        return get_processes()

    def _redraw(self) -> None:
        """Repaint the table from the cached snapshot without re-collecting."""
        self.render_data(self._processes)

    def render_data(self, processes: tuple[ProcessInfo, ...]) -> None:
        """Apply the active filter and order, then repaint the table."""
        self._processes = processes
        selected = self.selected_pid()

        matched = [process for process in processes if self._matches(process)]
        matched.sort(key=_SORT_MODES[self._sort_index][1])
        visible = matched[:MAX_PROCESS_ROWS]
        self._visible_pids = tuple(process.pid for process in visible)

        table = self.query_one("#process-table", DataTable)
        table.clear(columns=False)
        for process in visible:
            self._add_process_row(table, process)

        if selected in self._visible_pids:
            table.cursor_coordinate = Coordinate(self._visible_pids.index(selected), 0)

        self._update_summary(len(visible), len(matched))

    def _matches(self, process: ProcessInfo) -> bool:
        query = self._query.casefold()
        return not query or query in process.name.casefold() or query in str(process.pid)

    def _update_summary(self, shown: int, matched: int) -> None:
        summary = self.query_one("#process-summary", Static)
        if not self._processes:
            summary.update("[#f59e0b]No processes visible[/]")
            return

        total = len(self._processes)
        count = f"{shown} of {total} processes" if self._query else f"{shown} processes"
        parts = [count]
        if matched > shown:
            parts.append(f"table limited to {MAX_PROCESS_ROWS} rows")
        parts.append(f"sorted by {self.sort_label}")
        if self._query:
            parts.append(f"filter: {self._query}")
        summary.update(" · ".join(parts))

    def _add_process_row(self, table: DataTable, process: ProcessInfo) -> None:
        table.add_row(
            Text(str(process.pid), justify="right"),
            Text(process.name),
            Text(process.username or "—"),
            Text(f"{process.cpu_percent:.1f}", justify="right"),
            Text(format_bytes(process.memory_rss_bytes), justify="right"),
            Text(process.status),
            Text(format_duration(process.runtime_seconds), justify="right"),
            key=str(process.pid),
        )
