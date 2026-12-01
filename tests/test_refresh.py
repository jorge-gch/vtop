"""Tests for automatic refresh, background collection and resource limits."""

from __future__ import annotations

import asyncio
import threading

import pytest
from textual.widgets import DataTable, ProgressBar, Static, TabbedContent

from vtop.app import VtopApp
from vtop.config import MAX_PROCESS_ROWS, clamp_refresh_interval
from vtop.core.cpu import CpuFrequency, CpuInfo, CpuTemperature
from vtop.core.memory import MemoryInfo, RamInfo, SwapInfo
from vtop.core.network import NetworkInfo
from vtop.core.processes import ProcessInfo
from vtop.core.system import Distribution, SystemInfo
from vtop.ui import cpu_view, dashboard, network_view, process_screens, process_view


def _system_info() -> SystemInfo:
    return SystemInfo(
        hostname="refresh-host",
        distribution=Distribution(name="Test", version="1", pretty_name="Test 1"),
        kernel="6.1.0-test",
        architecture="x86_64",
        boot_time=None,
        uptime_seconds=120,
        load_average=(0.1, 0.2, 0.3),
        process_count=10,
    )


def _cpu_info(percent: float = 10.0) -> CpuInfo:
    return CpuInfo(
        total_percent=percent,
        per_core_percent=(percent, percent),
        physical_cores=1,
        logical_cores=2,
        frequency=CpuFrequency(current_mhz=2_000.0, min_mhz=800.0, max_mhz=3_000.0),
        temperature=CpuTemperature(
            current_celsius=45.0,
            high_celsius=90.0,
            critical_celsius=100.0,
            label="Package id 0",
        ),
    )


def _memory_info() -> MemoryInfo:
    gib = 1024**3
    return MemoryInfo(
        ram=RamInfo(
            total_bytes=8 * gib,
            used_bytes=4 * gib,
            available_bytes=4 * gib,
            free_bytes=2 * gib,
            percent=50.0,
        ),
        swap=SwapInfo(
            total_bytes=2 * gib,
            used_bytes=gib,
            free_bytes=gib,
            percent=50.0,
        ),
    )


def _process(pid: int, cpu: float) -> ProcessInfo:
    return ProcessInfo(
        pid=pid,
        name=f"process-{pid}",
        username="alice",
        cpu_percent=cpu,
        memory_rss_bytes=1024,
        memory_percent=0.1,
        status="running",
        create_time=900.0,
        runtime_seconds=60.0,
    )


def test_clamp_refresh_interval() -> None:
    assert clamp_refresh_interval(0) == 0.0
    assert clamp_refresh_interval(-5) == 0.0
    assert clamp_refresh_interval(0.01) == 0.5
    assert clamp_refresh_interval(2) == 2.0
    assert clamp_refresh_interval(1_000) == 30.0


def test_auto_refresh_updates_the_active_section(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    percent = {"value": 10.0}
    calls = {"count": 0}

    def cpu_collector() -> CpuInfo:
        calls["count"] += 1
        return _cpu_info(percent["value"])

    monkeypatch.setattr(dashboard, "get_system_info", _system_info)
    monkeypatch.setattr(dashboard, "get_cpu_info", cpu_collector)
    monkeypatch.setattr(dashboard, "get_memory_info", _memory_info)

    async def scenario() -> None:
        app = VtopApp(refresh_interval=0.05)
        async with app.run_test(size=(100, 30)) as pilot:
            await pilot.pause()
            baseline = calls["count"]

            percent["value"] = 64.0
            await asyncio.sleep(0.2)
            await app.workers.wait_for_complete()
            await pilot.pause()

            assert calls["count"] > baseline
            assert app.query_one("#cpu-bar", ProgressBar).progress == 64.0
            assert "live" in str(app.query_one("#status", Static).render())

    asyncio.run(scenario())


def test_pause_stops_automatic_refreshing(monkeypatch: pytest.MonkeyPatch) -> None:
    calls = {"count": 0}

    def cpu_collector() -> CpuInfo:
        calls["count"] += 1
        return _cpu_info(40.0)

    monkeypatch.setattr(dashboard, "get_system_info", _system_info)
    monkeypatch.setattr(dashboard, "get_cpu_info", cpu_collector)
    monkeypatch.setattr(dashboard, "get_memory_info", _memory_info)

    async def scenario() -> None:
        app = VtopApp(refresh_interval=0.05)
        async with app.run_test(size=(100, 30)) as pilot:
            await pilot.press("p")
            await app.workers.wait_for_complete()
            await pilot.pause()
            assert "paused" in str(app.query_one("#status", Static).render())

            baseline = calls["count"]
            await asyncio.sleep(0.2)
            assert calls["count"] == baseline

            await pilot.press("p")
            await pilot.pause()
            assert app._paused is False

            await asyncio.sleep(0.2)
            await app.workers.wait_for_complete()
            assert calls["count"] > baseline

    asyncio.run(scenario())


def test_pause_reports_when_auto_refresh_is_disabled(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    monkeypatch.setattr(dashboard, "get_system_info", _system_info)
    monkeypatch.setattr(dashboard, "get_cpu_info", lambda: _cpu_info(10.0))
    monkeypatch.setattr(dashboard, "get_memory_info", _memory_info)

    async def scenario() -> None:
        app = VtopApp(refresh_interval=0)
        async with app.run_test(size=(100, 30)) as pilot:
            await pilot.pause()
            assert "auto off" in str(app.query_one("#status", Static).render())

            await pilot.press("p")
            await pilot.pause()
            status = str(app.query_one("#status", Static).render())
            assert "Automatic refresh is disabled" in status

    asyncio.run(scenario())


def test_slow_collection_does_not_freeze_the_interface(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    started = threading.Event()
    release = threading.Event()
    block = {"enabled": False}

    def system_collector() -> SystemInfo:
        if block["enabled"]:
            started.set()
            release.wait(timeout=5)
        return _system_info()

    monkeypatch.setattr(dashboard, "get_system_info", system_collector)
    monkeypatch.setattr(dashboard, "get_cpu_info", lambda: _cpu_info(5.0))
    monkeypatch.setattr(dashboard, "get_memory_info", _memory_info)
    monkeypatch.setattr(cpu_view, "get_cpu_info", lambda: _cpu_info(7.0))

    async def scenario() -> None:
        app = VtopApp(refresh_interval=0)
        async with app.run_test(size=(100, 30)) as pilot:
            await pilot.pause()
            block["enabled"] = True

            await pilot.press("r")
            for _ in range(100):
                if started.is_set():
                    break
                await asyncio.sleep(0.01)
            assert started.is_set()

            # The blocking collector must not stop navigation or key handling.
            await pilot.press("2")
            await pilot.pause()
            assert app.query_one(TabbedContent).active == "cpu"

            release.set()
            await app.workers.wait_for_complete()
            await pilot.pause()
            assert "7.0%" in str(app.query_one("#cpu-summary", Static).render())

    asyncio.run(scenario())


def test_collection_errors_are_reported_without_crashing(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    monkeypatch.setattr(dashboard, "get_system_info", _system_info)
    monkeypatch.setattr(dashboard, "get_cpu_info", lambda: _cpu_info(10.0))
    monkeypatch.setattr(dashboard, "get_memory_info", _memory_info)

    def broken_collector() -> SystemInfo:
        raise RuntimeError("sensor exploded")

    async def scenario() -> None:
        app = VtopApp(refresh_interval=0)
        async with app.run_test(size=(100, 30)) as pilot:
            await pilot.pause()
            monkeypatch.setattr(dashboard, "get_system_info", broken_collector)

            await pilot.press("r")
            await app.workers.wait_for_complete()
            await pilot.pause()

            status = str(app.query_one("#status", Static).render())
            assert "Refresh failed" in status
            assert "sensor exploded" in status
            assert app.query_one(TabbedContent).active == "dashboard"

    asyncio.run(scenario())


def test_process_table_caps_rendered_rows(monkeypatch: pytest.MonkeyPatch) -> None:
    processes = tuple(_process(pid, float(pid)) for pid in range(1, MAX_PROCESS_ROWS + 51))
    monkeypatch.setattr(process_view, "get_processes", lambda: processes)

    async def scenario() -> None:
        app = VtopApp(refresh_interval=0)
        async with app.run_test(size=(100, 30)) as pilot:
            await pilot.press("4")
            await pilot.pause()

            table = app.query_one("#process-table", DataTable)
            assert table.row_count == MAX_PROCESS_ROWS
            summary = str(app.query_one("#process-summary", Static).render())
            assert f"table limited to {MAX_PROCESS_ROWS} rows" in summary

    asyncio.run(scenario())


def test_filtering_uses_the_cached_snapshot(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    calls = {"count": 0}

    def process_collector() -> tuple[ProcessInfo, ...]:
        calls["count"] += 1
        return (_process(1, 10.0), _process(2, 20.0))

    monkeypatch.setattr(process_view, "get_processes", process_collector)

    async def scenario() -> None:
        app = VtopApp(refresh_interval=0)
        async with app.run_test(size=(100, 30)) as pilot:
            await pilot.press("4")
            await pilot.pause()
            assert calls["count"] == 1

            await pilot.press("/")
            for character in "process-2":
                await pilot.press(character)
            await pilot.pause()

            table = app.query_one("#process-table", DataTable)
            assert table.row_count == 1
            assert str(table.get_row_at(0)[0]) == "2"
            assert calls["count"] == 1

    asyncio.run(scenario())


def test_inspector_reports_a_process_that_disappeared(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    monkeypatch.setattr(process_view, "get_processes", lambda: (_process(20, 60.0),))
    monkeypatch.setattr(process_screens, "get_process_details", lambda pid: None)

    async def scenario() -> None:
        app = VtopApp(refresh_interval=0)
        async with app.run_test(size=(100, 30)) as pilot:
            await pilot.press("4")
            await pilot.press("i")
            await pilot.pause()

            body = str(app.screen.query_one("#process-detail-body", Static).render())
            assert "no longer available" in body

    asyncio.run(scenario())


def test_auto_refresh_pauses_while_a_dialog_is_open(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    calls = {"count": 0}

    def cpu_collector() -> CpuInfo:
        calls["count"] += 1
        return _cpu_info(30.0)

    monkeypatch.setattr(dashboard, "get_system_info", _system_info)
    monkeypatch.setattr(dashboard, "get_cpu_info", cpu_collector)
    monkeypatch.setattr(dashboard, "get_memory_info", _memory_info)

    async def scenario() -> None:
        app = VtopApp(refresh_interval=0.05)
        async with app.run_test(size=(100, 30)) as pilot:
            await pilot.press("f1")
            await app.workers.wait_for_complete()
            await pilot.pause()

            baseline = calls["count"]
            await asyncio.sleep(0.2)
            assert calls["count"] == baseline

            await pilot.press("escape")
            await asyncio.sleep(0.2)
            await app.workers.wait_for_complete()
            assert calls["count"] > baseline

    asyncio.run(scenario())


def test_hidden_sections_are_collected_lazily(monkeypatch: pytest.MonkeyPatch) -> None:
    calls = {"processes": 0, "network": 0}

    def process_collector() -> tuple[ProcessInfo, ...]:
        calls["processes"] += 1
        return ()

    def network_collector() -> NetworkInfo:
        calls["network"] += 1
        return NetworkInfo(())

    monkeypatch.setattr(process_view, "get_processes", process_collector)
    monkeypatch.setattr(network_view, "get_network_info", network_collector)
    monkeypatch.setattr(dashboard, "get_system_info", _system_info)
    monkeypatch.setattr(dashboard, "get_cpu_info", lambda: _cpu_info(10.0))
    monkeypatch.setattr(dashboard, "get_memory_info", _memory_info)
    monkeypatch.setattr(cpu_view, "get_cpu_info", lambda: _cpu_info(10.0))

    async def scenario() -> None:
        app = VtopApp(refresh_interval=0)
        async with app.run_test(size=(100, 30)) as pilot:
            await pilot.pause()
            assert calls == {"processes": 0, "network": 0}

            await pilot.press("4")
            await pilot.pause()
            assert calls["processes"] == 1
            assert calls["network"] == 0

            await pilot.press("5")
            await pilot.pause()
            assert calls["network"] == 1

    asyncio.run(scenario())
