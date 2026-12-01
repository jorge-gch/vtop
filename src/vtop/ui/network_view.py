"""Network section with a connection and open-port table."""

from __future__ import annotations

from rich.markup import escape
from rich.text import Text
from textual.app import ComposeResult
from textual.containers import Vertical
from textual.widgets import DataTable, Static

from vtop.config import MAX_CONNECTION_ROWS
from vtop.core.network import NetworkConnection, NetworkInfo, get_network_info
from vtop.ui.base import SectionView
from vtop.utils.helpers import format_endpoint

__all__ = ["NetworkView"]

_RowSignature = tuple[tuple[str, str, int, str | None, int | None, str, int | None], ...]


class NetworkView(SectionView[NetworkInfo]):
    """Network and ports section."""

    SECTION_ID = "network"
    SECTION_TITLE = "Network"

    def __init__(self) -> None:
        super().__init__()
        self._rendered_rows: _RowSignature = ()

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
        """Create the columns. Data is collected lazily when visible."""
        table = self.query_one("#network-table", DataTable)
        table.add_column("PROTO", width=5)
        table.add_column("LOCAL", width=16)
        table.add_column("REMOTE", width=16)
        table.add_column("STATE", width=8)
        table.add_column("PID", width=5)
        table.add_column("PROCESS", width=12)

    def collect(self) -> NetworkInfo:
        """Collect a connection snapshot off the UI thread."""
        return get_network_info()

    def render_data(self, info: NetworkInfo) -> None:
        """Render connections, skipping repaints that would change nothing."""
        visible = info.connections[:MAX_CONNECTION_ROWS]
        signature = tuple(
            (
                connection.protocol,
                connection.local_ip,
                connection.local_port,
                connection.remote_ip,
                connection.remote_port,
                connection.status,
                connection.pid,
            )
            for connection in visible
        )

        if signature != self._rendered_rows:
            self._rendered_rows = signature
            table = self.query_one("#network-table", DataTable)
            table.clear(columns=False)
            for connection in visible:
                self._add_connection_row(table, connection)

        summary = self.query_one("#network-summary", Static)
        if info.error is not None:
            summary.update(f"[#ef4444]{escape(info.error)}[/]")
            return

        tcp = sum(1 for item in info.connections if item.protocol == "tcp")
        udp = sum(1 for item in info.connections if item.protocol == "udp")
        listening = sum(1 for item in info.connections if item.status == "LISTEN")
        text = (
            f"{len(info.connections)} connections · {tcp} TCP · {udp} UDP · {listening} listening"
        )
        if len(info.connections) > MAX_CONNECTION_ROWS:
            text += f" · table limited to {MAX_CONNECTION_ROWS} rows"
        summary.update(text)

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
