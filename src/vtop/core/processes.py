"""Process collection.

The collector performs a single ``psutil.process_iter`` pass and tolerates
processes disappearing or denying access while their attributes are read.
Process management actions are intentionally kept out of this module until
Phase 4.
"""

from __future__ import annotations

import time
from dataclasses import dataclass
from typing import Any

import psutil

__all__ = ["ProcessInfo", "get_processes"]

_PROCESS_ATTRIBUTES = (
    "pid",
    "name",
    "username",
    "cpu_percent",
    "memory_info",
    "memory_percent",
    "status",
    "create_time",
)


@dataclass(frozen=True, slots=True)
class ProcessInfo:
    """Immutable snapshot of a single process."""

    pid: int
    name: str
    username: str | None
    cpu_percent: float
    memory_rss_bytes: int
    memory_percent: float
    status: str
    create_time: float | None
    runtime_seconds: float | None


def _clamp_percent(value: float) -> float:
    return max(0.0, min(100.0, float(value)))


def _build_process_info(info: dict[str, Any], now: float) -> ProcessInfo:
    """Build a ProcessInfo from a psutil process info mapping."""
    pid = int(info["pid"])
    name = str(info.get("name") or f"PID {pid}")
    username = info.get("username")
    memory_info = info.get("memory_info")
    create_time = info.get("create_time")

    runtime = None
    if create_time is not None:
        runtime = max(0.0, now - float(create_time))

    return ProcessInfo(
        pid=pid,
        name=name,
        username=str(username) if username is not None else None,
        cpu_percent=max(0.0, float(info.get("cpu_percent") or 0.0)),
        memory_rss_bytes=int(getattr(memory_info, "rss", 0) or 0),
        memory_percent=_clamp_percent(info.get("memory_percent") or 0.0),
        status=str(info.get("status") or "unknown"),
        create_time=float(create_time) if create_time is not None else None,
        runtime_seconds=runtime,
    )


def get_processes() -> tuple[ProcessInfo, ...]:
    """Collect and return a snapshot of all visible processes.

    Processes that disappear or cannot be inspected are skipped. The first
    call primes psutil's per-process CPU counters, so CPU percentages become
    meaningful on subsequent calls.
    """
    now = time.time()
    processes: list[ProcessInfo] = []

    try:
        iterator = psutil.process_iter(attrs=_PROCESS_ATTRIBUTES, ad_value=None)
    except (OSError, psutil.Error):
        return ()

    while True:
        try:
            process = next(iterator)
        except StopIteration:
            break
        except (OSError, psutil.Error):
            continue

        try:
            processes.append(_build_process_info(process.info, now))
        except (KeyError, TypeError, ValueError):
            continue

    return tuple(sorted(processes, key=lambda process: process.pid))
