"""RAM and SWAP monitoring.

Snapshots are immutable and independent: a failure reading RAM does not
prevent reading SWAP, and neither failure raises to the caller.
"""

from __future__ import annotations

from dataclasses import dataclass

import psutil

__all__ = ["MemoryInfo", "RamInfo", "SwapInfo", "get_memory_info"]


@dataclass(frozen=True, slots=True)
class RamInfo:
    """Physical memory usage."""

    total_bytes: int
    used_bytes: int
    available_bytes: int
    free_bytes: int
    percent: float


@dataclass(frozen=True, slots=True)
class SwapInfo:
    """Swap memory usage."""

    total_bytes: int
    used_bytes: int
    free_bytes: int
    percent: float


@dataclass(frozen=True, slots=True)
class MemoryInfo:
    """Snapshot of RAM and SWAP usage."""

    ram: RamInfo | None
    swap: SwapInfo | None


def _clamp_percent(value: float) -> float:
    return max(0.0, min(100.0, float(value)))


def _get_ram() -> RamInfo | None:
    try:
        memory = psutil.virtual_memory()
    except (OSError, psutil.Error):
        return None

    return RamInfo(
        total_bytes=int(memory.total),
        used_bytes=int(memory.used),
        available_bytes=int(memory.available),
        free_bytes=int(memory.free),
        percent=_clamp_percent(memory.percent),
    )


def _get_swap() -> SwapInfo | None:
    try:
        swap = psutil.swap_memory()
    except (OSError, psutil.Error):
        return None

    return SwapInfo(
        total_bytes=int(swap.total),
        used_bytes=int(swap.used),
        free_bytes=int(swap.free),
        percent=_clamp_percent(swap.percent),
    )


def get_memory_info() -> MemoryInfo:
    """Collect and return a snapshot of RAM and SWAP usage."""
    return MemoryInfo(ram=_get_ram(), swap=_get_swap())
