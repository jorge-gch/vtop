"""Tests for the process view."""

from __future__ import annotations

import asyncio

import pytest
from textual.widgets import DataTable, Static, TabbedContent

from vtop.app import VtopApp
from vtop.core.processes import ProcessInfo
from vtop.ui import process_view
from vtop.ui.process_view import ProcessView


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


def _snapshot(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(
        process_view,
        "get_processes",
        lambda: (
            _process(10, "alpha", 8.0, memory=1024),
            _process(20, "worker", 60.0, memory=4096),
            _process(30, "worker-helper", 3.0, memory=512),
        ),
    )


def test_search_filters_by_name_as_you_type(monkeypatch: pytest.MonkeyPatch) -> None:
    _snapshot(monkeypatch)

    async def scenario() -> None:
        app = VtopApp()
        async with app.run_test(size=(100, 30)) as pilot:
            await pilot.press("4")
            await pilot.press("/")
            await pilot.pause()
            search = app.query_one("#process-search")
            assert search.display is True
            assert search.has_focus

            for character in "helper":
                await pilot.press(character)
            await pilot.pause()

            table = app.query_one("#process-table", DataTable)
            assert table.row_count == 1
            assert str(table.get_row_at(0)[1]) == "worker-helper"
            summary = str(app.query_one("#process-summary", Static).render())
            assert "1 of 3 processes" in summary
            assert "filter: helper" in summary

    asyncio.run(scenario())


def test_search_filters_by_pid_and_enter_keeps_filter(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    _snapshot(monkeypatch)

    async def scenario() -> None:
        app = VtopApp()
        async with app.run_test(size=(100, 30)) as pilot:
            await pilot.press("4")
            await pilot.press("/")
            for character in "20":
                await pilot.press(character)
            await pilot.pause()

            table = app.query_one("#process-table", DataTable)
            assert table.row_count == 1
            assert str(table.get_row_at(0)[0]) == "20"

            await pilot.press("enter")
            await pilot.pause()
            search = app.query_one("#process-search")
            assert search.display is False
            assert table.row_count == 1
            assert table.has_focus

    asyncio.run(scenario())


def test_escape_clears_filter_and_shortcuts_do_not_fire_while_typing(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    _snapshot(monkeypatch)

    async def scenario() -> None:
        app = VtopApp()
        async with app.run_test(size=(100, 30)) as pilot:
            await pilot.press("4")
            await pilot.press("/")

            # These letters and digits must reach the Input, not the app.
            for character in "qr2":
                await pilot.press(character)
            await pilot.pause()
            search = app.query_one("#process-search")
            assert search.value == "qr2"
            assert app.query_one(TabbedContent).active == "processes"

            await pilot.press("escape")
            await pilot.pause()
            assert search.display is False
            assert search.value == ""
            assert app.query_one("#process-table", DataTable).row_count == 3
            assert str(app.query_one("#status", Static).render()).find("Search cleared") >= 0

    asyncio.run(scenario())


def test_sort_cycles_through_cpu_mem_pid_and_name(monkeypatch: pytest.MonkeyPatch) -> None:
    _snapshot(monkeypatch)

    async def scenario() -> None:
        app = VtopApp()
        async with app.run_test(size=(100, 30)) as pilot:
            await pilot.press("4")
            await pilot.pause()
            table = app.query_one("#process-table", DataTable)
            assert str(table.get_row_at(0)[0]) == "20"  # CPU default

            await pilot.press("s")
            await pilot.pause()
            assert str(table.get_row_at(0)[0]) == "20"  # still highest MEM
            summary = str(app.query_one("#process-summary", Static).render())
            assert "sorted by MEM" in summary

            await pilot.press("s")
            await pilot.pause()
            assert str(table.get_row_at(0)[0]) == "10"  # PID

            await pilot.press("s")
            await pilot.pause()
            assert str(table.get_row_at(0)[1]) == "alpha"  # NAME

            await pilot.press("s")
            await pilot.pause()
            assert str(table.get_row_at(0)[0]) == "20"  # wraps back to CPU

    asyncio.run(scenario())


def test_search_is_case_insensitive(monkeypatch: pytest.MonkeyPatch) -> None:
    _snapshot(monkeypatch)

    async def scenario() -> None:
        app = VtopApp(refresh_interval=0)
        async with app.run_test(size=(100, 30)) as pilot:
            await pilot.press("4")
            await pilot.press("/")
            for character in "WORKER":
                await pilot.press(character)
            await pilot.pause()

            table = app.query_one("#process-table", DataTable)
            assert table.row_count == 2
            names = {str(table.get_row_at(row)[1]) for row in range(table.row_count)}
            assert names == {"worker", "worker-helper"}

    asyncio.run(scenario())


def test_search_without_matches_reports_zero_results(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    _snapshot(monkeypatch)

    async def scenario() -> None:
        app = VtopApp(refresh_interval=0)
        async with app.run_test(size=(100, 30)) as pilot:
            await pilot.press("4")
            await pilot.press("/")
            for character in "does-not-exist":
                await pilot.press(character)
            await pilot.pause()

            table = app.query_one("#process-table", DataTable)
            assert table.row_count == 0
            summary = str(app.query_one("#process-summary", Static).render())
            assert "0 of 3 processes" in summary
            assert "filter: does-not-exist" in summary

    asyncio.run(scenario())


def test_sort_ties_fall_back_to_pid(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(
        process_view,
        "get_processes",
        lambda: (
            _process(30, "later", 5.0),
            _process(10, "earlier", 5.0),
        ),
    )

    async def scenario() -> None:
        app = VtopApp(refresh_interval=0)
        async with app.run_test(size=(100, 30)) as pilot:
            await pilot.press("4")
            await pilot.pause()

            table = app.query_one("#process-table", DataTable)
            assert str(table.get_row_at(0)[0]) == "10"
            assert str(table.get_row_at(1)[0]) == "30"

    asyncio.run(scenario())


def test_is_dangerous_flags_system_processes() -> None:
    assert ProcessView.is_dangerous(_process(1, "init", 0.0))
    assert ProcessView.is_dangerous(_process(50, "daemon", 0.0, username="root"))
    assert ProcessView.is_dangerous(_process(51, "service", 0.0, username="System"))
    assert not ProcessView.is_dangerous(_process(52, "application", 0.0, username="alice"))


def test_selection_is_dropped_when_the_process_disappears(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    _snapshot(monkeypatch)

    async def scenario() -> None:
        app = VtopApp(refresh_interval=0)
        async with app.run_test(size=(100, 30)) as pilot:
            await pilot.press("4")
            await pilot.pause()
            assert app.query_one(ProcessView).selected_pid() is not None

            monkeypatch.setattr(process_view, "get_processes", lambda: ())
            await pilot.press("r")
            await app.workers.wait_for_complete()
            await pilot.pause()

            view = app.query_one(ProcessView)
            assert view.selected_pid() is None
            assert view.selected_process() is None
            assert "No processes visible" in str(app.query_one("#process-summary", Static).render())

    asyncio.run(scenario())
