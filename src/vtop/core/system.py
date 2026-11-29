"""General system information collection.

This module is UI-independent: it only gathers real data from the operating
system and returns immutable snapshots. Metrics that cannot be read are
reported as ``None`` instead of raising, so a partial failure never prevents
the rest of the application from working.
"""

from __future__ import annotations

import platform
import time
from dataclasses import dataclass
from datetime import datetime

import psutil

__all__ = ["Distribution", "SystemInfo", "get_distribution", "get_system_info"]


@dataclass(frozen=True, slots=True)
class Distribution:
    """Linux distribution identification."""

    name: str
    version: str
    pretty_name: str


@dataclass(frozen=True, slots=True)
class SystemInfo:
    """Immutable snapshot of general system information."""

    hostname: str
    distribution: Distribution
    kernel: str
    architecture: str
    boot_time: datetime | None
    uptime_seconds: float | None
    load_average: tuple[float, float, float] | None
    process_count: int | None


def get_distribution() -> Distribution:
    """Return the Linux distribution name and version.

    Reads ``/etc/os-release`` through the standard library. When the file is
    missing or unreadable, falls back to the platform name.
    """
    try:
        os_release = platform.freedesktop_os_release()
    except (OSError, UnicodeError):
        os_release = {}

    name = os_release.get("NAME") or platform.system() or "Unknown"
    version = os_release.get("VERSION_ID") or os_release.get("VERSION") or ""
    pretty_name = os_release.get("PRETTY_NAME") or " ".join(
        part for part in (name, version) if part
    )

    return Distribution(name=name, version=version, pretty_name=pretty_name)


def _get_boot_time() -> datetime | None:
    """Return the last boot time as a timezone-aware local datetime."""
    try:
        return datetime.fromtimestamp(psutil.boot_time()).astimezone()
    except (OSError, OverflowError, ValueError, NotImplementedError, psutil.Error):
        return None


def _get_uptime(boot_time: datetime | None) -> float | None:
    """Return seconds since boot, or ``None`` if the boot time is unknown."""
    if boot_time is None:
        return None

    return max(0.0, time.time() - boot_time.timestamp())


def _get_load_average() -> tuple[float, float, float] | None:
    """Return the 1, 5 and 15 minute load averages when supported."""
    try:
        load = psutil.getloadavg()
    except (OSError, AttributeError, NotImplementedError, psutil.Error):
        return None

    return (load[0], load[1], load[2])


def _get_process_count() -> int | None:
    """Return the number of process IDs currently known to the system."""
    try:
        return len(psutil.pids())
    except (OSError, NotImplementedError, psutil.Error):
        return None


def get_system_info() -> SystemInfo:
    """Collect and return a snapshot of general system information."""
    boot_time = _get_boot_time()

    return SystemInfo(
        hostname=platform.node() or "unknown",
        distribution=get_distribution(),
        kernel=platform.release() or "unknown",
        architecture=platform.machine() or "unknown",
        boot_time=boot_time,
        uptime_seconds=_get_uptime(boot_time),
        load_average=_get_load_average(),
        process_count=_get_process_count(),
    )
