import shutil
import tempfile
import unittest
from pathlib import Path

from release import VERSION_LINES, next_version, prepare, summary
from security import Finding

ROOT = Path(__file__).resolve().parent.parent


class ReleaseTest(unittest.TestCase):
    def setUp(self):
        self.root = Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.root)
        for name, line in VERSION_LINES.items():
            (self.root / name).parent.mkdir(parents=True, exist_ok=True)
            (self.root / name).write_bytes(f'first\r\n{line.format("0.9.8")}\r\nlast 0.9.8\r\n'.encode())
        (self.root / 'CHANGELOG.md').write_bytes(b'# Changelog\n\n## [0.9.8] - 2026-12-27\n\n- old\n')

    def test_next_version(self):
        for version, expected in (('0.9.8', '0.9.8.1'), ('0.9.8.1', '0.9.8.2'), ('0.9.8.9', '0.9.8.10')):
            self.assertEqual(next_version(version), expected)
        for version in ('0.9', '1.0.0-dev', 'v0.9.8', '0.9.8.1.1'):
            with self.subTest(version=version), self.assertRaises(ValueError):
                next_version(version)

    def test_prepare(self):
        prepare(self.root, '0.9.8.1', '2027-01-03', ['`stdlib`: CVE-2'])
        for name, line in VERSION_LINES.items():
            self.assertEqual((self.root / name).read_bytes().decode(),
                             f'first\r\n{line.format("0.9.8.1")}\r\nlast 0.9.8\r\n', name)
        self.assertEqual((self.root / 'CHANGELOG.md').read_text(),
                         '# Changelog\n\n## [0.9.8.1] - 2027-01-03\n\n### Security\n\n'
                         '- **Dependencies updated** — fixes for known vulnerabilities:\n'
                         '  - `stdlib`: CVE-2\n\n'
                         '## [0.9.8] - 2026-12-27\n\n- old\n')

    def test_nothing_is_written_if_a_file_has_another_version(self):
        path = self.root / 'swagger/swagger.yml'
        path.write_text('version: 0.9.7\n')
        before = {name: (self.root / name).read_bytes() for name in VERSION_LINES}
        with self.assertRaises(ValueError):
            prepare(self.root, '0.9.8.1', '2027-01-03', [])
        self.assertEqual(before, {name: (self.root / name).read_bytes() for name in VERSION_LINES})

    def test_the_files_of_the_repository_fit(self):
        for name in (*VERSION_LINES, 'CHANGELOG.md'):
            (self.root / name).write_bytes((ROOT / name).read_bytes())
        prepare(self.root, '99.0.0.1', '2027-01-03', [])
        self.assertIn('99.0.0.1', (self.root / 'lib/version.go').read_text())

    def test_summary_groups_by_package(self):
        self.assertEqual(summary({Finding('go', 'openvpn-ui', 'stdlib', 'CVE-3'),
                                  Finding('qrencode', 'qrencode', 'stdlib', 'CVE-2'),
                                  Finding('go', 'openvpn-ui', 'stdlib', 'CVE-2'),
                                  Finding('alpine', 'os', 'busybox', 'CVE-1')}),
                         ['`busybox`: CVE-1', '`stdlib`: CVE-2, CVE-3'])


if __name__ == '__main__':
    unittest.main()
