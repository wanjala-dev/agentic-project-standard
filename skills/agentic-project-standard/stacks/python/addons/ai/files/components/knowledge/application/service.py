"""The knowledge module's front door: add documents, search them, ask questions about them."""

from langgraph.checkpoint.base import BaseCheckpointSaver

from components.knowledge.application import providers
from components.knowledge.application.commands import AddDocument, Ask
from components.knowledge.application.ports.embedder import Embedder
from components.knowledge.application.ports.generator import Generator
from components.knowledge.application.ports.passages import Passages
from components.knowledge.application.queries import AddedDocument, Answer, Search

__all__ = ["AddedDocument", "Answer", "EmptyDocumentError", "add_document", "ask", "search"]
from components.knowledge.application.use_cases.answer import build_answer_graph
from components.knowledge.domain.model.passage import Hit, split_into_passages


class EmptyDocumentError(ValueError):
    """The document has no text to index."""


def add_document(cmd: AddDocument, passages: Passages | None = None, embedder: Embedder | None = None) -> AddedDocument:
    chunks = split_into_passages(cmd.text)
    if not chunks:
        raise EmptyDocumentError("a document needs some text")
    vectors = (embedder or providers.embedder()).embed_documents(chunks)
    document_id = (passages or providers.passages()).add(cmd.title, chunks, vectors)
    return AddedDocument(id=document_id, passages=len(chunks))


def search(query: Search, passages: Passages | None = None, embedder: Embedder | None = None) -> list[Hit]:
    vector = (embedder or providers.embedder()).embed_query(query.text)
    return (passages or providers.passages()).search(query.text, vector, query.limit)


def ask(
    cmd: Ask,
    passages: Passages | None = None,
    embedder: Embedder | None = None,
    generator: Generator | None = None,
    checkpointer: BaseCheckpointSaver[str] | None = None,
) -> Answer:
    graph = build_answer_graph(
        passages or providers.passages(),
        embedder or providers.embedder(),
        generator or providers.generator(),
        checkpointer or providers.checkpointer(),
    )
    state = graph.invoke({"question": cmd.question}, {"configurable": {"thread_id": cmd.thread_id}})
    return Answer(answer=state["answer"], sources=list(state["hits"]), thread_id=cmd.thread_id)
