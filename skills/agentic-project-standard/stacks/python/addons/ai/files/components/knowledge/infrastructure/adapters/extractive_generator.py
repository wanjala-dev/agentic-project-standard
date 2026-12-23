"""A keyless generator: answers with the best passage, quoted, and its source. No model, no cost, no
invented facts; set AI_CHAT_MODEL for written answers."""

from collections.abc import Sequence

from components.knowledge.domain.model.passage import Hit


class ExtractiveGenerator:
    def generate(self, question: str, hits: Sequence[Hit]) -> str:
        if not hits:
            return "I couldn't find anything about that in the knowledge base."
        best = hits[0]
        return f'From "{best.title}": {best.text}'
