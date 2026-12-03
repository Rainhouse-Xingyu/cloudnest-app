#!/usr/bin/env python3
"""Build a read-only CloudNest DMG and verify a private installation copy."""
import argparse
from datetime import datetime, timezone
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import platform
import plistlib
import re
import shutil
import subprocess
import sys
import tempfile

SPEC = importlib.util.spec_from_file_location('cloudnest_app_package', Path(__file__).with_name('package-macos-app.py'))
APP = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(APP)

INSTALL_TEXT = '''CloudNest macOS 安装说明

将 CloudNest.app 拖到 Applications；若没有系统目录写权限，可复制到自己的 ~/Applications。
请先退出已运行的 CloudNest，再处理同名应用；替换前保留旧版应用，以便核实兼容性。
仅替换应用本体，不删除钥匙串、Application Support、传输检查点或服务器数据。
运行系统要求、版本及摘要见镜像旁的 CloudNest-dmg.json。

此构建用于本地开发/毕业设计验证。ad-hoc 签名和镜像校验不代表 Developer ID 分发签名或 Apple 公证。
若系统拒绝运行，请核对来源、摘要和签名，按项目发行说明处理；不要关闭 Gatekeeper 或批量移除隔离属性。
正式对外分发须使用 Developer ID 签名、Apple 公证并装订票据，再重新核验最终镜像。
首次打开应用可能要求访问 CloudNest 会话钥匙串；只对你确认来源的构建授权。
没有安装/删除服务，不捆绑后端、数据库、模型或设备凭据。
'''


def command(*args, timeout=120):
    result = subprocess.run(args, stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=timeout)
    # macOS 27 emits hdiutil deprecation notices on stderr. They remain visible
    # diagnostics, but must never be concatenated into machine-readable plist.
    if result.stderr:
        sys.stderr.buffer.write(result.stderr)
        sys.stderr.buffer.flush()
    result.check_returncode()
    return result.stdout


def mounted_images():
    return plistlib.loads(command('/usr/bin/hdiutil', 'info', '-plist'))['images']


def detach_created_image(image):
    # Inspect authoritative mount state even after an interrupted/failed attach.
    # Detach only the exact image created by this invocation, never other disks.
    for record in mounted_images():
        raw = record.get('image-path')
        if raw and Path(raw).resolve() == image.resolve():
            # An attach may have created the disk device but failed before
            # mounting its volume. Detach that exact image's whole device too.
            devices = [e.get('dev-entry', '') for e in record.get('system-entities', [])]
            whole = next((value for value in devices if re.fullmatch(r'/dev/disk\d+', value)), None)
            if whole is None:
                raise ValueError('cannot identify the created image device; retained for inspection')
            command('/usr/bin/hdiutil', 'detach', whole)


def verify_image(image, expected, directory):
    command('/usr/bin/hdiutil', 'verify', str(image))
    mount = directory / 'mounted'
    mount.mkdir()
    try:
        attached = plistlib.loads(command('/usr/bin/hdiutil', 'attach', '-readonly', '-nobrowse',
                                         '-noautoopen', '-plist', '-mountpoint', str(mount), str(image)))
        if not any(e.get('mount-point') and Path(e['mount-point']).resolve() == mount.resolve()
                   for e in attached.get('system-entities', [])):
            raise ValueError('created image did not mount at the private destination')
        if not os.statvfs(mount).f_flag & os.ST_RDONLY:
            raise ValueError('image must mount read-only')
        app = mount / 'CloudNest.app'
        info, architectures = APP.verify(app)
        if APP.bundle_manifest(app) != expected:
            raise ValueError('mounted app differs from the original bundle')
        link = mount / 'Applications'
        if not link.is_symlink() or os.readlink(link) != '/Applications':
            raise ValueError('Applications shortcut changed')
        if (mount / '安装说明.txt').read_text() != INSTALL_TEXT:
            raise ValueError('installation instructions changed')
        installed = directory / 'private Applications' / 'CloudNest.app'
        installed.parent.mkdir(mode=0o700)
        command('/usr/bin/ditto', str(app), str(installed))
        installed_info, installed_architectures = APP.verify(installed)
        if (installed_info != info or installed_architectures != architectures
                or APP.bundle_manifest(installed) != expected):
            raise ValueError('installed copy differs from the mounted app')
        return {'read_only_mount': True, 'mounted_and_copied_signature': 'strict codesign passed',
                'private_installation_copy_matches': True, 'architectures': architectures,
                'launch': 'not performed; no session Keychain or application data accessed'}
    finally:
        detach_created_image(image)


def package(app, output):
    if platform.system() != 'Darwin':
        raise ValueError('DMG packaging requires native macOS tools')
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
    info, architectures = APP.verify(app)
    before = APP.bundle_manifest(app)
    output.mkdir(mode=0o700)
    work = Path(tempfile.mkdtemp(prefix='.dmg-', dir=output))
    image = output / '.CloudNest.incomplete.dmg'
    try:
        stage = work / 'payload'
        stage.mkdir()
        command('/usr/bin/ditto', str(app), str(stage / 'CloudNest.app'))
        if APP.bundle_manifest(stage / 'CloudNest.app') != before:
            raise ValueError('staged bundle differs from the original app')
        (stage / 'Applications').symlink_to('/Applications', target_is_directory=True)
        (stage / '安装说明.txt').write_text(INSTALL_TEXT)
        command('/usr/bin/hdiutil', 'create', '-fs', 'HFS+', '-format', 'UDZO', '-volname',
                'CloudNest', '-srcfolder', str(stage), str(image), timeout=180)
        checks = verify_image(image, before, work)
        if APP.bundle_manifest(app) != before:
            raise ValueError('original bundle changed during image creation')
    finally:
        # A failed detach deliberately leaves the private work directory for
        # inspection; never recursively clean a still-mounted filesystem.
        detach_created_image(image)
        shutil.rmtree(work)
    receipt = {'schema': 1, 'verified_utc': datetime.now(timezone.utc).isoformat(),
               'packaging_checkout_commit': APP.command('/usr/bin/git', '-C', str(APP.ROOT), 'rev-parse', 'HEAD').strip(),
               'packaging_checkout_dirty': bool(APP.command('/usr/bin/git', '-C', str(APP.ROOT), 'status', '--porcelain').strip()),
               'build_provenance': 'not inferred from packaging checkout; associate with build evidence',
               'bundle_identifier': info['CFBundleIdentifier'], 'version': info.get('CFBundleShortVersionString'),
               'build': info.get('CFBundleVersion'), 'minimum_macos': info.get('LSMinimumSystemVersion'),
               'architectures': architectures, 'executable_sha256': APP.sha256(app / 'Contents/MacOS/CloudNest'),
               'bundle_manifest_sha256': hashlib.sha256(json.dumps(before, ensure_ascii=True, separators=(',', ':')).encode()).hexdigest(),
               'image': 'CloudNest.dmg', 'image_bytes': image.stat().st_size, 'image_sha256': APP.sha256(image),
               'checks': checks, 'distribution_signing_and_notarization': 'not assessed',
               'installation_scope': 'copied from mounted image to a private temporary Applications directory; no real Applications replacement'}
    image.rename(output / 'CloudNest.dmg')
    temporary = output / '.CloudNest-dmg.json.incomplete'
    descriptor = os.open(temporary, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    with os.fdopen(descriptor, 'w') as stream:
        json.dump(receipt, stream, ensure_ascii=False, indent=2)
        stream.write('\n')
        stream.flush()
        os.fsync(stream.fileno())
    temporary.rename(output / 'CloudNest-dmg.json')
    print(output / 'CloudNest.dmg')
    print(output / 'CloudNest-dmg.json')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('app', type=Path)
    parser.add_argument('output_directory', type=Path, help='new directory with an existing parent')
    args = parser.parse_args()
    try:
        package(args.app, args.output_directory)
    except (OSError, ValueError, subprocess.SubprocessError) as error:
        parser.exit(1, 'DMG packaging failed: ' + str(error) + '\n')
