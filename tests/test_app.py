"""Tests for the Textual application shell and navigation."""

from __future__ import annotations

import asyncio

from textual.widgets import Footer, Header, Static, TabbedContent

from vtop.app import VtopApp
from vtop.ui.help import HelpScreen


def test_app_composes_navigation_and_sections() -> None:
    async def scenario() -> None:
        app = VtopApp()
        async with app.run_test() as pilot:
            assert app.query_one(Header)
            assert app.query_one(Footer)
            tabs = app.query_one(TabbedContent)
            assert tabs.active == "dashboard"
            assert len(tabs.query("TabPane")) == 5
            assert "Dashboard" in str(app.query_one("#status", Static).render())
            await pilot.pause()

    asyncio.run(scenario())


def test_number_keys_switch_sections() -> None:
    async def scenario() -> None:
        app = VtopApp()
        async with app.run_test() as pilot:
            await pilot.press("2")
            await pilot.pause()
            assert app.query_one(TabbedContent).active == "cpu"
            assert "CPU" in str(app.query_one("#status", Static).render())

            await pilot.press("5")
            await pilot.pause()
            assert app.query_one(TabbedContent).active == "network"

            active_tab = next(
                tab for tab in app.query_one(TabbedContent).query("Tab") if tab.has_class("-active")
            )
            assert str(active_tab.label) == "5 Network"

    asyncio.run(scenario())


def test_refresh_updates_status() -> None:
    async def scenario() -> None:
        app = VtopApp()
        async with app.run_test() as pilot:
            await pilot.press("r")
            await pilot.pause()
            assert "Refreshed" in str(app.query_one("#status", Static).render())

    asyncio.run(scenario())


def test_help_opens_and_closes() -> None:
    async def scenario() -> None:
        app = VtopApp()
        async with app.run_test() as pilot:
            await pilot.press("f1")
            await pilot.pause()
            assert isinstance(app.screen, HelpScreen)
            help_text = app.screen.query_one("#help-text", Static)
            assert "Keyboard shortcuts" in str(help_text.render())

            await pilot.press("escape")
            await pilot.pause()
            assert not isinstance(app.screen, HelpScreen)

            await pilot.press("f1")
            await pilot.pause()
            await pilot.press("q")
            await pilot.pause()
            assert not isinstance(app.screen, HelpScreen)

    asyncio.run(scenario())


def test_app_quits_with_q() -> None:
    async def scenario() -> None:
        app = VtopApp()
        async with app.run_test() as pilot:
            await pilot.press("q")

        assert app.return_code == 0

    asyncio.run(scenario())
