"""Tests for process collection."""

from __future__ import annotations

import os
from types import SimpleNamespace

import psutil
import pytest

from vtop.core import processes


def _fake_process(**info: object) -> SimpleNamespace:
    return SimpleNamespace(info=info)


def test_get_processes_maps_fields_and_sorts_by_pid(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    def fake_process_iter(attrs: object = None, ad_value: object = None) -> object:
        yield _fake_process(
            pid=200,
            name="worker",
            username="alice",
            cpu_percent=12.5,
            memory_info=SimpleNamespace(rss=2048),
            memory_percent=3.5,
            status="running",
            create_time=900.0,
        )
        yield _fake_process(
            pid=100,
            name="init",
            username="root",
            cpu_percent=0.5,
            memory_info=SimpleNamespace(rss=4096),
            memory_percent=1.5,
            status="sleeping",
            create_time=800.0,
        )

    monkeypatch.setattr(processes.psutil, "process_iter", fake_process_iter)
    monkeypatch.setattr(processes.time, "time", lambda: 1_000.0)

    result = processes.get_processes()

    assert [process.pid for process in result] == [100, 200]
    assert result[0].name == "init"
    assert result[0].username == "root"
    assert result[0].memory_rss_bytes == 4096
    assert result[0].memory_percent == 1.5
    assert result[0].status == "sleeping"
    assert result[0].runtime_seconds == pytest.approx(200.0)
    assert result[1].cpu_percent == 12.5
    assert result[1].runtime_seconds == pytest.approx(100.0)


def test_get_processes_uses_fallbacks_for_inaccessible_fields(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    def fake_process_iter(attrs: object = None, ad_value: object = None) -> object:
        yield _fake_process(pid=123)

    monkeypatch.setattr(processes.psutil, "process_iter", fake_process_iter)
    monkeypatch.setattr(processes.time, "time", lambda: 1_000.0)

    process = processes.get_processes()[0]

    assert process.name == "PID 123"
    assert process.username is None
    assert process.cpu_percent == 0.0
    assert process.memory_rss_bytes == 0
    assert process.memory_percent == 0.0
    assert process.status == "unknown"
    assert process.create_time is None
    assert process.runtime_seconds is None


def test_get_processes_skips_processes_that_disappear(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    def fake_process_iter(attrs: object = None, ad_value: object = None) -> object:
        yield _fake_process(pid=1, name="init", create_time=900.0)
        raise psutil.NoSuchProcess(pid=2)

    monkeypatch.setattr(processes.psutil, "process_iter", fake_process_iter)
    monkeypatch.setattr(processes.time, "time", lambda: 1_000.0)

    result = processes.get_processes()

    assert len(result) == 1
    assert result[0].pid == 1


def test_get_processes_handles_global_permission_error(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    def fake_process_iter(attrs: object = None, ad_value: object = None) -> object:
        raise psutil.AccessDenied(pid=1)

    monkeypatch.setattr(processes.psutil, "process_iter", fake_process_iter)

    assert processes.get_processes() == ()


def test_get_processes_against_real_system() -> None:
    result = processes.get_processes()

    assert result
    assert len({process.pid for process in result}) == len(result)
    assert any(process.pid == os.getpid() for process in result)
    assert all(process.pid > 0 for process in result)
    assert all(process.name for process in result)
    assert all(
        process.runtime_seconds is None or process.runtime_seconds >= 0 for process in result
    )


def test_get_process_details_maps_all_fields(monkeypatch: pytest.MonkeyPatch) -> None:
    data = {
        "pid": 55,
        "ppid": 1,
        "name": "worker",
        "username": "alice",
        "status": "running",
        "cpu_percent": 25.5,
        "memory_info": SimpleNamespace(rss=4096),
        "memory_percent": 2.5,
        "create_time": 900.0,
        "cmdline": ["/usr/bin/worker", "--flag"],
        "exe": "/usr/bin/worker",
        "num_threads": 4,
        "nice": 10,
    }
    monkeypatch.setattr(
        processes.psutil,
        "Process",
        lambda pid: SimpleNamespace(as_dict=lambda **_kwargs: data),
    )
    monkeypatch.setattr(processes.time, "time", lambda: 1_000.0)

    details = processes.get_process_details(55)

    assert details is not None
    assert details.pid == 55
    assert details.ppid == 1
    assert details.name == "worker"
    assert details.username == "alice"
    assert details.memory_rss_bytes == 4096
    assert details.runtime_seconds == pytest.approx(100.0)
    assert details.cmdline == ("/usr/bin/worker", "--flag")
    assert details.executable == "/usr/bin/worker"
    assert details.num_threads == 4
    assert details.nice == 10


def test_get_process_details_uses_fallbacks_for_inaccessible_fields(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    data = {"pid": 77}
    monkeypatch.setattr(
        processes.psutil,
        "Process",
        lambda pid: SimpleNamespace(as_dict=lambda **_kwargs: data),
    )
    monkeypatch.setattr(processes.time, "time", lambda: 1_000.0)

    details = processes.get_process_details(77)

    assert details is not None
    assert details.ppid is None
    assert details.name == "PID 77"
    assert details.username is None
    assert details.cmdline == ()
    assert details.runtime_seconds is None
    assert details.nice is None


def test_get_process_details_returns_none_for_missing_process(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    def raise_gone(**_kwargs: object) -> None:
        raise psutil.NoSuchProcess(pid=3)

    monkeypatch.setattr(
        processes.psutil,
        "Process",
        lambda pid: SimpleNamespace(as_dict=raise_gone),
    )

    assert processes.get_process_details(3) is None


def test_get_process_details_returns_none_on_denied_access(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    def raise_denied(**_kwargs: object) -> None:
        raise psutil.AccessDenied(pid=4)

    monkeypatch.setattr(
        processes.psutil,
        "Process",
        lambda pid: SimpleNamespace(as_dict=raise_denied),
    )

    assert processes.get_process_details(4) is None


def test_get_process_details_against_real_system() -> None:
    details = processes.get_process_details(os.getpid())

    assert details is not None
    assert details.pid == os.getpid()
    assert details.name
    assert details.runtime_seconds is not None
    assert details.runtime_seconds >= 0
    assert processes.get_process_details(2**31 - 1) is None
