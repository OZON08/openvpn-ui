"""Prints why the nightly run needs attention, or nothing.

Usage: reasons.py FINDINGS   with RESULTS, ACTIONS, PUBLISH and RUN from nightly.yml
"""
import json
import os
import sys
from pathlib import Path


def reasons(results, actions, publish, found):
    texts = []
    if {'failure', 'cancelled'} & set(results):
        texts.append('The run failed, so the published images did not change. Open the run for the failed step.')
    if 'issue' in actions or ('rebuild' in actions and ('(go)' in found or '(qrencode)' in found)):
        texts.append('A dependency needs an update. Merge the pull request of Dependabot, or update `qrencode` in '
                     '`Dockerfile.ci`. If `main` also holds other changes, a release by hand is needed.')
    if not publish and found and {'rebuild', 'patch'} & set(actions):
        texts.append('A tested fix is ready, but publishing is off. Set the variable `NIGHTLY_PUBLISH` to `true`.')
    return texts


if __name__ == '__main__':
    path = Path(sys.argv[1])
    listing = path.read_text() if path.exists() else ''
    texts = reasons(json.loads(os.environ['RESULTS']), os.environ['ACTIONS'].split(),
                    os.environ['PUBLISH'] == 'true', listing)
    if texts:
        print('\n'.join(f'- {text}' for text in texts) + f'\n\nLast run: {os.environ["RUN"]}\n{listing}')
