"""Process collection and inspection.

The collector performs a single ``psutil.process_iter`` pass and tolerates
processes disappearing or denying access while their attributes are read.
Signal delivery lives in :mod:`vtop.core.process_actions` so collection stays
read-only.
"""

from __future__ import annotations

import time
from dataclasses import dataclass
from typing import Any

import psutil

__all__ = ["ProcessDetails", "ProcessInfo", "get_process_details", "get_processes"]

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

_DETAIL_ATTRIBUTES = (
    *_PROCESS_ATTRIBUTES,
    "ppid",
    "cmdline",
    "exe",
    "num_threads",
    "nice",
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


@dataclass(frozen=True, slots=True)
class ProcessDetails:
    """Immutable, richer snapshot used by the process inspector."""

    pid: int
    ppid: int | None
    name: str
    username: str | None
    status: str
    cpu_percent: float
    memory_rss_bytes: int
    memory_percent: float
    runtime_seconds: float | None
    cmdline: tuple[str, ...]
    executable: str | None
    num_threads: int | None
    nice: int | None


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


def get_process_details(pid: int) -> ProcessDetails | None:
    """Return a detailed snapshot of ``pid``, or None when it is unavailable.

    Processes that exit between the lookup and the attribute read, or that
    deny access to some fields, are handled without raising.
    """
    try:
        info = psutil.Process(pid).as_dict(attrs=_DETAIL_ATTRIBUTES, ad_value=None)
    except (OSError, psutil.Error, ValueError):
        return None

    try:
        create_time = info.get("create_time")
        runtime = None
        if create_time is not None:
            runtime = max(0.0, time.time() - float(create_time))

        cmdline = tuple(str(arg) for arg in (info.get("cmdline") or ()))
        exe = info.get("exe")
        nice = info.get("nice")
        num_threads = info.get("num_threads")
        ppid = info.get("ppid")

        return ProcessDetails(
            pid=int(info["pid"]),
            ppid=int(ppid) if ppid is not None else None,
            name=str(info.get("name") or f"PID {pid}"),
            username=str(info["username"]) if info.get("username") is not None else None,
            status=str(info.get("status") or "unknown"),
            cpu_percent=max(0.0, float(info.get("cpu_percent") or 0.0)),
            memory_rss_bytes=int(getattr(info.get("memory_info"), "rss", 0) or 0),
            memory_percent=_clamp_percent(info.get("memory_percent") or 0.0),
            runtime_seconds=runtime,
            cmdline=cmdline,
            executable=str(exe) if exe else None,
            num_threads=int(num_threads) if num_threads is not None else None,
            nice=int(nice) if nice is not None else None,
        )
    except (KeyError, TypeError, ValueError):
        return None
