"""Cross-module tests for permission errors and degraded collection."""

from __future__ import annotations

import psutil
import pytest

from vtop.core import cpu, memory, network, processes, system


def _deny(*args: object, **kwargs: object) -> None:
    raise psutil.AccessDenied(pid=1)


def test_collectors_degrade_when_permission_is_denied(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    for name in (
        "boot_time",
        "getloadavg",
        "pids",
        "cpu_percent",
        "cpu_count",
        "cpu_freq",
        "sensors_temperatures",
        "virtual_memory",
        "swap_memory",
        "net_connections",
        "process_iter",
    ):
        monkeypatch.setattr(psutil, name, _deny)

    def deny_os_release() -> dict[str, str]:
        raise PermissionError("cannot read /etc/os-release")

    monkeypatch.setattr(system.platform, "freedesktop_os_release", deny_os_release)

    system_info = system.get_system_info()
    assert system_info.boot_time is None
    assert system_info.uptime_seconds is None
    assert system_info.load_average is None
    assert system_info.process_count is None
    assert system_info.distribution.name

    cpu_info = cpu.get_cpu_info()
    assert cpu_info.total_percent == 0.0
    assert cpu_info.per_core_percent == ()
    assert cpu_info.frequency is None
    assert cpu_info.temperature is None
    assert cpu_info.logical_cores == 1

    memory_info = memory.get_memory_info()
    assert memory_info.ram is None
    assert memory_info.swap is None

    assert processes.get_processes() == ()

    network_info = network.get_network_info()
    assert network_info.connections == ()
    assert network_info.error is not None
