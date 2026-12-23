"""The Passages port on Postgres: pgvector for meaning, full-text search for keywords, fused with
reciprocal rank fusion (RRF), so a passage near the top of either list ranks well without tuning weights."""

from collections.abc import Sequence

from django.contrib.postgres.search import SearchQuery, SearchRank
from django.db import transaction
from pgvector.django import CosineDistance

from components.knowledge.domain.model.passage import Hit
from infrastructure.persistence.knowledge.models import Document, Passage, search_vector

CANDIDATES = 20  # how deep each list goes before fusion
RRF_K = 60  # the standard RRF constant: damps the difference between rank 1 and rank 2


class DjangoPassages:
    def add(self, title: str, passages: Sequence[str], vectors: Sequence[Sequence[float]]) -> int:
        if len(passages) != len(vectors):
            raise ValueError("one vector per passage")
        with transaction.atomic():
            document = Document.objects.create(title=title)
            Passage.objects.bulk_create(
                Passage(document=document, position=i, text=text, embedding=list(vector))
                for i, (text, vector) in enumerate(zip(passages, vectors, strict=True))
            )
        return document.pk

    def search(self, text: str, vector: Sequence[float], limit: int) -> list[Hit]:
        by_meaning = list(
            Passage.objects.order_by(CosineDistance("embedding", list(vector))).values_list("pk", flat=True)[
                :CANDIDATES
            ]
        )
        query = SearchQuery(text, config="english", search_type="websearch")
        by_keywords = list(
            Passage.objects.annotate(search=search_vector())  # the indexed expression, so the GIN index is used
            .filter(search=query)
            .annotate(rank=SearchRank(search_vector(), query))
            .order_by("-rank", "pk")
            .values_list("pk", flat=True)[:CANDIDATES]
        )
        scores: dict[int, float] = {}
        for ranking in (by_meaning, by_keywords):
            for rank, pk in enumerate(ranking, start=1):
                scores[pk] = scores.get(pk, 0.0) + 1.0 / (RRF_K + rank)
        best = sorted(scores, key=lambda pk: (-scores[pk], pk))[:limit]
        rows = Passage.objects.filter(pk__in=best).select_related("document").only("pk", "text", "document__title")
        by_pk = {row.pk: row for row in rows}
        return [
            Hit(
                document_id=by_pk[pk].document_id, title=by_pk[pk].document.title, text=by_pk[pk].text, score=scores[pk]
            )
            for pk in best
        ]
