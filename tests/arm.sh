#!/bin/bash
# Starts an image of another architecture under QEMU. Usage: arm.sh openvpn-ui|openvpn-server IMAGE PLATFORM
set -euo pipefail
NAME=$1 IMAGE=$2 PLATFORM=$3 URL=http://127.0.0.1:18081/login

if [ "$NAME" = openvpn-server ]; then
  docker run --rm --platform "$PLATFORM" --entrypoint openvpn "$IMAGE" --version | grep '^OpenVPN 2'
  exit
fi

trap 'docker rm -f arm-ui >/dev/null' EXIT
docker run -d --name arm-ui --platform "$PLATFORM" -p 127.0.0.1:18081:8080 \
  -e OPENVPN_ADMIN_USERNAME=admin -e OPENVPN_ADMIN_PASSWORD=Stack-Test-Passw0rd "$IMAGE" >/dev/null
for _ in $(seq 60); do
  curl -fso /dev/null "$URL" && echo "$PLATFORM: login page answers" && exit
  sleep 2
done
docker logs --tail 20 arm-ui
exit 1
