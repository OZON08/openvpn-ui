#!/bin/bash
# Scans both images and decides what to do. Writes ui_action, ui_version, ui_alpine and the same for
# server to GITHUB_OUTPUT, the reports to REPORTS and the findings to REPORTS/findings.md.
# Runs in a checkout of openvpn-ui with its history and needs GH_TOKEN. FORCE=true rebuilds images without findings.
set -euo pipefail
: "${REPORTS:?}" "${GITHUB_OUTPUT:?}"
mkdir -p "$REPORTS"
git clone --quiet https://github.com/OZON08/openvpn-server "$REPORTS/openvpn-server"

for IMAGE in openvpn-ui openvpn-server; do
  REPO=.
  [ "$IMAGE" = openvpn-ui ] || REPO=$REPORTS/$IMAGE
  VERSION=$(ci/latest-version.sh "$IMAGE")
  # Before the scan, because the image may get ready during it. Without an answer, a missing image is reported.
  RUNS=$(gh run list -R "OZON08/$IMAGE" -w docker-build.yml -b "v$VERSION" --json status --jq '.[].status') || RUNS=
  ci/scan/scan.sh "ozon08/$IMAGE:latest" "$REPORTS/$IMAGE-scan"
  # Three dots: the tag of a patch release is not on main, so compare with the commit it was built from
  git -C "$REPO" diff --name-only "v$VERSION...HEAD" > "$REPORTS/$IMAGE-changed.txt"
  ACTION=$(python3 ci/security.py decide "$REPORTS/$IMAGE-scan" "$REPORTS/$IMAGE-changed.txt" "$VERSION")
  # The release is still being built, so the next night looks again
  [ "$ACTION" != unpublished ] || [[ ! $RUNS =~ queued|in_progress|pending|requested|waiting ]] || ACTION=building
  [ "$ACTION" != none ] || [ "${FORCE:-}" != true ] || ACTION=rebuild
  python3 ci/security.py list "$REPORTS/$IMAGE-scan" > "$REPORTS/$IMAGE.md"
  ALPINE=false
  ! grep -q '(alpine)' "$REPORTS/$IMAGE.md" || ALPINE=true
  if [ -s "$REPORTS/$IMAGE.md" ]; then
    printf '\n### %s %s: %s\n\n' "$IMAGE" "$VERSION" "$ACTION"
    head -n 100 "$REPORTS/$IMAGE.md"
  fi >> "$REPORTS/findings.md"
  echo "$IMAGE $VERSION: $(wc -l < "$REPORTS/$IMAGE.md") lines in the report, $ACTION"
  printf "${IMAGE#openvpn-}_%s\n" "action=$ACTION" "version=$VERSION" "alpine=$ALPINE" >> "$GITHUB_OUTPUT"
done
