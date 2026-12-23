"""Adapters from LangChain models to this module's ports, so any provider LangChain supports can be used
without the application knowing which. Vectors are checked against the column's size: a model with
another size fails here, loudly, not as a database error later."""

from collections.abc import Sequence

from langchain_core.embeddings import Embeddings
from langchain_core.language_models import BaseChatModel
from langchain_core.messages import HumanMessage, SystemMessage

from components.knowledge.domain.model.passage import EMBEDDING_DIMENSIONS, Hit

SYSTEM = (
    "Answer the question using only the numbered passages. Cite passages like [1]. "
    "If the passages don't contain the answer, say so."
)


class EmbeddingSizeError(ValueError):
    pass


def _checked(vectors: list[list[float]]) -> list[list[float]]:
    for v in vectors:
        if len(v) != EMBEDDING_DIMENSIONS:
            raise EmbeddingSizeError(
                f"the embeddings model returned {len(v)} dimensions; the vector column has {EMBEDDING_DIMENSIONS} "
                "(choose a model or dimensions setting that matches, or migrate the column)"
            )
    return vectors


class LangChainEmbedder:
    def __init__(self, model: Embeddings) -> None:
        self._model = model

    def embed_documents(self, texts: Sequence[str]) -> list[list[float]]:
        return _checked(self._model.embed_documents(list(texts)))

    def embed_query(self, text: str) -> list[float]:
        return _checked([self._model.embed_query(text)])[0]


class LangChainGenerator:
    def __init__(self, model: BaseChatModel) -> None:
        self._model = model

    def generate(self, question: str, hits: Sequence[Hit]) -> str:
        context = "\n\n".join(f"[{i}] {h.title}: {h.text}" for i, h in enumerate(hits, start=1))
        reply = self._model.invoke(
            [SystemMessage(SYSTEM), HumanMessage(f"Passages:\n{context}\n\nQuestion: {question}")]
        )
        return reply.text
