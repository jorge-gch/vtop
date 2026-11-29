"""Tests for the network view."""

from __future__ import annotations

import asyncio

import pytest
from textual.widgets import DataTable, Static

from vtop.app import VtopApp
from vtop.core.network import NetworkConnection, NetworkInfo
from vtop.ui import network_view


def _connection(
    protocol: str,
    local_ip: str,
    local_port: int,
    *,
    remote_ip: str | None = None,
    remote_port: int | None = None,
    status: str = "LISTEN",
    pid: int | None = 10,
    process_name: str | None = "server",
) -> NetworkConnection:
    return NetworkConnection(
        protocol=protocol,
        family="IPv4",
        local_ip=local_ip,
        local_port=local_port,
        remote_ip=remote_ip,
        remote_port=remote_port,
        status=status,
        pid=pid,
        process_name=process_name,
    )


def test_network_view_renders_connections(monkeypatch: pytest.MonkeyPatch) -> None:
    connections = (
        _connection("tcp", "0.0.0.0", 22),
        _connection(
            "tcp",
            "192.168.1.10",
            50000,
            remote_ip="1.1.1.1",
            remote_port=443,
            status="ESTABLISHED",
            pid=20,
            process_name="browser",
        ),
        _connection(
            "udp",
            "::1",
            53,
            status="NONE",
            pid=None,
            process_name=None,
        ),
    )
    monkeypatch.setattr(
        network_view,
        "get_network_info",
        lambda: NetworkInfo(connections=connections),
    )

    async def scenario() -> None:
        app = VtopApp()
        async with app.run_test(size=(100, 30)) as pilot:
            await pilot.press("5")
            await pilot.pause()

            table = app.query_one("#network-table", DataTable)
            assert table.row_count == 3

            first_row = [str(cell) for cell in table.get_row_at(0)]
            assert first_row[0] == "TCP"
            assert first_row[1] == "0.0.0.0:22"
            assert first_row[2] == "—"
            assert first_row[3] == "LISTEN"

            udp_row = [str(cell) for cell in table.get_row_at(2)]
            assert udp_row[0] == "UDP"
            assert udp_row[1] == "[::1]:53"
            assert udp_row[3] == "—"
            assert udp_row[4] == "—"

            summary = str(app.query_one("#network-summary", Static).render())
            assert "3 connections" in summary
            assert "2 TCP" in summary
            assert "1 UDP" in summary
            assert "1 listening" in summary

    asyncio.run(scenario())


def test_network_view_reports_permission_error(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(
        network_view,
        "get_network_info",
        lambda: NetworkInfo((), "permission denied while reading network connections"),
    )

    async def scenario() -> None:
        app = VtopApp()
        async with app.run_test(size=(100, 30)) as pilot:
            await pilot.press("5")
            await pilot.pause()

            summary = str(app.query_one("#network-summary", Static).render())
            assert "permission denied" in summary
            assert app.query_one("#network-table", DataTable).row_count == 0

    asyncio.run(scenario())
