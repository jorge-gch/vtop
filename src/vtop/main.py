"""Command-line entry point for vtop."""

from __future__ import annotations

import argparse
from collections.abc import Sequence

from vtop import __version__

_DESCRIPTION = "vtop (Vital Top) — interactive real-time system monitor for the terminal."


def build_parser() -> argparse.ArgumentParser:
    """Build the command-line argument parser."""
    parser = argparse.ArgumentParser(prog="vtop", description=_DESCRIPTION)
    parser.add_argument(
        "-V",
        "--version",
        action="version",
        version=f"%(prog)s {__version__}",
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
    parser.parse_args(argv)

    # Imported lazily so --version and --help stay fast and do not require a
    # terminal-capable environment.
    from vtop.app import VtopApp

    VtopApp().run()
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
