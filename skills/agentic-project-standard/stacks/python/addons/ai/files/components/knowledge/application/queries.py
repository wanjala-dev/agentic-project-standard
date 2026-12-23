"""Read models the knowledge module returns."""

from dataclasses import dataclass

from components.knowledge.domain.model.passage import Hit


@dataclass(frozen=True, slots=True)
class Search:
    text: str
    limit: int = 5


@dataclass(frozen=True, slots=True)
class AddedDocument:
    id: int
    passages: int


@dataclass(frozen=True, slots=True)
class Answer:
    answer: str
    sources: list[Hit]
    thread_id: str
