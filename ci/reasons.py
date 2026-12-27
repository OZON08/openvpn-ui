"""Prints why the nightly run needs attention, or nothing.

Usage: reasons.py FINDINGS   with RESULTS, ACTIONS, PUBLISH, QUIET_DAYS and RUN from nightly.yml
"""
import json
import os
import sys
from pathlib import Path


def reasons(results, actions, publish, found, quiet_days=0):
    texts = []
    failed = bool({'failure', 'cancelled'} & set(results))
    if failed:
        texts.append('The run failed, so the published images did not change. Open the run for the failed step.')
    if 'unpublished' in actions:
        texts.append('The newest release has no image, because its tests or its publication failed. Until this is '
                     'solved, the image gets no fixes. Open the run that created the release and choose "Re-run failed '
                     'jobs", or release a newer version.')
    if 'issue' in actions or ('rebuild' in actions and ('(go)' in found or '(qrencode)' in found)):
        texts.append('A dependency needs an update. Merge the pull request of Dependabot, or update `qrencode` in '
                     '`Dockerfile.ci`. If `main` also holds other changes, a release by hand is needed.')
    if not failed and not publish and found and {'rebuild', 'patch'} & set(actions):
        texts.append('A tested fix is ready, but publishing is off. Set the variable `NIGHTLY_PUBLISH` to `true`.')
    if quiet_days > 45:
        texts.append(f'`main` had no commit for {quiet_days} days. GitHub switches this schedule off after 60 days '
                     'without activity, so merge a pull request.')
    return texts


if __name__ == '__main__':
    path = Path(sys.argv[1])
    listing = path.read_text() if path.exists() else ''
    texts = reasons(json.loads(os.environ['RESULTS']), os.environ['ACTIONS'].split(),
                    os.environ['PUBLISH'] == 'true', listing, int(os.environ['QUIET_DAYS']))
    if texts:
        print('\n'.join(f'- {text}' for text in texts) + f'\n\nLast run: {os.environ["RUN"]}\n{listing}')
