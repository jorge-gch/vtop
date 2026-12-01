"""Application configuration and constants.

These values tune collection and refresh behaviour. The defaults favour a
responsive monitor on low-power machines: a slow refresh interval, lazy
collection per section and a bounded number of rendered rows.
"""

from __future__ import annotations

DEFAULT_REFRESH_INTERVAL = 2.0
"""Seconds between automatic refreshes of the active section."""

MIN_REFRESH_INTERVAL = 0.5
"""Fastest interval accepted by the command-line interface."""

MAX_REFRESH_INTERVAL = 30.0
"""Slowest interval accepted by the command-line interface."""

MAX_PROCESS_ROWS = 500
"""Maximum number of process rows painted per refresh."""

MAX_CONNECTION_ROWS = 500
"""Maximum number of network rows painted per refresh."""


def clamp_refresh_interval(value: float) -> float:
    """Clamp an interval to the supported range.

    A value of zero (or lower) disables automatic refreshing entirely, which
    is useful on very constrained systems or while debugging.
    """
    if value <= 0:
        return 0.0
    return max(MIN_REFRESH_INTERVAL, min(MAX_REFRESH_INTERVAL, float(value)))
