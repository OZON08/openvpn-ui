#!/bin/bash
# Points the release tags of a repository to a tested image.
# Usage: promote.sh REPOSITORY VERSION DIGEST RELEASED
# RELEASED is the version of the latest GitHub release. An older version must not take over its tags.
set -euo pipefail
REPOSITORY=$1 VERSION=${2#v} DIGEST=$3 RELEASED=${4#v}

if [ "$(printf '%s\n' "$VERSION" "$RELEASED" | sort -V | tail -n 1)" != "$VERSION" ]; then
  echo "Version $VERSION is older than the release $RELEASED, no tag was changed"
  exit 1
fi

# Prints nothing if the tag does not exist. Other errors end the script, or a kept tag could be overwritten.
digest_of() {
  local output
  if output=$(docker buildx imagetools inspect "$REPOSITORY:$1" --format '{{.Manifest.Digest}}' 2>&1); then
    echo "$output"
  elif ! grep -q 'not found' <<<"$output"; then
    echo "$output" >&2
    return 1
  fi
}
move() { docker buildx imagetools create --progress quiet --tag "$REPOSITORY:$1" "$REPOSITORY@$2" >/dev/null; }

# Gives an image a tag with its build date that is never moved, so that going back is possible
keep() {
  local built tag other number=1
  built=$(docker buildx imagetools inspect "$REPOSITORY@$1" --format '{{json .Image}}' |
    jq -er '(.["linux/amd64"] // .).created[:10] | gsub("-"; "")')
  tag=$VERSION-$built
  other=$(digest_of "$tag")
  while [ -n "$other" ] && [ "$other" != "$1" ]; do
    number=$((number + 1)) tag=$VERSION-$built.$number
    other=$(digest_of "$tag")
  done
  [ -n "$other" ] || move "$tag" "$1"
  echo "- \`$tag\` is \`$1\`"
}

CURRENT=$(digest_of "$VERSION")
[ -z "$CURRENT" ] || keep "$CURRENT"
keep "$DIGEST"
for TAG in "$VERSION" "$(cut -d. -f1,2 <<<"$VERSION")" latest; do
  move "$TAG" "$DIGEST"
  NOW=$(digest_of "$TAG")
  [ "$NOW" = "$DIGEST" ] || { echo "Tag $TAG was not moved"; exit 1; }
  echo "- \`$TAG\` is \`$DIGEST\`"
done
