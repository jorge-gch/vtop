"""Integration tests for process inspection and signal actions."""

from __future__ import annotations

import asyncio

import pytest
from textual.widgets import Static

from vtop.app import VtopApp
from vtop.core.process_actions import ActionResult, Signal
from vtop.core.processes import ProcessDetails
from vtop.ui import process_screens, process_view
from vtop.ui.process_screens import ConfirmSignalScreen, ProcessDetailScreen

_DETAILS = ProcessDetails(
    pid=20,
    ppid=1,
    name="worker",
    username="alice",
    status="running",
    cpu_percent=60.0,
    memory_rss_bytes=4096,
    memory_percent=2.5,
    runtime_seconds=120.0,
    cmdline=("/usr/bin/worker", "--flag"),
    executable="/usr/bin/worker",
    num_threads=4,
    nice=0,
)


def _selected_process(username: str | None = "alice") -> object:
    return process_view.ProcessInfo(
        pid=20,
        name="worker",
        username=username,
        cpu_percent=60.0,
        memory_rss_bytes=4096,
        memory_percent=2.5,
        status="running",
        create_time=1000.0,
        runtime_seconds=120.0,
    )


@pytest.fixture
def snapshot(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(process_view, "get_processes", lambda: (_selected_process(),))
    monkeypatch.setattr(process_screens, "get_process_details", lambda pid: _DETAILS)


def test_inspect_opens_detail_screen(monkeypatch: pytest.MonkeyPatch, snapshot: None) -> None:
    async def scenario() -> None:
        app = VtopApp()
        async with app.run_test(size=(100, 30)) as pilot:
            await pilot.press("4")
            await pilot.press("i")
            await pilot.pause()
            assert isinstance(app.screen, ProcessDetailScreen)

            body = str(app.screen.query_one("#process-detail-body", Static).render())
            assert "worker" in body
            assert "/usr/bin/worker --flag" in body
            assert "4" in body  # threads

            await pilot.press("escape")
            await pilot.pause()
            assert not isinstance(app.screen, ProcessDetailScreen)

    asyncio.run(scenario())


def test_terminate_requires_confirmation_and_can_be_cancelled(
    monkeypatch: pytest.MonkeyPatch,
    snapshot: None,
) -> None:
    calls: list[tuple[int, Signal]] = []

    def fake_send(pid: int, sig: Signal) -> ActionResult:
        calls.append((pid, sig))
        return ActionResult(pid, sig, True, "sent")

    monkeypatch.setattr("vtop.app.send_signal", fake_send)

    async def scenario() -> None:
        app = VtopApp()
        async with app.run_test(size=(100, 30)) as pilot:
            await pilot.press("4")
            await pilot.press("t")
            await pilot.pause()
            assert isinstance(app.screen, ConfirmSignalScreen)
            body = str(app.screen.query_one("#confirm-body", Static).render())
            assert "SIGTERM" in body
            assert "worker" in body

            await pilot.press("n")
            await pilot.pause()
            assert not isinstance(app.screen, ConfirmSignalScreen)
            assert calls == []
            assert "Cancelled" in str(app.query_one("#status", Static).render())

    asyncio.run(scenario())


def test_kill_is_delivered_after_confirmation(
    monkeypatch: pytest.MonkeyPatch,
    snapshot: None,
) -> None:
    calls: list[tuple[int, Signal]] = []

    def fake_send(pid: int, sig: Signal) -> ActionResult:
        calls.append((pid, sig))
        return ActionResult(pid, sig, True, f"Sent SIG{sig.name} to PID {pid}")

    monkeypatch.setattr("vtop.app.send_signal", fake_send)

    async def scenario() -> None:
        app = VtopApp()
        async with app.run_test(size=(100, 30)) as pilot:
            await pilot.press("4")
            await pilot.press("k")
            await pilot.pause()
            body = str(app.screen.query_one("#confirm-body", Static).render())
            assert "SIGKILL" in body

            await pilot.press("y")
            await pilot.pause()
            assert calls == [(20, Signal.KILL)]
            assert "Sent SIGKILL to PID 20" in str(app.query_one("#status", Static).render())

    asyncio.run(scenario())


def test_privileged_process_shows_extra_warning(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    monkeypatch.setattr(
        process_view, "get_processes", lambda: (_selected_process(username="root"),)
    )

    async def scenario() -> None:
        app = VtopApp()
        async with app.run_test(size=(100, 30)) as pilot:
            await pilot.press("4")
            await pilot.press("t")
            await pilot.pause()
            body = str(app.screen.query_one("#confirm-body", Static).render())
            assert "Warning" in body

    asyncio.run(scenario())


def test_actions_report_when_no_process_is_selected(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    monkeypatch.setattr(process_view, "get_processes", lambda: ())

    async def scenario() -> None:
        app = VtopApp()
        async with app.run_test(size=(100, 30)) as pilot:
            await pilot.press("4")
            await pilot.press("i")
            await pilot.pause()
            assert not isinstance(app.screen, ProcessDetailScreen)
            assert "No process selected" in str(app.query_one("#status", Static).render())

    asyncio.run(scenario())


def test_quit_does_not_fire_while_confirmation_is_open(
    monkeypatch: pytest.MonkeyPatch,
    snapshot: None,
) -> None:
    async def scenario() -> None:
        app = VtopApp()
        async with app.run_test(size=(100, 30)) as pilot:
            await pilot.press("4")
            await pilot.press("t")
            await pilot.press("q")
            await pilot.pause()
            assert isinstance(app.screen, ConfirmSignalScreen)

    asyncio.run(scenario())


def test_terminate_is_delivered_after_confirmation(
    monkeypatch: pytest.MonkeyPatch,
    snapshot: None,
) -> None:
    calls: list[tuple[int, Signal]] = []

    def fake_send(pid: int, sig: Signal) -> ActionResult:
        calls.append((pid, sig))
        return ActionResult(pid, sig, True, f"Sent SIG{sig.name} to PID {pid}")

    monkeypatch.setattr("vtop.app.send_signal", fake_send)

    async def scenario() -> None:
        app = VtopApp(refresh_interval=0)
        async with app.run_test(size=(100, 30)) as pilot:
            await pilot.press("4")
            await pilot.press("t")
            await pilot.pause()
            assert isinstance(app.screen, ConfirmSignalScreen)

            await pilot.press("y")
            await pilot.pause()
            assert calls == [(20, Signal.TERM)]
            assert "Sent SIGTERM to PID 20" in str(app.query_one("#status", Static).render())

    asyncio.run(scenario())


def test_signal_failure_is_reported_to_the_user(
    monkeypatch: pytest.MonkeyPatch,
    snapshot: None,
) -> None:
    def denied(pid: int, sig: Signal) -> ActionResult:
        return ActionResult(pid, sig, False, f"Permission denied for PID {pid}")

    monkeypatch.setattr("vtop.app.send_signal", denied)

    async def scenario() -> None:
        app = VtopApp(refresh_interval=0)
        async with app.run_test(size=(100, 30)) as pilot:
            await pilot.press("4")
            await pilot.press("k")
            await pilot.pause()
            await pilot.press("y")
            await pilot.pause()

            status = str(app.query_one("#status", Static).render())
            assert "Permission denied for PID 20" in status

    asyncio.run(scenario())


def test_detail_screen_handles_missing_optional_fields(
    monkeypatch: pytest.MonkeyPatch,
    snapshot: None,
) -> None:
    empty_details = ProcessDetails(
        pid=20,
        ppid=None,
        name="worker",
        username=None,
        status="unknown",
        cpu_percent=0.0,
        memory_rss_bytes=0,
        memory_percent=0.0,
        runtime_seconds=None,
        cmdline=(),
        executable=None,
        num_threads=None,
        nice=None,
    )
    monkeypatch.setattr(process_screens, "get_process_details", lambda pid: empty_details)

    async def scenario() -> None:
        app = VtopApp(refresh_interval=0)
        async with app.run_test(size=(100, 30)) as pilot:
            await pilot.press("4")
            await pilot.press("i")
            await pilot.pause()

            body = str(app.screen.query_one("#process-detail-body", Static).render())
            assert "worker" in body
            assert "N/A" in body  # runtime
            assert "—" in body  # optional fields

    asyncio.run(scenario())
