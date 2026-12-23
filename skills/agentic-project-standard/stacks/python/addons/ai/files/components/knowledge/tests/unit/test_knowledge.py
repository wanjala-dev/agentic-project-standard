"""Use cases and the answer workflow with fakes for the ports: no database, no model, no network."""

from collections.abc import Sequence

import pytest
from langgraph.checkpoint.memory import InMemorySaver

from components.knowledge.application import service
from components.knowledge.application.commands import AddDocument, Ask
from components.knowledge.application.queries import Search
from components.knowledge.domain.model.passage import EMBEDDING_DIMENSIONS, Hit, split_into_passages
from components.knowledge.infrastructure.adapters.extractive_generator import ExtractiveGenerator
from components.knowledge.infrastructure.adapters.hashing_embedder import HashingEmbedder


class FakePassages:
    def __init__(self) -> None:
        self.docs: list[tuple[str, list[str]]] = []

    def add(self, title: str, passages: Sequence[str], vectors: Sequence[Sequence[float]]) -> int:
        assert len(passages) == len(vectors)
        self.docs.append((title, list(passages)))
        return len(self.docs)

    def search(self, text: str, vector: Sequence[float], limit: int) -> list[Hit]:
        words = set(text.lower().split())
        hits = [
            Hit(document_id=i, title=title, text=p, score=len(words & set(p.lower().split())))
            for i, (title, passages) in enumerate(self.docs, start=1)
            for p in passages
        ]
        return sorted((h for h in hits if h.score), key=lambda h: -h.score)[:limit]


def test_passages_overlap_and_cover_the_text():
    words = [f"w{i}" for i in range(250)]
    passages = split_into_passages(" ".join(words), words=100, overlap=20)
    assert [len(p.split()) for p in passages] == [100, 100, 90]
    assert passages[1].split()[0] == "w80"  # 20 words of overlap
    assert split_into_passages("   ") == []
    with pytest.raises(ValueError):
        split_into_passages("x", words=10, overlap=10)


def test_hashing_embedder_is_deterministic_normalized_and_lexical():
    e = HashingEmbedder()
    a, b, c = e.embed_documents(["Refunds take five days", "refunds take five days!", "Kubernetes probes"])
    assert len(a) == EMBEDDING_DIMENSIONS and a == b
    assert abs(sum(v * v for v in a) - 1.0) < 1e-9
    assert sum(x * y for x, y in zip(a, b, strict=True)) > sum(x * y for x, y in zip(a, c, strict=True))
    assert e.embed_query("") == [0.0] * EMBEDDING_DIMENSIONS


def test_add_document_splits_embeds_and_stores():
    store = FakePassages()
    added = service.add_document(AddDocument("Policy", "Refunds take five days."), store, HashingEmbedder())
    assert (added.id, added.passages) == (1, 1)
    with pytest.raises(service.EmptyDocumentError):
        service.add_document(AddDocument("Empty", "   "), store, HashingEmbedder())


def test_ask_retrieves_then_answers_and_remembers_the_thread():
    store = FakePassages()
    service.add_document(AddDocument("Refunds", "Refunds take five business days."), store, HashingEmbedder())
    saver = InMemorySaver()

    def ask(question: str, thread: str) -> service.Answer:
        return service.ask(Ask(question, thread_id=thread), store, HashingEmbedder(), ExtractiveGenerator(), saver)

    first = ask("How long do refunds take?", "t1")
    assert "five business days" in first.answer and first.sources[0].title == "Refunds"
    ask("And refunds again?", "t1")
    state = saver.get({"configurable": {"thread_id": "t1"}})
    assert state is not None and state["channel_values"]["asked"] == 2  # state survived between questions
    nothing = ask("Quantum chromodynamics?", "t2")
    assert "couldn't find" in nothing.answer and nothing.sources == []
    assert service.search(Search("refunds"), store, HashingEmbedder())[0].title == "Refunds"
