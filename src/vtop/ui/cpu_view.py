"""CPU section with live usage, per-core load and history."""

from __future__ import annotations

from textual.app import ComposeResult
from textual.containers import Horizontal, Vertical, VerticalScroll
from textual.widgets import Sparkline, Static

from vtop.core.cpu import CpuHistory, CpuInfo, get_cpu_info
from vtop.ui.base import SectionView
from vtop.utils.helpers import (
    format_frequency,
    format_percent,
    format_temperature,
    render_bar,
)

__all__ = ["CpuView"]


def _usage_color(percent: float) -> str:
    if percent >= 85:
        return "#ef4444"
    if percent >= 60:
        return "#f59e0b"
    return "#22c55e"


class CpuView(SectionView[CpuInfo]):
    """CPU monitoring section."""

    SECTION_ID = "cpu"
    SECTION_TITLE = "CPU"

    def __init__(self) -> None:
        super().__init__()
        self._history = CpuHistory(maxlen=60)

    def compose(self) -> ComposeResult:
        with VerticalScroll(id="cpu-content"):
            yield Static("CPU monitor", classes="section-heading")
            with Horizontal(id="cpu-top"):
                with Vertical(classes="panel", id="cpu-summary-panel"):
                    yield Static("Overview", classes="panel-title")
                    yield Static("Loading...", id="cpu-summary", classes="panel-body")
                    yield Static("Usage history", classes="panel-subtitle")
                    yield Sparkline(
                        (),
                        min_color="#1d4ed8",
                        max_color="#38bdf8",
                        id="cpu-history",
                    )
                with Vertical(classes="panel", id="cpu-cores-panel"):
                    yield Static("Per-core usage", classes="panel-title")
                    yield Static("Loading...", id="cpu-cores", classes="panel-body")

    def ensure_loaded(self) -> None:
        """Load the section and take a second sample for real CPU usage.

        ``psutil`` reports the CPU time elapsed since the previous call, so the
        very first sample is always 0%. A short extra refresh gives the user a
        meaningful reading without waiting for the regular refresh interval.
        """
        if not self.is_loaded:
            super().ensure_loaded()
            self.set_timer(0.5, self.refresh_data)

    def collect(self) -> CpuInfo:
        """Collect a CPU snapshot off the UI thread."""
        return get_cpu_info()

    def render_data(self, info: CpuInfo) -> None:
        """Render a CPU snapshot and append it to the usage history."""
        self._history.append(info.total_percent)

        self.query_one("#cpu-summary", Static).update(self._render_summary(info))
        self.query_one("#cpu-cores", Static).update(self._render_cores(info))
        self.query_one("#cpu-history", Sparkline).data = self._history.samples

    def _render_summary(self, info: CpuInfo) -> str:
        physical = "?" if info.physical_cores is None else str(info.physical_cores)
        temperature = (
            format_temperature(info.temperature.current_celsius)
            if info.temperature is not None
            else "N/A"
        )

        frequency = "N/A"
        if info.frequency is not None:
            frequency = (
                f"{format_frequency(info.frequency.current_mhz)} / "
                f"{format_frequency(info.frequency.max_mhz)}"
            )

        color = _usage_color(info.total_percent)
        return "\n".join(
            (
                f"[#94a3b8]Usage[/]  [bold {color}]{format_percent(info.total_percent)}[/]",
                f"[#94a3b8]Cores[/]  {physical} physical / {info.logical_cores} logical",
                f"[#94a3b8]Temp[/]   {temperature}",
                f"[#94a3b8]Freq[/]   {frequency}",
            )
        )

    def _render_cores(self, info: CpuInfo) -> str:
        if not info.per_core_percent:
            return "[#ef4444]No per-core data available[/]"

        lines = []
        for index, percent in enumerate(info.per_core_percent):
            color = _usage_color(percent)
            lines.append(
                f"[#94a3b8]Core {index:<2}[/] "
                f"[{color}]{render_bar(percent, 12)}[/] "
                f"{format_percent(percent):>6}"
            )

        return "\n".join(lines)
