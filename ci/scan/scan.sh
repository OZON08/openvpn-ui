#!/bin/bash
# Scans a published image for all architectures. Usage: scan.sh IMAGE OUTDIR
# Any failure ends the script, a missing report must never look like a clean image.
set -euo pipefail
IMAGE=${1:?image missing} OUT=${2:?output directory missing}

mkdir -p "$OUT"
SCANNER=$(docker build -q "$(dirname "$0")")
for ARCH in amd64 arm64 arm/v7; do
  docker run --rm -v security-scan-cache:/root/.cache "$SCANNER" image --quiet --platform "linux/$ARCH" \
    --scanners vuln --ignore-unfixed --severity MEDIUM,HIGH,CRITICAL --format json "$IMAGE" > "$OUT/${ARCH//\//}.json"
done
