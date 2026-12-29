# Design: the signer on a machine of its own

Status: approved by OZON08 on 2026-12-29, plan in [2026-12-29-signer-network.md](../plans/2026-12-29-signer-network.md)

## Goal

Since 0.13.0, the CA key can lie in the container `openvpn-signer`. That container runs on the VPN host, so whoever becomes root there still gets the key. The VPN host is also the machine that the internet can reach.

After this change, the signer can run on another machine in a protected zone. The connection is encrypted, and both sides prove who they are.

**Not goals:** a signer for several VPN servers, high availability, a hardware security module, keys of clients in the browser.

## Decided

- Encryption and authentication between UI and signer, for a signer in a protected zone (OZON08, 2026-12-29).
- 0.13.0 is released first.
- **Both ways are supported equally** (OZON08, 2026-12-29): the Unix socket on one host, and the gate for a machine of its own. Both are documented and part of the stack test. The socket needs no gate, no port and no fingerprints.
- The project is for everybody, not for one installation. So no address, zone or hypervisor is assumed, and the documentation helps to choose:

| Situation | Way |
|---|---|
| one host | socket |
| a second machine or VM, in a zone that the internet and VPN clients do not reach | gate |
| no signer | as before, easyrsa signs |

## Approaches

| Approach | For | Against |
|---|---|---|
| **1. Mutual TLS with pinned keys, in a gate of its own (recommended)** | only the standard library; no second authority; no certificate that runs out; the process with the key still has no network | one more small container on the machine of the signer |
| 2. Mutual TLS in the signer itself | one container less | the process with the key gets a network and an open port |
| 3. Mutual TLS with a small authority of its own | the usual way in larger companies | another CA key to protect, and certificates that run out and then stop the signer |
| 4. Tunnel between the hosts (WireGuard, SSH) with the socket of today | almost no code | setup outside of this project on both hosts, and an SSH access to the protected zone |
| 5. TLS with a password or token | easy to explain | a secret that both sides store and that travels over the connection |

The VPN authority itself must not issue the identities: the signer creates certificates for clients, so every VPN client could log in to it.

## Architecture

```mermaid
flowchart LR
    subgraph vpn[VPN host, reachable from the internet]
        UI[openvpn-ui]
        V[openvpn]
        P[(./pki<br>certificates, revocation list)]
        UI --- P
        V --- P
    end
    subgraph zone[Machine in the protected zone]
        G[openvpn-signer-gate<br>one port, no CA key]
        S[openvpn-signer<br>no network]
        CA[(./ca<br>CA key, ledger)]
        G -->|Unix socket| S
        S --- CA
    end
    UI ==>|TLS 1.3, both sides<br>show their key| G
```

- **Gate:** the same image and program, started as `openvpn-signer gate`. It accepts TLS, checks the key of the UI and passes the request on to the socket. It has a user of its own and does not mount `./ca`. Whoever breaks the gate can do what the UI can do, within the limits of the signer, and no more.
- **Signer:** unchanged, still `network_mode: none`.
- **UI:** `signer.Client` gets a second way to connect. Everything above it stays as it is.

## Identities

Each side has a key pair of its own (Ed25519) and knows the SHA-256 fingerprint of the other public key, as with SSH and WireGuard.

- The gate creates its key at the first start in `./gate`, the UI in `./db/signer.key`, both with mode 0600. So the UI needs no new mount, and its backup has the key. The private keys never leave their machine.
- Fingerprints are not secret. The administrator copies each one to the other side:

| Setting | Where | Example |
|---|---|---|
| `SIGNER_ADDRESS` | UI, instead of `SIGNER_SOCKET` | `10.0.50.10:8443` |
| `SIGNER_PIN` | UI | fingerprint of the gate |
| `GATE_CLIENT_PIN` | gate | fingerprint of the UI |

- The start page shows administrators the fingerprint of the UI, and `openvpn-signer gate fingerprint` prints the one of the gate.
- **Nothing runs out.** Only the key counts, not the dates of the certificate around it. To change a key, a setting takes two fingerprints for a while.
- **Without a fingerprint there is no connection.** Neither side accepts an unknown key at the first contact. `SIGNER_ADDRESS` together with `SIGNER_SOCKET`, or without a valid `SIGNER_PIN`, is a wrong setting: the start page names it, and nothing is signed. The UI never falls back to easyrsa then. The gate does not start without `GATE_CLIENT_PIN`, but prints its own fingerprint.
- TLS 1.3 only. The check happens in the handshake, before the gate reads any request. Connections and their time are limited, so that silent ones do not block it.

## Two clocks

On one host there is one clock, on two machines there are two. If the clock of the signer runs ahead, its new revocation list begins in the future, and then **the VPN server refuses every client**. New certificates have the same problem.

- The signer dates certificates and lists back by one hour.
- The UI installs a list only if it is valid by its own clock. Otherwise the current one stays and the start page warns.
- `GET /status` also returns the time of the signer. From one minute of difference on, the start page warns.

## Firewall

- Only the VPN host reaches the port of the gate. Machine and zone start no connections to the VPN host.
- **The server hides VPN clients behind the address of its container.** For the firewall of the zone, a VPN client can look like the VPN host. So the documentation adds a rule for `fw-rules.sh` that drops traffic of VPN clients to the gate. If it is missing, the check of the keys still refuses them.
- A Docker network with `internal: true` is no solution for the gate, because a published port does not work there. The firewall of the machine or zone has to block outgoing connections.

## Moving the signer

- **From 0.13 with a signer:** stop it, copy `./ca` to the new machine, start it there, change the settings of the UI. The old one must never start again: two signers with the same key would each know only their own revocations.
- **From a PKI without a signer:** copy `./pki` to the new machine, import it there as today, and delete that copy afterwards.
- **Way back:** as in 0.13, or back to the socket with the same `./ca`.
- The certificate of the server is still signed only on the machine of the signer: copy `server.req` there, and the certificate back.

## When something fails

| Case | What happens |
|---|---|
| Connection down | no new certificates and revocations, with a clear message. Clients connect until the list ends: it is valid for 180 days and renewed after 90 |
| Answer lost after signing | the certificate is in the ledger, but nobody has it. The UI deletes the key, and the name can be used again. It counts for the daily limit |
| Answer lost after a revocation | the certificate is revoked. Trying again is safe |
| Wrong fingerprint | own message with the fingerprint that was seen, because this is an attack or a changed key |
| Different versions | the machines are updated one after the other. `GET /status` names the version of the protocol. A newer UI works with a signer that is one minor version older, and the other way round |

## What this protects against, and what not

| Case | Signer on the VPN host (0.13) | Signer in the protected zone |
|---|---|---|
| UI taken over | key is safe, certificates within the limits | the same |
| Root on the VPN host | **key is lost** | **key is safe**, certificates within the limits. Remove the fingerprint in the gate, and it ends |
| Somebody listens or answers in between | not possible, no network | sees no content and is refused |
| Root on the machine of the signer, or on the hypervisor of both | key is lost | key is lost |

The last line matters: two virtual machines on the same hypervisor are separate for an attacker from the internet, but not for one who controls the hypervisor.

**The price:** a second machine that needs updates, one open port, and one more thing that can fail.

## Tried for this design

In throwaway containers and a small Go program on 2026-12-29:

- Revocation list that begins 5 minutes in the future: `openssl verify -crl_check` answers "CRL is not yet valid" and refuses a valid certificate.
- Pinned keys with the standard library, with certificates that ended long ago: the right keys connect. A foreign UI, a foreign signer, a client without a certificate and TLS 1.2 are refused, and no request reaches the handler. A silent connection is closed after the time limit.
- `internal: true`: no way out, but the published port does not answer either.

## Tests

- Unit: each wrong key and missing setting; two fingerprints; limits of connections; a list and a status from a clock that runs ahead; lost answers.
- Stack test with real VPN clients: signer and gate in a network of their own; create, renew, revoke; the gate has no `ca.key`; the signer has only `lo`; a VPN client does not reach the gate; the gate stops and comes back.
- Update from 0.13 with a socket: nothing changes. Move to the gate and back.
- BITV: the new messages and fingerprints in English and German, both themes, readable by a screen reader and easy to copy.

## Answers of OZON08

- There is a machine of its own for the protected zone, and it can load updates. The images come from Docker Hub as on the VPN host. An installation without internet in the zone is possible with `docker save` and `docker load`, and the documentation says that such a machine gets updates only by hand.
