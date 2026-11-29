"""Tests for network connection collection."""

from __future__ import annotations

import socket
from types import SimpleNamespace

import psutil
import pytest

from vtop.core import network


def _connection(
    *,
    socket_type: int = socket.SOCK_STREAM,
    family: int = socket.AF_INET,
    laddr: tuple[object, ...] = ("127.0.0.1", 8080),
    raddr: tuple[object, ...] = (),
    status: str = "LISTEN",
    pid: int | None = 10,
) -> SimpleNamespace:
    return SimpleNamespace(
        type=socket_type,
        family=family,
        laddr=laddr,
        raddr=raddr,
        status=status,
        pid=pid,
    )


class _FakeProcess:
    def __init__(self, pid: int) -> None:
        self.pid = pid

    def name(self) -> str:
        if self.pid == 404:
            raise psutil.NoSuchProcess(pid=self.pid)
        return f"process-{self.pid}"


def test_get_network_info_maps_tcp_and_udp(monkeypatch: pytest.MonkeyPatch) -> None:
    raw = [
        _connection(
            laddr=("0.0.0.0", 22),
            status="LISTEN",
            pid=10,
        ),
        _connection(
            socket_type=socket.SOCK_DGRAM,
            family=socket.AF_INET6,
            laddr=("::1", 53, 0, 0),
            status="NONE",
            pid=20,
        ),
        _connection(
            laddr=("192.168.1.10", 50000),
            raddr=("1.1.1.1", 443),
            status="ESTABLISHED",
            pid=30,
        ),
    ]
    monkeypatch.setattr(network.psutil, "net_connections", lambda kind: raw)
    monkeypatch.setattr(network.psutil, "Process", _FakeProcess)

    info = network.get_network_info()

    assert info.error is None
    assert len(info.connections) == 3

    tcp = next(item for item in info.connections if item.local_port == 22)
    assert tcp.protocol == "tcp"
    assert tcp.family == "IPv4"
    assert tcp.local_ip == "0.0.0.0"
    assert tcp.remote_ip is None
    assert tcp.remote_port is None
    assert tcp.status == "LISTEN"
    assert tcp.pid == 10
    assert tcp.process_name == "process-10"

    udp = next(item for item in info.connections if item.local_port == 53)
    assert udp.protocol == "udp"
    assert udp.family == "IPv6"
    assert udp.local_ip == "::1"

    established = next(item for item in info.connections if item.local_port == 50000)
    assert established.remote_ip == "1.1.1.1"
    assert established.remote_port == 443
    assert established.status == "ESTABLISHED"


def test_get_network_info_skips_sockets_without_local_address(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    monkeypatch.setattr(
        network.psutil,
        "net_connections",
        lambda kind: [_connection(laddr=())],
    )

    assert network.get_network_info().connections == ()


def test_get_network_info_skips_malformed_connections(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    raw = [
        _connection(laddr=("127.0.0.1", "not-a-port")),
        _connection(laddr=("127.0.0.1", 8080)),
    ]
    monkeypatch.setattr(network.psutil, "net_connections", lambda kind: raw)
    monkeypatch.setattr(network.psutil, "Process", _FakeProcess)

    info = network.get_network_info()

    assert info.error is None
    assert len(info.connections) == 1
    assert info.connections[0].local_port == 8080


def test_get_network_info_handles_missing_process_name(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    monkeypatch.setattr(
        network.psutil,
        "net_connections",
        lambda kind: [_connection(pid=404)],
    )
    monkeypatch.setattr(network.psutil, "Process", _FakeProcess)

    connection = network.get_network_info().connections[0]

    assert connection.pid == 404
    assert connection.process_name is None


def test_get_network_info_reports_permission_denied(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    def denied(kind: str) -> list[SimpleNamespace]:
        raise psutil.AccessDenied(pid=1)

    monkeypatch.setattr(network.psutil, "net_connections", denied)

    info = network.get_network_info()

    assert info.connections == ()
    assert info.error == "permission denied while reading network connections"


def test_get_network_info_reports_generic_error(monkeypatch: pytest.MonkeyPatch) -> None:
    def fail(kind: str) -> list[SimpleNamespace]:
        raise OSError("network subsystem unavailable")

    monkeypatch.setattr(network.psutil, "net_connections", fail)

    info = network.get_network_info()

    assert info.connections == ()
    assert info.error == "network subsystem unavailable"


def test_get_network_info_against_real_system() -> None:
    info = network.get_network_info()

    assert info.error is None or isinstance(info.error, str)
    for connection in info.connections:
        assert connection.protocol in {"tcp", "udp", "unknown"}
        assert connection.family in {"IPv4", "IPv6"}
        assert connection.local_ip
        assert connection.local_port >= 0
        assert connection.pid is None or connection.pid >= 0
