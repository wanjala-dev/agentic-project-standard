from collections.abc import Sequence
from typing import Protocol

from components.knowledge.domain.model.passage import Hit


class Passages(Protocol):
    """Where documents and their passages are stored and searched."""

    def add(self, title: str, passages: Sequence[str], vectors: Sequence[Sequence[float]]) -> int:
        """Store a document and its passages with their vectors; returns the document's id."""
        ...

    def search(self, text: str, vector: Sequence[float], limit: int) -> list[Hit]:
        """The best passages for a query, by meaning (vector) and by keywords (full-text), fused."""
        ...
