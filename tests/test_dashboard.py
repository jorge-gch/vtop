"""Tests for the dashboard view."""

from __future__ import annotations

import asyncio

import pytest
from textual.widgets import ProgressBar, Static

from vtop.app import VtopApp
from vtop.core.cpu import CpuFrequency, CpuInfo, CpuTemperature
from vtop.core.memory import MemoryInfo, RamInfo, SwapInfo
from vtop.core.system import Distribution, SystemInfo
from vtop.ui import dashboard


def _system_info() -> SystemInfo:
    return SystemInfo(
        hostname="test-host",
        distribution=Distribution(
            name="Test Linux",
            version="42",
            pretty_name="Test Linux 42",
        ),
        kernel="6.1.0-test",
        architecture="x86_64",
        boot_time=None,
        uptime_seconds=3_661,
        load_average=(0.5, 1.0, 1.5),
        process_count=42,
    )


def _cpu_info(percent: float = 42.5) -> CpuInfo:
    return CpuInfo(
        total_percent=percent,
        per_core_percent=tuple([percent] * 8),
        physical_cores=4,
        logical_cores=8,
        frequency=CpuFrequency(current_mhz=3_200.0, min_mhz=800.0, max_mhz=4_200.0),
        temperature=CpuTemperature(
            current_celsius=55.0,
            high_celsius=90.0,
            critical_celsius=100.0,
            label="Package id 0",
        ),
    )


def _memory_info() -> MemoryInfo:
    gib = 1024**3
    return MemoryInfo(
        ram=RamInfo(
            total_bytes=16 * gib,
            used_bytes=8 * gib,
            available_bytes=8 * gib,
            free_bytes=6 * gib,
            percent=50.0,
        ),
        swap=SwapInfo(
            total_bytes=4 * gib,
            used_bytes=1 * gib,
            free_bytes=3 * gib,
            percent=25.0,
        ),
    )


def _patch_collectors(monkeypatch: pytest.MonkeyPatch, cpu: dict[str, float]) -> None:
    monkeypatch.setattr(dashboard, "get_system_info", _system_info)
    monkeypatch.setattr(dashboard, "get_cpu_info", lambda: _cpu_info(cpu["percent"]))
    monkeypatch.setattr(dashboard, "get_memory_info", _memory_info)


def test_dashboard_renders_real_data_shape(monkeypatch: pytest.MonkeyPatch) -> None:
    cpu = {"percent": 42.5}
    _patch_collectors(monkeypatch, cpu)

    async def scenario() -> None:
        app = VtopApp()
        async with app.run_test(size=(100, 30)) as pilot:
            await pilot.pause()

            system_text = str(app.query_one("#system-details", Static).render())
            assert "test-host" in system_text
            assert "Test Linux 42" in system_text
            assert "1h 01m" in system_text
            assert "Processes 42" in system_text

            cpu_text = str(app.query_one("#cpu-details", Static).render())
            assert "42.5%" in cpu_text
            assert "55.0 °C" in cpu_text
            assert "4 physical / 8 logical" in cpu_text

            ram_text = str(app.query_one("#ram-details", Static).render())
            assert "8.0 GiB" in ram_text
            assert "50.0%" in ram_text
            assert "8.0 GiB available" in ram_text

            swap_text = str(app.query_one("#swap-details", Static).render())
            assert "1.0 GiB" in swap_text
            assert "25.0%" in swap_text

            assert app.query_one("#cpu-bar", ProgressBar).progress == 42.5
            assert app.query_one("#ram-bar", ProgressBar).progress == 50.0
            assert app.query_one("#swap-bar", ProgressBar).progress == 25.0

    asyncio.run(scenario())


def test_dashboard_refresh_updates_values(monkeypatch: pytest.MonkeyPatch) -> None:
    cpu = {"percent": 10.0}
    _patch_collectors(monkeypatch, cpu)

    async def scenario() -> None:
        app = VtopApp()
        async with app.run_test(size=(100, 30)) as pilot:
            await pilot.pause()
            assert app.query_one("#cpu-bar", ProgressBar).progress == 10.0

            cpu["percent"] = 77.0
            await pilot.press("r")
            await pilot.pause()

            assert app.query_one("#cpu-bar", ProgressBar).progress == 77.0
            assert "77.0%" in str(app.query_one("#cpu-details", Static).render())

    asyncio.run(scenario())


def test_dashboard_handles_unavailable_memory(monkeypatch: pytest.MonkeyPatch) -> None:
    _patch_collectors(monkeypatch, {"percent": 10.0})
    monkeypatch.setattr(
        dashboard,
        "get_memory_info",
        lambda: MemoryInfo(ram=None, swap=None),
    )

    async def scenario() -> None:
        app = VtopApp()
        async with app.run_test(size=(100, 30)) as pilot:
            await pilot.pause()
            assert "unavailable" in str(app.query_one("#ram-details", Static).render())
            assert "unavailable" in str(app.query_one("#swap-details", Static).render())

    asyncio.run(scenario())


def test_dashboard_renders_na_for_optional_metrics(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    monkeypatch.setattr(
        dashboard,
        "get_system_info",
        lambda: SystemInfo(
            hostname="minimal-host",
            distribution=Distribution(name="Linux", version="", pretty_name="Linux"),
            kernel="6.1.0",
            architecture="x86_64",
            boot_time=None,
            uptime_seconds=None,
            load_average=None,
            process_count=None,
        ),
    )
    monkeypatch.setattr(
        dashboard,
        "get_cpu_info",
        lambda: CpuInfo(
            total_percent=0.0,
            per_core_percent=(),
            physical_cores=None,
            logical_cores=1,
            frequency=None,
            temperature=None,
        ),
    )
    monkeypatch.setattr(
        dashboard,
        "get_memory_info",
        lambda: MemoryInfo(ram=None, swap=SwapInfo(0, 0, 0, 0.0)),
    )

    async def scenario() -> None:
        app = VtopApp(refresh_interval=0)
        async with app.run_test(size=(100, 30)) as pilot:
            await pilot.pause()

            system_text = str(app.query_one("#system-details", Static).render())
            assert "N/A" in system_text  # load and process count
            assert "N/A" in str(app.query_one("#cpu-details", Static).render())

            cpu_text = str(app.query_one("#cpu-details", Static).render())
            assert "? physical / 1 logical" in cpu_text
            assert "not configured" in str(app.query_one("#swap-details", Static).render())
            assert "unavailable" in str(app.query_one("#ram-details", Static).render())

    asyncio.run(scenario())
