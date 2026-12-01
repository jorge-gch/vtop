"""Tests for the memory view."""

from __future__ import annotations

import asyncio

import pytest
from textual.widgets import ProgressBar, Static

from vtop.app import VtopApp
from vtop.core.memory import MemoryInfo, RamInfo, SwapInfo
from vtop.ui import memory_view


def _memory_info(ram_percent: float = 50.0) -> MemoryInfo:
    gib = 1024**3
    return MemoryInfo(
        ram=RamInfo(
            total_bytes=16 * gib,
            used_bytes=int(8 * gib),
            available_bytes=int(8 * gib),
            free_bytes=int(6 * gib),
            percent=ram_percent,
        ),
        swap=SwapInfo(
            total_bytes=4 * gib,
            used_bytes=int(1 * gib),
            free_bytes=int(3 * gib),
            percent=25.0,
        ),
    )


def test_memory_view_renders_ram_and_swap(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(memory_view, "get_memory_info", lambda: _memory_info())

    async def scenario() -> None:
        app = VtopApp()
        async with app.run_test(size=(100, 30)) as pilot:
            await pilot.press("3")
            await pilot.pause()

            ram_text = str(app.query_one("#memory-ram-details", Static).render())
            assert "16.0 GiB" in ram_text
            assert "8.0 GiB" in ram_text
            assert "50.0%" in ram_text

            swap_text = str(app.query_one("#memory-swap-details", Static).render())
            assert "4.0 GiB" in swap_text
            assert "1.0 GiB" in swap_text
            assert "25.0%" in swap_text

            assert app.query_one("#memory-ram-bar", ProgressBar).progress == 50.0
            assert app.query_one("#memory-swap-bar", ProgressBar).progress == 25.0

    asyncio.run(scenario())


def test_memory_view_refresh_updates_values(monkeypatch: pytest.MonkeyPatch) -> None:
    percent = {"value": 10.0}
    monkeypatch.setattr(memory_view, "get_memory_info", lambda: _memory_info(percent["value"]))

    async def scenario() -> None:
        app = VtopApp()
        async with app.run_test(size=(100, 30)) as pilot:
            await pilot.press("3")
            await pilot.pause()
            assert app.query_one("#memory-ram-bar", ProgressBar).progress == 10.0

            percent["value"] = 80.0
            await pilot.press("r")
            await pilot.pause()

            assert app.query_one("#memory-ram-bar", ProgressBar).progress == 80.0
            assert "80.0%" in str(app.query_one("#memory-ram-details", Static).render())

    asyncio.run(scenario())


def test_memory_view_handles_unavailable_and_empty_swap(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    monkeypatch.setattr(
        memory_view,
        "get_memory_info",
        lambda: MemoryInfo(ram=None, swap=None),
    )

    async def scenario() -> None:
        app = VtopApp()
        async with app.run_test(size=(100, 30)) as pilot:
            await pilot.press("3")
            await pilot.pause()
            assert "unavailable" in str(app.query_one("#memory-ram-details", Static).render())
            assert "unavailable" in str(app.query_one("#memory-swap-details", Static).render())

    asyncio.run(scenario())


def test_memory_view_reports_swap_not_configured(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    monkeypatch.setattr(
        memory_view,
        "get_memory_info",
        lambda: MemoryInfo(
            ram=_memory_info().ram,
            swap=SwapInfo(total_bytes=0, used_bytes=0, free_bytes=0, percent=0.0),
        ),
    )

    async def scenario() -> None:
        app = VtopApp(refresh_interval=0)
        async with app.run_test(size=(100, 30)) as pilot:
            await pilot.press("3")
            await pilot.pause()

            assert "not configured" in str(app.query_one("#memory-swap-details", Static).render())
            assert app.query_one("#memory-swap-bar", ProgressBar).progress == 0

    asyncio.run(scenario())
