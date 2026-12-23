from collections.abc import Sequence
from typing import Protocol

from components.knowledge.domain.model.passage import Hit


class Generator(Protocol):
    """Writes an answer to a question from the passages found for it. Adapters: an extractive generator
    (quotes the best passage; no key) or any LangChain chat model."""

    def generate(self, question: str, hits: Sequence[Hit]) -> str: ...
