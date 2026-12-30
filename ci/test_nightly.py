import json
import os
import shutil
import subprocess
import tempfile
import unittest
from pathlib import Path

CI = Path(__file__).resolve().parent
# Stands for the image `latest`, which still holds the release before
REPORT = {'Metadata': {'ImageConfig': {'config': {'Labels': {'org.opencontainers.image.version': '0.9.8'}}}},
          'Results': [{'Class': 'os-pkgs', 'Target': 'alpine'}]}


class NightlyTest(unittest.TestCase):
    """Runs nightly.sh with local repositories, and with stubs for Docker and for the release runs on GitHub."""

    def setUp(self):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        self.root = Path(directory.name)
        self.env = {**os.environ, 'PATH': f'{self.root}/bin:{os.environ["PATH"]}',
                    'REPORTS': f'{self.root}/reports', 'GITHUB_OUTPUT': f'{self.root}/output', 'FORCE': '',
                    'GIT_CONFIG_COUNT': '3', 'GIT_CONFIG_KEY_0': f'url.{self.root}/.insteadOf',
                    'GIT_CONFIG_VALUE_0': 'https://github.com/OZON08/',
                    'GIT_CONFIG_KEY_1': 'user.name', 'GIT_CONFIG_VALUE_1': 'test',
                    'GIT_CONFIG_KEY_2': 'user.email', 'GIT_CONFIG_VALUE_2': 'test@example.com'}
        for image in ('openvpn-ui', 'openvpn-server'):
            repository = self.root / image
            for command in (['init', '-q', repository], ['-C', repository, 'commit', '-q', '--allow-empty', '-m', 'release'],
                            ['-C', repository, 'tag', 'v0.9.9']):
                subprocess.run(['git', *command], env=self.env, check=True)
        shutil.copytree(CI, self.root / 'openvpn-ui/ci')
        self.stub('docker', f"[ \"$1\" = build ] || echo '{json.dumps(REPORT)}'")

    def stub(self, name, script):
        path = self.root / 'bin' / name
        path.parent.mkdir(exist_ok=True)
        path.write_text(f'#!/bin/bash\n{script}\n')
        path.chmod(0o755)

    def actions(self):
        shutil.rmtree(self.root / 'reports', ignore_errors=True)
        (self.root / 'output').unlink(missing_ok=True)
        subprocess.run(['ci/nightly.sh'], cwd=self.root / 'openvpn-ui', env=self.env, check=True, capture_output=True)
        lines = dict(line.split('=') for line in (self.root / 'output').read_text().split())
        return [lines['ui_action'], lines['server_action']]

    def test_a_release_that_is_being_built_is_no_problem(self):
        for status in ('queued', 'in_progress'):
            with self.subTest(status=status):
                # Only the run of this image and this tag counts
                self.stub('gh', f'[[ "$*" != *"-R OZON08/openvpn-ui "*"-b v0.9.9 "* ]] || printf "%s\\n" completed {status}')
                self.assertEqual(self.actions(), ['building', 'unpublished'])

    def test_a_release_without_image_after_its_build_needs_attention(self):
        for script in ('echo completed', 'true', 'exit 1'):  # failed or cancelled, no run, GitHub does not answer
            with self.subTest(script=script):
                self.stub('gh', script)
                self.assertEqual(self.actions(), ['unpublished', 'unpublished'])

    def test_an_image_that_gets_ready_during_the_scan(self):
        self.stub('gh', f'[ -e "{self.root}/scanned" ] && echo completed || echo in_progress')
        self.stub('docker', f"touch '{self.root}/scanned'; [ \"$1\" = build ] || echo '{json.dumps(REPORT)}'")
        self.assertEqual(self.actions()[0], 'building')


if __name__ == '__main__':
    unittest.main()
