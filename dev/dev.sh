#!/bin/bash
# Development environment: OpenVPN server and the UI from this checkout.
# Usage: dev/dev.sh up|down|reset
#   up      builds the UI and starts both containers, run it again after a change
#   down    stops them and keeps the data
#   reset   stops them and deletes dev/data with its certificates and users
# SERVER_REPO is a checkout of openvpn-server for its default files, the default is ../openvpn-server.
# Without it, the files are downloaded. SERVER_IMAGE selects another server image.
set -euo pipefail
cd "$(dirname "$0")"
SERVER_REPO=${SERVER_REPO:-../../openvpn-server}

prepare() {
  local source=$SERVER_REPO download
  if [ ! -f "$source/server.conf" ]; then
    download=$(mktemp -d)
    git clone --quiet --depth 1 https://github.com/OZON08/openvpn-server "$download"
    source=$download
  fi
  mkdir -p data/{pki,clients,config,staticclients,run,log,db}
  cp "$source/config/client.conf" data/config/
  sed 's/4096/2048/' "$source/config/easy-rsa.vars" > data/config/easy-rsa.vars # keys are ready in seconds
  touch data/fw-rules.sh
  cp "$source/server.conf" data/
  [ -z "${download:-}" ] || rm -rf "$download"
}

case ${1:-} in
  up)
    [ -f data/server.conf ] || prepare
    [ -f .env ] || (umask 077 && echo "OPENVPN_ADMIN_PASSWORD=$(openssl rand -hex 12)" > .env)
    docker compose up --build --detach --wait
    echo "Open http://localhost:8080 and log in as admin. The password is in dev/.env."
    ;;
  down)
    OPENVPN_ADMIN_PASSWORD=unused docker compose down
    ;;
  reset)
    "./$(basename "$0")" down
    # The files belong to the users of the containers
    [ ! -d data ] || docker run --rm -v "$PWD:/dev-dir" alpine rm -rf /dev-dir/data
    rm -f .env
    ;;
  *)
    sed -n '2,9s/^# \{0,1\}//p' "$(basename "$0")"
    exit 1
    ;;
esac
