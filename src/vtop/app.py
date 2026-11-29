"""Textual application root."""

from __future__ import annotations

from datetime import datetime
from typing import ClassVar

from textual.app import App, ComposeResult
from textual.binding import Binding
from textual.widgets import Footer, Header, Static, TabbedContent, TabPane

from vtop.ui.base import SectionView
from vtop.ui.cpu_view import CpuView
from vtop.ui.dashboard import DashboardView
from vtop.ui.help import HelpScreen
from vtop.ui.memory_view import MemoryView
from vtop.ui.network_view import NetworkView
from vtop.ui.process_view import ProcessView

__all__ = ["VtopApp"]


class VtopApp(App[None]):
    """Main vtop terminal application."""

    TITLE = "vtop — Vital Top"
    SUB_TITLE = "Interactive system monitor"

    BINDINGS: ClassVar[list[Binding]] = [
        Binding("1", "show_section('dashboard')", "Dashboard", show=False),
        Binding("2", "show_section('cpu')", "CPU", show=False),
        Binding("3", "show_section('memory')", "Memory", show=False),
        Binding("4", "show_section('processes')", "Processes", show=False),
        Binding("5", "show_section('network')", "Network", show=False),
        Binding("r", "refresh", "Refresh"),
        Binding("f1", "help", "Help"),
        Binding("q", "quit", "Quit"),
    ]

    CSS = """
    Screen {
        background: #0b1120;
        color: #e5e7eb;
    }

    TabbedContent {
        height: 1fr;
    }

    Tabs {
        background: #0b1120;
    }

    Tab {
        color: #94a3b8;
        padding: 0 1;
    }

    Tab.-active {
        color: #38bdf8;
        text-style: bold;
    }

    .placeholder {
        padding: 2 4;
    }

    #dashboard-content {
        height: 1fr;
        padding: 0 2;
    }

    .section-heading {
        height: 1;
        color: #e5e7eb;
        text-style: bold;
        margin-bottom: 1;
    }

    #dashboard-top {
        height: auto;
    }

    .panel {
        background: #111827;
        border: round #1f2937;
        padding: 0 1;
        height: auto;
    }

    #system-panel {
        width: 1fr;
        margin-right: 1;
    }

    #cpu-panel {
        width: 1fr;
    }

    .panel-title {
        height: 1;
        color: #38bdf8;
        text-style: bold;
    }

    .panel-body {
        height: auto;
    }

    #cpu-bar {
        height: 1;
        margin-top: 1;
    }

    #memory-panel {
        margin-top: 1;
    }

    .memory-row {
        height: 2;
    }

    .metric-label {
        width: 8;
        color: #94a3b8;
        content-align: left middle;
    }

    .metric-bar {
        width: 1fr;
        height: 1;
    }

    .metric-detail {
        width: 38;
        content-align: right middle;
    }

    #cpu-content,
    #memory-content {
        height: 1fr;
        padding: 0 2;
    }

    #cpu-top,
    #memory-top {
        height: auto;
    }

    #cpu-summary-panel,
    #ram-panel {
        width: 1fr;
        margin-right: 1;
    }

    #cpu-cores-panel,
    #swap-panel {
        width: 1fr;
    }

    .panel-subtitle {
        height: 1;
        color: #94a3b8;
        margin-top: 1;
    }

    #cpu-history {
        height: 1;
    }

    #memory-ram-bar,
    #memory-swap-bar {
        height: 1;
        margin: 1 0;
    }

    #process-content,
    #network-content {
        height: 1fr;
    }

    .table-panel {
        height: 1fr;
    }

    #process-table,
    #network-table {
        height: 1fr;
    }

    DataTable {
        background: #0b1120;
    }

    DataTable > .datatable--header {
        background: #111827;
        color: #38bdf8;
    }

    DataTable > .datatable--cursor {
        background: #1e3a5f;
    }

    #status {
        height: 1;
        background: #111827;
        color: #94a3b8;
        padding: 0 1;
    }
    """

    def compose(self) -> ComposeResult:
        """Build the application layout."""
        yield Header(show_clock=True)
        with TabbedContent(initial="dashboard", id="sections"):
            with TabPane("1 Dashboard", id="dashboard"):
                yield DashboardView()
            with TabPane("2 CPU", id="cpu"):
                yield CpuView()
            with TabPane("3 Memory", id="memory"):
                yield MemoryView()
            with TabPane("4 Processes", id="processes"):
                yield ProcessView()
            with TabPane("5 Network", id="network"):
                yield NetworkView()
        yield Static("", id="status")
        yield Footer()

    def on_mount(self) -> None:
        """Initialize the status bar once all widgets are mounted."""
        self._update_status()

    def on_tabbed_content_tab_activated(self, event: TabbedContent.TabActivated) -> None:
        """Update the status bar when the active section changes."""
        self._update_status()

    def _active_view(self) -> SectionView:
        tabs = self.query_one(TabbedContent)
        pane = tabs.get_pane(tabs.active)
        return pane.query_one(SectionView)

    def _update_status(self, prefix: str | None = None) -> None:
        view = self._active_view()
        message = f"[bold]{view.SECTION_TITLE}[/]  ·  R refresh  ·  F1 help"
        if prefix:
            message = f"{prefix}  ·  {message}"
        self.query_one("#status", Static).update(message)

    def action_show_section(self, section: str) -> None:
        """Switch to a section by its pane id."""
        tabs = self.query_one(TabbedContent)
        available = {pane.id for pane in tabs.query(TabPane)}
        if section in available:
            tabs.active = section

    def action_refresh(self) -> None:
        """Refresh the active section and report the time."""
        self._active_view().refresh_data()
        timestamp = datetime.now().strftime("%H:%M:%S")
        self._update_status(prefix=f"[#22c55e]Refreshed {timestamp}[/]")

    def action_help(self) -> None:
        """Open the keyboard help overlay."""
        if not isinstance(self.screen, HelpScreen):
            self.push_screen(HelpScreen())
