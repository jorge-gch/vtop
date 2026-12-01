"""Modal screens for inspecting processes and confirming signals."""

from __future__ import annotations

from typing import ClassVar

from rich.markup import escape
from textual.app import ComposeResult
from textual.binding import Binding
from textual.containers import Container, VerticalScroll
from textual.screen import ModalScreen
from textual.widgets import Static

from vtop.core.process_actions import Signal
from vtop.core.processes import ProcessDetails, get_process_details
from vtop.utils.helpers import format_bytes, format_duration, format_percent

__all__ = ["ConfirmSignalScreen", "ProcessDetailScreen"]

_MODAL_CSS = """
    align: center middle;
    background: rgba(0, 0, 0, 0.7);
"""

_DIALOG_CSS = """
    width: 78;
    max-width: 90%;
    max-height: 80%;
    height: auto;
    padding: 1 2;
    border: round #38bdf8;
    background: #111827;
    color: #e5e7eb;
"""


class ProcessDetailScreen(ModalScreen[None]):
    """Read-only inspector for the process selected in the table."""

    BINDINGS: ClassVar[list[Binding]] = [
        Binding("escape", "dismiss", "Close"),
        Binding("q", "dismiss", "Close", show=False),
    ]

    CSS = f"""
    ProcessDetailScreen {{
        {_MODAL_CSS}
    }}

    #process-dialog {{
        {_DIALOG_CSS}
    }}

    #process-detail-title {{
        height: 1;
        color: #38bdf8;
        text-style: bold;
    }}

    #process-detail-scroll {{
        height: 1fr;
        max-height: 50;
    }}

    #process-detail-body {{
        height: auto;
    }}
    """

    def __init__(self, pid: int) -> None:
        super().__init__()
        self._pid = pid

    def compose(self) -> ComposeResult:
        with Container(id="process-dialog"):
            yield Static("Process details", id="process-detail-title")
            with VerticalScroll(id="process-detail-scroll"):
                yield Static("Loading...", id="process-detail-body")
            yield Static("[#94a3b8]Esc or Q to close[/]", id="detail-hint")

    def on_mount(self) -> None:
        """Load a snapshot of the selected process."""
        details = get_process_details(self._pid)
        self.query_one("#process-detail-body", Static).update(self._render_details(details))

    def _render_details(self, details: ProcessDetails | None) -> str:
        if details is None:
            return "[#f59e0b]Process is no longer available.[/]"

        cmdline = " ".join(escape(arg) for arg in details.cmdline) or "—"
        fields = (
            ("PID", str(details.pid)),
            ("PPID", "—" if details.ppid is None else str(details.ppid)),
            ("NAME", escape(details.name)),
            ("USER", escape(details.username or "—")),
            ("STATE", escape(details.status)),
            ("CPU", format_percent(details.cpu_percent)),
            ("MEMORY", format_bytes(details.memory_rss_bytes)),
            ("MEM %", format_percent(details.memory_percent)),
            ("RUNTIME", format_duration(details.runtime_seconds)),
            ("THREADS", "—" if details.num_threads is None else str(details.num_threads)),
            ("NICE", "—" if details.nice is None else str(details.nice)),
            ("EXE", escape(details.executable or "—")),
            ("CMD", cmdline),
        )
        return "\n".join(f"[bold #94a3b8]{label:<8}[/] {value}" for label, value in fields)


class ConfirmSignalScreen(ModalScreen[bool]):
    """Ask for explicit confirmation before signaling a process."""

    BINDINGS: ClassVar[list[Binding]] = [
        Binding("y", "confirm", "Confirm"),
        Binding("enter", "confirm", "Confirm", show=False),
        Binding("n", "cancel", "Cancel"),
        Binding("escape", "cancel", "Cancel"),
    ]

    CSS = f"""
    ConfirmSignalScreen {{
        {_MODAL_CSS}
    }}

    #confirm-dialog {{
        {_DIALOG_CSS}
        width: 62;
        border: round #ef4444;
    }}

    #confirm-title {{
        height: 1;
        color: #ef4444;
        text-style: bold;
    }}

    #confirm-body {{
        height: auto;
        margin: 1 0;
    }}

    #confirm-hint {{
        height: 1;
        color: #94a3b8;
    }}
    """

    def __init__(
        self,
        pid: int,
        name: str,
        sig: Signal,
        dangerous: bool = False,
    ) -> None:
        super().__init__()
        self._pid = pid
        self._name = name
        self._sig = Signal(sig)
        self._dangerous = dangerous

    def compose(self) -> ComposeResult:
        with Container(id="confirm-dialog"):
            yield Static("Confirm signal", id="confirm-title")
            yield Static(self._message(), id="confirm-body")
            yield Static("[bold]Y[/] confirm  ·  [bold]N[/] or Esc cancel", id="confirm-hint")

    def _message(self) -> str:
        lines = [
            f"Send [bold #f59e0b]SIG{self._sig.name}[/] to "
            f"[bold]{escape(self._name)}[/] (PID {self._pid})?"
        ]
        if self._dangerous:
            lines.append("[#ef4444]Warning: system or privileged process.[/]")
        if self._sig is Signal.KILL:
            lines.append("[#ef4444]SIGKILL cannot be caught; unsaved data will be lost.[/]")
        else:
            lines.append("[#94a3b8]The process will be asked to terminate.[/]")
        lines.append("[#94a3b8]This action cannot be undone.[/]")
        return "\n".join(lines)

    def action_confirm(self) -> None:
        """Accept the requested signal."""
        self.dismiss(True)

    def action_cancel(self) -> None:
        """Reject the requested signal."""
        self.dismiss(False)
