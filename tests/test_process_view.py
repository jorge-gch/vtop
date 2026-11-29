"""Tests for the process view."""

from __future__ import annotations

import asyncio

import pytest
from textual.widgets import DataTable, Static

from vtop.app import VtopApp
from vtop.core.processes import ProcessInfo
from vtop.ui import process_view


def _process(
    pid: int,
    name: str,
    cpu: float,
    memory: int = 1024**2,
    username: str | None = "alice",
) -> ProcessInfo:
    return ProcessInfo(
        pid=pid,
        name=name,
        username=username,
        cpu_percent=cpu,
        memory_rss_bytes=memory,
        memory_percent=1.5,
        status="running",
        create_time=900.0,
        runtime_seconds=100.0,
    )


def test_process_view_renders_sorted_table(monkeypatch: pytest.MonkeyPatch) -> None:
    processes = [
        _process(1, "init", 1.0, username="root"),
        _process(2, "worker", 50.0),
        _process(3, "helper", 10.0),
    ]
    monkeypatch.setattr(process_view, "get_processes", lambda: tuple(processes))

    async def scenario() -> None:
        app = VtopApp()
        async with app.run_test(size=(100, 30)) as pilot:
            await pilot.press("4")
            await pilot.pause()

            table = app.query_one("#process-table", DataTable)
            assert table.row_count == 3

            first_row = [str(cell) for cell in table.get_row_at(0)]
            assert first_row[0] == "2"
            assert first_row[1] == "worker"
            assert first_row[3] == "50.0"

            summary = str(app.query_one("#process-summary", Static).render())
            assert "3 processes" in summary
            assert "sorted by CPU" in summary

    asyncio.run(scenario())


def test_process_view_refresh_replaces_rows(monkeypatch: pytest.MonkeyPatch) -> None:
    processes = [_process(1, "init", 1.0), _process(2, "worker", 50.0)]
    monkeypatch.setattr(process_view, "get_processes", lambda: tuple(processes))

    async def scenario() -> None:
        app = VtopApp()
        async with app.run_test(size=(100, 30)) as pilot:
            await pilot.press("4")
            await pilot.pause()
            table = app.query_one("#process-table", DataTable)
            assert table.row_count == 2

            processes.clear()
            processes.append(_process(3, "new-process", 90.0))
            await pilot.press("r")
            await pilot.pause()

            assert table.row_count == 1
            assert str(table.get_row_at(0)[1]) == "new-process"

    asyncio.run(scenario())
