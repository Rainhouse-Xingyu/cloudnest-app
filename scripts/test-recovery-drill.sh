#!/usr/bin/env bash
# SQL backup/restore and credential fencing in brand-new private services only.
set -euo pipefail
umask 077
cd "$(dirname "$0")/.."
: "${CLOUDNEST_TEST_RECOVERY_REPORT:?Set a new absolute JSON receipt path}"
if [[ "$(uname -s)" == Darwin && -n "${CLOUDNEST_TEST_MYSQL_PREFIX:-}" ]]; then
  python3 scripts/test-macos-backend.py --go-tags integration,legacyupgrade,recoverydrill --filter '^TestRecoveryDrillRotatesSessionsAndReenrollsAgents$'
  exit $?
fi
./scripts/test-integration.sh -tags=integration,legacyupgrade,recoverydrill -run '^TestRecoveryDrillRotatesSessionsAndReenrollsAgents$' -timeout=3m
