# Two-Factor Authentication for the UI Design

Issue: [#47](https://github.com/OZON08/openvpn-ui/issues/47)

## Intent

The UI controls the VPN server and its certificates, but one stolen password is enough to log in.
A login shall need a second factor: a code from an authenticator app, or a code sent by email.
2FA of VPN profiles (`oath.secrets`) is separate and does not change.

## Goals

- Every user can switch 2FA on, with the app or with email. This is optional by default.
- An administrator can require 2FA for all users.
- Nobody is locked out for good, also not the only administrator.
- A stolen copy of `data.db` is not enough to create codes.

## Non-goals

- Passkeys and hardware keys, SMS, and "remember this device".
- Login with OpenID Connect, see issue #48.

## Approaches

| Approach | Trade-off |
|---|---|
| **A: own code with the Go standard library (recommended)** | about 50 lines for the codes of the app, tested with the values of RFC 6238, one small module that only draws the QR code |
| B: a TOTP library | less own code, but one more dependency to watch in a security-critical place |
| C: an authentication proxy in front of the UI | no code here, but every installation needs one more service |

## Login

```mermaid
flowchart TD
  P[Password, LDAP or Google correct] --> F{2FA set up?}
  F -->|yes| C[Page for the code]
  F -->|no| R{Required for all?}
  R -->|no| L[Logged in]
  R -->|yes| S[Only the setup page is open]
  S -->|set up| L
  C -->|app, email or recovery code correct| L
  C -->|5 wrong codes| B[Locked for 15 minutes]
```

- Between password and code, the session only knows who is waiting for a code. It is not logged in and
  opens no other page. After 10 minutes the login starts again.
- 2FA applies to every way to log in, also LDAP and Google.
- A correct password does not clear the counted failures, only a complete login does.
- Wrong codes count per account, from all addresses together. This cannot be used to lock out
  others, because this step needs the correct password. This limit stays on if `LoginMaxFailures` is 0.
- The requirement is checked in one place, `BaseController.Prepare`, so it covers all pages, the API and
  Grafana. Users who are logged in when it is switched on go to the setup page on their next click.

## Methods

**App:** 6 digits, 30 seconds, SHA-1, as all common apps support it. The code before and after the current
one is accepted, because clocks differ. Each code works once. The setup shows a QR code and the key as
text. The QR code is made inside the process, so the key is never an argument of a command. This uses the module
`rsc.io/qr`: `OZON08/qrencode` is under GPL 3 and must stay a separate program next to this MIT project.

**Email:** 6 random digits, valid for 10 minutes, one use. A new code replaces the old one, at most one
per minute and 5 in 15 minutes for each user. The address is confirmed during setup and stored with the factor. Changing the address in the
profile does not change where codes go.

**Recovery codes:** 10 codes, each works once, shown once after setup. A user can create new ones, which
replace the old ones.

Setup only takes effect after a correct code. Switching off, changing the method and new recovery codes need
a current code. If 2FA is required, it can be changed but not switched off.

## Settings

| Setting | Place |
|---|---|
| Require 2FA for all users | Profile, tab "Managing Profiles". Only possible if the administrator uses 2FA already |
| `OPENVPN_UI_SMTP_HOST`, `_PORT`, `_USER`, `_PASSWORD`, `_FROM`, `_TLS` | environment and `app.conf`, as for InfluxDB and Grafana |

`_TLS` is `starttls` (default), `tls`, or `none`. A password is never sent without encryption, and certificates are always checked.
Without `OPENVPN_UI_SMTP_HOST`, email is not offered.

## Storage

- New table `second_factor`: user, method, encrypted key or email address, last used time step.
- New table `recovery_code`: user, hash of the code.
- New table `login_policy`: one row, whether 2FA is required.
- The key of the app is encrypted with AES-GCM. The encryption key is `2fa.key` next to `data.db`, created when it is
  first needed, with mode 600. Whoever copies the whole folder has both. The README says to store backups of both files separately.
- Deleting a user deletes both. No existing table changes, so going back to 0.9 works, without 2FA.

## If something goes wrong

| Case | Way out |
|---|---|
| Phone lost | recovery code, or an administrator resets 2FA of the user in "Managing Profiles" |
| Mail server does not answer | message on the page after 10 seconds at most, recovery code works |
| Only administrator, no recovery code | `docker exec -u openvpn-ui -w /opt/openvpn-ui openvpn-ui ./openvpn-ui -reset-2fa <login>` |
| `2fa.key` missing or replaced | codes of the app fail with a clear entry in the log, recovery codes work |

The audit log records switching on, switching off, reset, the use of a recovery code and changes of the
requirement, never a code or key.

## Interface

German and English, light and dark. The field for the code has a label, `autocomplete="one-time-code"` and
the numeric keyboard, accepts pasted codes, and errors use `role="alert"`. The same page has a second field for a recovery code.

## Tests

- Unit: values of RFC 6238, reuse of a code, clock difference, encryption with a wrong key, expiry.
- HTTP: no page, API or Grafana before the code, limits, requirement, recovery code works once, reset, forged session steps.
- Mail against a small SMTP server inside the test, with STARTTLS, with TLS and with no answer.
- Stack test: set up the app and log in with a code in the real container, reset with the command.

## Release

0.10.0, after 0.9.11. Documentation: README with screenshots, DOCKER_HUB, changelog, roadmap.
