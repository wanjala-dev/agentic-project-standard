"""Documents, the passages they are split into, and search hits: plain values, no framework."""

from dataclasses import dataclass

EMBEDDING_DIMENSIONS = 1536  # the vector column's size; changing the embedding model's size needs a migration
PASSAGE_WORDS = 120  # a passage is about a paragraph: small enough to be precise, big enough to make sense
OVERLAP_WORDS = 20  # a sentence cut at a boundary still appears whole in one of the two passages


@dataclass(frozen=True, slots=True)
class Hit:
    """A passage that matched a search, with the document it came from."""

    document_id: int
    title: str
    text: str
    score: float


def split_into_passages(text: str, words: int = PASSAGE_WORDS, overlap: int = OVERLAP_WORDS) -> list[str]:
    """Split text into overlapping passages of about `words` words. Empty text has no passages."""
    if words <= overlap or overlap < 0:
        raise ValueError("words must be greater than overlap, and overlap at least 0")
    tokens = text.split()
    if not tokens:
        return []
    step = words - overlap
    starts = range(0, max(len(tokens) - overlap, 1), step)
    return [" ".join(tokens[i : i + words]) for i in starts]
