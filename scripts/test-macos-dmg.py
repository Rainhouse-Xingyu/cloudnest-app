#!/usr/bin/env python3
"""Verify a real DMG round trip, rejected inputs and unmounted-device cleanup."""
import argparse
import importlib.util
import json
from pathlib import Path
import plistlib
import subprocess
import sys
import tempfile

SCRIPT = Path(__file__).with_name('package-macos-dmg.py')
SPEC = importlib.util.spec_from_file_location('cloudnest_dmg_package', SCRIPT)
DMG = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(DMG)


def invoke(app, output):
    return subprocess.run([sys.executable, str(SCRIPT), str(app), str(output)],
                          capture_output=True, text=True, timeout=300)


def validate(app, output):
    original = DMG.APP.bundle_manifest(app)
    response = invoke(app, output)
    assert response.returncode == 0, response.stdout + response.stderr
    receipt = json.loads((output / 'CloudNest-dmg.json').read_text())
    image = output / 'CloudNest.dmg'
    assert DMG.APP.sha256(image) == receipt['image_sha256']
    assert receipt['checks']['read_only_mount'] and receipt['checks']['private_installation_copy_matches']
    assert receipt['executable_sha256'] == DMG.APP.sha256(app / 'Contents/MacOS/CloudNest')
    assert receipt['architectures'] == ['arm64', 'x86_64']
    assert sorted(p.name for p in output.iterdir()) == ['CloudNest-dmg.json', 'CloudNest.dmg']
    assert (output / 'CloudNest-dmg.json').stat().st_mode & 0o777 == 0o600
    cases = []
    with tempfile.TemporaryDirectory(prefix='cloudnest-dmg-guards-') as directory:
        stage = Path(directory)
        before = {p.name: DMG.APP.sha256(p) for p in output.iterdir()}
        response = invoke(app, output)
        assert response.returncode != 0 and 'must not already exist' in response.stderr
        assert before == {p.name: DMG.APP.sha256(p) for p in output.iterdir()}
        cases.append({'case': 'existing-output-preserved', 'passed': True})

        for name, source, destination, message in [
            ('inside-bundle', app, app / 'must-not-create-dmg', 'must be outside'),
            ('symlink-app', stage / 'CloudNest.app', stage / 'symlink-output', 'must not be a symbolic link'),
        ]:
            if name == 'symlink-app':
                source.symlink_to(app, target_is_directory=True)
            response = invoke(source, destination)
            assert response.returncode != 0 and message in response.stderr, (name, response.stderr)
            assert not destination.exists(), name
            cases.append({'case': name, 'passed': True, 'output_created': False})

        corrupt = stage / 'corrupt.dmg'
        DMG.command('/bin/cp', str(image), str(corrupt))
        with corrupt.open('r+b') as stream:
            stream.seek(corrupt.stat().st_size // 2)
            value = stream.read(1)
            stream.seek(-1, 1)
            stream.write(bytes([value[0] ^ 1]))
        check = stage / 'corrupt-check'
        check.mkdir()
        try:
            DMG.verify_image(corrupt, original, check)
            raise AssertionError('corrupted DMG accepted')
        except subprocess.CalledProcessError:
            pass
        assert not list(check.iterdir()), 'corrupt image reached mount/copy stage'
        cases.append({'case': 'corrupt-image-rejected-before-mount', 'passed': True})

        # Exercise the failure window that has a device but no mount-point.
        # Use only this just-created image and never detach unrelated disks.
        attached = plistlib.loads(DMG.command('/usr/bin/hdiutil', 'attach', '-readonly', '-nomount',
                                             '-noautoopen', '-plist', str(image)))
        try:
            assert attached.get('system-entities')
            assert not any(e.get('mount-point') for e in attached['system-entities'])
            assert any(Path(r.get('image-path', '/')).resolve() == image.resolve() for r in DMG.mounted_images())
        finally:
            DMG.detach_created_image(image)
        assert not any(Path(r.get('image-path', '/')).resolve() == image.resolve() for r in DMG.mounted_images())
        cases.append({'case': 'attached-without-volume-device-detached', 'passed': True})

    assert DMG.APP.bundle_manifest(app) == original
    with (output / 'CloudNest-dmg-tests.json').open('x') as stream:
        json.dump({'real_readonly_mount_and_installation_copy': True, 'cases': cases,
                   'original_bundle_unchanged': True, 'no_application_launch': True}, stream, indent=2)
        stream.write('\n')
    print('Actual DMG mount, private installation copy and five guard cases passed')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('app', type=Path)
    parser.add_argument('output_directory', type=Path)
    args = parser.parse_args()
    validate(args.app, args.output_directory)
