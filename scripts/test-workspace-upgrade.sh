#!/usr/bin/env bash
# Real historical/current binaries, offline backup and a new disposable DB only.
set -euo pipefail
cd "$(dirname "$0")/.."
: "${CLOUDNEST_TEST_UPGRADE_REPORT:?Set an absolute, previously nonexistent JSON report path}"
git diff --quiet -- cloudnest_go/cmd cloudnest_go/internal cloudnest_go/model cloudnest_go/go.mod cloudnest_go/go.sum
git diff --cached --quiet -- cloudnest_go/cmd cloudnest_go/internal cloudnest_go/model cloudnest_go/go.mod cloudnest_go/go.sum
if [[ -n "$(git ls-files --others --exclude-standard -- cloudnest_go/cmd cloudnest_go/internal cloudnest_go/model)" ]]; then
  echo 'Commit production sources before recording an upgrade build manifest.' >&2
  exit 1
fi
work=$(mktemp -d "${TMPDIR:-/tmp}/cloudnest-workspace-upgrade.XXXXXX")
trap 'rm -rf -- "$work"' EXIT
baseline=6e2c8792b343f41348bc728f6eb2accab51a010b
head=$(git rev-parse HEAD)
mkdir "$work/before"
git archive "$baseline" cloudnest_go > "$work/before.tar"
tar -xf "$work/before.tar" -C "$work/before"
go -C "$work/before/cloudnest_go" build -race -trimpath -buildvcs=false -o "$work/cloudnest-before" ./cmd/server
go -C cloudnest_go build -race -trimpath -buildvcs=false -o "$work/cloudnest-after" ./cmd/server
python3 - "$work" "$baseline" "$head" <<'PY'
import hashlib, json, pathlib, subprocess, sys
work = pathlib.Path(sys.argv[1])
def sha(path):
    digest = hashlib.sha256()
    with path.open('rb') as source:
        for block in iter(lambda: source.read(65536), b''): digest.update(block)
    return digest.hexdigest()
manifest = dict(before_commit=sys.argv[2], after_commit=sys.argv[3],
    before_archive_sha256=sha(work/'before.tar'),
    before_binary_sha256=sha(work/'cloudnest-before'),
    after_binary_sha256=sha(work/'cloudnest-after'),
    go_version=subprocess.check_output(['go', 'version'], text=True).strip())
(work/'manifest.json').write_text(json.dumps(manifest, indent=2)+'\n')
PY
export CLOUDNEST_TEST_WORKSPACE_BEFORE="$work/cloudnest-before"
export CLOUDNEST_TEST_WORKSPACE_AFTER="$work/cloudnest-after"
export CLOUDNEST_TEST_WORKSPACE_MANIFEST="$work/manifest.json"
if [[ "$(uname -s)" == Darwin && -n "${CLOUDNEST_TEST_MYSQL_PREFIX:-}" ]]; then
  exec_status=0
  python3 scripts/test-macos-backend.py --go-tags integration,legacyupgrade --filter '^TestLegacyWorkspaceUpgradePreservesFilesAndAuthorization$' || exec_status=$?
  exit "$exec_status"
fi
./scripts/test-integration.sh -tags=integration,legacyupgrade -run '^TestLegacyWorkspaceUpgradePreservesFilesAndAuthorization$' -timeout=3m
