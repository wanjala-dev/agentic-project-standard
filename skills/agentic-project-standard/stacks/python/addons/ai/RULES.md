---
paths:
  - "components/knowledge/**"
  - "infrastructure/persistence/knowledge/**"
  - "**/embedd*"
  - "**/llm*"
---

# AI Rules (add-on)

The ai add-on gives Django projects vector search on the Postgres they already run (pgvector), an
embeddings port, a LangGraph workflow with its state in Postgres, and `components/knowledge` as a working
sample: documents split into passages, hybrid search, and cited answers. It runs and tests with **no API
key**: the defaults are a deterministic hashing embedder and an extractive generator.

1. **Models are adapters behind ports.** The application depends on `Embedder` and `Generator`, never on a
   provider SDK; the architecture tests ban `openai`, `anthropic` and LangChain provider packages outside
   infrastructure. Choose models with `AI_EMBEDDINGS` / `AI_CHAT_MODEL` (`package.module:factory`); keys
   come from the environment.
2. **The vector column has one size** (`EMBEDDING_DIMENSIONS`, 1536). A model with another size fails
   loudly in the adapter; changing size is a migration plus re-embedding every passage.
3. **LangGraph graphs hold orchestration only** (application/use_cases): nodes call ports. Graph state is
   saved by the Postgres checkpointer, whose tables a migration creates. Thread ids are scoped to the user
   in the API, so one user can never resume another's conversation.
4. **Search is hybrid by default:** meaning (pgvector, HNSW cosine index) and keywords (Postgres full-text,
   GIN index), fused by reciprocal rank. Keyword search is what finds exact codes, names and numbers that
   embeddings blur.
5. **Tests never call a model:** unit tests use the keyless adapters and LangGraph's in-memory saver;
   integration tests run on Postgres. The suite scrubs provider keys and LangSmith settings. Evaluate real
   models in a separate, opt-in eval run with its own budget (see the llm-reliability skill, if installed).
6. **Untrusted text stays data:** documents and questions go into prompts as quoted context, never as
   instructions; answers cite the passages they used. Log ids and counts, not document text or answers.
7. **Cost and latency are bounded:** batch embeddings, cap passages per answer, set timeouts and max tokens
   on every chat model, and record the model, tokens and duration of every call in telemetry.
