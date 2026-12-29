# Design: the CA key in a container of its own

Status: approved by OZON08 on 2026-12-28, plan in [2026-12-28-ca-signer.md](../plans/2026-12-28-ca-signer.md)

## Goal

The key of the certificate authority (`ca.key`) can issue any number of valid client certificates. Today it lies in `pki/private`, has no password, and the web process of OpenVPN UI can read it. Whoever takes over the UI, or gets a copy of its files or its backup, keeps that power until every certificate of the installation is replaced.

After this change, the UI cannot read the key. A small container, the *signer*, holds it and only answers a few requests.

**Not goals:** removing the private keys of the clients from the server (they can later be created in the browser), ACME, several authorities, a password on the key.

## Decided

- Way 2, the signer (OZON08, 2026-12-28).
- The authority stays the same. All certificates and `.ovpn` files stay valid, nobody has to renew anything.
- The signer is optional. Without it, everything works as today.

## Approaches

| Approach | For | Against |
|---|---|---|
| 1. Password on `ca.key` | smallest change, protects copies and backups | the UI sees the password whenever somebody enters it |
| **2. Signer container (chosen)** | the key cannot be read through the UI, same authority | one more container and one more backup |
| 3. `step-ca` | finished product, also speaks ACME | much more setup; CRLs for OpenVPN would have to be proven; ACME checks domains, not names of clients |

## Architecture

```
browser -> openvpn-ui ---- Unix socket ----> openvpn-signer
              |            (JSON over HTTP)     | ./ca: ca.key, ledger, log
              | ./pki: certificates, crl.pem    | no network
              v
           openvpn
```

- **Same image as the UI**, started with the program `openvpn-signer`. It is separate from the UI, so that only the standard library of Go runs beside the key. So there is one build, one SBOM and one nightly rebuild. The server image does not change.
- **Container:** `network_mode: none`, read-only root file system, `cap_drop: ALL`, `no-new-privileges`, an own user. It mounts only `./ca` and the directory of the socket, not `./pki`.
- **Written in Go with the standard library** (`crypto/x509`, `net/http`). No shell, no `openssl`, no new dependency.
- In the UI, an interface `Authority` has two implementations: `EasyRSAAuthority` (the scripts of today) and `SignerAuthority`. The UI uses the signer if its socket is configured.

## What the signer does

| Request | Answer | Rules |
|---|---|---|
| `POST /sign` with a CSR and days | certificate | see below |
| `POST /revoke` with a serial | new CRL | also for certificates from before the signer |
| `GET /crl` | current CRL | renews it first if less than half of its time is left |
| `GET /status` | version, fingerprint of the CA, end of the CRL, number of signatures today | no secrets |

There is no request that returns the key, creates an authority, removes a revocation or empties the ledger.

Rules for `/sign`, which the UI cannot change:

- Only client certificates: the signer sets `clientAuth`, `CA:FALSE` and all other extensions itself and ignores those of the CSR.
- The name follows the same rule as in the UI, and is never the name of the server.
- The signature of the CSR is valid, and its key has at least 2048 bits RSA or is an elliptic curve.
- At most `SIGNER_MAX_DAYS` (825) and `SIGNER_MAX_PER_DAY` (50). Both are settings of the signer container.
- Each request is in the ledger and in the log of the signer, also a refused one. The UI cannot write there.

The certificate of the server is not signed over the socket. The administrator does it on the host: `docker exec -i openvpn-signer openvpn-signer sign-server`. The command uses a second socket in `./ca`, which the UI cannot see, so that only one process writes the ledger.

## Taking over the key

One command, run by the administrator. It deletes nothing:

```shell
docker compose run --rm -v ./pki:/import:ro openvpn-signer import /import
```

1. It checks that `ca.key` belongs to `ca.crt`.
2. It reads all revoked certificates from `index.txt` **and** from `crl.pem`. If the CRL lists one that the index does not know, it is taken over too. Otherwise a revoked client could connect again.
3. It writes key, certificate and ledger to `./ca`, signs a new CRL and compares it with the old one: no revocation may be missing.
4. It names the last step, which the administrator does: move `pki/private/ca.key` to a safe place outside the server.

As long as `pki/private/ca.key` still exists, the UI shows a warning. **Way back:** put the file back and remove the setting of the socket. Certificates that the signer issued stay valid. The new CRL has to stay, so the way back also takes over its revocations into `index.txt`.

## What changes in the UI

- Create, renew and revoke use the signer. The CSR and the key of the client are created in the UI as before. A renewal signs the stored CSR again, as `easyrsa renew` does.
- The UI keeps `index.txt` for its list. The ledger of the signer decides what the CRL contains.
- If the signer does not answer, the action fails with a clear message and leaves no half-finished certificate, and no static IP is taken.
- The page "Maintenance" does not offer "Remove PKI", "Initialize all" and "Build CA" with a signer, and says why.
- The start page shows where the CA key is, and until when the CRL is valid. Texts in English and German, states as words and not only as colors.

## The revocation list expires

Found while preparing this design: `crl.pem` is valid for 180 days (`EASYRSA_CRL_DAYS`) and is only renewed by a revocation or by hand. **After that day OpenVPN refuses every client**, also with a valid certificate. Tried in a throwaway container: `VERIFY ERROR: depth=0, error=CRL has expired`.

This exists without a signer too and is more urgent. It becomes a bug fix of its own **before** this feature, as 0.12.1: the UI renews the CRL at its start and once a day if less than half of its time is left, and warns if that fails. With a signer, the UI fetches the CRL there at the same times.

## What this protects against, and what not

| Case | Today | With the signer |
|---|---|---|
| Copy of `pki` or of its backup | attacker issues certificates forever | no key in it |
| UI taken over | same | attacker can request client certificates while it lasts, limited and logged. They can be revoked afterwards, the authority survives |
| UI taken over: revocations | attacker can put back an old CRL or change `server.conf` | same as today, not solved here |
| Host taken over (root) | everything lost | everything lost |

If somebody already copied the key, moving it does not help. Then only a new authority does, with new certificates for all clients. There is no sign of that, but nobody can prove it either.

**New risk:** `./ca` needs its own backup, separate from the one of the UI. If it is lost and no copy of the key exists, existing clients work until the CRL expires, and then a new authority is necessary.

## Tests

- Unit: each rule of `/sign` with a CSR that breaks it (CA:TRUE, name of the server, weak key, too many days, over the limit), oversized and malformed requests.
- Import: revoked certificate only in the index, only in the CRL, wrong key, second import.
- Stack test with real VPN clients: old certificate still connects after the import, new one connects, a certificate revoked before the import and one revoked by the signer do not, renewal works, the UI cannot read the key, the signer has no network.
- Signer stopped: a clear message, existing clients keep working.
- Update test: UI without signer behaves as before; there and back.

## Order

1. 0.12.1: renew the CRL automatically.
2. 0.13.0: signer, import, UI, documentation with a picture of the architecture.
3. The administrator decides when to take over the key. Until then nothing changes.
