#!/usr/bin/env bash
# Search and index control protocol/ACL tests using disposable DB/Redis.
set -euo pipefail
# The build tag excludes real-model/scale suites. Match every AI family so new
# generation, summary and HTTP-boundary regressions cannot silently miss CI.
exec "$(dirname "$0")/test-integration.sh" -tags=integration,aisearch -run '^TestAI' -timeout=3m "$@"
