"""The module end to end on Postgres: pgvector + full-text hybrid search, the API, and the answer
workflow's state saved by the Postgres checkpointer."""

import pytest
from django.contrib.auth import get_user_model
from rest_framework.test import APIClient

from components.knowledge.domain.model.passage import EMBEDDING_DIMENSIONS, Hit
from components.knowledge.infrastructure.adapters.checkpoints import close_pools, postgres_checkpointer
from components.knowledge.infrastructure.adapters.hashing_embedder import HashingEmbedder
from components.knowledge.infrastructure.repositories.passages import DjangoPassages
from infrastructure.persistence.knowledge.models import Passage

pytestmark = pytest.mark.django_db(transaction=True)  # the checkpointer uses its own connections


@pytest.fixture(autouse=True, scope="module")
def _close_checkpoint_pools():
    yield
    close_pools()  # its connections would otherwise keep the test database from being dropped


def test_the_vector_column_matches_the_domain():
    assert Passage._meta.get_field("embedding").dimensions == EMBEDDING_DIMENSIONS


DOCS = {
    "Refund policy": "Refunds are paid back to the original card within five business days of approval.",
    "Deploying": "The migrate job runs before the web pods roll out, and probes call /readyz on each pod.",
    "Holidays": "The office is closed on public holidays; support answers urgent tickets only.",
}


def _client(username: str = "ada") -> APIClient:
    client = APIClient()
    client.force_authenticate(get_user_model().objects.create_user(username=username))  # no password: unusable
    return client


def _seed(client: APIClient) -> None:
    for title, text in DOCS.items():
        assert (
            client.post("/api/knowledge/documents/", {"title": title, "text": text}, format="json").status_code == 201
        )


def test_hybrid_search_ranks_the_relevant_passage_first():
    store, embedder = DjangoPassages(), HashingEmbedder()
    for title, text in DOCS.items():
        store.add(title, [text], embedder.embed_documents([text]))
    hits = store.search("when are refunds paid", embedder.embed_query("when are refunds paid"), 3)
    assert isinstance(hits[0], Hit) and hits[0].title == "Refund policy"
    assert hits[0].score > hits[-1].score


def test_api_requires_authentication():
    assert APIClient().get("/api/knowledge/search/", {"q": "refunds"}).status_code in (401, 403)


def test_api_add_search_and_ask_with_a_resumable_thread():
    client = _client()
    _seed(client)
    hits = client.get("/api/knowledge/search/", {"q": "readyz probes"}).json()
    assert hits[0]["title"] == "Deploying"
    first = client.post("/api/knowledge/ask/", {"question": "How fast are refunds?"}, format="json").json()
    assert "five business days" in first["answer"] and first["sources"][0]["title"] == "Refund policy"
    again = client.post("/api/knowledge/ask/", {"question": "Refunds?", "thread_id": first["thread_id"]}, format="json")
    assert again.status_code == 200 and again.json()["thread_id"] == first["thread_id"]
    assert client.post("/api/knowledge/documents/", {"title": "Blank", "text": "  "}, format="json").status_code == 400


def test_threads_are_per_user():
    ada, bob = _client("ada"), _client("bob")
    _seed(ada)
    tid = ada.post("/api/knowledge/ask/", {"question": "refunds?"}, format="json").json()["thread_id"]
    bob.post("/api/knowledge/ask/", {"question": "holidays?", "thread_id": tid}, format="json")
    saver = postgres_checkpointer()
    ada_state = saver.get(
        {"configurable": {"thread_id": f"user-{get_user_model().objects.get(username='ada').pk}:{tid}"}}
    )
    assert ada_state is not None and ada_state["channel_values"]["asked"] == 1  # bob's question went to his own thread
