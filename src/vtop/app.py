"""Textual application root.

The application owns the refresh loop. Collection always happens in a worker
thread (see :meth:`VtopApp._refresh_worker`) and rendering is marshalled back
to the UI thread, so a slow ``psutil`` call never freezes the interface.
"""

from __future__ import annotations

import contextlib
from collections.abc import Callable
from datetime import datetime
from functools import partial
from typing import ClassVar

from rich.markup import escape
from textual import events, work
from textual.app import App, ComposeResult
from textual.binding import Binding
from textual.css.query import NoMatches
from textual.screen import ModalScreen
from textual.widgets import Footer, Header, Input, Static, TabbedContent, TabPane

from vtop.config import DEFAULT_REFRESH_INTERVAL
from vtop.core.process_actions import Signal, send_signal
from vtop.ui.base import SectionView
from vtop.ui.cpu_view import CpuView
from vtop.ui.dashboard import DashboardView
from vtop.ui.help import HelpScreen
from vtop.ui.memory_view import MemoryView
from vtop.ui.network_view import NetworkView
from vtop.ui.process_screens import ConfirmSignalScreen, ProcessDetailScreen
from vtop.ui.process_view import ProcessView

__all__ = ["VtopApp"]


def _describe_error(exc: BaseException) -> str:
    """Return a short, user-facing description of a collection error."""
    return str(exc) or exc.__class__.__name__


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
        Binding("p", "toggle_pause", "Pause"),
        Binding("/", "search", "Search"),
        Binding("s", "sort_processes", "Sort", show=False),
        Binding("i", "inspect_process", "Inspect", show=False),
        Binding("t", "terminate_process", "SIGTERM", show=False),
        Binding("k", "kill_process", "SIGKILL", show=False),
        Binding("escape", "close_search", "Close", show=False),
        Binding("f1", "help", "Help"),
        Binding("q", "quit_app", "Quit"),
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

    #process-search {
        display: none;
        height: 1;
        margin-bottom: 1;
    }
    """

    def __init__(self, refresh_interval: float = DEFAULT_REFRESH_INTERVAL) -> None:
        """Create the application.

        Args:
            refresh_interval: Seconds between automatic refreshes of the active
                section. A value of zero or less disables automatic refresh.
        """
        super().__init__()
        self._refresh_interval = float(refresh_interval)
        self._auto_refresh = self._refresh_interval > 0
        self._paused = False
        self._refresh_pending = False
        self._last_updated: datetime | None = None

    # -- layout -------------------------------------------------------------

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
        """Load the initial section and start the automatic refresh loop."""
        self._update_status()
        self._active_view().ensure_loaded()
        if self._auto_refresh:
            self.set_interval(self._refresh_interval, self._auto_refresh_tick)

    def on_tabbed_content_tab_activated(self, event: TabbedContent.TabActivated) -> None:
        """Update the status bar and lazily load the newly visible section."""
        self._update_status()
        try:
            view = event.pane.query_one(SectionView)
        except NoMatches:
            return
        view.ensure_loaded()

    def on_app_blur(self, event: events.AppBlur) -> None:
        """Stop collecting while the terminal window is in the background."""
        self._update_status()

    def on_app_focus(self, event: events.AppFocus) -> None:
        """Refresh the status bar when the terminal window regains focus."""
        self._update_status()

    # -- helpers ------------------------------------------------------------

    def _active_view(self) -> SectionView[object]:
        tabs = self.query_one(TabbedContent)
        pane = tabs.get_pane(tabs.active)
        return pane.query_one(SectionView)

    def _process_view(self) -> ProcessView | None:
        """Return the process view when it is the active section."""
        view = self._active_view()
        return view if isinstance(view, ProcessView) else None

    def _shortcuts_allowed(self) -> bool:
        """Guard global shortcuts while typing or while a dialog is open."""
        return not isinstance(self.screen, ModalScreen) and not isinstance(self.focused, Input)

    def _auto_refresh_label(self) -> str:
        if not self._auto_refresh:
            return "[#94a3b8]auto off[/]"
        if self._paused:
            return "[#f59e0b]paused[/]"
        if not self.app_focus:
            return "[#94a3b8]idle[/]"
        return f"[#22c55e]live {self._refresh_interval:.1f}s[/]"

    def _update_status(self, prefix: str | None = None) -> None:
        view = self._active_view()
        parts = [f"[bold]{view.SECTION_TITLE}[/]"]
        if view.SECTION_ACTIONS:
            parts.append(view.SECTION_ACTIONS)
        parts.append(self._auto_refresh_label())
        if self._last_updated is not None:
            parts.append(f"updated {self._last_updated.strftime('%H:%M:%S')}")
        parts.extend(("R refresh", "F1 help"))
        message = "  ·  ".join(parts)
        if prefix:
            message = f"{prefix}  ·  {message}"
        self.query_one("#status", Static).update(message)

    # -- automatic refresh --------------------------------------------------

    def _auto_refresh_tick(self) -> None:
        """Request a background refresh when the section is being watched."""
        if not self._auto_refresh or self._paused or not self.app_focus:
            return
        if isinstance(self.screen, ModalScreen) or isinstance(self.focused, Input):
            return
        if self._refresh_pending:
            return
        self._request_refresh()

    def _request_refresh(self, manual: bool = False) -> None:
        """Start a refresh worker for the active section."""
        if self._refresh_pending:
            if manual:
                self._update_status(prefix="[#f59e0b]Refresh already running[/]")
            return

        view = self._active_view()
        self._refresh_pending = True
        if manual:
            self._update_status(prefix="[#38bdf8]Refreshing...[/]")
        self._refresh_worker(view.collect, view.SECTION_ID, manual)

    @work(thread=True, exclusive=True, group="refresh", exit_on_error=False)
    def _refresh_worker(
        self,
        collect: Callable[[], object],
        section_id: str,
        manual: bool,
    ) -> None:
        """Collect a snapshot in a worker thread and hand it to the UI thread.

        ``collect`` is a bound ``SectionView.collect`` method; by contract it
        only touches system APIs, never widgets.
        """
        try:
            snapshot = collect()
        except Exception as exc:  # One bad snapshot must not kill the refresh loop.
            self._call_ui(self._finish_refresh_error, section_id, _describe_error(exc))
            return

        self._call_ui(self._apply_snapshot, section_id, snapshot, manual)

    def _call_ui(self, callback: Callable[..., None], *args: object) -> None:
        """Marshal a worker callback onto the UI thread, tolerating shutdown."""
        # The application may be shutting down, in which case the message loop
        # is already gone and there is nothing left to update.
        with contextlib.suppress(RuntimeError):
            self.call_from_thread(callback, *args)

    def _apply_snapshot(self, section_id: str, snapshot: object, manual: bool) -> None:
        """Render a snapshot if its section is still the active one."""
        self._refresh_pending = False
        if not self.is_running:
            return
        try:
            view = self._active_view()
        except NoMatches:
            return
        if section_id != view.SECTION_ID:
            self._update_status(prefix="[#94a3b8]Section changed during refresh[/]")
            return

        try:
            view.render_data(snapshot)
        except Exception as exc:  # Rendering errors are reported, never raised.
            self._finish_refresh_error(section_id, _describe_error(exc))
            return

        view.mark_loaded()
        self._last_updated = datetime.now()
        prefix = None
        if manual:
            prefix = f"[#22c55e]Refreshed {self._last_updated.strftime('%H:%M:%S')}[/]"
        self._update_status(prefix=prefix)

    def _finish_refresh_error(self, section_id: str, message: str) -> None:
        """Report a failed collection without interrupting the refresh loop."""
        self._refresh_pending = False
        if not self.is_running:
            return
        try:
            view = self._active_view()
        except NoMatches:
            return
        if section_id != view.SECTION_ID:
            return
        self._update_status(prefix=f"[#ef4444]Refresh failed: {escape(message)}[/]")

    # -- global actions -----------------------------------------------------

    def action_show_section(self, section: str) -> None:
        """Switch to a section by its pane id and load it on first use."""
        if not self._shortcuts_allowed():
            return
        tabs = self.query_one(TabbedContent)
        available = {pane.id for pane in tabs.query(TabPane)}
        if section not in available:
            return

        tabs.active = section
        # Load immediately so the next key press already sees real rows.
        tabs.get_pane(section).query_one(SectionView).ensure_loaded()

    def action_refresh(self) -> None:
        """Refresh the active section in the background."""
        if not self._shortcuts_allowed():
            return
        self._request_refresh(manual=True)

    def action_toggle_pause(self) -> None:
        """Pause or resume automatic refreshing."""
        if not self._shortcuts_allowed():
            return
        if not self._auto_refresh:
            self._update_status(prefix="[#94a3b8]Automatic refresh is disabled[/]")
            return
        self._paused = not self._paused
        state = "paused" if self._paused else "resumed"
        self._update_status(prefix=f"[#94a3b8]Automatic refresh {state}[/]")

    def action_help(self) -> None:
        """Open the keyboard help overlay."""
        if self._shortcuts_allowed() and not isinstance(self.screen, HelpScreen):
            self.push_screen(HelpScreen())

    def action_quit_app(self) -> None:
        """Quit unless the user is typing in a text field."""
        if isinstance(self.focused, Input):
            return
        self.exit()

    # -- process search, sorting and actions --------------------------------

    def action_search(self) -> None:
        """Open the process search from any section."""
        if not self._shortcuts_allowed():
            return
        if self.query_one(TabbedContent).active != "processes":
            self.action_show_section("processes")
        view = self._process_view()
        if view is not None:
            view.open_search()

    def action_close_search(self) -> None:
        """Close the search box, dropping the filter when it was open."""
        if isinstance(self.screen, ModalScreen):
            return
        view = self._process_view()
        if view is not None and view.is_search_open:
            view.close_search(clear=True)
            self._update_status(prefix="[#94a3b8]Search cleared[/]")

    def action_sort_processes(self) -> None:
        """Cycle the process table sort mode."""
        if not self._shortcuts_allowed():
            return
        view = self._process_view()
        if view is not None:
            view.cycle_sort()
            self._update_status(prefix=f"Sort: [bold]{view.sort_label}[/]")

    def action_inspect_process(self) -> None:
        """Open the inspector for the highlighted process."""
        if not self._shortcuts_allowed():
            return
        view = self._process_view()
        process = None if view is None else view.selected_process()
        if process is None:
            self._update_status(prefix="[#f59e0b]No process selected[/]")
            return
        self.push_screen(ProcessDetailScreen(process.pid))

    def action_terminate_process(self) -> None:
        """Request SIGTERM for the highlighted process."""
        self._request_signal(Signal.TERM)

    def action_kill_process(self) -> None:
        """Request SIGKILL for the highlighted process."""
        self._request_signal(Signal.KILL)

    def _request_signal(self, sig: Signal) -> None:
        """Confirm a signal before delivering it."""
        if not self._shortcuts_allowed():
            return
        view = self._process_view()
        process = None if view is None else view.selected_process()
        if process is None:
            self._update_status(prefix="[#f59e0b]No process selected[/]")
            return

        self.push_screen(
            ConfirmSignalScreen(
                pid=process.pid,
                name=process.name,
                sig=sig,
                dangerous=view.is_dangerous(process),
            ),
            partial(self._apply_signal, pid=process.pid, sig=sig),
        )

    def _apply_signal(self, confirmed: bool | None, *, pid: int, sig: Signal) -> None:
        """Deliver a confirmed signal and report the result in the status bar."""
        if not confirmed:
            self._update_status(prefix="[#94a3b8]Cancelled[/]")
            return

        result = send_signal(pid, sig)
        color = "#22c55e" if result.success else "#ef4444"
        self._update_status(prefix=f"[{color}]{result.message}[/]")

        view = self._process_view()
        if view is not None:
            view.refresh_data()
