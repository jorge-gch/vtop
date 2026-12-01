"""Shared base classes for navigable sections."""

from __future__ import annotations

from typing import ClassVar, Generic, TypeVar

from textual.containers import Vertical

SnapshotT = TypeVar("SnapshotT")


class SectionView(Vertical, Generic[SnapshotT]):
    """Base container for a navigable application section.

    Sections split data handling in two halves:

    * :meth:`collect` gathers a real snapshot and runs in a worker thread, so
      it must never touch widgets.
    * :meth:`render_data` paints that snapshot and always runs on the UI
      thread.

    This keeps slow ``psutil`` calls from blocking the interface while the
    section is being updated in the background.
    """

    SECTION_ID: ClassVar[str] = ""
    SECTION_TITLE: ClassVar[str] = ""
    SECTION_ACTIONS: ClassVar[str] = ""

    def __init__(self) -> None:
        super().__init__()
        self._loaded = False

    @property
    def is_loaded(self) -> bool:
        """Whether the section has rendered at least one snapshot."""
        return self._loaded

    def mark_loaded(self) -> None:
        """Record that the section has data to show."""
        self._loaded = True

    def collect(self) -> SnapshotT:
        """Gather a snapshot of real system data.

        Runs off the UI thread, so implementations must not access Textual
        widgets or other UI state.
        """
        raise NotImplementedError

    def render_data(self, data: SnapshotT) -> None:
        """Paint a snapshot on the UI thread."""
        raise NotImplementedError

    def refresh_data(self) -> None:
        """Collect and render synchronously.

        Used for the first paint of a section and by callers that explicitly
        ask for a blocking snapshot (for example tests). Periodic updates go
        through the application worker instead.
        """
        self.render_data(self.collect())
        self.mark_loaded()

    def ensure_loaded(self) -> None:
        """Render the first snapshot when the section becomes visible.

        Sections are loaded lazily, so expensive collectors such as the
        process or connection tables are not queried until the user opens
        them.
        """
        if not self._loaded:
            self.refresh_data()
