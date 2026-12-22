#!/usr/bin/env bash
# Convenience wrapper: the scaffold lives with the skill.
exec "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/skills/agentic-project-standard/scaffold.sh" "$@"
