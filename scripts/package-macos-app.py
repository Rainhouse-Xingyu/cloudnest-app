#!/usr/bin/env python3
"""Package a built CloudNest.app and verify the extracted bundle before publishing."""
import argparse
from datetime import datetime, timezone
import hashlib
import json
import os
from pathlib import Path
import platform
import plistlib
import stat
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]


def command(*arguments, timeout=30):
    return subprocess.check_output(arguments, stderr=subprocess.STDOUT, timeout=timeout).decode()


def sha256(path):
    digest = hashlib.sha256()
    with path.open('rb') as stream:
        for block in iter(lambda: stream.read(1024 * 1024), b''):
            digest.update(block)
    return digest.hexdigest()


def bundle_manifest(app):
    entries = []
    for directory, dirs, files in os.walk(app, followlinks=False):
        for path in [Path(directory)] + [Path(directory) / name for name in sorted(dirs + files)]:
            relative = path.relative_to(app).as_posix()
            info = path.lstat()
            if stat.S_ISLNK(info.st_mode):
                entry = [relative, 'link', os.readlink(path)]
            elif stat.S_ISREG(info.st_mode):
                entry = [relative, 'file', stat.S_IMODE(info.st_mode), info.st_size, sha256(path)]
            elif stat.S_ISDIR(info.st_mode):
                entry = [relative, 'directory', stat.S_IMODE(info.st_mode)]
            else:
                raise ValueError('bundle contains a special file')
            entries.append(entry)
    # Directory entries are encountered as both parent children and walk roots.
    return sorted({entry[0]: entry for entry in entries}.values())


def verify(app):
    command('/usr/bin/codesign', '--verify', '--deep', '--strict', str(app))
    with (app / 'Contents/Info.plist').open('rb') as stream:
        info = plistlib.load(stream)
    if info.get('CFBundleIdentifier') != 'org.cloudnest.macos' or info.get('CFBundleExecutable') != 'CloudNest':
        raise ValueError('expected the shipping CloudNest application')
    executable = app / 'Contents/MacOS/CloudNest'
    if executable.is_symlink() or not executable.is_file():
        raise ValueError('expected a regular CloudNest executable')
    if not os.access(executable, os.X_OK):
        raise ValueError('CloudNest binary must be executable')
    architectures = sorted(command('/usr/bin/lipo', '-archs', str(executable)).split())
    if architectures != ['arm64', 'x86_64']:
        raise ValueError('expected a Universal arm64/x86_64 application')
    return info, architectures


def package(app, output):
    if platform.system() != 'Darwin':
        raise ValueError('macOS packaging requires native codesign, lipo and ditto')
    if app.is_symlink():
        raise ValueError('application must not be a symbolic link')
    app = app.resolve(strict=True)
    if app.name != 'CloudNest.app' or not app.is_dir():
        raise ValueError('expected a built CloudNest.app directory')
    if output.exists() or output.is_symlink():
        raise ValueError('output directory must not already exist')
    output = output.resolve()
    if app in output.parents:
        raise ValueError('output directory must be outside the application bundle')
    info, architectures = verify(app)
    before = bundle_manifest(app)
    output.mkdir(mode=0o700)  # Exclusive; never overwrite an earlier package.
    incomplete = output / '.CloudNest.zip.incomplete'
    command('/usr/bin/ditto', '-c', '-k', '--sequesterRsrc', '--keepParent',
            str(app), str(incomplete), timeout=120)
    with tempfile.TemporaryDirectory(prefix='.verify-', dir=output) as directory:
        command('/usr/bin/ditto', '-x', '-k', str(incomplete), directory, timeout=120)
        extracted = Path(directory) / 'CloudNest.app'
        extracted_info, extracted_architectures = verify(extracted)
        if extracted_info != info or extracted_architectures != architectures:
            raise ValueError('extracted bundle metadata changed')
        if bundle_manifest(extracted) != before or bundle_manifest(app) != before:
            raise ValueError('bundle changed during archive round trip')
    bundle_digest = hashlib.sha256(json.dumps(before, ensure_ascii=True, separators=(',', ':')).encode()).hexdigest()
    commit = command('/usr/bin/git', '-C', str(ROOT), 'rev-parse', 'HEAD').strip()
    dirty = bool(command('/usr/bin/git', '-C', str(ROOT), 'status', '--porcelain').strip())
    receipt = {
        'schema': 1,
        'verified_utc': datetime.now(timezone.utc).isoformat(),
        # Checkout context is not proof that an arbitrary supplied app was built
        # from it. CI associates its preceding build with the same checked-out run.
        'packaging_checkout_commit': commit,
        'packaging_checkout_dirty': dirty,
        'build_provenance': 'not inferred from packaging checkout; associate with the build run',
        'bundle_identifier': info['CFBundleIdentifier'],
        'version': info.get('CFBundleShortVersionString'),
        'build': info.get('CFBundleVersion'),
        'minimum_macos': info.get('LSMinimumSystemVersion'),
        'architectures': architectures,
        'bundle_manifest_sha256': bundle_digest,
        'bundle_entries': len(before),
        'executable_sha256': sha256(app / 'Contents/MacOS/CloudNest'),
        'archive': 'CloudNest.zip',
        'archive_bytes': incomplete.stat().st_size,
        'archive_sha256': sha256(incomplete),
        'original_and_extracted_signature': 'codesign --verify --deep --strict passed',
        'notarization': 'not assessed',
    }
    incomplete.rename(output / 'CloudNest.zip')
    # The receipt is the completion record; interrupted/failed runs do not have it.
    receipt_path = output / '.CloudNest-package.json.incomplete'
    descriptor = os.open(receipt_path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    with os.fdopen(descriptor, 'w') as stream:
        json.dump(receipt, stream, indent=2)
        stream.write('\n')
        stream.flush()
        os.fsync(stream.fileno())
    receipt_path.rename(output / 'CloudNest-package.json')
    print(output / 'CloudNest.zip')
    print(output / 'CloudNest-package.json')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('app', type=Path)
    parser.add_argument('output_directory', type=Path, help='new directory with an existing parent')
    arguments = parser.parse_args()
    try:
        package(arguments.app, arguments.output_directory)
    except (OSError, ValueError, subprocess.SubprocessError) as error:
        parser.exit(1, 'Packaging failed: ' + str(error) + '\n')
