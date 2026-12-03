#!/usr/bin/env python3
"""Build server/Agent archives, verify their contents, and smoke-test native CLIs."""
import argparse
from datetime import datetime, timezone
import hashlib
import json
import os
from pathlib import Path, PurePosixPath
import re
import shutil
import subprocess
import tarfile
import tempfile

GO_ROOT = Path(__file__).resolve().parents[1]
REPOSITORY = GO_ROOT.parent
TARGETS = {'darwin/amd64', 'darwin/arm64', 'linux/amd64', 'linux/arm64'}


def command(arguments, cwd=GO_ROOT, env=None):
    return subprocess.check_output(arguments, cwd=cwd, env=env, timeout=300).decode().strip()


def digest(path):
    value = hashlib.sha256()
    with path.open('rb') as stream:
        for block in iter(lambda: stream.read(1024 * 1024), b''):
            value.update(block)
    return value.hexdigest()


def source_snapshot():
    paths = command(['git', 'ls-files', '-z', '--cached', '--others', '--exclude-standard'], cwd=REPOSITORY).split('\0')
    selected = set()
    for name in paths:
        if not name:
            continue
        if (name.startswith('docs/') or name == 'cloudnest_go/docs/部署打包与命令行启动.md'
                or name.startswith('cloudnest_go/internal/store/migrations/')
                or (name.startswith('cloudnest_go/') and name.endswith('.go'))
                or name in {'cloudnest_go/go.mod', 'cloudnest_go/go.sum', 'cloudnest_go/.env.example',
                            'cloudnest_go/scripts/release.py', 'cloudnest_go/scripts/release.sh',
                            'scripts/monitor-cloudnest.py'}):
            selected.add(name)
    snapshot = {}
    for name in sorted(selected):
        path = REPOSITORY / name
        if '\n' in name or '\r' in name or path.is_symlink() or not path.is_file():
            raise ValueError('release input must be a regular file with a single-line path')
        snapshot[name] = digest(path)
    return snapshot


def write_json(path, value):
    with path.open('x') as stream:
        json.dump(value, stream, ensure_ascii=False, indent=2)
        stream.write('\n')


def verify_archive(archive_path, name, directory):
    with tarfile.open(archive_path, 'r:gz') as archive:
        members = archive.getmembers()
        if len(members) > 8192 or sum(member.size for member in members) > (2 << 30):
            raise ValueError('release archive exceeds its verification bounds')
        names = set()
        for member in members:
            path = PurePosixPath(member.name)
            if (path.is_absolute() or '..' in path.parts or not path.parts or path.parts[0] != name
                    or not (member.isdir() or member.isfile()) or member.name in names):
                raise ValueError('unexpected release archive member')
            names.add(member.name)
        # Only this just-created archive is extracted, after validating every entry.
        archive.extractall(directory)
    package = directory / name
    expected = {}
    for line in (package / 'SHA256SUMS').read_text().splitlines():
        checksum, relative = line.split('  ', 1)
        if relative in expected or not re.fullmatch('[0-9a-f]{64}', checksum):
            raise ValueError('invalid release checksum inventory')
        expected[relative] = checksum
    actual = {path.relative_to(package).as_posix(): digest(path) for path in package.rglob('*') if path.is_file()}
    actual.pop('SHA256SUMS')
    if actual != expected:
        raise ValueError('release archive contents differ from the checksum inventory')
    for executable in ['cloudnest', 'cloudnest-agent']:
        if not os.access(package / executable, os.X_OK):
            raise ValueError('extracted release binary is not executable')
    if (package / '.env').exists():
        raise ValueError('release contains runtime environment credentials')
    return package


def build(version, output, targets):
    host_os = command(['go', 'env', 'GOHOSTOS'])
    host_arch = command(['go', 'env', 'GOHOSTARCH'])
    version = version or command(['git', 'describe', '--tags', '--always', '--dirty'])
    if not re.fullmatch('[A-Za-z0-9][A-Za-z0-9._+-]{0,79}', version):
        raise ValueError('release version must be 1-80 safe filename characters')
    targets = targets or (['darwin/amd64', 'darwin/arm64', 'linux/amd64', 'linux/arm64']
                          if host_os == 'darwin' else ['linux/amd64', 'linux/arm64'])
    if len(set(targets)) != len(targets) or any(target not in TARGETS for target in targets):
        raise ValueError('select each supported release target at most once')
    if any(target.startswith('darwin/') for target in targets) and host_os != 'darwin':
        raise ValueError('macOS Agent releases require a macOS compiler host for native Keychain support')
    output = output or GO_ROOT / 'dist/release' / version
    if output.exists() or output.is_symlink():
        raise ValueError('release output directory must not already exist')
    output = output.resolve()
    if not output.is_relative_to(GO_ROOT / 'dist') and (REPOSITORY == output or REPOSITORY in output.parents):
        raise ValueError('release output inside the source tree must be under cloudnest_go/dist')
    snapshot = source_snapshot()
    commit = command(['git', 'rev-parse', 'HEAD'])
    dirty = bool(command(['git', 'status', '--porcelain']))
    timestamp = datetime.now(timezone.utc).strftime('%Y-%m-%dT%H:%M:%SZ')
    toolchain = command(['go', 'version'])
    source_digest = hashlib.sha256(json.dumps(snapshot, sort_keys=True).encode()).hexdigest()
    output.mkdir(parents=True, mode=0o700)
    archives = []
    pending = []
    with tempfile.TemporaryDirectory(prefix='.build-', dir=output) as temporary:
        stage = Path(temporary)
        for target in targets:
            goos, goarch = target.split('/')
            name = 'cloudnest_' + version + '_' + goos + '_' + goarch
            package = stage / name
            package.mkdir()
            build_info = {}
            for binary, module in [('cloudnest', './cmd/server'), ('cloudnest-agent', './cmd/agent')]:
                env = dict(os.environ, GOOS=goos, GOARCH=goarch, GOFLAGS='',
                           CGO_ENABLED='1' if binary == 'cloudnest-agent' and goos == 'darwin' else '0')
                flags = '-s -w -X main.buildVersion=' + version + ' -X main.buildCommit=' + commit + ' -X main.buildTime=' + timestamp
                subprocess.run(['go', 'build', '-p=2', '-trimpath', '-buildvcs=true', '-ldflags', flags,
                                '-o', str(package / binary), module], cwd=GO_ROOT, env=env, check=True, timeout=300)
                info = json.loads(command(['go', 'version', '-m', '-json', str(package / binary)]))
                settings = {item['Key']: item['Value'] for item in info['Settings']}
                if settings.get('GOOS') != goos or settings.get('GOARCH') != goarch or settings.get('-race') == 'true':
                    raise ValueError('built binary does not match the requested non-race release target')
                if binary == 'cloudnest-agent' and goos == 'darwin' and settings.get('CGO_ENABLED') != '1':
                    raise ValueError('macOS Agent was built without native Keychain support')
                build_info[binary] = info
            for relative in snapshot:
                if relative.startswith('docs/') or relative == 'cloudnest_go/docs/部署打包与命令行启动.md':
                    destination = package / relative
                    destination.parent.mkdir(parents=True, exist_ok=True)
                    shutil.copyfile(REPOSITORY / relative, destination)
            monitor = package / 'tools/monitor-cloudnest.py'
            monitor.parent.mkdir()
            shutil.copyfile(REPOSITORY / 'scripts/monitor-cloudnest.py', monitor)
            template = (GO_ROOT / '.env.example').read_text()
            lines = template.splitlines(keepends=True)
            if sum(line.startswith('AI_GUIDE_DOC_PATH=') for line in lines) != 1:
                raise ValueError('expected one AI guide path in the environment template')
            (package / '.env.example').write_text(''.join('AI_GUIDE_DOC_PATH=docs/项目功能汇总.md\n' if line.startswith('AI_GUIDE_DOC_PATH=') else line for line in lines))
            (package / 'README.txt').write_text(
                'CloudNest server and Agent release\n'
                'Read cloudnest_go/docs/部署打包与命令行启动.md before starting.\n'
                'Configure a private .env from .env.example; no live credentials are included.\n'
                'Review docs/remediation/MODEL-MIGRATIONS.md before any schema write.\n'
                'Agent: docs/remediation/FRP-AGENT.md; official frpc is separately verified and installed.\n'
                'Health: docs/remediation/OPERATIONAL-HEALTH.md. No service is installed or started by extraction.\n'
                'Monitor: python3 tools/monitor-cloudnest.py --help (Python3.9+; read-only TLS observations).\n')
            write_json(package / 'SOURCE.json', {'files': snapshot, 'sha256': source_digest})
            write_json(package / 'RELEASE.json', {'version': version, 'commit': commit, 'source_dirty': dirty,
                       'build_utc': timestamp, 'toolchain': toolchain, 'target': target,
                       'source_snapshot_sha256': source_digest, 'build_info': build_info,
                       'template_adjustments': {'AI_GUIDE_DOC_PATH': 'docs/项目功能汇总.md'}})
            files = sorted(path for path in package.rglob('*') if path.is_file())
            (package / 'SHA256SUMS').write_text(''.join(digest(path) + '  ' + path.relative_to(package).as_posix() + '\n' for path in files))
            incomplete = output / (name + '.tar.gz.incomplete')
            with tarfile.open(incomplete, 'w:gz') as archive:
                archive.add(package, arcname=name)
            verify_dir = stage / ('verify-' + goos + '-' + goarch)
            verify_dir.mkdir()
            extracted = verify_archive(incomplete, name, verify_dir)
            if digest(extracted / 'tools/monitor-cloudnest.py') != snapshot['scripts/monitor-cloudnest.py']:
                raise ValueError('packaged monitor differs from its source input')
            native = target == host_os + '/' + host_arch
            if native:
                command(['python3', str(extracted / 'tools/monitor-cloudnest.py'), '--help'], cwd=extracted)
                for binary in ['cloudnest', 'cloudnest-agent']:
                    actual = command([str(extracted / binary), 'version'], cwd=extracted)
                    expected = binary + ' version=' + version + ' commit=' + commit + ' build_time=' + timestamp
                    if actual != expected:
                        raise ValueError('native release version smoke test failed')
                invalid = subprocess.run([str(extracted / 'cloudnest-agent'), 'version', 'extra'], cwd=extracted,
                                         capture_output=True, text=True, timeout=10)
                if invalid.returncode == 0 or 'version takes no arguments' not in invalid.stderr:
                    raise ValueError('Agent version command accepted unexpected arguments')
                if sorted(path.name for path in extracted.iterdir()) != sorted(path.name for path in package.iterdir()):
                    raise ValueError('version smoke test created unexpected state')
            final = output / (name + '.tar.gz')
            pending.append((incomplete, final))
            archives.append({'file': final.name, 'bytes': incomplete.stat().st_size, 'sha256': digest(incomplete),
                             'target': target, 'archive_verified': True, 'native_cli_smoke': native})
            print('Verified release ' + target + (' with native CLI smoke' if native else ' (cross-build; not executed)'), flush=True)
        if source_snapshot() != snapshot:
            raise ValueError('release inputs changed while building')
    for incomplete, final in pending:
        incomplete.rename(final)
    index = output / '.release-index.json.incomplete'
    write_json(index, {'version': version, 'commit': commit, 'source_dirty': dirty,
               'build_utc': timestamp, 'toolchain': toolchain, 'source_snapshot_sha256': source_digest, 'archives': archives})
    index.rename(output / 'release-index.json')
    print(output / 'release-index.json')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('version', nargs='?', default='')
    parser.add_argument('--output', type=Path)
    parser.add_argument('--target', action='append', choices=sorted(TARGETS))
    arguments = parser.parse_args()
    try:
        build(arguments.version, arguments.output, arguments.target)
    except (OSError, ValueError, subprocess.SubprocessError, tarfile.TarError) as error:
        parser.exit(1, 'Release failed: ' + str(error) + '\n')
