"""Signal delivery for process management.

Signal sending is isolated from the read-only collectors in
:mod:`vtop.core.processes`. The current process can never be signaled, even
if a caller explicitly asks for it.
"""

from __future__ import annotations

import os
import signal
from dataclasses import dataclass
from enum import IntEnum

import psutil

__all__ = ["ActionResult", "Signal", "send_signal"]


class Signal(IntEnum):
    """Signals supported by the process manager."""

    TERM = signal.SIGTERM
    KILL = signal.SIGKILL


@dataclass(frozen=True, slots=True)
class ActionResult:
    """Outcome of a signal request, safe to display without further parsing."""

    pid: int
    signal: Signal
    success: bool
    message: str


def send_signal(pid: int, sig: Signal = Signal.TERM) -> ActionResult:
    """Send ``sig`` to ``pid`` and describe the outcome.

    Returns a structured result instead of raising: processes may exit or
    become inaccessible between selection and delivery.
    """
    selected = Signal(sig)

    if pid <= 0:
        return ActionResult(pid, selected, False, "Invalid PID")
    if pid == os.getpid():
        return ActionResult(pid, selected, False, "Refusing to signal vtop itself")

    try:
        process = psutil.Process(pid)
        process.send_signal(int(selected))
    except psutil.NoSuchProcess:
        return ActionResult(pid, selected, False, f"PID {pid} no longer exists")
    except psutil.AccessDenied:
        return ActionResult(pid, selected, False, f"Permission denied for PID {pid}")
    except (OSError, psutil.Error) as exc:
        return ActionResult(pid, selected, False, str(exc) or exc.__class__.__name__)

    return ActionResult(pid, selected, True, f"Sent SIG{selected.name} to PID {pid}")
