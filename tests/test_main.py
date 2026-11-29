"""Smoke tests for the package metadata and command-line entry point."""

from __future__ import annotations

import re

import pytest

import vtop
from vtop.main import main


def test_package_exposes_a_semantic_version() -> None:
    assert re.fullmatch(r"\d+\.\d+\.\d+", vtop.__version__)


def test_main_prints_banner(capsys: pytest.CaptureFixture[str]) -> None:
    assert main([]) == 0
    assert f"vtop {vtop.__version__}" in capsys.readouterr().out


def test_version_flag_exits_successfully(capsys: pytest.CaptureFixture[str]) -> None:
    with pytest.raises(SystemExit) as exc_info:
        main(["--version"])

    assert exc_info.value.code == 0
    assert f"vtop {vtop.__version__}" in capsys.readouterr().out
