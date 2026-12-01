"""Tests for the CPU view."""

from __future__ import annotations

import asyncio

import pytest
from textual.widgets import Sparkline, Static

from vtop.app import VtopApp
from vtop.core.cpu import CpuFrequency, CpuInfo, CpuTemperature
from vtop.ui import cpu_view


def _cpu_info(percent: float) -> CpuInfo:
    return CpuInfo(
        total_percent=percent,
        per_core_percent=(10.0, 20.0, 30.0, 40.0, 50.0, 60.0, 70.0, 80.0),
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


def test_cpu_view_renders_summary_cores_and_history(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(cpu_view, "get_cpu_info", lambda: _cpu_info(42.5))

    async def scenario() -> None:
        app = VtopApp()
        async with app.run_test(size=(100, 30)) as pilot:
            await pilot.press("2")
            await pilot.pause()

            summary = str(app.query_one("#cpu-summary", Static).render())
            assert "42.5%" in summary
            assert "4 physical / 8 logical" in summary
            assert "55.0 °C" in summary
            assert "3.20 GHz / 4.20 GHz" in summary

            cores = str(app.query_one("#cpu-cores", Static).render())
            assert "Core 0" in cores
            assert "Core 7" in cores
            assert "80.0%" in cores

            sparkline = app.query_one("#cpu-history", Sparkline)
            assert sparkline.data
            assert len(sparkline.data) >= 1

    asyncio.run(scenario())


def test_cpu_view_refresh_grows_history(monkeypatch: pytest.MonkeyPatch) -> None:
    percent = {"value": 10.0}
    monkeypatch.setattr(cpu_view, "get_cpu_info", lambda: _cpu_info(percent["value"]))

    async def scenario() -> None:
        app = VtopApp()
        async with app.run_test(size=(100, 30)) as pilot:
            await pilot.press("2")
            await pilot.pause()
            sparkline = app.query_one("#cpu-history", Sparkline)
            initial_samples = len(sparkline.data or ())

            percent["value"] = 90.0
            await pilot.press("r")
            await pilot.pause()

            assert "90.0%" in str(app.query_one("#cpu-summary", Static).render())
            assert len(sparkline.data or ()) >= initial_samples + 1

    asyncio.run(scenario())


def test_cpu_view_reports_missing_per_core_data(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    monkeypatch.setattr(
        cpu_view,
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

    async def scenario() -> None:
        app = VtopApp(refresh_interval=0)
        async with app.run_test(size=(100, 30)) as pilot:
            await pilot.press("2")
            await pilot.pause()

            cores = str(app.query_one("#cpu-cores", Static).render())
            assert "No per-core data available" in cores
            summary = str(app.query_one("#cpu-summary", Static).render())
            assert "N/A" in summary

    asyncio.run(scenario())
