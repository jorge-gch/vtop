"""Command-line entry point for vtop."""

from __future__ import annotations

import argparse
from collections.abc import Sequence

from vtop import __version__
from vtop.config import (
    DEFAULT_REFRESH_INTERVAL,
    MAX_REFRESH_INTERVAL,
    MIN_REFRESH_INTERVAL,
    clamp_refresh_interval,
)

_DESCRIPTION = "vtop (Vital Top) — interactive real-time system monitor for the terminal."


def _interval(value: str) -> float:
    """Parse a refresh interval in seconds for argparse."""
    try:
        seconds = float(value)
    except ValueError as exc:
        raise argparse.ArgumentTypeError(f"invalid interval: {value!r}") from exc
    if seconds < 0:
        raise argparse.ArgumentTypeError("interval must be zero or greater")
    return clamp_refresh_interval(seconds)


def build_parser() -> argparse.ArgumentParser:
    """Build the command-line argument parser."""
    parser = argparse.ArgumentParser(prog="vtop", description=_DESCRIPTION)
    parser.add_argument(
        "-V",
        "--version",
        action="version",
        version=f"%(prog)s {__version__}",
    )
    parser.add_argument(
        "-i",
        "--interval",
        type=_interval,
        default=DEFAULT_REFRESH_INTERVAL,
        metavar="SECONDS",
        help=(
            "automatic refresh interval for the active section "
            f"({MIN_REFRESH_INTERVAL:g}-{MAX_REFRESH_INTERVAL:g} seconds; "
            "0 disables auto-refresh, default: %(default)s)"
        ),
    )
    return parser


def main(argv: Sequence[str] | None = None) -> int:
    """Run the vtop command-line interface.

    Args:
        argv: Optional argument vector, mainly for tests. Defaults to
            ``sys.argv[1:]`` when omitted.

    Returns:
        Process exit status.
    """
    parser = build_parser()
    args = parser.parse_args(argv)

    # Imported lazily so --version and --help stay fast and do not require a
    # terminal-capable environment.
    from vtop.app import VtopApp

    VtopApp(refresh_interval=args.interval).run()
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
