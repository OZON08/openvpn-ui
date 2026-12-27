import contextlib
import io
import json
import re
import tempfile
import unittest
from pathlib import Path

from security import Finding, candidate_ok, decide, findings, go_version, listing, main, version

APK = Finding('alpine', 'os', 'busybox', 'CVE-1')
GO = Finding('go', 'openvpn-ui', 'stdlib', 'CVE-2')
QR = Finding('qrencode', 'qrencode', 'stdlib', 'CVE-3')
CLEAN = {'Results': [{'Class': 'os-pkgs', 'Target': 'image (alpine 3.25.1)'}]}


def report(kind, target, package, cve):
    return {'Results': [*CLEAN['Results'], {
        'Class': kind, 'Target': target, 'Vulnerabilities': [{'PkgName': package, 'VulnerabilityID': cve}]}]}


class DecideTest(unittest.TestCase):
    def test_decisions(self):
        for found, changed, expected in (
            (set(), [], 'none'),
            (set(), ['go.mod'], 'none'),
            ({APK}, [], 'rebuild'),
            ({APK}, ['controllers/login.go'], 'rebuild'),
            ({GO}, [], 'issue'),  # the fix is not merged yet
            ({GO}, ['docs/a.md', 'README.md', '.github/workflows/test.yml'], 'issue'),  # nothing that fixes it
            ({GO}, ['go.mod', 'vendor/x/y.go', 'Dockerfile.ci'], 'patch'),
            ({GO}, ['go.mod', 'docs/a.md', 'ci/security.py'], 'patch'),
            ({GO}, ['go.mod', 'dev/dev.sh', '.gitignore', '.dockerignore', 'LICENSE'], 'patch'),
            ({GO}, ['go.mod', 'controllers/login.go'], 'issue'),
            ({GO}, ['go.mod', 'controllers/README.md.go'], 'issue'),
            ({GO, APK}, [], 'rebuild'),  # an open Go finding does not block Alpine
            ({GO, APK}, ['go.mod', 'controllers/login.go'], 'rebuild'),
            ({GO, APK}, ['go.mod'], 'patch'),
            ({QR}, [], 'issue'),
            ({QR}, ['Dockerfile.ci'], 'patch'),
        ):
            with self.subTest(found=found, changed=changed):
                self.assertEqual(decide(found, changed), expected)


    def test_release_without_image(self):
        # Its tests may have failed, and nothing in git proves that they passed. So it is never rebuilt.
        for found in ({APK}, {GO}, set()):
            with self.subTest(found=found):
                self.assertEqual(decide(found, ['go.mod'], published=False), 'unpublished')

    def test_the_author_of_a_commit_is_no_proof(self):
        with self.assertRaises(TypeError):
            decide({APK}, [], published=False, by_bot=True)


class VersionTest(unittest.TestCase):
    @staticmethod
    def report(label):
        return {'Metadata': {'ImageConfig': {'config': {'Labels': {'org.opencontainers.image.version': label}}}}}

    def test_version_of_the_image(self):
        self.assertEqual(version([self.report('0.9.8'), self.report('0.9.8')]), '0.9.8')

    def test_unknown_version_is_an_error(self):
        for reports in ([], [{}], [self.report('0.9.8'), self.report('0.9.7')]):
            with self.subTest(reports=reports), self.assertRaises((ValueError, KeyError)):
                version(reports)

    def test_go_version_of_the_image(self):
        self.assertEqual(go_version('# x\nFROM golang:1.27.6-alpine AS builder\nFROM golang:1.27.6-alpine AS b\n'), '1.27.6')
        for text in ('FROM alpine:3', 'FROM golang:1.27.6-alpine\nFROM golang:1.27.5-alpine'):
            with self.subTest(text=text), self.assertRaises(ValueError):
                go_version(text)


class BaseImageTest(unittest.TestCase):
    def test_each_base_image_has_a_version(self):
        # Dependabot only updates a version, and "latest" could change Alpine in a rebuild
        dockerfile = (Path(__file__).resolve().parent.parent / 'Dockerfile.ci').read_text()
        for image in re.findall(r'^FROM (\S+)', dockerfile, re.MULTILINE):
            self.assertRegex(image, r':\d')

    @staticmethod
    def list(system):
        with tempfile.TemporaryDirectory() as reports, contextlib.redirect_stdout(io.StringIO()) as output:
            for name in ('amd64', 'arm64'):
                Path(reports, f'{name}.json').write_text(json.dumps({**CLEAN, 'Metadata': {'OS': system}}))
            main('list', reports)
        return output.getvalue()

    def test_an_alpine_without_support_is_not_clean(self):
        self.assertEqual(self.list({'Family': 'alpine', 'Name': '3.25.1'}), '')
        self.assertEqual(self.list({'Family': 'alpine', 'Name': '3.18.12', 'EOSL': True}),
                         '- Alpine 3.18.12 (end of life)\n')


class CandidateTest(unittest.TestCase):
    def test_candidate(self):
        for old, new, expected in (
            (set(), set(), True),
            ({APK}, set(), True),
            ({APK, GO}, {GO}, True),
            ({APK}, {APK}, False),  # the rebuild changed nothing, for example on ARM
            ({GO}, {GO}, False),
            ({APK}, {GO}, False),  # new finding
            (set(), {APK}, False),
        ):
            with self.subTest(old=old, new=new):
                self.assertEqual(candidate_ok(old, new), expected)


class FindingsTest(unittest.TestCase):
    def test_listing_groups_by_package(self):
        self.assertEqual(listing({APK, APK._replace(cve='CVE-0'), GO}),
                         ['- `busybox` (alpine): CVE-0, CVE-1', '- `stdlib` in openvpn-ui (go): CVE-2'])

    def test_kinds(self):
        self.assertEqual(findings([
            CLEAN,
            report('os-pkgs', 'image (alpine 3.25.1)', 'busybox', 'CVE-1'),
            report('lang-pkgs', 'opt/openvpn-ui/openvpn-ui', 'stdlib', 'CVE-2'),
            report('lang-pkgs', 'opt/scripts/qrencode', 'stdlib', 'CVE-3'),
        ]), {APK, GO, QR})

    def test_a_failed_scan_is_not_a_clean_scan(self):
        for reports in ([], [{}], [CLEAN, {'Results': []}], [{'Results': None}],
                        [{'Results': [{'Class': 'lang-pkgs', 'Target': 'opt/openvpn-ui/openvpn-ui'}]}]):
            with self.subTest(reports=reports), self.assertRaises(ValueError):
                findings(reports)


if __name__ == '__main__':
    unittest.main()
