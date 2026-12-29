#!/bin/bash
# Tests for backup.sh, started as root in a container: tests/backup.sh BACKUP_SCRIPT
# The same file is in openvpn-server and openvpn-ui.
SCRIPT=$(realpath "${1:?script missing}")
FAILED=0
cd "$(mktemp -d)" || exit 1

report() { # name, expected, actual
    [ "$2" = "$3" ] && echo "ok    $1" || { echo "FAIL  $1 (expected $2, got $3)"; FAILED=1; }
}
run() { # done|refused, name, option, server directory, backup directory, answer
    local got=done
    printf '%s' "${6-y}" | bash "$SCRIPT" "$3" "$4" "$5" > output 2>&1 || got=refused
    report "$2" "$1" "$got"
    [ "$1" = "$got" ] || cat output
}
content() { (cd "$1" && find . -type f ! -name data.db-wal -exec sha256sum {} + | sort -k 2); }

DIR="my server"
create() {
    rm -rf "$DIR" backup
    mkdir -p "$DIR"/{config,db,pki/private,staticclients,clients,run,log}
    for file in config/client.conf db/data.db db/2fa.key pki/index.txt pki/private/server.key staticclients/anna clients/anna.ovpn \
                server.conf .env fw-rules.sh checkpsw.sh docker-compose.yml; do
        echo "$file" > "$DIR/$file"
    done
    chmod 600 "$DIR/.env" "$DIR/pki/private/server.key"
    chown 1234:1234 "$DIR/server.conf"
}

create
BEFORE=$(content "$DIR")
run done "backup" -b "$DIR" "backup/one two"
report "backup has every file" "$BEFORE" "$(content "backup/one two")"
report "backup is only for its owner" 700 "$(stat -c %a "backup/one two")"

# Changes after the backup
echo changed > "$DIR/server.conf"
echo newer > "$DIR/pki/newer"
rm "$DIR/.env" "$DIR/clients/anna.ovpn"
INODE=$(stat -c %i "$DIR/server.conf")
run done "restore" -r "$DIR" "backup/one two"
report "restore brings everything back" "$BEFORE" "$(content "$DIR")"
report "owner and mode stay" "1234:1234 600" "$(stat -c %u:%g "$DIR/server.conf") $(stat -c %a "$DIR/.env")"
report "server.conf stays mounted" "$INODE" "$(stat -c %i "$DIR/server.conf")"

# Backups of earlier versions have no server.conf and .env
rm "backup/one two"/{server.conf,.env}
echo current > "$DIR/server.conf"
run done "restore an earlier backup" -r "$DIR" "backup/one two"
report "keeps the current server.conf" current "$(cat "$DIR/server.conf")"
report "and says so" 1 "$(grep -c 'server.conf.*not in' output)"

# Nothing may be deleted without a replacement
create
BEFORE=$(content "$DIR")
mkdir -p empty broken/pki
run refused "restore from an empty directory" -r "$DIR" empty
run refused "restore from a missing directory" -r "$DIR" missing
run refused "restore without the database" -r "$DIR" broken
run refused "restore, answer no" -r "$DIR" broken n
run refused "unknown option" -x "$DIR" empty
report "deletes nothing" "$BEFORE" "$(content "$DIR")"
run refused "backup of a missing directory" -b missing backup/none
run refused "backup, answer no" -b "$DIR" backup/none n
report "creates nothing" no "$([ -e backup/none ] && echo yes || echo no)"

# A restore makes certificates valid again that were revoked after the backup
create
printf 'V\t1\t\tAA\tunknown\t/CN=anna\nR\t1\t2\tBB\tunknown\t/CN=ben\nV\t1\t\tCC\tunknown\t/CN=carl\n' > "$DIR/pki/index.txt"
run done "backup before a revocation" -b "$DIR" backup
sed -i '/CN=anna/ s/^V\t1\t/R\t1\t3/' "$DIR/pki/index.txt"
BEFORE=$(content "$DIR")
run refused "restore, only one yes" -r "$DIR" backup y
report "deletes nothing either" "$BEFORE" "$(content "$DIR")"
report "names the revoked certificate" "AA /CN=anna" "$(sed -n 's/^ *\(AA .*\)/\1/p' output)"
report "and no other one" 0 "$(grep -c '/CN=ben\|/CN=carl' output)"
run done "restore, both confirmed" -r "$DIR" backup yy

# Without openvpn-ui, there is no database
create
rm "$DIR"/db/* "$DIR/checkpsw.sh"
run done "backup without openvpn-ui" -b "$DIR" backup
report "has the PKI" pki/index.txt "$(cat backup/pki/index.txt)"

# The signer on this host
create
mkdir -m 700 "$DIR/ca"
for file in ca.key ca.crt crl.pem ledger.jsonl unknown; do echo "$file" > "$DIR/ca/$file"; done
run done "backup with a signer" -b "$DIR" backup
report "has the authority" "ca.crt ca.key crl.pem ledger.jsonl" "$(ls backup/ca | xargs)"
echo newer > "$DIR/ca/crl.pem"
run done "restore beside the authority" -r "$DIR" backup
report "keeps newer revocations" newer "$(cat "$DIR/ca/crl.pem")"
rm -rf "$DIR/ca"
run done "restore with a signer" -r "$DIR" backup
report "restores the authority" "crl.pem 61196:61195 700" "$(cat "$DIR/ca/crl.pem") $(stat -c '%u:%g %a' "$DIR/ca")"

exit $FAILED
