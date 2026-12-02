"""Real archive-envelope and output-guard tests; real Go binaries are tested by release.py."""
import hashlib
import io
from pathlib import Path
import runpy
import tarfile
import tempfile
import unittest

RELEASE = runpy.run_path(str(Path(__file__).with_name('release.py')))


class ReleaseGuards(unittest.TestCase):
    def setUp(self):
        self.temporary = tempfile.TemporaryDirectory(prefix='cloudnest-release-guards-')
        self.addCleanup(self.temporary.cleanup)
        self.root = Path(self.temporary.name)

    def archive(self, files=None, extra=None, checksum_override=None):
        files = files or {'cloudnest': (b'server-envelope-fixture', 0o755),
                          'cloudnest-agent': (b'agent-envelope-fixture', 0o755)}
        checksums = ''.join(hashlib.sha256(data).hexdigest() + '  ' + name + '\n'
                            for name, (data, _) in sorted(files.items()))
        archive_path = self.root / 'input.tar.gz'
        with tarfile.open(archive_path, 'w:gz') as archive:
            for name, (data, mode) in dict(files, SHA256SUMS=((checksum_override or checksums).encode(), 0o644)).items():
                member = tarfile.TarInfo('pkg/' + name)
                member.size = len(data)
                member.mode = mode
                archive.addfile(member, io.BytesIO(data))
            for member in extra or []:
                archive.addfile(member, io.BytesIO(b''))
        return archive_path

    def verify(self, archive):
        destination = self.root / 'extracted'
        destination.mkdir()
        return RELEASE['verify_archive'](archive, 'pkg', destination)

    def test_regular_envelope_checksums_and_modes(self):
        package = self.verify(self.archive())
        self.assertEqual((package / 'cloudnest').read_bytes(), b'server-envelope-fixture')
        self.assertEqual((package / 'cloudnest-agent').stat().st_mode & 0o777, 0o755)

    def test_checksum_drift_is_rejected(self):
        with self.assertRaisesRegex(ValueError, 'differ'):
            self.verify(self.archive(checksum_override='0' * 64 + '  cloudnest\n'))

    def test_non_executable_binary_is_rejected(self):
        files = {'cloudnest': (b'server', 0o644), 'cloudnest-agent': (b'agent', 0o755)}
        with self.assertRaisesRegex(ValueError, 'not executable'):
            self.verify(self.archive(files=files))

    def test_runtime_environment_is_rejected(self):
        files = {'cloudnest': (b'server', 0o755), 'cloudnest-agent': (b'agent', 0o755),
                 '.env': (b'disposable-test-config', 0o600)}
        with self.assertRaisesRegex(ValueError, 'runtime environment'):
            self.verify(self.archive(files=files))

    def test_paths_links_and_duplicates_are_rejected_before_extraction(self):
        for kind in ['parent', 'absolute', 'wrong-root', 'symlink', 'hardlink', 'duplicate']:
            with self.subTest(kind=kind):
                member = tarfile.TarInfo({'parent': 'pkg/../../escape', 'absolute': str(self.root / 'escape'),
                                         'wrong-root': 'other/file', 'duplicate': 'pkg/cloudnest'}.get(kind, 'pkg/link'))
                if kind in ['symlink', 'hardlink']:
                    member.type = tarfile.SYMTYPE if kind == 'symlink' else tarfile.LNKTYPE
                    member.linkname = '../../escape'
                archive = self.archive(extra=[member])
                destination = self.root / ('extract-' + kind)
                destination.mkdir()
                with self.assertRaisesRegex(ValueError, 'unexpected'):
                    RELEASE['verify_archive'](archive, 'pkg', destination)
                self.assertEqual(list(destination.iterdir()), [])
                self.assertFalse((self.root / 'escape').exists())

    def test_member_count_is_bounded_before_extraction(self):
        extra = [tarfile.TarInfo('pkg/extra-' + str(index)) for index in range(8193)]
        with self.assertRaisesRegex(ValueError, 'bounds'):
            self.verify(self.archive(extra=extra))

    def test_existing_output_and_invalid_inputs_do_not_build_or_write(self):
        output = self.root / 'existing'
        output.mkdir()
        sentinel = output / 'keep.txt'
        sentinel.write_text('retained-release')
        with self.assertRaisesRegex(ValueError, 'already exist'):
            RELEASE['build']('test', output, ['linux/amd64'])
        self.assertEqual(sentinel.read_text(), 'retained-release')
        self.assertEqual(list(output.iterdir()), [sentinel])
        for version, targets in [('../unsafe', ['linux/amd64']),
                                 ('safe', ['linux/amd64', 'linux/amd64']), ('safe', ['windows/amd64'])]:
            with self.subTest(version=version, targets=targets):
                absent = self.root / 'must-not-create'
                with self.assertRaises(ValueError):
                    RELEASE['build'](version, absent, targets)
                self.assertFalse(absent.exists())


if __name__ == '__main__':
    unittest.main()
