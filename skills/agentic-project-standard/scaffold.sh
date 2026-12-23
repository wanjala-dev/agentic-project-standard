#!/usr/bin/env bash
# Scaffold a project from the agentic-project-standard kit. Never overwrites an existing file: anything
# already present is listed as SKIPPED so you can merge it by hand. `scaffold.sh --help` lists the options.
#
# This is a launcher: the scaffolding is done by aps, the kit's Go implementation (aps new runs the same
# code). See aps-launch.sh for where aps comes from and how it is verified.
set -euo pipefail
# shellcheck source=aps-launch.sh
. "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/aps-launch.sh"
aps_launch scaffold 1 "$@"
