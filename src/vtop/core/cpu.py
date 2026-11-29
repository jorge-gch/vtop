"""CPU monitoring.

The module returns immutable snapshots and never raises for missing hardware
features. CPU usage is sampled without blocking: ``psutil.cpu_percent`` with
``interval=None`` measures the time elapsed since the previous call, so the
first call only primes the counters and may report 0%.
"""

from __future__ import annotations

from collections import deque
from dataclasses import dataclass

import psutil

__all__ = [
    "CpuFrequency",
    "CpuHistory",
    "CpuInfo",
    "CpuTemperature",
    "get_cpu_info",
]

_PREFERRED_TEMPERATURE_SENSORS = (
    "coretemp",
    "k10temp",
    "zenpower",
    "cpu_thermal",
    "cpu-thermal",
    "acpitz",
)


@dataclass(frozen=True, slots=True)
class CpuFrequency:
    """CPU clock frequencies in MHz."""

    current_mhz: float | None
    min_mhz: float | None
    max_mhz: float | None


@dataclass(frozen=True, slots=True)
class CpuTemperature:
    """CPU temperature reading in Celsius, with optional limits."""

    current_celsius: float
    high_celsius: float | None
    critical_celsius: float | None
    label: str


@dataclass(frozen=True, slots=True)
class CpuInfo:
    """Immutable snapshot of CPU usage and capabilities."""

    total_percent: float
    per_core_percent: tuple[float, ...]
    physical_cores: int | None
    logical_cores: int
    frequency: CpuFrequency | None
    temperature: CpuTemperature | None


class CpuHistory:
    """Fixed-size rolling history of total CPU usage percentages."""

    def __init__(self, maxlen: int = 60) -> None:
        if maxlen < 1:
            raise ValueError("maxlen must be at least 1")
        self._samples: deque[float] = deque(maxlen=maxlen)

    def append(self, percent: float) -> None:
        """Append a sample, clamped to the valid 0-100 range."""
        self._samples.append(max(0.0, min(100.0, percent)))

    @property
    def samples(self) -> tuple[float, ...]:
        """Return the stored samples from oldest to newest."""
        return tuple(self._samples)

    def __len__(self) -> int:
        return len(self._samples)


def _get_usage() -> tuple[float, tuple[float, ...]]:
    """Return total and per-core CPU usage percentages."""
    try:
        raw_per_core = psutil.cpu_percent(interval=None, percpu=True)
    except (OSError, NotImplementedError, psutil.Error):
        return 0.0, ()

    per_core = tuple(max(0.0, min(100.0, float(value))) for value in raw_per_core)
    if not per_core:
        return 0.0, ()

    return sum(per_core) / len(per_core), per_core


def _get_core_counts(per_core_count: int) -> tuple[int | None, int]:
    """Return physical and logical core counts."""
    try:
        physical = psutil.cpu_count(logical=False)
        logical = psutil.cpu_count(logical=True)
    except (OSError, NotImplementedError, psutil.Error):
        physical = None
        logical = None

    if logical is None:
        logical = per_core_count or 1

    return physical, logical


def _get_frequency() -> CpuFrequency | None:
    """Return CPU frequencies when the platform exposes them."""
    try:
        frequency = psutil.cpu_freq(percpu=False)
    except (OSError, AttributeError, NotImplementedError, psutil.Error):
        return None

    if frequency is None:
        return None

    current = frequency.current if frequency.current > 0 else None
    minimum = frequency.min if frequency.min > 0 else None
    maximum = frequency.max if frequency.max > 0 else None

    if current is None and minimum is None and maximum is None:
        return None

    return CpuFrequency(current_mhz=current, min_mhz=minimum, max_mhz=maximum)


def _get_temperature() -> CpuTemperature | None:
    """Return a CPU temperature reading when a sensor is available."""
    try:
        sensors = psutil.sensors_temperatures()
    except (OSError, AttributeError, NotImplementedError, psutil.Error):
        return None

    if not sensors:
        return None

    ordered_names = [name for name in _PREFERRED_TEMPERATURE_SENSORS if name in sensors]
    ordered_names.extend(name for name in sensors if name not in ordered_names)

    for name in ordered_names:
        entries = [entry for entry in sensors[name] if entry.current is not None]
        if not entries:
            continue

        package = next(
            (entry for entry in entries if "package" in (entry.label or "").lower()),
            None,
        )
        entry = package or entries[0]

        return CpuTemperature(
            current_celsius=float(entry.current),
            high_celsius=float(entry.high) if entry.high is not None else None,
            critical_celsius=float(entry.critical) if entry.critical is not None else None,
            label=entry.label or name,
        )

    return None


def get_cpu_info() -> CpuInfo:
    """Collect and return a snapshot of CPU usage and capabilities."""
    total_percent, per_core_percent = _get_usage()
    physical_cores, logical_cores = _get_core_counts(len(per_core_percent))

    return CpuInfo(
        total_percent=total_percent,
        per_core_percent=per_core_percent,
        physical_cores=physical_cores,
        logical_cores=logical_cores,
        frequency=_get_frequency(),
        temperature=_get_temperature(),
    )
