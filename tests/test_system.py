"""Tests for general system information collection."""

from __future__ import annotations

from datetime import datetime

import psutil
import pytest

from vtop.core import system


def test_get_distribution_reads_os_release(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(
        system.platform,
        "freedesktop_os_release",
        lambda: {
            "NAME": "Test Linux",
            "VERSION_ID": "42",
            "PRETTY_NAME": "Test Linux 42",
        },
    )

    distribution = system.get_distribution()

    assert distribution.name == "Test Linux"
    assert distribution.version == "42"
    assert distribution.pretty_name == "Test Linux 42"


def test_get_distribution_falls_back_without_os_release(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    def raise_os_error() -> dict[str, str]:
        raise OSError("/etc/os-release not found")

    monkeypatch.setattr(system.platform, "freedesktop_os_release", raise_os_error)
    monkeypatch.setattr(system.platform, "system", lambda: "Linux")

    distribution = system.get_distribution()

    assert distribution.name == "Linux"
    assert distribution.version == ""
    assert distribution.pretty_name == "Linux"


def test_get_system_info_computes_uptime(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(system.psutil, "boot_time", lambda: 900.0)
    monkeypatch.setattr(system.time, "time", lambda: 1_000.0)
    monkeypatch.setattr(system.platform, "node", lambda: "test-host")
    monkeypatch.setattr(system.platform, "release", lambda: "6.1.0-test")
    monkeypatch.setattr(system.platform, "machine", lambda: "x86_64")
    monkeypatch.setattr(system.psutil, "getloadavg", lambda: (0.5, 1.0, 1.5))
    monkeypatch.setattr(system.psutil, "pids", lambda: [1, 2, 3])

    info = system.get_system_info()

    assert info.hostname == "test-host"
    assert info.kernel == "6.1.0-test"
    assert info.architecture == "x86_64"
    assert info.boot_time == datetime.fromtimestamp(900.0).astimezone()
    assert info.uptime_seconds == pytest.approx(100.0)
    assert info.load_average == (0.5, 1.0, 1.5)
    assert info.process_count == 3


def test_get_system_info_degrades_gracefully(monkeypatch: pytest.MonkeyPatch) -> None:
    def raise_psutil_error() -> float:
        raise psutil.Error("not available")

    monkeypatch.setattr(system.psutil, "boot_time", raise_psutil_error)
    monkeypatch.setattr(system.psutil, "getloadavg", raise_psutil_error)
    monkeypatch.setattr(system.psutil, "pids", raise_psutil_error)

    info = system.get_system_info()

    assert info.boot_time is None
    assert info.uptime_seconds is None
    assert info.load_average is None
    assert info.process_count is None


def test_get_system_info_against_real_system() -> None:
    info = system.get_system_info()

    assert info.hostname
    assert info.distribution.name
    assert info.kernel
    assert info.architecture
    assert info.process_count is not None and info.process_count > 0
    assert info.uptime_seconds is not None and info.uptime_seconds >= 0
    assert info.load_average is not None and len(info.load_average) == 3
