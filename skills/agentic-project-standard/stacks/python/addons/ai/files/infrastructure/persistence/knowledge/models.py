from django.contrib.postgres.indexes import GinIndex
from django.contrib.postgres.search import SearchVector
from django.db import models
from pgvector.django import HnswIndex, VectorField

# The vector column's size. It must equal components.knowledge.domain.model.passage.EMBEDDING_DIMENSIONS
# (models don't import module code; a test keeps the two in step). Changing it is a migration plus
# re-embedding every passage.
EMBEDDING_DIMENSIONS = 1536


def search_vector() -> SearchVector:
    """The full-text expression: the GIN index below is built on it, and queries must use the same one."""
    return SearchVector("text", config="english")


class Document(models.Model):
    title = models.CharField(max_length=300)
    created_at = models.DateTimeField(auto_now_add=True)

    class Meta:
        db_table = "knowledge_document"


class Passage(models.Model):
    """A searchable piece of a document: its vector (meaning) and, through an index, its words (keywords)."""

    document = models.ForeignKey(Document, on_delete=models.CASCADE, related_name="passages")
    position = models.PositiveIntegerField()
    text = models.TextField()
    embedding = VectorField(dimensions=EMBEDDING_DIMENSIONS)

    class Meta:
        db_table = "knowledge_passage"
        constraints = (models.UniqueConstraint(fields=["document", "position"], name="knowledge_passage_position"),)
        indexes = (
            HnswIndex(name="knowledge_passage_embedding", fields=["embedding"], opclasses=["vector_cosine_ops"]),
            GinIndex(search_vector(), name="knowledge_passage_search"),
        )
