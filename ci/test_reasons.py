import unittest

from reasons import reasons


class ReasonsTest(unittest.TestCase):
    def test_all_is_well(self):
        self.assertEqual(reasons(['success', 'skipped'], ['none', 'none'], True, ''), [])

    def test_a_published_fix_needs_nobody(self):
        self.assertEqual(reasons(['success', 'success'], ['rebuild', 'none'], True, '- `curl` (alpine): CVE-1'), [])

    def test_attention(self):
        for results, actions, publish, found, expected in (
            (['failure', 'skipped'], ['', ''], False, '', 'failed'),
            (['success', 'cancelled'], ['rebuild', 'none'], True, '', 'failed'),
            (['success'], ['unpublished', 'none'], True, '', 'Re-run failed jobs'),
            (['failure'], ['rebuild', 'none'], False, '- `curl` (alpine)', 'failed'),  # no fix is ready
            (['success'], ['issue', 'none'], True, '- CVE-2 (go)', 'dependency'),
            (['success'], ['rebuild', 'none'], True, '- CVE-1 (alpine)\n- CVE-2 (go)', 'dependency'),
            (['success'], ['rebuild', 'none'], True, '- CVE-3 (qrencode)', 'dependency'),
            (['success'], ['rebuild', 'none'], False, '- CVE-1 (alpine)', 'NIGHTLY_PUBLISH'),
        ):
            with self.subTest(results=results, actions=actions):
                found = reasons(results, actions, publish, found)
                self.assertEqual(len(found), 1)
                self.assertIn(expected, found[0])

    def test_a_quiet_repository(self):
        self.assertEqual(reasons(['success'], ['none'], True, '', 45), [])
        self.assertIn('60 days', reasons(['success'], ['none'], True, '', 46)[0])

    def test_a_forced_rebuild_without_findings_is_no_reason(self):
        self.assertEqual(reasons(['success'], ['rebuild', 'rebuild'], False, ''), [])


if __name__ == '__main__':
    unittest.main()
