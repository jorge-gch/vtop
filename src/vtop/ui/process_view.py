"""Process section with an interactive process table."""

from __future__ import annotations

from rich.text import Text
from textual.app import ComposeResult
from textual.containers import Vertical
from textual.widgets import DataTable, Static

from vtop.core.processes import ProcessInfo, get_processes
from vtop.ui.base import SectionView
from vtop.utils.helpers import format_bytes, format_duration

__all__ = ["ProcessView"]


class ProcessView(SectionView):
    """Process management section."""

    SECTION_ID = "processes"
    SECTION_TITLE = "Processes"

    def compose(self) -> ComposeResult:
        with Vertical(classes="panel table-panel", id="process-content"):
            yield Static("Processes", classes="panel-title")
            yield Static("Loading...", id="process-summary", classes="panel-body")
            yield DataTable(
                id="process-table",
                zebra_stripes=True,
                cursor_type="row",
                show_row_labels=False,
            )

    def on_mount(self) -> None:
        """Create the columns and load the first process snapshot."""
        table = self.query_one("#process-table", DataTable)
        table.add_column("PID", width=6)
        table.add_column("NAME", width=16)
        table.add_column("USER", width=9)
        table.add_column("CPU%", width=5)
        table.add_column("MEM", width=8)
        table.add_column("STATE", width=8)
        table.add_column("TIME", width=7)
        self.refresh_data()
        self.set_timer(0.5, self.refresh_data)

    def refresh_data(self) -> None:
        """Collect and render the current process list."""
        processes = get_processes()
        table = self.query_one("#process-table", DataTable)
        table.clear(columns=False)

        for process in sorted(
            processes,
            key=lambda item: item.cpu_percent,
            reverse=True,
        ):
            self._add_process_row(table, process)

        summary = self.query_one("#process-summary", Static)
        if processes:
            summary.update(f"{len(processes)} processes · sorted by CPU")
        else:
            summary.update("[#f59e0b]No processes visible[/]")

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
