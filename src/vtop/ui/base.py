"""Shared base classes for navigable sections."""

from __future__ import annotations

from typing import ClassVar

from textual.containers import Vertical


class SectionView(Vertical):
    """Base container for a navigable application section."""

    SECTION_ID: ClassVar[str] = ""
    SECTION_TITLE: ClassVar[str] = ""

    def refresh_data(self) -> None:
        """Refresh the data displayed by this section.

        Concrete views override this hook.
        """
