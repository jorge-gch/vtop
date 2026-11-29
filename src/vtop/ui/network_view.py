"""Network section with a connection and open-port table."""

from __future__ import annotations

from rich.markup import escape
from rich.text import Text
from textual.app import ComposeResult
from textual.containers import Vertical
from textual.widgets import DataTable, Static

from vtop.core.network import NetworkConnection, get_network_info
from vtop.ui.base import SectionView
from vtop.utils.helpers import format_endpoint

__all__ = ["NetworkView"]


class NetworkView(SectionView):
    """Network and ports section."""

    SECTION_ID = "network"
    SECTION_TITLE = "Network"

    def compose(self) -> ComposeResult:
        with Vertical(classes="panel table-panel", id="network-content"):
            yield Static("Network & ports", classes="panel-title")
            yield Static("Loading...", id="network-summary", classes="panel-body")
            yield DataTable(
                id="network-table",
                zebra_stripes=True,
                cursor_type="row",
                show_row_labels=False,
            )

    def on_mount(self) -> None:
        """Create the columns and load the first connection snapshot."""
        table = self.query_one("#network-table", DataTable)
        table.add_column("PROTO", width=5)
        table.add_column("LOCAL", width=16)
        table.add_column("REMOTE", width=16)
        table.add_column("STATE", width=8)
        table.add_column("PID", width=5)
        table.add_column("PROCESS", width=12)
        self.refresh_data()

    def refresh_data(self) -> None:
        """Collect and render the current network connections."""
        info = get_network_info()
        table = self.query_one("#network-table", DataTable)
        table.clear(columns=False)

        for connection in info.connections:
            self._add_connection_row(table, connection)

        summary = self.query_one("#network-summary", Static)
        if info.error is not None:
            summary.update(f"[#ef4444]{escape(info.error)}[/]")
            return

        tcp = sum(1 for item in info.connections if item.protocol == "tcp")
        udp = sum(1 for item in info.connections if item.protocol == "udp")
        listening = sum(1 for item in info.connections if item.status == "LISTEN")
        summary.update(
            f"{len(info.connections)} connections · {tcp} TCP · {udp} UDP · {listening} listening"
        )

    def _add_connection_row(
        self,
        table: DataTable,
        connection: NetworkConnection,
    ) -> None:
        table.add_row(
            Text(connection.protocol.upper()),
            Text(format_endpoint(connection.local_ip, connection.local_port)),
            Text(format_endpoint(connection.remote_ip, connection.remote_port)),
            Text("—" if connection.status == "NONE" else connection.status),
            Text("—" if connection.pid is None else str(connection.pid), justify="right"),
            Text(connection.process_name or "—"),
        )
