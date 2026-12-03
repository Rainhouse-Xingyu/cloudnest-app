#!/usr/bin/env python3
"""Exercise packaging with a real signed Universal app and disposable damaged copies."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import plistlib
import subprocess
import sys
import tempfile

PACKAGER = Path(__file__).with_name('package-macos-app.py')


def digest(path):
    value = hashlib.sha256()
    with path.open('rb') as stream:
        for block in iter(lambda: stream.read(1024 * 1024), b''):
            value.update(block)
    return value.hexdigest()


def invoke(app, output):
    return subprocess.run([sys.executable, str(PACKAGER), str(app), str(output)],
                          capture_output=True, text=True, timeout=180)


def validate(app, output):
    original = digest(app / 'Contents/MacOS/CloudNest')
    result = invoke(app, output)
    assert result.returncode == 0, result.stdout + result.stderr
    receipt = json.loads((output / 'CloudNest-package.json').read_text())
    assert digest(output / 'CloudNest.zip') == receipt['archive_sha256']
    assert receipt['executable_sha256'] == original
    assert sorted(path.name for path in output.iterdir()) == ['CloudNest-package.json', 'CloudNest.zip']
    assert (output / 'CloudNest-package.json').stat().st_mode & 0o777 == 0o600
    cases = []
    with tempfile.TemporaryDirectory(prefix='cloudnest-package-guards-') as directory:
        stage = Path(directory)

        def reject(name, source, destination, message):
            response = invoke(source, destination)
            assert response.returncode != 0 and message in response.stderr, (name, response.stdout, response.stderr)
            assert not destination.exists(), name
            cases.append({'case': name, 'exit_code': response.returncode, 'output_created': False})

        def copy(name):
            copied = stage / name / 'CloudNest.app'
            copied.parent.mkdir()
            subprocess.run(['/usr/bin/ditto', str(app), str(copied)], check=True, timeout=30)
            return copied

        def sign(copied):
            subprocess.run(['/usr/bin/codesign', '--force', '--sign', '-', str(copied)],
                           check=True, capture_output=True, timeout=30)

        before = {path.name: digest(path) for path in output.iterdir()}
        response = invoke(app, output)
        assert response.returncode != 0 and 'must not already exist' in response.stderr
        assert before == {path.name: digest(path) for path in output.iterdir()}
        cases.append({'case': 'existing-output', 'exit_code': response.returncode, 'existing_files_unchanged': True})
        reject('output-inside-bundle', app, app / 'packaging-must-not-create', 'must be outside')
        link = stage / 'CloudNest.app'
        link.symlink_to(app, target_is_directory=True)
        reject('app-symlink', link, stage / 'link-output', 'must not be a symbolic link')

        damaged = copy('tampered')
        with (damaged / 'Contents/MacOS/CloudNest').open('r+b') as stream:
            stream.seek(65536)
            value = stream.read(1)
            assert value
            stream.seek(65536)
            stream.write(bytes([value[0] ^ 1]))
        reject('tampered-signature', damaged, stage / 'tampered-output', 'codesign')

        non_executable = copy('non-executable')
        (non_executable / 'Contents/MacOS/CloudNest').chmod(0o644)
        reject('non-executable', non_executable, stage / 'non-executable-output', 'must be executable')

        wrong = copy('wrong-id')
        info_path = wrong / 'Contents/Info.plist'
        info = plistlib.loads(info_path.read_bytes())
        info['CFBundleIdentifier'] = 'org.cloudnest.packaging-test.invalid'
        info_path.write_bytes(plistlib.dumps(info))
        sign(wrong)
        reject('wrong-bundle-id', wrong, stage / 'wrong-id-output', 'expected the shipping CloudNest')

        thin = copy('thin')
        executable = thin / 'Contents/MacOS/CloudNest'
        thinned = stage / 'thin-binary'
        subprocess.run(['/usr/bin/lipo', str(executable), '-thin', 'arm64', '-output', str(thinned)], check=True, timeout=30)
        os.replace(thinned, executable)
        sign(thin)
        reject('single-architecture', thin, stage / 'thin-output', 'expected a Universal')

    assert digest(app / 'Contents/MacOS/CloudNest') == original
    with (output / 'CloudNest-package-tests.json').open('x') as stream:
        json.dump({'positive_round_trip': True, 'negative_cases': cases, 'original_executable_unchanged': True}, stream, indent=2)
        stream.write('\n')
    print('Actual archive round trip and seven rejection cases passed')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('app', type=Path)
    parser.add_argument('output_directory', type=Path)
    arguments = parser.parse_args()
    validate(arguments.app.resolve(strict=True), arguments.output_directory.resolve())
