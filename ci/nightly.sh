#!/bin/bash
# Scans both images and decides what to do. Writes ui_action, ui_version, server_action and
# server_version to GITHUB_OUTPUT, the reports to REPORTS and the findings to REPORTS/findings.md.
# Runs in a checkout of openvpn-ui with its history. FORCE=true rebuilds images without findings.
set -euo pipefail
: "${REPORTS:?}" "${GITHUB_OUTPUT:?}"
mkdir -p "$REPORTS"
git clone --quiet https://github.com/OZON08/openvpn-server "$REPORTS/openvpn-server"

for IMAGE in openvpn-ui openvpn-server; do
  REPO=.
  [ "$IMAGE" = openvpn-ui ] || REPO=$REPORTS/$IMAGE
  VERSION=$(ci/latest-version.sh "$IMAGE")
  ci/scan/scan.sh "ozon08/$IMAGE:latest" "$REPORTS/$IMAGE-scan"
  # Three dots: the tag of a patch release is not on main, so compare with the commit it was built from
  git -C "$REPO" diff --name-only "v$VERSION...HEAD" > "$REPORTS/$IMAGE-changed.txt"
  AUTHOR=$(git -C "$REPO" log -1 --format=%an "v$VERSION")
  ACTION=$(python3 ci/security.py decide "$REPORTS/$IMAGE-scan" "$REPORTS/$IMAGE-changed.txt" "$VERSION" "$AUTHOR")
  [ "$ACTION" != none ] || [ "${FORCE:-}" != true ] || ACTION=rebuild
  python3 ci/security.py list "$REPORTS/$IMAGE-scan" > "$REPORTS/$IMAGE.md"
  if [ -s "$REPORTS/$IMAGE.md" ]; then
    printf '\n### %s %s: %s\n\n' "$IMAGE" "$VERSION" "$ACTION"
    head -n 100 "$REPORTS/$IMAGE.md"
  fi >> "$REPORTS/findings.md"
  echo "$IMAGE $VERSION: $(wc -l < "$REPORTS/$IMAGE.md") packages with findings, $ACTION"
  { echo "${IMAGE#openvpn-}_action=$ACTION"; echo "${IMAGE#openvpn-}_version=$VERSION"; } >> "$GITHUB_OUTPUT"
done
