"""Smoke tests for the package metadata and command-line entry point."""

from __future__ import annotations

import re

import pytest

import vtop
from vtop.main import main


def test_package_exposes_a_semantic_version() -> None:
    assert re.fullmatch(r"\d+\.\d+\.\d+", vtop.__version__)


def test_main_launches_the_app(monkeypatch: pytest.MonkeyPatch) -> None:
    launched: list[float] = []

    class FakeApp:
        def __init__(self, refresh_interval: float) -> None:
            launched.append(refresh_interval)

        def run(self) -> None:
            pass

    monkeypatch.setattr("vtop.app.VtopApp", FakeApp)

    assert main([]) == 0
    assert launched == [2.0]


def test_main_passes_the_refresh_interval(monkeypatch: pytest.MonkeyPatch) -> None:
    launched: list[float] = []

    class FakeApp:
        def __init__(self, refresh_interval: float) -> None:
            launched.append(refresh_interval)

        def run(self) -> None:
            pass

    monkeypatch.setattr("vtop.app.VtopApp", FakeApp)

    assert main(["--interval", "5"]) == 0
    assert launched == [5.0]


def test_interval_is_clamped_and_zero_disables_refresh(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    launched: list[float] = []

    class FakeApp:
        def __init__(self, refresh_interval: float) -> None:
            launched.append(refresh_interval)

        def run(self) -> None:
            pass

    monkeypatch.setattr("vtop.app.VtopApp", FakeApp)

    assert main(["--interval", "0.01"]) == 0
    assert main(["--interval", "120"]) == 0
    assert main(["--interval", "0"]) == 0
    assert launched == [0.5, 30.0, 0.0]


def test_negative_interval_is_rejected() -> None:
    with pytest.raises(SystemExit) as exc_info:
        main(["--interval", "-1"])

    assert exc_info.value.code == 2


def test_version_flag_exits_successfully(capsys: pytest.CaptureFixture[str]) -> None:
    with pytest.raises(SystemExit) as exc_info:
        main(["--version"])

    assert exc_info.value.code == 0
    assert f"vtop {vtop.__version__}" in capsys.readouterr().out
