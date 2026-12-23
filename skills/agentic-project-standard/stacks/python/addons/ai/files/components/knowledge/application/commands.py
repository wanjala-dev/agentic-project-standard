"""Input to the knowledge module's use cases, parsed and checked at the edge (the API)."""

from dataclasses import dataclass


@dataclass(frozen=True, slots=True)
class AddDocument:
    title: str
    text: str


@dataclass(frozen=True, slots=True)
class Ask:
    question: str
    thread_id: str  # a conversation: the workflow's state is saved per thread and resumed on the next question
