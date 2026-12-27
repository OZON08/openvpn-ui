"""Prints why the nightly run needs attention, or nothing.

Usage: reasons.py FINDINGS   with NEEDS, ACTIONS, PUBLISH, QUIET_DAYS and RUN from nightly.yml
"""
import json
import os
import sys
from pathlib import Path


def unfinished(results, actions, publish):
    """Failed jobs, or else the last jobs of the images that were skipped although they had work to do."""
    last = {'patch': 'patch-release' if publish else 'patch-image'}
    ends = [{**last, 'rebuild': image}.get(action) for image, action in zip(('ui', 'server'), actions)]
    return ([job for job, result in results.items() if result in ('failure', 'cancelled')]
            or [job for job in ends if job and results.get(job) != 'success'])


def reasons(results, actions, publish, found, quiet_days=0):
    """RESULTS maps the jobs to their results, ACTIONS holds the action for openvpn-ui and openvpn-server."""
    texts = []
    failed = unfinished(results, actions, publish)
    if failed:
        texts.append(f'These jobs did not succeed: {", ".join(f"`{job}`" for job in failed)}. A published image '
                     'only changes after all its tests passed. Open the run for the failed step.')
        if 'patch' in actions and results.get('ui') == 'success':
            texts[-1] += ' Instead of the patch release, `openvpn-ui` was rebuilt with only the Alpine fixes.'
    if 'unpublished' in actions:
        texts.append('The newest release has no image, because its tests or its publication failed. Until this is '
                     'solved, the image gets no fixes. Open the run that created the release and choose "Re-run failed '
                     'jobs", or release a newer version.')
    if 'issue' in actions or ('rebuild' in actions and ('(go)' in found or '(qrencode)' in found)):
        texts.append('A dependency needs an update. Merge the pull request of Dependabot, or update `qrencode` in '
                     '`Dockerfile.ci`. If `main` also holds other changes, a release by hand is needed.')
    if not failed and not publish and found and {'rebuild', 'patch'} & set(actions):
        texts.append('A tested fix is ready, but publishing is off. Set the variable `NIGHTLY_PUBLISH` to `true`.')
    if '(end of life)' in found:
        texts.append('An image uses a version of Alpine that gets no more security fixes, so the scan misses new '
                     'vulnerabilities. Update `FROM alpine` in its Dockerfile and release a new version.')
    if quiet_days > 45:
        texts.append(f'`main` had no commit for {quiet_days} days. GitHub switches this schedule off after 60 days '
                     'without activity, so merge a pull request.')
    return texts


if __name__ == '__main__':
    path = Path(sys.argv[1])
    listing = path.read_text() if path.exists() else ''
    jobs = {job: need['result'] for job, need in json.loads(os.environ['NEEDS']).items()}
    texts = reasons(jobs, os.environ['ACTIONS'].split(),
                    os.environ['PUBLISH'] == 'true', listing, int(os.environ['QUIET_DAYS']))
    if texts:
        print('\n'.join(f'- {text}' for text in texts) + f'\n\nLast run: {os.environ["RUN"]}\n{listing}')
