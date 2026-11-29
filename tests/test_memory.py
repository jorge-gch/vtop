"""Tests for RAM and SWAP monitoring."""

from __future__ import annotations

from types import SimpleNamespace

import psutil
import pytest

from vtop.core import memory


def test_get_memory_info_maps_ram_and_swap(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(
        memory.psutil,
        "virtual_memory",
        lambda: SimpleNamespace(
            total=16_000,
            used=8_000,
            available=7_000,
            free=6_000,
            percent=50.0,
        ),
    )
    monkeypatch.setattr(
        memory.psutil,
        "swap_memory",
        lambda: SimpleNamespace(total=4_000, used=1_000, free=3_000, percent=25.0),
    )

    info = memory.get_memory_info()

    assert info.ram is not None
    assert info.ram.total_bytes == 16_000
    assert info.ram.used_bytes == 8_000
    assert info.ram.available_bytes == 7_000
    assert info.ram.free_bytes == 6_000
    assert info.ram.percent == 50.0

    assert info.swap is not None
    assert info.swap.total_bytes == 4_000
    assert info.swap.used_bytes == 1_000
    assert info.swap.free_bytes == 3_000
    assert info.swap.percent == 25.0


def test_get_memory_info_clamps_percentages(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(
        memory.psutil,
        "virtual_memory",
        lambda: SimpleNamespace(
            total=1_000,
            used=1_000,
            available=0,
            free=0,
            percent=150.0,
        ),
    )
    monkeypatch.setattr(
        memory.psutil,
        "swap_memory",
        lambda: SimpleNamespace(total=1_000, used=0, free=1_000, percent=-10.0),
    )

    info = memory.get_memory_info()

    assert info.ram is not None and info.ram.percent == 100.0
    assert info.swap is not None and info.swap.percent == 0.0


def test_get_memory_info_degrades_per_source(monkeypatch: pytest.MonkeyPatch) -> None:
    def fail() -> None:
        raise psutil.AccessDenied(pid=1)

    monkeypatch.setattr(memory.psutil, "virtual_memory", fail)
    monkeypatch.setattr(
        memory.psutil,
        "swap_memory",
        lambda: SimpleNamespace(total=2_000, used=500, free=1_500, percent=25.0),
    )

    info = memory.get_memory_info()

    assert info.ram is None
    assert info.swap is not None


def test_get_memory_info_against_real_system() -> None:
    info = memory.get_memory_info()

    assert info.ram is not None
    assert info.ram.total_bytes > 0
    assert 0.0 <= info.ram.percent <= 100.0
    assert 0 <= info.ram.used_bytes <= info.ram.total_bytes
    assert info.swap is not None
    assert 0.0 <= info.swap.percent <= 100.0
