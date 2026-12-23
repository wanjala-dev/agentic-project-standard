"""The answer workflow as a LangGraph graph: retrieve passages for the question, then generate an answer
from them. The graph holds orchestration only; models and storage come in through the ports, and the
checkpointer (where each thread's state is saved) is chosen by the composition root."""

from collections.abc import Sequence
from typing import TypedDict

from langgraph.checkpoint.base import BaseCheckpointSaver
from langgraph.graph import END, START, StateGraph
from langgraph.graph.state import CompiledStateGraph

from components.knowledge.application.ports.embedder import Embedder
from components.knowledge.application.ports.generator import Generator
from components.knowledge.application.ports.passages import Passages
from components.knowledge.domain.model.passage import Hit


class AnswerState(TypedDict, total=False):
    question: str
    hits: Sequence[Hit]
    answer: str
    asked: int  # questions asked in this thread so far: state the checkpointer keeps between calls


def build_answer_graph(
    passages: Passages,
    embedder: Embedder,
    generator: Generator,
    checkpointer: BaseCheckpointSaver[str] | None,
    limit: int = 5,
) -> CompiledStateGraph[AnswerState, None, AnswerState, AnswerState]:
    def retrieve(state: AnswerState) -> AnswerState:
        question = state["question"]
        return {"hits": passages.search(question, embedder.embed_query(question), limit)}

    def generate(state: AnswerState) -> AnswerState:
        return {"answer": generator.generate(state["question"], state["hits"]), "asked": state.get("asked", 0) + 1}

    graph = StateGraph(AnswerState)
    graph.add_node("retrieve", retrieve)
    graph.add_node("generate", generate)
    graph.add_edge(START, "retrieve")
    graph.add_edge("retrieve", "generate")
    graph.add_edge("generate", END)
    return graph.compile(checkpointer=checkpointer)
