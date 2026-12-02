#!/usr/bin/env bash
# Explicit actual local-model + real HTTP/2 transfer acceptance; no model changes.
set -euo pipefail
umask 077
cd "$(dirname "$0")/.."
: "${CLOUDNEST_TEST_MODEL_LOAD_REPORT:?Set a new absolute JSON receipt path}"
if [[ "${CLOUDNEST_TEST_AI_MODEL:-}" != 1 ]]; then
  echo 'Set CLOUDNEST_TEST_AI_MODEL=1 to opt in to actual local inference.' >&2
  exit 2
fi
if [[ "$(uname -s)" == Darwin && -n "${CLOUDNEST_TEST_MYSQL_PREFIX:-}" ]]; then
  python3 scripts/test-macos-backend.py --go-tags integration,aimodel,modelload --filter '^TestModelTransferConcurrentHTTP2$'
  exit $?
fi
./scripts/test-integration.sh -tags=integration,aimodel,modelload -run '^TestModelTransferConcurrentHTTP2$' -timeout=3m
