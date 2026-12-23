#!/usr/bin/env bash
# doctor: check whether a repo meets the agentic-project-standard, and say how to fix what doesn't.
# `doctor.sh [--json] [dir]`; exit 0 = no failures, 1 = failures, 2 = usage error. Read-only.
#
# This is a launcher: the audit is done by aps, the kit's Go implementation (aps doctor runs the same code).
# See aps-launch.sh for where aps comes from and how it is verified.
set -euo pipefail
# shellcheck source=aps-launch.sh
. "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/aps-launch.sh"
aps_launch doctor 2 "$@"
