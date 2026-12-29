# Signer on a machine of its own Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The signer can run on another machine, over an encrypted connection where both sides prove who they are. The socket on one host stays an equal way.

**Architecture:** `openvpn-signer gate` accepts TLS 1.3, checks the pinned key of the UI and passes requests to the Unix socket of the signer, which stays without a network. In the UI, `signer.Client` connects by socket or by TLS, and nothing above it knows the difference.

**Tech Stack:** Go 1.27 standard library (`crypto/tls`, `crypto/ed25519`), Beego only in the UI, Docker Compose, Python stack test.

**Spec:** [2026-12-29-signer-network-design.md](../specs/2026-12-29-signer-network-design.md)

## Global Constraints

- Socket and gate are supported equally: both in the documentation and in the stack test. An installation with `SIGNER_SOCKET` or without a signer needs no change.
- TLS 1.3 only. Without the right fingerprint there is no connection, on neither side. No acceptance at the first contact, no switch that turns the check off.
- The gate never mounts `./ca`. The signer keeps `network_mode: none`.
- A wrong setting never leads to signing with easyrsa.
- Settings: `SIGNER_ADDRESS`, `SIGNER_PIN` (UI), `GATE_CLIENT_PIN`, `GATE_LISTEN` (gate, `:8443`). Pins are `sha256:` and 64 hex digits, up to two with a comma.
- No new Go dependency. Texts in English and German. Private keys never in logs, pages or environment variables.
- The feature lands on `main` and is released together with others as the next minor version, not on its own.

## Review Focus

1. The clock of the signer runs ahead or behind: no list that the VPN server refuses is ever installed. (Task 1)
2. Both or half of the settings are there, or a pin has a typo: clear message, nothing is signed, the UI still starts. (Task 4)
3. Many or silent connections to the gate: the UI still gets an answer after the time limit, and the signer notices nothing. (Task 3)
4. The answer is lost after the signer has signed or revoked: no half certificate, a second revocation is safe, the name can be used again. (Task 4)
5. The old signer is started again after the move: documentation warns, and the UI hands over revocations that the list of the signer lacks. (Task 5)

---

### Task 1: Two clocks

**Files:** Modify `lib/signer/authority.go`, `lib/authority.go`, tests beside them.

**Interfaces:** Produces `Status.Time time.Time`, `Status.Protocol int` (1); `const backdate = time.Hour` in `lib/signer`.

- [ ] Tests first: `NotBefore` of a certificate and `ThisUpdate` of a list are one hour before the clock of the authority; a list still ends 180 days after now; it is still renewed after half of its time.
- [ ] Tests first in `lib`: a signer whose clock is 2 hours ahead: `RenewCRL` fails, `crl.pem` keeps its content; the same with a list that has ended. 10 minutes ahead: the list is installed.
- [ ] Implement. `fetchCRL` compares with the clock of the UI. This also covers the socket.
- [ ] Commit `feat: signer and UI may have different clocks`.

### Task 2: Identities and pinned TLS

**Files:** Create `lib/signer/identity.go`, `lib/signer/identity_test.go`. Modify `lib/signer/client.go`.

**Interfaces:**
- Produces: `LoadIdentity(path string) (Identity, error)` creates the key if the file is missing; `type Pin [32]byte` with `String()`; `ParsePins(text string) ([]Pin, error)`; `Client{Socket string; Address string; Own Identity; Pins []Pin}`; `WrongPinError{Seen Pin}`; `ErrNotAccepted`.

- [ ] Tests first: the file has mode 0600 and a second call returns the same pin; a damaged or empty file is an error and is not replaced; `ParsePins` refuses none, three, short, and non-hex values.
- [ ] Tests first over real TLS: right keys; foreign client; foreign server (`WrongPinError` names its pin); no certificate; TLS 1.2; certificate with dates in the past; two pins, each of them works. In every refused case the handler was not reached.
- [ ] Implement with `VerifyConnection`, `RequireAnyClientCert`, session tickets off.
- [ ] Commit `feat: pinned identities for signer and UI`.

### Task 3: Gate

**Files:** Create `lib/signer/gate.go`, `lib/signer/gate_test.go`. Modify `lib/signer/command.go`, `Dockerfile.ci`, `build/Dockerfile` (user `openvpn-gate`, UID 61197, group 61195).

**Interfaces:** Consumes Task 2. Produces `ServeGate(ctx context.Context, listener net.Listener, socket string, own Identity, pins []Pin) error`; commands `openvpn-signer gate`, `openvpn-signer gate fingerprint`, `openvpn-signer gate status` (health check: the port answers and the signer behind it does).

- [ ] Tests first: sign, revoke, CRL and status through the gate give the same as the socket, errors keep their type; `/sign-server` and unknown paths answer 404 and never reach the socket; a body over 64 KiB is refused; without the signer behind it, the answer is `ErrUnavailable`.
- [ ] Tests first: at most 100 connections; 200 silent ones are closed after the time limit, and a right client gets its answer afterwards; the end of the process finishes a running request.
- [ ] Tests first: without `GATE_CLIENT_PIN` exit code 1, and the own fingerprint in the message. `gate fingerprint` creates the key if necessary and prints only the fingerprint.
- [ ] Implement: read the whole request, then send method, path and body over the socket, but no header. A fixed list of the four routes. Refused keys are logged, but at most 20 lines a minute. The gate also accepts its own key, for the health check.
- [ ] Commit `feat: gate for a signer on another machine`.

### Task 4: UI

**Files:** Modify `lib/authority.go`, `controllers/signer.go`, `controllers/default.go`, `views/index.html`, `conf/app.conf`, `build/assets/app.conf`, `conf/locale/de.json`, tests beside them.

**Interfaces:** Produces `signerClient() (signer.Client, error)` as the only place that reads the settings; `SignerState{Down, KeyLeft bool; Setting, SeenPin, OwnPin string; ClockOff time.Duration}`.

- [ ] Tests first for the settings: none, socket only, address with pin; both, address without pin, damaged pin. In the wrong cases `UsesSigner()` is true, each action fails with `ErrSignerSetting`, and no script of easyrsa runs.
- [ ] Tests first: create, renew and revoke over TLS leave the same files as over the socket; the connection ends after the signer has signed (no files left, the name works again) and after it has revoked (a second try succeeds).
- [ ] Tests of the start page: own fingerprint with a label and a button to copy it, wrong setting, wrong pin with the one that was seen, clock from one minute of difference on. Only for administrators.
- [ ] Implement, use ui-ux-pro-max for the page. Text of the CA key: "on this host" or "on another machine".
- [ ] Commit `feat: connect the UI to a signer on another machine`.

### Task 5: Both ways with real clients, documentation

**Files:** Create `docs/docker-compose.signer.yml` (signer and gate for the second machine). Modify `tests/stack/stack.py`, `docs/docker-compose.yml`, `README.md`, `CHANGELOG.md` (`[Unreleased]`), `docs/screenshots`, `build/assets/backup.sh` (key of the gate).

- [ ] Stack test: `check_signer` stays as it is for the socket. New `check_gate`: signer and gate in a network of their own, move `./ca` there, connect the UI; create, renew and revoke with real clients; revoked clients from both times are refused; the gate finds no `ca.key`, the signer has only `lo`, a VPN client does not reach the gate with the documented rule, a foreign key is refused; gate stops and comes back; back to the socket.
- [ ] Update test: 0.13 with a socket, and without a signer: nothing changes. UI new with signer 0.13, and the other way round.
- [ ] README: table to choose the way, picture of both, setup in steps, exchange of the fingerprints, firewall with the rule for `fw-rules.sh`, moving, way back, changing a key, what it protects against and what not, a machine without internet.
- [ ] `govulncheck`, Trivy, axe, keyboard and phone width in both languages and themes, mutations of the new rules, review, pull request. Merge and release need the approval of OZON08.
