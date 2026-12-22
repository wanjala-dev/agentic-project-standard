"""Modules form a DAG: no import cycles between bounded contexts (architecture.md §1.4).

A cycle means two modules can't change or be extracted independently. Break it by making one
side react to the other's integration events, or by redrawing the boundary.
"""

from tests.architecture._imports import CONTEXTS_PACKAGE, contexts, imports_in, python_files


def module_graph() -> dict[str, set[str]]:
    names = {c.name for c in contexts()}
    graph: dict[str, set[str]] = {n: set() for n in names}
    for ctx in contexts():
        for f in python_files(ctx):
            if "tests" in f.relative_to(ctx).parts:
                continue
            for imp in imports_in(f):
                parts = imp.module.split(".")
                if len(parts) >= 2 and parts[0] == CONTEXTS_PACKAGE and parts[1] in names and parts[1] != ctx.name:
                    graph[ctx.name].add(parts[1])
    return graph


def find_cycle(graph: dict[str, set[str]]) -> list[str] | None:
    state: dict[str, int] = {}  # 1 = on stack, 2 = done
    stack: list[str] = []

    def visit(node: str) -> list[str] | None:
        state[node] = 1
        stack.append(node)
        for nxt in sorted(graph[node]):
            if state.get(nxt) == 1:
                return [*stack[stack.index(nxt) :], nxt]
            if nxt not in state and (cycle := visit(nxt)):
                return cycle
        stack.pop()
        state[node] = 2
        return None

    for node in sorted(graph):
        if node not in state and (cycle := visit(node)):
            return cycle
    return None


def test_no_module_cycles():
    cycle = find_cycle(module_graph())
    assert cycle is None, "module import cycle: " + " -> ".join(cycle or [])
