#!/bin/bash
# Keeps one open issue while something needs attention, and closes it when all is well.
# Usage: report.sh BODY_FILE   an empty file means that all is well. Needs GH_TOKEN and GH_REPO.
set -euo pipefail
LABEL=security-rebuild
NUMBER=$(gh issue list --label "$LABEL" --state open --limit 1 --json number --jq '.[].number')

if [ ! -s "$1" ]; then
  [ -z "$NUMBER" ] || gh issue close "$NUMBER" --comment "The last nightly run found nothing to do."
elif [ -n "$NUMBER" ]; then
  gh issue edit "$NUMBER" --body-file "$1"
else
  gh label create "$LABEL" --description "Report of the nightly security run" --force
  gh issue create --label "$LABEL" --title "Security updates of the images need attention" --body-file "$1"
fi
