"""Composition root: the only place in application/ that may import infrastructure.

Models are chosen by environment, so the starter runs and tests with no API key:
  AI_EMBEDDINGS  "hashing" (default: deterministic, keyless) or "package.module:factory", a function that
                 returns a LangChain Embeddings with EMBEDDING_DIMENSIONS dimensions
  AI_CHAT_MODEL  "extractive" (default: quotes the best passage, keyless) or "package.module:factory", a
                 function that returns a LangChain chat model
Install the provider package you choose (uv add langchain-openai, ...) and keep its key in the environment.
"""

import functools
import importlib
import os
from collections.abc import Callable
from typing import Any

from langgraph.checkpoint.base import BaseCheckpointSaver

from components.knowledge.application.ports.embedder import Embedder
from components.knowledge.application.ports.generator import Generator
from components.knowledge.application.ports.passages import Passages


def _factory(spec: str) -> Callable[[], Any]:
    module, _, name = spec.partition(":")
    if not module or not name:
        raise ValueError(f"expected 'package.module:factory', got {spec!r}")
    factory: Callable[[], Any] = getattr(importlib.import_module(module), name)
    return factory


def passages() -> Passages:
    from components.knowledge.infrastructure.repositories.passages import DjangoPassages

    return DjangoPassages()


@functools.cache
def embedder() -> Embedder:
    spec = os.environ.get("AI_EMBEDDINGS", "hashing")
    if spec == "hashing":
        from components.knowledge.infrastructure.adapters.hashing_embedder import HashingEmbedder

        return HashingEmbedder()
    from components.knowledge.infrastructure.adapters.langchain_models import LangChainEmbedder

    return LangChainEmbedder(_factory(spec)())


@functools.cache
def generator() -> Generator:
    spec = os.environ.get("AI_CHAT_MODEL", "extractive")
    if spec == "extractive":
        from components.knowledge.infrastructure.adapters.extractive_generator import ExtractiveGenerator

        return ExtractiveGenerator()
    from components.knowledge.infrastructure.adapters.langchain_models import LangChainGenerator

    return LangChainGenerator(_factory(spec)())


def checkpointer() -> BaseCheckpointSaver[str]:
    from components.knowledge.infrastructure.adapters.checkpoints import postgres_checkpointer

    return postgres_checkpointer()
