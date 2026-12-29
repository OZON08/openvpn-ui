#!/bin/bash
# Backs up or restores the environment of openvpn-server and openvpn-ui.
# The same file is in both projects.
set -e

DIRECTORIES=(config db pki staticclients clients)
FILES=(server.conf .env fw-rules.sh checkpsw.sh docker-compose.yml)

usage() {
    cat << 'TEXT'
Backup:   sudo ./backup.sh -b SERVER_DIRECTORY BACKUP_DIRECTORY
Restore:  sudo ./backup.sh -r SERVER_DIRECTORY BACKUP_DIRECTORY
Example:  sudo ./backup.sh -b ~/openvpn-server backup/openvpn-server-1
TEXT
    exit 1
}
die() { echo "ERROR: $*" >&2; exit 1; }

confirm() { # question
    read -p "$1 (y/n) " -n 1 -r
    echo
    [[ $REPLY =~ ^[Yy]$ ]] || die 'Cancelled, nothing was changed'
}

need_directories() { # directory
    for name in "${DIRECTORIES[@]}"; do
        [ -d "$1/$name" ] || die "$1/$name is missing, nothing was changed"
    done
}

# Overwrites in place, because a container can have the file mounted
copy_files() { # from, to
    for name in "${FILES[@]}"; do
        if [ -f "$1/$name" ]; then
            cp -p "$1/$name" "$2/$name"
            echo " $name copied"
        else
            echo " $name is not in $1, skipped"
        fi
    done
}

# Lists certificates that are revoked now, but not in the backup
lost_revocations() {
    [ -f "$SERVER/pki/index.txt" ] && [ -f "$BACKUP/pki/index.txt" ] || return 0
    awk -F '\t' '$1 != "R" { next } FILENAME == ARGV[1] { known[$4]; next } !($4 in known) { print "  " $4, $6 }' \
        "$BACKUP/pki/index.txt" "$SERVER/pki/index.txt"
}

backup() {
    need_directories "$SERVER"
    confirm "Back up \"$SERVER\" to \"$BACKUP\"?"
    # Private keys and passwords
    [ -d "$BACKUP" ] || install -d -m 700 "$BACKUP"
    for name in "${DIRECTORIES[@]}"; do
        cp -Rp "$SERVER/$name" "$BACKUP"
        echo " $name copied"
    done
    [ -f "$BACKUP/db/data.db" ] || echo ' db has no data.db, so there is no database of openvpn-ui in this backup'
    if [ -d "$SERVER/ca" ]; then
        install -d -m 700 "$BACKUP/ca"
        cp -p "$SERVER"/ca/{ca.key,ca.crt,crl.pem,ledger.jsonl} "$BACKUP/ca"
        echo ' CA key and record of the signer copied'
    fi
    copy_files "$SERVER" "$BACKUP"
    echo "Backup created in $BACKUP. It has private keys and passwords, keep it in a safe place."
}

restore() {
    need_directories "$BACKUP"
    confirm "Delete the environment in \"$SERVER\" and restore it from \"$BACKUP\"?"
    LOST=$(lost_revocations)
    if [ -n "$LOST" ]; then
        echo "These certificates were revoked after the backup:"
        echo "$LOST"
        confirm 'The restore makes them VALID again, revoke them afterwards. Continue?'
    fi
    for name in "${DIRECTORIES[@]}"; do
        rm -rf "${SERVER:?}/$name"
        cp -Rp "$BACKUP/$name" "$SERVER"
        echo " $name restored"
    done
    if [ -d "$BACKUP/ca" ]; then
        if [ -e "$SERVER/ca" ]; then
            # The backup may not know the latest revocations
            echo " CA key and record of the signer NOT restored, because $SERVER/ca exists"
        else
            install -d -o 61196 -g 61195 -m 700 "$SERVER/ca"
            cp -p "$BACKUP"/ca/* "$SERVER/ca"
            echo ' CA key and record of the signer restored'
        fi
    fi
    copy_files "$BACKUP" "$SERVER"
    echo 'Restore completed'
}

[ $# = 3 ] || usage
SERVER=$2
BACKUP=$3
[ -d "$SERVER" ] || die "$SERVER does not exist"
case $1 in
    -b) backup ;;
    -r) restore ;;
    *) usage ;;
esac
