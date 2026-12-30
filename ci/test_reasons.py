import unittest

from reasons import reasons


def results(**changed):
    """Results of the jobs in nightly.yml, all skipped except decide and the given ones."""
    names = ('server', 'ui', 'patch_commit', 'patch_image', 'patch_tag', 'patch_promote', 'patch_release')
    jobs = {'decide': 'success', **dict.fromkeys(names, 'skipped'), **changed}
    return {name.replace('_', '-'): result for name, result in jobs.items()}


BUILT = {'patch_commit': 'success', 'patch_image': 'success'}
RELEASED = {**BUILT, 'patch_tag': 'success', 'patch_promote': 'success', 'patch_release': 'success'}
APK = '- `curl` (alpine): CVE-1'
GO = '- `stdlib` in openvpn-ui (go): CVE-2'


class ReasonsTest(unittest.TestCase):
    def test_all_is_well(self):
        self.assertEqual(reasons(results(), ['none', 'none'], True, ''), [])
        self.assertEqual(reasons(results(), ['building', 'none'], True, APK), [])

    def test_a_published_fix_needs_nobody(self):
        self.assertEqual(reasons(results(ui='success'), ['rebuild', 'none'], True, APK), [])
        self.assertEqual(reasons(results(**RELEASED), ['patch', 'none'], True, GO), [])

    def test_attention(self):
        for jobs, actions, publish, found, expected in (
            (results(decide='failure'), [], False, '', '`decide`'),
            (results(ui='cancelled'), ['rebuild', 'none'], True, '', '`ui`'),
            (results(), ['unpublished', 'none'], True, '', 'Re-run failed jobs'),
            (results(ui='failure'), ['rebuild', 'none'], False, APK, '`ui`'),  # no fix is ready
            (results(), ['issue', 'none'], True, GO, 'dependency'),
            (results(ui='success'), ['rebuild', 'none'], True, f'{APK}\n{GO}', 'dependency'),
            (results(ui='success'), ['rebuild', 'none'], True, '- CVE-3 (qrencode)', 'dependency'),
            (results(ui='success'), ['rebuild', 'none'], False, APK, 'NIGHTLY_PUBLISH'),
            (results(**BUILT), ['patch', 'none'], False, GO, 'NIGHTLY_PUBLISH'),
            (results(), ['none', 'none'], True, '- Alpine 3.18.12 (end of life)', 'no more security fixes'),
        ):
            with self.subTest(jobs=jobs, actions=actions):
                texts = reasons(jobs, actions, publish, found)
                self.assertEqual(len(texts), 1)
                self.assertIn(expected, texts[0])

    def test_a_skipped_publication_is_no_success(self):
        for jobs, actions, missing in (
            (results(**BUILT), ['patch', 'none'], '`patch-release`'),
            (results(**{**RELEASED, 'patch_release': 'skipped'}), ['patch', 'none'], '`patch-release`'),
            (results(), ['rebuild', 'none'], '`ui`'),
            (results(), ['none', 'rebuild'], '`server`'),
        ):
            with self.subTest(jobs=jobs, actions=actions):
                texts = reasons(jobs, actions, True, GO if 'patch' in actions else APK)
                self.assertEqual(len(texts), 1)
                self.assertIn(missing, texts[0])

    def test_a_failed_patch_with_a_rebuild_instead(self):
        jobs = results(patch_commit='success', patch_image='failure', ui='success')
        text = reasons(jobs, ['patch', 'none'], True, f'{APK}\n{GO}')[0]
        self.assertIn('`patch-image`', text)
        self.assertIn('only the Alpine fixes', text)

    def test_a_quiet_repository(self):
        self.assertEqual(reasons(results(), ['none'], True, '', 45), [])
        self.assertIn('60 days', reasons(results(), ['none'], True, '', 46)[0])

    def test_a_forced_rebuild_without_findings_is_no_reason(self):
        jobs = results(ui='success', server='success')
        self.assertEqual(reasons(jobs, ['rebuild', 'rebuild'], False, ''), [])


if __name__ == '__main__':
    unittest.main()
