"""Dashboard section with a live system overview."""

from __future__ import annotations

from dataclasses import dataclass

from rich.markup import escape
from textual.app import ComposeResult
from textual.containers import Horizontal, Vertical, VerticalScroll
from textual.widgets import ProgressBar, Static

from vtop.core.cpu import CpuInfo, get_cpu_info
from vtop.core.memory import MemoryInfo, get_memory_info
from vtop.core.system import SystemInfo, get_system_info
from vtop.ui.base import SectionView
from vtop.utils.helpers import (
    format_bytes,
    format_duration,
    format_frequency,
    format_percent,
    format_temperature,
)

__all__ = ["DashboardSnapshot", "DashboardView"]


@dataclass(frozen=True, slots=True)
class DashboardSnapshot:
    """Bundle of the three collectors used by the dashboard."""

    system: SystemInfo
    cpu: CpuInfo
    memory: MemoryInfo


class DashboardView(SectionView[DashboardSnapshot]):
    """System overview section."""

    SECTION_ID = "dashboard"
    SECTION_TITLE = "Dashboard"

    def compose(self) -> ComposeResult:
        with VerticalScroll(id="dashboard-content"):
            yield Static("System overview", classes="section-heading")
            with Horizontal(id="dashboard-top"):
                with Vertical(classes="panel", id="system-panel"):
                    yield Static("System", classes="panel-title")
                    yield Static("Loading...", id="system-details", classes="panel-body")
                with Vertical(classes="panel", id="cpu-panel"):
                    yield Static("CPU", classes="panel-title")
                    yield Static("Loading...", id="cpu-details", classes="panel-body")
                    yield ProgressBar(total=100, show_eta=False, id="cpu-bar")
            with Vertical(classes="panel", id="memory-panel"):
                yield Static("Memory", classes="panel-title")
                with Horizontal(classes="memory-row"):
                    yield Static("RAM", classes="metric-label")
                    yield ProgressBar(
                        total=100,
                        show_eta=False,
                        id="ram-bar",
                        classes="metric-bar",
                    )
                    yield Static("Loading...", id="ram-details", classes="metric-detail")
                with Horizontal(classes="memory-row"):
                    yield Static("SWAP", classes="metric-label")
                    yield ProgressBar(
                        total=100,
                        show_eta=False,
                        id="swap-bar",
                        classes="metric-bar",
                    )
                    yield Static("Loading...", id="swap-details", classes="metric-detail")

    def collect(self) -> DashboardSnapshot:
        """Collect the system, CPU and memory snapshots off the UI thread."""
        return DashboardSnapshot(
            system=get_system_info(),
            cpu=get_cpu_info(),
            memory=get_memory_info(),
        )

    def render_data(self, data: DashboardSnapshot) -> None:
        """Render a previously collected dashboard snapshot."""
        self.query_one("#system-details", Static).update(self._render_system(data.system))
        self.query_one("#cpu-details", Static).update(self._render_cpu(data.cpu))
        self.query_one("#cpu-bar", ProgressBar).update(progress=data.cpu.total_percent)
        self._render_memory(data.memory)

    def _render_system(self, info: SystemInfo) -> str:
        load = "N/A"
        if info.load_average is not None:
            load = " ".join(f"{value:.2f}" for value in info.load_average)

        processes = "N/A" if info.process_count is None else str(info.process_count)
        uptime = format_duration(info.uptime_seconds)

        return "\n".join(
            (
                f"[#94a3b8]Host[/]      {escape(info.hostname)}",
                f"[#94a3b8]OS[/]        {escape(info.distribution.pretty_name)}",
                f"[#94a3b8]Kernel[/]    {escape(info.kernel)}",
                f"[#94a3b8]Uptime[/]    {uptime}",
                f"[#94a3b8]Load[/]      {load}",
                f"[#94a3b8]Processes[/] {processes}",
            )
        )

    def _render_cpu(self, info: CpuInfo) -> str:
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

        return "\n".join(
            (
                f"[#94a3b8]Usage[/]  [bold #38bdf8]{format_percent(info.total_percent)}[/]",
                f"[#94a3b8]Cores[/]  {physical} physical / {info.logical_cores} logical",
                f"[#94a3b8]Temp[/]   {temperature}",
                f"[#94a3b8]Freq[/]   {frequency}",
            )
        )

    def _render_memory(self, info: MemoryInfo) -> None:
        ram_bar = self.query_one("#ram-bar", ProgressBar)
        ram_details = self.query_one("#ram-details", Static)

        if info.ram is None:
            ram_bar.update(progress=0)
            ram_details.update("[#ef4444]unavailable[/]")
        else:
            ram = info.ram
            ram_bar.update(progress=ram.percent)
            ram_details.update(
                f"[bold]{format_bytes(ram.used_bytes)}[/] / {format_bytes(ram.total_bytes)} "
                f"({format_percent(ram.percent)})\n"
                f"[#94a3b8]{format_bytes(ram.available_bytes)} available[/]"
            )

        swap_bar = self.query_one("#swap-bar", ProgressBar)
        swap_details = self.query_one("#swap-details", Static)

        if info.swap is None:
            swap_bar.update(progress=0)
            swap_details.update("[#ef4444]unavailable[/]")
        elif info.swap.total_bytes == 0:
            swap_bar.update(progress=0)
            swap_details.update("[#94a3b8]not configured[/]")
        else:
            swap = info.swap
            swap_bar.update(progress=swap.percent)
            swap_details.update(
                f"[bold]{format_bytes(swap.used_bytes)}[/] / {format_bytes(swap.total_bytes)} "
                f"({format_percent(swap.percent)})\n"
                f"[#94a3b8]{format_bytes(swap.free_bytes)} free[/]"
            )
