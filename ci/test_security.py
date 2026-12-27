import unittest

from security import Finding, candidate_ok, decide, findings, listing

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
