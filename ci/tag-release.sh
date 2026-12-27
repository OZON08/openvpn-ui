#!/bin/bash
# Gives the commit of a patch release its tag. Usage: tag-release.sh VERSION RELEASED BUNDLE
# RELEASED is the version the patch was made for. A newer one could have been released during the build,
# then the tag would stay without an image.
set -euo pipefail
VERSION=$1 RELEASED=$2 BUNDLE=$3

NOW=$("$(dirname "$0")/latest-version.sh" openvpn-ui)
if [ "$NOW" != "$RELEASED" ]; then
  echo "Version $NOW was released during this run, so $VERSION gets no tag"
  exit 1
fi
git fetch --quiet "$BUNDLE" HEAD
git push origin "FETCH_HEAD:refs/tags/v$VERSION"
