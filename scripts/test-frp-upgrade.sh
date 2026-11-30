#!/usr/bin/env bash
# Compile the real pre-ledger server and exercise migration in disposable MySQL.
set -euo pipefail
cd "$(dirname "$0")/.."
git diff --quiet -- cloudnest_go/cmd cloudnest_go/internal cloudnest_go/model cloudnest_go/go.mod cloudnest_go/go.sum
git diff --cached --quiet -- cloudnest_go/cmd cloudnest_go/internal cloudnest_go/model cloudnest_go/go.mod cloudnest_go/go.sum
if [[ -n "$(git ls-files --others --exclude-standard -- cloudnest_go/cmd cloudnest_go/internal cloudnest_go/model)" ]]; then
  echo 'Commit production sources before recording a historical FRP upgrade.' >&2
  exit 1
fi
work=$(mktemp -d "${TMPDIR:-/tmp}/cloudnest-frp-upgrade.XXXXXX")
trap 'rm -rf -- "$work"' EXIT
baseline=50ac977d416823487ee8ba2bdb63462610ad930c
mkdir "$work/baseline"
git archive "$baseline" cloudnest_go | tar -xf - -C "$work/baseline"
go -C "$work/baseline/cloudnest_go" build -race -trimpath -buildvcs=false -o "$work/cloudnest-before" ./cmd/server
go -C cloudnest_go build -race -trimpath -buildvcs=false -o "$work/cloudnest-after" ./cmd/server
python3 - "$work" "$baseline" "$(git rev-parse HEAD)" <<'PY'
import hashlib, json, pathlib, subprocess, sys
work = pathlib.Path(sys.argv[1])
def sha(path):
    digest = hashlib.sha256()
    with path.open('rb') as source:
        for block in iter(lambda: source.read(65536), b''): digest.update(block)
    return digest.hexdigest()
print(json.dumps(dict(before_commit=sys.argv[2], after_commit=sys.argv[3],
    before_binary_sha256=sha(work/'cloudnest-before'),
    after_binary_sha256=sha(work/'cloudnest-after'),
    go_version=subprocess.check_output(['go', 'version'], text=True).strip())))
PY
export CLOUDNEST_TEST_FRP_BEFORE="$work/cloudnest-before"
export CLOUDNEST_TEST_FRP_AFTER="$work/cloudnest-after"
if [[ "$(uname -s)" == Darwin && -n "${CLOUDNEST_TEST_MYSQL_PREFIX:-}" ]]; then
  python3 scripts/test-macos-backend.py --go-tags integration,frpupgrade --filter '^TestFRPUpgradeFromPreLedgerRelease$'
  exit $?
fi
./scripts/test-integration.sh -tags=integration,frpupgrade -run '^TestFRPUpgradeFromPreLedgerRelease$'
