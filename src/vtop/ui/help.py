"""Keyboard help overlay."""

from __future__ import annotations

from typing import ClassVar

from textual.app import ComposeResult
from textual.binding import Binding
from textual.containers import Container
from textual.screen import ModalScreen
from textual.widgets import Static

_HELP_TEXT = """\
[bold #38bdf8]vtop — Keyboard shortcuts[/]

[bold]1[/]  Dashboard
[bold]2[/]  CPU
[bold]3[/]  Memory
[bold]4[/]  Processes
[bold]5[/]  Network

[bold]R[/]   Refresh the active section (background)
[bold]P[/]   Pause or resume automatic refresh
[bold]F1[/]  Show this help
[bold]Q[/]   Quit

[bold #38bdf8]Processes[/]
[bold]/[/]   Search by name or PID
[bold]S[/]   Cycle sort: CPU, MEM, PID, NAME
[bold]I[/]   Inspect the selected process
[bold]T[/]   Send SIGTERM (asks confirmation)
[bold]K[/]   Send SIGKILL (asks confirmation)

[#94a3b8]The active section refreshes automatically. Collection runs in the
background and pauses when the terminal is unfocused or a dialog is open.
Enter keeps the filter; Esc clears it or closes a dialog.[/]
"""


class HelpScreen(ModalScreen[None]):
    """Modal overlay listing the available keyboard shortcuts."""

    BINDINGS: ClassVar[list[Binding]] = [
        Binding("escape", "dismiss", "Close"),
        Binding("q", "dismiss", "Close"),
        Binding("f1", "dismiss", "Close"),
    ]

    CSS = """
    HelpScreen {
        align: center middle;
        background: rgba(0, 0, 0, 0.7);
    }

    #help-dialog {
        width: 68;
        max-width: 90%;
        height: auto;
        padding: 1 2;
        border: round #38bdf8;
        background: #111827;
    }

    #help-text {
        color: #e5e7eb;
    }
    """

    def compose(self) -> ComposeResult:
        with Container(id="help-dialog"):
            yield Static(_HELP_TEXT, id="help-text")
