"""Network connections and open ports monitoring.

Collects TCP/UDP sockets through ``psutil.net_connections``. Reading all
connections may be restricted by the operating system; in that case the
snapshot carries an error message instead of raising to the caller.
"""

from __future__ import annotations

import socket
from dataclasses import dataclass
from typing import Any

import psutil

__all__ = ["NetworkConnection", "NetworkInfo", "get_network_info"]


@dataclass(frozen=True, slots=True)
class NetworkConnection:
    """Immutable snapshot of one TCP/UDP socket."""

    protocol: str
    family: str
    local_ip: str
    local_port: int
    remote_ip: str | None
    remote_port: int | None
    status: str
    pid: int | None
    process_name: str | None


@dataclass(frozen=True, slots=True)
class NetworkInfo:
    """Snapshot of network connections plus an optional collection error."""

    connections: tuple[NetworkConnection, ...]
    error: str | None = None


def _protocol_name(socket_type: Any) -> str:
    if socket_type == socket.SOCK_STREAM:
        return "tcp"
    if socket_type == socket.SOCK_DGRAM:
        return "udp"
    return "unknown"


def _family_name(family: Any) -> str:
    if family == socket.AF_INET:
        return "IPv4"
    if family == socket.AF_INET6:
        return "IPv6"
    return str(family)


def _split_address(address: Any) -> tuple[str, int] | None:
    """Return (ip, port) from a psutil address tuple, or None when empty."""
    if not address or len(address) < 2:
        return None

    return str(address[0]), int(address[1])


def _process_name(pid: int, cache: dict[int, str | None]) -> str | None:
    """Resolve a PID to a process name, caching the result."""
    if pid not in cache:
        try:
            cache[pid] = psutil.Process(pid).name()
        except (OSError, psutil.Error):
            cache[pid] = None

    return cache[pid]


def _build_connection(
    connection: Any,
    process_names: dict[int, str | None],
) -> NetworkConnection | None:
    local = _split_address(connection.laddr)
    if local is None:
        return None

    remote = _split_address(connection.raddr)
    pid = connection.pid
    process_name = _process_name(pid, process_names) if pid is not None else None

    return NetworkConnection(
        protocol=_protocol_name(connection.type),
        family=_family_name(connection.family),
        local_ip=local[0],
        local_port=local[1],
        remote_ip=remote[0] if remote is not None else None,
        remote_port=remote[1] if remote is not None else None,
        status=str(connection.status or "NONE"),
        pid=pid,
        process_name=process_name,
    )


def get_network_info() -> NetworkInfo:
    """Collect and return a snapshot of TCP/UDP connections.

    When the operating system denies access, the result has no connections
    and a descriptive ``error`` instead of raising an exception.
    """
    try:
        raw_connections = psutil.net_connections(kind="inet")
    except psutil.AccessDenied:
        return NetworkInfo((), "permission denied while reading network connections")
    except (OSError, psutil.Error) as exc:
        return NetworkInfo((), str(exc) or exc.__class__.__name__)

    process_names: dict[int, str | None] = {}
    connections: list[NetworkConnection] = []

    for raw_connection in raw_connections:
        try:
            connection = _build_connection(raw_connection, process_names)
        except (AttributeError, TypeError, ValueError):
            continue

        if connection is not None:
            connections.append(connection)

    connections.sort(
        key=lambda item: (
            item.protocol,
            item.local_port,
            item.local_ip,
            item.remote_ip or "",
            item.remote_port or 0,
            item.pid or 0,
        )
    )

    return NetworkInfo(tuple(connections))
