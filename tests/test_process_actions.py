"""Tests for signal delivery."""

from __future__ import annotations

import os
import signal
from types import SimpleNamespace

import psutil
import pytest

from vtop.core import process_actions
from vtop.core.process_actions import Signal, send_signal


def _fake_process(send_side_effect: object = None) -> SimpleNamespace:
    return SimpleNamespace(send_signal=send_side_effect or (lambda _sig: None))


def test_signal_enum_uses_system_signal_numbers() -> None:
    assert int(Signal.TERM) == signal.SIGTERM
    assert int(Signal.KILL) == signal.SIGKILL


def test_send_signal_uses_psutil_process(monkeypatch: pytest.MonkeyPatch) -> None:
    sent: list[int] = []
    process = _fake_process(lambda sig: sent.append(sig))
    monkeypatch.setattr(process_actions.psutil, "Process", lambda pid: process)

    result = send_signal(4242, Signal.TERM)

    assert sent == [signal.SIGTERM]
    assert result.success is True
    assert "SIGTERM" in result.message
    assert result.pid == 4242


def test_send_signal_refuses_to_signal_vtop_itself(monkeypatch: pytest.MonkeyPatch) -> None:
    def unexpected(_pid: int) -> None:
        raise AssertionError("psutil.Process must not be called for vtop itself")

    monkeypatch.setattr(process_actions.psutil, "Process", unexpected)

    result = send_signal(os.getpid(), Signal.KILL)

    assert result.success is False
    assert "itself" in result.message


def test_send_signal_rejects_invalid_pid() -> None:
    result = send_signal(0, Signal.TERM)

    assert result.success is False
    assert "Invalid PID" in result.message


def test_send_signal_reports_process_that_disappeared(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    def raise_gone(_sig: int) -> None:
        raise psutil.NoSuchProcess(pid=7)

    monkeypatch.setattr(process_actions.psutil, "Process", lambda pid: _fake_process(raise_gone))

    result = send_signal(7, Signal.TERM)

    assert result.success is False
    assert "no longer exists" in result.message


def test_send_signal_reports_permission_denied(monkeypatch: pytest.MonkeyPatch) -> None:
    def raise_denied(_sig: int) -> None:
        raise psutil.AccessDenied(pid=9)

    monkeypatch.setattr(process_actions.psutil, "Process", lambda pid: _fake_process(raise_denied))

    result = send_signal(9, Signal.KILL)

    assert result.success is False
    assert "Permission denied" in result.message


def test_send_signal_reports_unexpected_psutil_error(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    error = psutil.Error("boom")

    def raise_error(_sig: int) -> None:
        raise error

    monkeypatch.setattr(process_actions.psutil, "Process", lambda pid: _fake_process(raise_error))

    result = send_signal(11, Signal.TERM)

    assert result.success is False
    assert result.message == (str(error) or error.__class__.__name__)
