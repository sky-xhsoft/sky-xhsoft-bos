#!/usr/bin/env bash
# Fallback only if the sandbox terminates browser processes. Same isolated DB/ports.
set -euo pipefail
cd "$(dirname "$0")/.."
exec make e2e
