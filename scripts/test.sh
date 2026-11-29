#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

# One workspace, three modules: the root (v5), v6, and examples. A pattern that
# crosses a module boundary needs the workspace, so this is one command instead
# of a loop.
packages=(./... ./v6/... ./examples/...)
go vet "${packages[@]}"
go test -race -count=1 "${packages[@]}"
