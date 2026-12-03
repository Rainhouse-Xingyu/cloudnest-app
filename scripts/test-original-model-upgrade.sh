#!/usr/bin/env bash
# Original initializer, current production CLI and new disposable services only.
set -euo pipefail
umask 077
cd "$(dirname "$0")/.."
git diff --quiet -- cloudnest_go/cmd cloudnest_go/internal cloudnest_go/model cloudnest_go/go.mod cloudnest_go/go.sum
git diff --cached --quiet -- cloudnest_go/cmd cloudnest_go/internal cloudnest_go/model cloudnest_go/go.mod cloudnest_go/go.sum
if [[ -n "$(git ls-files --others --exclude-standard -- cloudnest_go/cmd cloudnest_go/internal cloudnest_go/model)" ]]; then
  echo 'Commit production sources before the original-model upgrade rehearsal.' >&2
  exit 1
fi
work=$(mktemp -d "${TMPDIR:-/tmp}/cloudnest-original-upgrade.XXXXXX")
trap 'rm -rf -- "$work"' EXIT
python3 scripts/prepare-original-model-fixture.py --directory "$work"
export CLOUDNEST_TEST_ORIGINAL_BINARY="$work/cloudnest-before"
export CLOUDNEST_TEST_ORIGINAL_MANIFEST="$work/manifest.json"
if [[ "$(uname -s)" == Darwin && -n "${CLOUDNEST_TEST_MYSQL_PREFIX:-}" ]]; then
  python3 scripts/test-macos-backend.py --go-tags integration,originalupgrade --filter '^TestOriginalModelInitializerUpgrade$'
  exit $?
fi
./scripts/test-integration.sh -tags=integration,originalupgrade -run '^TestOriginalModelInitializerUpgrade$' -timeout=3m
