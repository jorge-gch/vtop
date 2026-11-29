"""Formatting helpers shared by the user interface."""

from __future__ import annotations

_BYTE_UNITS = ("B", "KiB", "MiB", "GiB", "TiB", "PiB")


def format_bytes(value: int | float, precision: int = 1) -> str:
    """Format a byte count using binary units."""
    size = float(max(0, value))
    for unit in _BYTE_UNITS:
        if size < 1024 or unit == _BYTE_UNITS[-1]:
            if unit == "B":
                return f"{size:.0f} B"
            return f"{size:.{precision}f} {unit}"
        size /= 1024

    return f"{size:.{precision}f} PiB"


def format_duration(seconds: float | None) -> str:
    """Format a duration in seconds using the most useful two units."""
    if seconds is None:
        return "N/A"

    total = int(max(0.0, seconds))
    days, remainder = divmod(total, 86_400)
    hours, remainder = divmod(remainder, 3_600)
    minutes, secs = divmod(remainder, 60)

    if days:
        return f"{days}d {hours}h {minutes}m"
    if hours:
        return f"{hours}h {minutes:02d}m"
    if minutes:
        return f"{minutes}m {secs:02d}s"
    return f"{secs}s"


def format_percent(value: float | None, precision: int = 1) -> str:
    """Format a percentage value."""
    if value is None:
        return "N/A"
    return f"{value:.{precision}f}%"


def format_frequency(mhz: float | None) -> str:
    """Format a frequency expressed in MHz."""
    if mhz is None:
        return "N/A"
    if mhz >= 1_000:
        return f"{mhz / 1_000:.2f} GHz"
    return f"{mhz:.0f} MHz"


def format_temperature(celsius: float | None) -> str:
    """Format a temperature expressed in Celsius."""
    if celsius is None:
        return "N/A"
    return f"{celsius:.1f} °C"


def render_bar(percent: float | None, width: int = 16) -> str:
    """Render a textual usage bar using Unicode blocks."""
    if width <= 0:
        return ""

    value = 0.0 if percent is None else max(0.0, min(100.0, percent))
    filled = round(value / 100 * width)
    return "█" * filled + "░" * (width - filled)


def format_endpoint(ip: str | None, port: int | None) -> str:
    """Format an IP address and port, bracketing IPv6 addresses."""
    if ip is None or port is None:
        return "—"

    host = f"[{ip}]" if ":" in ip else ip
    return f"{host}:{port}"
