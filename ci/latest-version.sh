#!/bin/bash
# Prints the highest released version of a repository, without v. Usage: latest-version.sh openvpn-ui
# Tags count, not GitHub releases, because a release page is created after its tag.
set -euo pipefail
git ls-remote --tags --refs "https://github.com/OZON08/$1" | sed -nE 's#.*refs/tags/v([0-9]+(\.[0-9]+)+)$#\1#p' |
  sort -V | tail -n 1 | grep .
