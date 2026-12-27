import os
import subprocess
import tempfile
import unittest
from pathlib import Path

SCRIPT = Path(__file__).resolve().parent / 'tag-release.sh'


class TagReleaseTest(unittest.TestCase):
    def setUp(self):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        self.remote, self.work = Path(directory.name, 'openvpn-ui'), Path(directory.name, 'work')
        self.bundle = Path(directory.name, 'release.bundle')
        # The script asks GitHub for the released versions, here Git reads the local repository instead
        self.env = {**os.environ, 'GIT_CONFIG_COUNT': '3',
                    'GIT_CONFIG_KEY_0': f'url.{directory.name}/.insteadOf',
                    'GIT_CONFIG_VALUE_0': 'https://github.com/OZON08/',
                    'GIT_CONFIG_KEY_1': 'user.name', 'GIT_CONFIG_VALUE_1': 'test',
                    'GIT_CONFIG_KEY_2': 'user.email', 'GIT_CONFIG_VALUE_2': 'test@example.com'}
        self.git('init', '-q', '--bare', self.remote, cwd=directory.name)
        self.git('clone', '-q', self.remote, self.work, cwd=directory.name)
        self.git('commit', '-q', '--allow-empty', '-m', 'release')
        self.git('tag', 'v0.9.9')
        self.git('push', '-q', 'origin', 'HEAD', 'v0.9.9')
        self.git('commit', '-q', '--allow-empty', '-m', 'patch')
        self.patch = self.git('rev-parse', 'HEAD')
        self.git('bundle', 'create', '-q', self.bundle, 'v0.9.9..HEAD')
        self.git('reset', '-q', '--hard', 'v0.9.9')

    def git(self, *args, cwd=None):
        return subprocess.run(['git', *args], cwd=cwd or self.work, env=self.env, check=True,
                              capture_output=True, text=True).stdout.strip()

    def tag_release(self):
        return subprocess.run([SCRIPT, '0.9.9.1', '0.9.9', self.bundle], cwd=self.work, env=self.env,
                              capture_output=True, text=True)

    def test_the_commit_gets_its_tag(self):
        result = self.tag_release()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(self.git('rev-parse', 'v0.9.9.1', cwd=self.remote), self.patch)

    def test_a_release_during_the_run_stops_the_patch(self):
        self.git('push', '-q', 'origin', 'v0.9.9:refs/tags/v0.9.10')
        result = self.tag_release()
        self.assertEqual(result.returncode, 1)
        self.assertIn('0.9.10', result.stdout)
        self.assertEqual(self.git('tag', cwd=self.remote).split(), ['v0.9.10', 'v0.9.9'])


if __name__ == '__main__':
    unittest.main()
