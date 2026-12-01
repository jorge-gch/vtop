"""Memory section with RAM and SWAP details."""

from __future__ import annotations

from textual.app import ComposeResult
from textual.containers import Horizontal, Vertical, VerticalScroll
from textual.widgets import ProgressBar, Static

from vtop.core.memory import MemoryInfo, RamInfo, SwapInfo, get_memory_info
from vtop.ui.base import SectionView
from vtop.utils.helpers import format_bytes, format_percent

__all__ = ["MemoryView"]


class MemoryView(SectionView[MemoryInfo]):
    """Memory monitoring section."""

    SECTION_ID = "memory"
    SECTION_TITLE = "Memory"

    def compose(self) -> ComposeResult:
        with VerticalScroll(id="memory-content"):
            yield Static("Memory monitor", classes="section-heading")
            with Horizontal(id="memory-top"):
                with Vertical(classes="panel", id="ram-panel"):
                    yield Static("RAM", classes="panel-title")
                    yield ProgressBar(total=100, show_eta=False, id="memory-ram-bar")
                    yield Static("Loading...", id="memory-ram-details", classes="panel-body")
                with Vertical(classes="panel", id="swap-panel"):
                    yield Static("SWAP", classes="panel-title")
                    yield ProgressBar(total=100, show_eta=False, id="memory-swap-bar")
                    yield Static("Loading...", id="memory-swap-details", classes="panel-body")

    def collect(self) -> MemoryInfo:
        """Collect a RAM and SWAP snapshot off the UI thread."""
        return get_memory_info()

    def render_data(self, info: MemoryInfo) -> None:
        """Render a RAM and SWAP snapshot."""
        self._render_ram(info.ram)
        self._render_swap(info.swap)

    def _render_ram(self, ram: RamInfo | None) -> None:
        bar = self.query_one("#memory-ram-bar", ProgressBar)
        details = self.query_one("#memory-ram-details", Static)

        if ram is None:
            bar.update(progress=0)
            details.update("[#ef4444]unavailable[/]")
            return

        bar.update(progress=ram.percent)
        details.update(
            "\n".join(
                (
                    f"[#94a3b8]Total[/]      {format_bytes(ram.total_bytes)}",
                    f"[#94a3b8]Used[/]       {format_bytes(ram.used_bytes)}",
                    f"[#94a3b8]Available[/]  {format_bytes(ram.available_bytes)}",
                    f"[#94a3b8]Free[/]       {format_bytes(ram.free_bytes)}",
                    f"[#94a3b8]Usage[/]      [bold #38bdf8]{format_percent(ram.percent)}[/]",
                )
            )
        )

    def _render_swap(self, swap: SwapInfo | None) -> None:
        bar = self.query_one("#memory-swap-bar", ProgressBar)
        details = self.query_one("#memory-swap-details", Static)

        if swap is None:
            bar.update(progress=0)
            details.update("[#ef4444]unavailable[/]")
            return

        if swap.total_bytes == 0:
            bar.update(progress=0)
            details.update("[#94a3b8]not configured[/]")
            return

        bar.update(progress=swap.percent)
        details.update(
            "\n".join(
                (
                    f"[#94a3b8]Total[/]      {format_bytes(swap.total_bytes)}",
                    f"[#94a3b8]Used[/]       {format_bytes(swap.used_bytes)}",
                    f"[#94a3b8]Free[/]       {format_bytes(swap.free_bytes)}",
                    f"[#94a3b8]Usage[/]      [bold #38bdf8]{format_percent(swap.percent)}[/]",
                )
            )
        )
