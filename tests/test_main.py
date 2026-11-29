"""Smoke tests for the package metadata and command-line entry point."""

from __future__ import annotations

import re

import pytest

import vtop
from vtop.main import main


def test_package_exposes_a_semantic_version() -> None:
    assert re.fullmatch(r"\d+\.\d+\.\d+", vtop.__version__)


def test_main_launches_the_app(monkeypatch: pytest.MonkeyPatch) -> None:
    launched: list[bool] = []

    class FakeApp:
        def run(self) -> None:
            launched.append(True)

    monkeypatch.setattr("vtop.app.VtopApp", FakeApp)

    assert main([]) == 0
    assert launched == [True]


def test_version_flag_exits_successfully(capsys: pytest.CaptureFixture[str]) -> None:
    with pytest.raises(SystemExit) as exc_info:
        main(["--version"])

    assert exc_info.value.code == 0
    assert f"vtop {vtop.__version__}" in capsys.readouterr().out
