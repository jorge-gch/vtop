"""Tests for CPU monitoring."""

from __future__ import annotations

from types import SimpleNamespace

import psutil
import pytest

from vtop.core import cpu


def test_get_cpu_info_aggregates_per_core_usage(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(
        cpu.psutil,
        "cpu_percent",
        lambda interval=None, percpu=False: [10.0, 20.0, 30.0, 40.0],
    )
    monkeypatch.setattr(
        cpu.psutil,
        "cpu_count",
        lambda logical=True: 4 if logical else 2,
    )
    monkeypatch.setattr(cpu.psutil, "cpu_freq", lambda percpu=False: None)
    monkeypatch.setattr(cpu.psutil, "sensors_temperatures", lambda: {})

    info = cpu.get_cpu_info()

    assert info.total_percent == pytest.approx(25.0)
    assert info.per_core_percent == (10.0, 20.0, 30.0, 40.0)
    assert info.physical_cores == 2
    assert info.logical_cores == 4
    assert info.frequency is None
    assert info.temperature is None


def test_get_cpu_info_clamps_invalid_percentages(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(
        cpu.psutil,
        "cpu_percent",
        lambda interval=None, percpu=False: [-5.0, 150.0],
    )
    monkeypatch.setattr(cpu.psutil, "cpu_count", lambda logical=True: 2)
    monkeypatch.setattr(cpu.psutil, "cpu_freq", lambda percpu=False: None)
    monkeypatch.setattr(cpu.psutil, "sensors_temperatures", lambda: {})

    info = cpu.get_cpu_info()

    assert info.per_core_percent == (0.0, 100.0)
    assert info.total_percent == pytest.approx(50.0)


def test_get_cpu_info_reads_frequency(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(cpu.psutil, "cpu_percent", lambda interval=None, percpu=False: [1.0])
    monkeypatch.setattr(cpu.psutil, "cpu_count", lambda logical=True: 1)
    monkeypatch.setattr(
        cpu.psutil,
        "cpu_freq",
        lambda percpu=False: SimpleNamespace(current=2400.0, min=800.0, max=3200.0),
    )
    monkeypatch.setattr(cpu.psutil, "sensors_temperatures", lambda: {})

    frequency = cpu.get_cpu_info().frequency

    assert frequency is not None
    assert frequency.current_mhz == 2400.0
    assert frequency.min_mhz == 800.0
    assert frequency.max_mhz == 3200.0


def test_get_cpu_info_prefers_package_temperature(monkeypatch: pytest.MonkeyPatch) -> None:
    sensors = {
        "coretemp": [
            SimpleNamespace(label="Core 0", current=41.0, high=80.0, critical=100.0),
            SimpleNamespace(label="Package id 0", current=45.0, high=85.0, critical=105.0),
        ]
    }
    monkeypatch.setattr(cpu.psutil, "cpu_percent", lambda interval=None, percpu=False: [1.0])
    monkeypatch.setattr(cpu.psutil, "cpu_count", lambda logical=True: 1)
    monkeypatch.setattr(cpu.psutil, "cpu_freq", lambda percpu=False: None)
    monkeypatch.setattr(cpu.psutil, "sensors_temperatures", lambda: sensors)

    temperature = cpu.get_cpu_info().temperature

    assert temperature is not None
    assert temperature.current_celsius == 45.0
    assert temperature.high_celsius == 85.0
    assert temperature.critical_celsius == 105.0
    assert temperature.label == "Package id 0"


def test_get_cpu_info_degrades_without_hardware_sensors(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    def unavailable() -> dict[str, list[SimpleNamespace]]:
        raise AttributeError("sensors not available")

    monkeypatch.setattr(cpu.psutil, "cpu_percent", lambda interval=None, percpu=False: [1.0])
    monkeypatch.setattr(cpu.psutil, "cpu_count", lambda logical=True: 1)
    monkeypatch.setattr(cpu.psutil, "cpu_freq", lambda percpu=False: None)
    monkeypatch.setattr(cpu.psutil, "sensors_temperatures", unavailable)

    info = cpu.get_cpu_info()

    assert info.temperature is None
    assert info.frequency is None


def test_get_cpu_info_handles_usage_error(monkeypatch: pytest.MonkeyPatch) -> None:
    def raise_error(interval: float | None = None, percpu: bool = False) -> list[float]:
        raise psutil.Error("cannot read CPU times")

    monkeypatch.setattr(cpu.psutil, "cpu_percent", raise_error)
    monkeypatch.setattr(cpu.psutil, "cpu_count", lambda logical=True: None)
    monkeypatch.setattr(cpu.psutil, "cpu_freq", lambda percpu=False: None)
    monkeypatch.setattr(cpu.psutil, "sensors_temperatures", lambda: {})

    info = cpu.get_cpu_info()

    assert info.total_percent == 0.0
    assert info.per_core_percent == ()
    assert info.logical_cores == 1


def test_cpu_history_keeps_only_latest_samples() -> None:
    history = cpu.CpuHistory(maxlen=3)

    for value in (10.0, 20.0, -5.0, 120.0):
        history.append(value)

    assert len(history) == 3
    assert history.samples == (20.0, 0.0, 100.0)


def test_cpu_history_rejects_invalid_size() -> None:
    with pytest.raises(ValueError, match="at least 1"):
        cpu.CpuHistory(maxlen=0)


def test_get_cpu_info_against_real_system() -> None:
    info = cpu.get_cpu_info()

    assert info.logical_cores > 0
    assert len(info.per_core_percent) == info.logical_cores
    assert 0.0 <= info.total_percent <= 100.0
    assert all(0.0 <= value <= 100.0 for value in info.per_core_percent)
    assert info.physical_cores is None or info.physical_cores > 0
    if info.frequency is not None:
        assert info.frequency.current_mhz is None or info.frequency.current_mhz > 0
    if info.temperature is not None:
        assert info.temperature.current_celsius > 0
