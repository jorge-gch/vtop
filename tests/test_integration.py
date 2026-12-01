"""End-to-end integration tests using the real system and the real UI.

These tests intentionally do not mock the collectors: they check that the
engine, the application and the terminal views work together against the
machine running the suite.
"""

from __future__ import annotations

import asyncio
import os

from textual.widgets import DataTable, Input, Static, TabbedContent

from vtop.app import VtopApp
from vtop.ui.help import HelpScreen


def _text(app: VtopApp, selector: str) -> str:
    return str(app.query_one(selector, Static).render())


def test_full_navigation_against_the_real_system() -> None:
    async def scenario() -> None:
        app = VtopApp(refresh_interval=0)
        async with app.run_test(size=(120, 34)) as pilot:
            await pilot.pause()
            assert "Loading..." not in _text(app, "#system-details")
            assert _text(app, "#cpu-details")

            await pilot.press("2")
            await pilot.pause()
            assert "Usage" in _text(app, "#cpu-summary")
            cores = _text(app, "#cpu-cores")
            assert "Core 0" in cores or "No per-core data" in cores

            await pilot.press("3")
            await pilot.pause()
            ram = _text(app, "#memory-ram-details")
            assert "Total" in ram or "unavailable" in ram

            await pilot.press("4")
            await pilot.pause()
            table = app.query_one("#process-table", DataTable)
            assert table.row_count > 0
            assert "sorted by CPU" in _text(app, "#process-summary")

            # Filter by the PID of this very test process.
            await pilot.press("/")
            for character in str(os.getpid()):
                await pilot.press(character)
            await pilot.pause()
            assert table.row_count >= 1
            assert f"filter: {os.getpid()}" in _text(app, "#process-summary")

            await pilot.press("escape")
            await pilot.pause()
            assert table.row_count > 0
            assert "Search cleared" in _text(app, "#status")

            await pilot.press("5")
            await pilot.pause()
            network_summary = _text(app, "#network-summary")
            assert network_summary.strip()
            assert "connections" in network_summary or "permission denied" in network_summary

            # The search shortcut must jump to the process section from anywhere.
            await pilot.press("/")
            await pilot.pause()
            assert app.query_one(TabbedContent).active == "processes"
            assert app.query_one("#process-search", Input).display is True
            await pilot.press("escape")
            await pilot.pause()

            await pilot.press("f1")
            await pilot.pause()
            assert isinstance(app.screen, HelpScreen)
            await pilot.press("escape")
            await pilot.pause()
            assert not isinstance(app.screen, HelpScreen)

            await pilot.press("q")

        assert app.return_code == 0

    asyncio.run(scenario())


def test_sections_keep_working_after_switching_back_and_forth() -> None:
    async def scenario() -> None:
        app = VtopApp(refresh_interval=0)
        async with app.run_test(size=(120, 34)) as pilot:
            await pilot.pause()

            for _ in range(2):
                for key in ("2", "3", "4", "5", "1"):
                    await pilot.press(key)
                    await pilot.pause()

            # Back on the dashboard, data is still rendered and consistent.
            assert "Loading..." not in _text(app, "#system-details")
            assert _text(app, "#ram-details")

            await pilot.press("4")
            await pilot.pause()
            first = app.query_one("#process-table", DataTable).row_count

            await pilot.press("1")
            await pilot.pause()
            await pilot.press("4")
            await pilot.pause()
            assert app.query_one("#process-table", DataTable).row_count == first

    asyncio.run(scenario())
