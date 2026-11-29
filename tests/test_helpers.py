"""Tests for formatting helpers."""

from __future__ import annotations

import pytest

from vtop.utils.helpers import (
    format_bytes,
    format_duration,
    format_endpoint,
    format_frequency,
    format_percent,
    format_temperature,
    render_bar,
)


@pytest.mark.parametrize(
    ("value", "expected"),
    [
        (0, "0 B"),
        (512, "512 B"),
        (1024, "1.0 KiB"),
        (1536, "1.5 KiB"),
        (1024**3, "1.0 GiB"),
        (int(7.3 * 1024**3), "7.3 GiB"),
    ],
)
def test_format_bytes(value: int, expected: str) -> None:
    assert format_bytes(value) == expected


def test_format_bytes_clamps_negative_values() -> None:
    assert format_bytes(-1) == "0 B"


@pytest.mark.parametrize(
    ("seconds", "expected"),
    [
        (None, "N/A"),
        (0, "0s"),
        (45, "45s"),
        (90, "1m 30s"),
        (3_600, "1h 00m"),
        (3_661, "1h 01m"),
        (90_061, "1d 1h 1m"),
    ],
)
def test_format_duration(seconds: float | None, expected: str) -> None:
    assert format_duration(seconds) == expected


def test_format_percent() -> None:
    assert format_percent(12.34) == "12.3%"
    assert format_percent(None) == "N/A"


def test_format_frequency() -> None:
    assert format_frequency(800.0) == "800 MHz"
    assert format_frequency(3_240.0) == "3.24 GHz"
    assert format_frequency(None) == "N/A"


def test_format_temperature() -> None:
    assert format_temperature(62.04) == "62.0 °C"
    assert format_temperature(None) == "N/A"


def test_render_bar() -> None:
    assert render_bar(0, width=4) == "░░░░"
    assert render_bar(50, width=4) == "██░░"
    assert render_bar(100, width=4) == "████"
    assert render_bar(None, width=4) == "░░░░"
    assert render_bar(50, width=0) == ""


def test_format_endpoint() -> None:
    assert format_endpoint("127.0.0.1", 80) == "127.0.0.1:80"
    assert format_endpoint("::1", 443) == "[::1]:443"
    assert format_endpoint(None, 80) == "—"
    assert format_endpoint("127.0.0.1", None) == "—"
