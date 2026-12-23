"""A deterministic, keyless embedder: the hashing trick over lowercase words, L2-normalized. Texts that
share words get similar vectors. Good enough for tests, local runs and trying hybrid search; use a
real embeddings model (AI_EMBEDDINGS) for meaning beyond shared words."""

import hashlib
import math
import re
from collections.abc import Sequence

from components.knowledge.domain.model.passage import EMBEDDING_DIMENSIONS

_WORD = re.compile(r"[a-z0-9]+")


class HashingEmbedder:
    def __init__(self, dimensions: int = EMBEDDING_DIMENSIONS) -> None:
        self.dimensions = dimensions

    def _vector(self, text: str) -> list[float]:
        vector = [0.0] * self.dimensions
        for word in _WORD.findall(text.lower()):
            digest = hashlib.blake2b(word.encode(), digest_size=8).digest()
            bucket = int.from_bytes(digest[:4], "big") % self.dimensions
            vector[bucket] += 1.0 if digest[4] & 1 else -1.0  # a sign bit spreads collisions out
        norm = math.sqrt(sum(v * v for v in vector))
        return [v / norm for v in vector] if norm else vector

    def embed_documents(self, texts: Sequence[str]) -> list[list[float]]:
        return [self._vector(t) for t in texts]

    def embed_query(self, text: str) -> list[float]:
        return self._vector(text)
