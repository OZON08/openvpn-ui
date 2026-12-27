"""Decides what the nightly run does with the findings of ci/scan/scan.sh.

Usage:
  security.py decide REPORTS CHANGED VERSION
                                       print none, rebuild, patch, issue or unpublished; CHANGED lists the
                                       files that changed on main since the release tag VERSION
  security.py check OLD NEW            exit code 1 if the candidate NEW must not replace OLD
  security.py list REPORTS             print the findings and an Alpine without support as a Markdown list
  security.py go-version DOCKERFILE    print the Go version that builds the image
REPORTS, OLD and NEW are directories written by scan.sh.
"""
import json
import re
import sys
from pathlib import Path
from typing import NamedTuple

# A patch release needs a change in one of these ...
DEPENDENCIES = ('go.mod', 'go.sum', 'vendor/', 'Dockerfile.ci', 'build/Dockerfile')
# ... and may also hold changes that are not part of the image
NOT_IN_IMAGE = ('.github/', 'ci/', 'dev/', 'docs/', 'tests/', '.gitignore', '.dockerignore', 'LICENSE')


class Finding(NamedTuple):
    kind: str  # alpine, go or qrencode
    target: str
    package: str
    cve: str


def findings(reports):
    """Findings of all architectures. A report that did not see the packages of the image is an error."""
    if not reports:
        raise ValueError('no scan reports')
    found = set()
    for report in reports:
        results = report.get('Results') or []
        if not any(result.get('Class') == 'os-pkgs' for result in results):
            raise ValueError('scan report without system packages')
        for result in results:
            target = 'os' if result['Class'] == 'os-pkgs' else result['Target'].rsplit('/', 1)[-1]
            kind = {'os': 'alpine', 'qrencode': 'qrencode'}.get(target, 'go')
            found |= {Finding(kind, target, item['PkgName'], item['VulnerabilityID'])
                      for item in result.get('Vulnerabilities') or []}
    return found


def version(reports):
    versions = {report['Metadata']['ImageConfig']['config']['Labels']['org.opencontainers.image.version']
                for report in reports}
    if len(versions) != 1:
        raise ValueError(f'the image has no clear version: {versions}')
    return versions.pop()


def go_version(dockerfile):
    versions = set(re.findall(r'^FROM golang:([0-9.]+)', dockerfile, re.MULTILINE))
    if len(versions) != 1:
        raise ValueError(f'the Dockerfile has no clear Go version: {versions}')
    return versions.pop()


def is_dependency(path):
    return path in DEPENDENCIES or path.startswith('vendor/')


def is_in_image(path):
    return not (path.startswith(NOT_IN_IMAGE) or ('/' not in path and path.endswith('.md')))


def decide(found, changed, published=True):
    if not published:
        return 'unpublished'  # its tests may have failed, so it must not be rebuilt
    if not found:
        return 'none'
    kinds = {finding.kind for finding in found}
    only_dependencies = all(is_dependency(path) for path in changed if is_in_image(path))
    if kinds != {'alpine'} and only_dependencies and any(map(is_dependency, changed)):
        return 'patch'
    return 'rebuild' if 'alpine' in kinds else 'issue'


def candidate_ok(old, new):
    """The candidate has no open Alpine finding, nothing new, and improves an image that has findings."""
    return new <= old and not any(finding.kind == 'alpine' for finding in new) and (new != old or not old)


def listing(found):
    groups = {}
    for finding in sorted(found):
        groups.setdefault((finding.kind, finding.target, finding.package), []).append(finding.cve)
    return [f'- `{package}`{"" if kind == "alpine" else f" in {target}"} ({kind}): {", ".join(cves)}'
            for (kind, target, package), cves in groups.items()]


def end_of_life(reports):
    """An Alpine without support gets no fixes, so its scan looks clean."""
    systems = [report.get('Metadata', {}).get('OS', {}) for report in reports]
    return sorted({f'- Alpine {system["Name"]} (end of life)' for system in systems if system.get('EOSL')})


def read(directory):
    return [json.loads(path.read_text()) for path in sorted(Path(directory).glob('*.json'))]


def load(directory):
    return findings(read(directory))


def main(command, *args):
    if command == 'decide':
        reports, (changed, released) = read(args[0]), args[1:]
        print(decide(findings(reports), Path(changed).read_text().split(), version(reports) == released))
    elif command == 'check':
        old, new = map(load, args)
        print(f'{len(old)} findings before, {len(new)} in the candidate')
        return 0 if candidate_ok(old, new) else 1
    elif command == 'list':
        reports = read(args[0])
        for line in end_of_life(reports) + listing(findings(reports)):
            print(line)
    elif command == 'go-version':
        print(go_version(Path(args[0]).read_text()))
    else:
        raise SystemExit(__doc__)
    return 0


if __name__ == '__main__':
    sys.exit(main(*sys.argv[1:]) if len(sys.argv) > 2 else __doc__)
