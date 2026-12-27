"""Sets version and changelog of a patch release that only updates dependencies.

Usage: release.py RELEASED DATE REPORTS   run in the root of the repository, prints the new version
RELEASED is the highest released version. The files on main may hold an older one, because a patch
release only gets a tag.
"""
import re
import sys
from pathlib import Path

from security import load

VERSION_LINES = {
    'lib/version.go': 'const Version = "{}"',
    'routers/router.go': '// @APIVersion {}',
    'swagger/swagger.json': '        "version": "{}",',
    'swagger/swagger.yml': '  version: {}',
    'build/Dockerfile': 'LABEL version="{}"',
}
CHANGELOG = 'CHANGELOG.md'


def next_version(version):
    """The fourth number counts the patch releases of a version."""
    match = re.fullmatch(r'(\d+\.\d+\.\d+)(?:\.(\d+))?', version)
    if not match:
        raise ValueError(f'unexpected version {version}')
    return f'{match[1]}.{int(match[2] or 0) + 1}'


def current_version(root):
    before, after = VERSION_LINES['lib/version.go'].split('{}')
    return re.search(re.escape(before) + '([^"]+)' + after, (root / 'lib/version.go').read_text())[1]


def prepare(root, new, date, updates):
    old = current_version(root)
    entry = f'## [{new}] - {date}\n\n### Security\n\n- **Dependencies updated** — fixes for known vulnerabilities:\n'
    entry += ''.join(f'  - {update}\n' for update in updates)
    changes = {name: (f'{line.format(old)}', f'{line.format(new)}') for name, line in VERSION_LINES.items()}
    changes[CHANGELOG] = (f'## [{old}]', f'{entry}\n## [{old}]')
    contents = {}
    for name, (before, after) in changes.items():
        contents[name] = (root / name).read_bytes()  # bytes keep the line endings
        if contents[name].count(before.encode()) != 1:
            raise ValueError(f'{name} does not hold version {old} exactly once')
        contents[name] = contents[name].replace(before.encode(), after.encode())
    for name, content in contents.items():
        (root / name).write_bytes(content)


def summary(findings):
    packages = {}
    for finding in findings:
        packages.setdefault(finding.package, set()).add(finding.cve)
    return [f'`{package}`: {", ".join(sorted(cves))}' for package, cves in sorted(packages.items())]


if __name__ == '__main__':
    if len(sys.argv) != 4:
        sys.exit(__doc__)
    version = next_version(sys.argv[1])
    prepare(Path(), version, sys.argv[2], summary(load(sys.argv[3])))
    print(version)
