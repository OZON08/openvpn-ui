# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- **The CA key can move to another machine** — with `openvpn-signer` on the same host, whoever becomes root there still gets the key. Now the signer can also run in a protected zone that neither the internet nor VPN clients reach. A small container `openvpn-gate` accepts the encrypted connection there. Both sides prove who they are with a key of their own, and accept nobody else. The README compares all three ways: without a signer, on the same host, and on another machine. Installations of the first two need no change.
- **Login with OpenID Connect** — users can log in with an account at a provider such as Authelia or Dex. OpenVPN UI stores no password for them. An administrator chooses password or OpenID for each account. Optional: create unknown users, and let a group decide who is an administrator. The first administrator always keeps a password, in case the provider fails.
- The start page tells administrators if the signer on the other machine does not answer, has an unexpected fingerprint, or has a clock that differs.

### Changed

- Certificates and revocation lists of the signer begin one hour earlier, and OpenVPN UI only uses a list that is valid by its own clock. Otherwise a wrong clock could make the VPN server refuse every client.

### Fixed

- **`backup.sh` left out `server.conf` and `.env`**, so a restore did not bring back all settings and passwords. Please take the current script and make a new backup. The script now also refuses to restore from an incomplete backup, before it deletes anything, asks again if a restore would make revoked certificates valid, saves the PKI of a server without OpenVPN UI, copes with blanks in paths, and creates backups that only their owner can open.
- **Screen readers and keyboard**: the menu, the buttons that collapse a card, the choice of the language and the tabs of the monitor now tell their name and state. The details in the list of certificates open with the keyboard, and links inside a text are underlined.
- **Main heading on every page**, also on the login page. Until now screen readers found no start of the content, and the levels of the headings had gaps. The title of the browser tab now names the same page. For the certificates it said "Settings" before.
- **API documentation**: the text was black on black in the dark theme. On a phone, this page and the one with Grafana were cut off.
- Long titles on the start page, such as the German ones, were cut off. Now they wrap.
- The start page waited up to 5 seconds if the signer did not answer. Now it waits at most 2.
- The page of the certificates said that a revocation needs a restart. In fact the server refuses new connections at once, and a restart only ends a connection that is still open.
- **Profile page**: changing the name or the email address no longer needs a new password. Accounts without a password, for example of the Google login, do not get one there.
- **Messages next to form fields** were in English and technical in the German interface too, for example `MinSize: Password Minimum size is 12`. Now they say in the chosen language what to do, stand below the field, and screen readers read them with it. If a new profile has a mistake, its tab stays open and keeps the input, except the passwords.
- **Wide tables** can be scrolled with the keyboard too, and screen readers name them. On a phone, the table of the certificate assignments no longer sticks out of the page.
- Links inside help texts are underlined. Until now only their color showed them.
- **LDAP**: only the first new user could log in. Every further one was refused, unless an administrator had created the account before.
- The buttons that copy the VPN address of a client on the start page did nothing. Now they copy it and say so.

## [0.13.1] - 2026-12-30

### Upgrade notes

- The tag `ozon08/openvpn-ui:0.13` gets this version, nothing else changes. Existing passwords stay.
- **If you could log in without a password until now**, this is no longer possible. Set `OPENVPN_ADMIN_USERNAME` and `OPENVPN_ADMIN_PASSWORD`, then create the container again. Please also check the audit log and the list of users for entries that are not yours.

### Security

- **Login as administrator without a password** — if `OPENVPN_ADMIN_PASSWORD` was missing or empty at the very first start, for example without the file `.env`, the administrator got an empty password, and anybody who reached the UI could log in with it. Now such an account cannot log in with a password until one is set, also after an update from an earlier version. The log says so. An empty password is always refused. Installations with a password were never affected.

## [0.13.0] - 2026-12-29

### Upgrade notes

- **Change the image tag from `ozon08/openvpn-ui:0.12` to `ozon08/openvpn-ui:0.13`.** The tag `0.12` stays on 0.12.1 and gets no more security fixes.
- Nothing else changes until you set up the signer. Without it, OpenVPN UI signs certificates as before.

### Added

- **The CA key can move to a container of its own** — whoever has the key of the certificate authority can create valid certificates for your VPN, now and later. So far it lay in the PKI, which OpenVPN UI can read. The optional container `openvpn-signer` keeps it without a network, and OpenVPN UI can only ask it to sign certificates for clients and to revoke them. The signer has its own limits and its own record of everything it did. Your authority, all certificates and all `.ovpn` files stay valid, and there is a way back. See [CA key in a container of its own](README.md#ca-key-in-a-container-of-its-own).
- `backup.sh` also saves the directory `ca` of the signer. A restore never overwrites an existing one, because the backup may lack the latest revocations.
- The start page tells administrators where the CA key is, and warns if the signer does not answer or a copy of the key was left in the PKI.

## [0.12.1] - 2026-12-28

### Upgrade notes

- The tag `ozon08/openvpn-ui:0.12` gets this version, nothing else changes.
- **If all clients are refused with `CRL has expired` in the log of the server, this update solves it.** The first start of the UI renews the list, nobody needs a new certificate.

### Fixed

- **The certificate revocation list no longer runs out** — it is valid for 180 days by default, and after that OpenVPN refuses every client. It was only renewed when somebody revoked a certificate or did it on the page "Maintenance". OpenVPN UI now renews it after half of its time, and warns administrators on the start page if that fails.
- **Earlier revocations stay in force** — old versions deleted the entries of removed certificates. The next list left them out, so such a certificate was valid again. OpenVPN UI now restores the entries that are still on the current list.

## [0.12.0] - 2026-12-28

### Upgrade notes

- **Change the image tag from `ozon08/openvpn-ui:0.11` to `ozon08/openvpn-ui:0.12`.** The tag `0.11` stays on 0.11.0 and gets no more security fixes.
- **The access rights need `ozon08/openvpn-server:0.7`.** Its tag `0.6` gets no more security fixes either. Updating the server interrupts all clients once, and containers with `network_mode: service:openvpn` must be recreated together with it. With an older server, everything else works as before.
- Nothing changes until you choose access rights for a range. Certificates, `.ovpn` files and static IPs stay as they are.
- With `openvpn-server` 0.7, the UI does not need the settings `TRUST_SUB` and `GUEST_SUB` any more.
- You can go back to 0.11.0 with the same database. The server keeps the last access rights, but 0.11.0 does not show them, and changes of ranges there do not reach the server. To remove all restrictions before, choose "Home network and internet" for each range.
- From an earlier version, follow the upgrade notes of 0.11.0, 0.10.1 and 0.10.0 below.

### Added

- **Access rights for each IP range** — clients of a range reach the home network and the internet, only the home network, or only the internet. The server applies a change within seconds, and nobody has to connect again. The page shows a right as active only after the server has confirmed it. See the [README](README.md#access-rights-of-a-range).
- **Hints for restricted ranges** — for example if the clients get a DNS server that they cannot reach.

### Fixed

- **Logo in the dark theme** — the logo in the menu was black on a dark background and is now white.

## [0.11.0] - 2026-12-28

### Upgrade notes

- **Change the image tag from `ozon08/openvpn-ui:0.10` to `ozon08/openvpn-ui:0.11`.** The tag `0.10` stays on 0.10.1 and gets no more security fixes.
- From 0.10.1, nothing else changes. `openvpn-server` stays at v0.6.5. Certificates, `.ovpn` files and static IPs stay as they are.
- Optional: set `TRUST_SUB` and `GUEST_SUB` in the container of the UI to the values of the server, and the page "IP ranges" names the access rights.
- You can go back to 0.10.1 with the same database. Clients keep a changed static IP, but the list of certificates in 0.10.1 shows their first one.
- From an earlier version, follow the upgrade notes of 0.10.1 and 0.10.0 below.

### Added

- **IP ranges** — administrators divide the networks of the server into named ranges, for example for family, devices and guests, and pick a free address from them when they create a certificate. The page also shows how to keep dynamic addresses out of the ranges. See the [README](README.md#ip-ranges).
- **Change the static IP of a client** — with the button "Change IP" on the page "Certificates". The certificate and the `.ovpn` file stay as they are.
- **Optional settings `TRUST_SUB` and `GUEST_SUB`** — with the same values as in the container of the server, the page "IP ranges" names the access rights of each network.

### Fixed

- **No static IP twice** — with the same address, the second client could not connect. OpenVPN UI now refuses an address that is taken, outside the networks of the server or reserved.
- **Removed certificates free their static IP** — the file in `staticclients` stayed behind, also after a failed creation, and a new client with the same name got the old address.
- **Wide tables can be scrolled on phones** — the right part, such as the buttons in the list of certificates, was cut off.
- **Labels for screen readers** — 92 fields on the pages for certificates, server, client, EasyRSA vars, settings and profile were not connected with their label.

## [0.10.1] - 2026-12-28

### Upgrade notes

- **Open the page "Certificates" after the update.** If it lists clients whose traffic may not use the VPN, add the shown line to their file in `staticclients`. It applies from the next connection on, without a restart of the server and without new certificates.
- From 0.10.0, nothing else changes. The image tag `0.10` and `openvpn-server` v0.6.5 stay, and you can go back to 0.10.0 with the same database.
- From an earlier version, follow the upgrade notes of 0.10.0 below.

### Fixed

- **Clients in the guest network use the VPN** — with a static IP outside the network of the server, such as `10.0.71.33`, a client connected but could not set its routes, so its traffic went past the VPN. New certificates get the missing `route-gateway` line. The page "Certificates" lists existing clients without it and the line to add. The certificates stay as they are.
- **One session for each connection in the monitor** — with the default configuration of the server, the monitor started a new session every minute, showed a wrong "Connected Since" and filled the history. The surplus entries disappear with the retention time.
- **Monitor shows the VPN address of clients with a network behind them** — with an `iroute`, it could show the local network, such as `192.168.178.0/24`, instead of the virtual IP. Active sessions are corrected after the update, closed ones keep the old value.

## [0.10.0] - 2026-12-28

### Upgrade notes

- **Change the image tag from `ozon08/openvpn-ui:0.9` to `ozon08/openvpn-ui:0.10`.** The tag `0.9` stays on 0.9.11 and gets no more security fixes.
- From 0.9.11, nothing else changes. `openvpn-server` stays at v0.6.5, and two-factor authentication is off until a user sets it up.
- You can go back to 0.9.11 with the same database. It ignores two-factor authentication, so the password alone is enough there.
- From an earlier version, follow the upgrade notes of 0.9.11 and 0.9.8 below.

### Added

- **Two-factor authentication for the login to the UI** — each user can switch it on, with an authenticator app or codes by email, and gets recovery codes. Administrators can require it for all users and reset it. Codes by email need a mail server in the new settings `OPENVPN_UI_SMTP_*`. Back up the new file `2fa.key` together with `data.db`. See the [README](README.md#two-factor-authentication-for-the-login).

## [0.9.11] - 2026-12-27

### Upgrade notes

- From 0.9.10, only the image changes. `openvpn-server` stays at v0.6.5.
- Behind a reverse proxy, set `OPENVPN_UI_TRUSTED_PROXIES` to its address. Without it, all users share the login limit, and the audit log shows the address of the proxy.
- From an earlier version, follow the upgrade notes of 0.9.8 below.

### Security

- **Limit for failed logins** — after 5 failures, a login is locked for 15 minutes, only for the address the attempts came from. The audit log shows it as `login.locked`. Behind a reverse proxy, set `OPENVPN_UI_TRUSTED_PROXIES`, otherwise all users share its address. See the [README](README.md#limit-for-failed-logins).
- **Addresses in the audit log cannot be forged** — it used the header `X-Forwarded-For` of any client. Now the header only counts from the proxies in `OPENVPN_UI_TRUSTED_PROXIES`. Without this setting, the audit log shows the address of your reverse proxy.

## [0.9.10] - 2026-12-27

### Upgrade notes

- From 0.9.9, only the image changes. Update `openvpn-server` to v0.6.5 as well to see its version on the start page. The order does not matter.
- From an earlier version, follow the upgrade notes of 0.9.8 below.

### Added

- **Version of the server image on the start page** — next to the version of OpenVPN. It needs `openvpn-server` 0.6.5 or newer, older images show "unknown".

### Fixed

- **Editor on the pages "Logs" and "EasyRSA vars"** — both showed a plain text field. All editors now also follow the dark theme of the operating system, have readable colors, and no longer trap the Tab key.

### Security

- **Alpine fixes do not wait for a broken Go update** — if a patch release fails its tests, the nightly run rebuilds the current release with the Alpine fixes.
- **Alpine version is fixed to 3.25** — a new Alpine version now goes through the tests of a pull request first. The nightly run reports an Alpine version that gets no more security fixes.

## [0.9.9] - 2026-12-27

### Upgrade notes

- From 0.9.8, only the image changes. `openvpn-server` stays at v0.6.4.
- From an earlier version, follow the upgrade notes of 0.9.8 below.

### Security

- **Released images are scanned at night** — for known vulnerabilities. If there is a fix, a new image is built and tested. Publishing it automatically is not switched on yet, see the [README](README.md#image-tags-and-security-updates).
- **Dependencies updated** — `go-sqlite3` v1.14.55, `golang.org/x/oauth2` v0.38.0, `google.golang.org/api` v0.319.0, `google.golang.org/grpc` v1.86.0 and `gosigar` v1.3.134.
- **Releases are tested before they are published** — with the Go tests, a scan, and real VPN clients.

### Fixed

- **Light and dark on the login page** — it was always dark. It now follows the operating system or your choice, like the other pages.
- **Theme after a change of the language** — a click on DE or EN switched the dark theme off.
- **Messages in the light theme** — warnings, errors and the version were hard to read.
- **Contrast in both themes** — text on buttons, tiles and badges, links, the menu and hints have a contrast of at least 4.5:1. Orange buttons have dark text now.
- **Login message in German** — a wrong password was reported in English.
- **Monitor with status version 3** — it showed no clients, because OpenVPN separates the columns of this version by tabs.
- **Labels on the login page and in the monitor** — screen readers now announce each field, and the labels stay visible while typing.
- **Image names in the README** — `docker pull` refused the upper case letters.
- **Address of IPv6-only clients** — the monitor showed no address, or a network behind the client, if the client has no IPv4 address in the VPN.

### Added

- **Development environment** — `dev/dev.sh up` starts the UI from the source together with a server.
- **Guide for contributors** — `CONTRIBUTING.md`, `SECURITY.md` and templates for issues and pull requests.

## [0.9.8] - 2026-12-27

### Upgrade notes

Back up the whole directory first, including `server.conf` and `db`.

- Update `openvpn` to `openvpn-server` v0.6.4 at the same time, and add `./run:/etc/openvpn/run` to both services.
- Replace `./:/etc/openvpn` of `openvpn-ui` by the single mounts of the [example](docs/docker-compose.yml) and remove `docker.sock`. Both services need `restart: always`.
- Keep UID and GID `61195` and GID `61194` free on the host.
- Containers with `network_mode: service:openvpn` must be recreated together with `openvpn`, and restarted after each restart of it.
- `openvpn-server` checks `server.conf` before it starts and refuses unknown settings and scripts in other places.
- With InfluxDB, check the mount path before you recreate its container, see the [README](README.md).
- Certificates that were renewed and then revoked, or revoked and then removed, with an earlier version may still be valid. Revoke them again.

### Security

- **2FA QR codes need access to the certificate** — any logged-in user could open the QR code of any certificate, which holds the 2FA secret.
- **A new user no longer takes over a deleted one** — the ID of the last user was reused, so the new user got the certificates of the deleted one, whose open session also became a session of the new user. Deleting a user now removes the assignments, and IDs are not reused. Leftovers are removed at startup. **Check the assignments of users created after another was deleted.**
- **API docs only load their own definition** — a link with `?url=` loaded a foreign definition into the page, which runs with the session of the user and could run scripts there.
- **New session ID at login** — an ID known before the login no longer works afterwards.
- **Google login needs a verified email address**.
- **Values of a renewal are checked** — users who may renew a certificate could write other text into `index.txt`.
- **New users need a password of 12 characters** — as on the profile page. It was 6, and the repeated password was not compared.
- **Fonts no longer load from Google** — each page sent the IP address of the user to Google.
- **Password hash and passphrases no longer in the log** — the log held the hash of the admin password on every start, passphrases of new certificates and full configurations. Debug output is off with `RunMode = prod`.
- **The web user has its own UID and GID 61195** — UID and GID 1000 often belong to the host user, who could read and change the PKI, including `ca.key`. `start.sh` takes over files of UID 1000 in the managed paths, so that host user loses access to them. `ca.key` now belongs to root with mode `0640`. The web process still has to read it, so its compromise remains a compromise of the CA.
- **Alpine packages are updated when the image is built** — the base image held a `busybox` with known vulnerabilities, such as CVE-2026-124747.
- **`docker.sock` removed** — access to it gives control over the host. Restart buttons now end the process and rely on `restart: always`. The web process could not reach the socket anyway, so these buttons and the TA key step had stopped working. The image has `openvpn` for the TA key, and no longer has `curl` and `jq`.
- **The UI container mounts only the paths it manages** — it no longer sees `fw-rules.sh` and `.env`.
- **Forged requests are rejected** — forms and API calls carry a token of the session, and the session cookie is `SameSite=Lax`. Scripts using the session API must send the token as `X-Xsrftoken`. The disconnect hook keeps its own token.
- **Actions use `POST`** — renew, revoke, remove, PKI and container actions, deleting users and logout. A link can no longer trigger them, and they redirect, so a reload cannot repeat them.
- **User management needs an administrator** — any logged-in user could create an administrator, and edit or delete users. Restarting the container needed no administrator either. The first user cannot be deleted.
- **Profiles from `genclient.sh` have mode `0600`** — they hold the private key.
- **Management interface moved to a Unix socket** — `server.conf` no longer opens TCP port 2080. The UI connects through `/etc/openvpn/run/mi.sock`, and stored TCP settings with port 2080 are migrated at startup. Requires `openvpn-server` v0.6.4 and the `./run:/etc/openvpn/run` volume in `docker-compose.yml`. The web process stays unprivileged and reaches the socket through the group `openvpn-mi` (GID 61194, `OPENVPN_MI_GID`).
- **Dependency security updates** — Go 1.27.5, `golang.org/x/net` v0.65.0, `golang.org/x/text` v0.45.0, `go.opentelemetry.io/otel` v1.48.0, `qrencode` v0.2.1, `google.golang.org/grpc` v1.85.0, `github.com/Azure/go-ntlmssp` v0.1.1 and `github.com/klauspost/compress` v1.20.3. `govulncheck` reports no vulnerabilities in called code.

- **`start.sh` no longer reads its path from `conf/app.conf`** — the web user can change that file, and the script uses the path as root for `chgrp` and `chmod`. A compromised web process could have become root in the container. The path is now `/etc/openvpn`, or `OPENVPN_DIR` if set.
- **`start.sh` limits group access in `/etc/openvpn`** — the web process could overwrite `fw-rules.sh`, `.env` and private keys. Group access now covers only `server.conf`, `config/`, `clients/`, `staticclients/` and `pki/`, and earlier group write is removed elsewhere.
- **Configuration pages and the signal API need an administrator** — any logged-in user could edit `server.conf`, the settings and EasyRSA values, use the maintenance actions and send signals. The menu already hid these pages from other users.
- **Signal API rejects other signals** — only `SIGUSR1`, `SIGUSR2` and `SIGTERM` are accepted. `SIGHUP` stopped OpenVPN once `server.conf` had mode `0600`.
- **Stricter management settings** — a socket path must be absolute and clean, and TCP needs an IP address and port. Host names no longer open a port on all addresses.
- **Workflow actions pinned to commit SHAs** — they receive the Docker Hub token.
- **Compose examples in `docs/` no longer use `privileged`** — they use `/dev/net/tun` and the forwarding sysctl, as `openvpn-server` does.
- **Revocation works for renewed and removed certificates** — `revoke.sh` deleted the record of a renewed certificate and `rmcert.sh` deleted revoked records, so these certificates were not on the next CRL and kept working. Certificates handled this way before stay valid until they are revoked again by hand or expire.
- **Creating certificates needs an administrator** — any logged-in user could create one with a direct request. The page already hid the form.
- **A reused certificate name loses its old assignment** — the former owner could otherwise download the new certificate.
- **Session API limited to the user's own certificates** — any logged-in user could list all sessions and routes and disconnect any client.
- **`start.sh` skips hardlinks** — a link to a file outside the managed paths could be taken over, because the script runs as root.
- **Client profiles are validated** — they now use the library's `SaveToFile`, which rejects line breaks in single-value fields.

### Changed

- **Images carry an SBOM** — every image has a list of its packages and Go modules in SPDX format and a provenance record attached.
- **German and English** — the top bar switches the language, which otherwise follows the browser. Texts are in `conf/locale/de.json`.
- **The installer chooses the TLS mode** — a new field on the OpenVPN Server page selects `tls-crypt` or `tls-auth`. Client profiles follow the active line in `server.conf`, so downloaded profiles match the server without saving the config first, and saving no longer switches the mode by accident.
- **`build/build.sh` rejects armv5 and armv6** — the script stops with an error on these architectures. The armv6 path already failed before, because `arm32v5/golang` has no current image.
- **`management` line comes from the settings** — `server.conf` now uses the stored management address and network.
- **Wider settings migration** — stored TCP settings with port 2080 move to the socket, but only once the `run` directory exists.
- **`start.sh` hands rendered files to `openvpn-ui`** — `server.conf`, `config/client.conf`, `config/easy-rsa.vars`, `pki/vars` and `clients/` now belong to the web user. Saving failed with `operation not permitted` when they belonged to root.

### Fixed

- **Failed certificate actions show an error** — a failed revocation, removal or renewal returned to the page without a message.
- **Removing a certificate keeps other 2FA secrets** — removing `bob` also deleted the secrets of names that contain it, such as `bob2`, who could then no longer log in.
- **Creating and editing users reports errors** — a name or email address that is taken failed without a message.
- **Pages can be zoomed** — zooming was blocked on mobile devices.
- **Monitor tracks each connection** — connections with `duplicate-cn` were merged and shown with one IP address, and a new session opened on each scrape. Real addresses no longer include `udp4:`.
- **Restart Server button** — it called a route that does not exist.
- **Log page** — the UI now mounts the log directory.
- **Drop DB** — it looked in the wrong directory, and now restarts the UI to create the new database.
- **Messages after a redirect** — assigning certificates, login and logout showed no message.
- **Disconnect hook** — it no longer closes another connection of the same name.
- **Saving the form keeps lines added by hand** — they were lost, such as the `client-disconnect` hook, which silently stopped the session data. A directive the form sets stays with the form.
- **Creating client certificates** — the web user can now read the PKI, and `genclient.sh` no longer stops at a `chmod` it may not run.
- **Static client addresses** — the files get mode `0644`, so that OpenVPN can read them without a server restart.
- **Profile from `genclient.sh`** — the certificate keeps its PEM lines. OpenVPN could not load this file before.
- **Recreated `server.conf`** — it uses the management settings, not a former stored value.
- **`OPENVPN_MI_GID` collisions** — a GID that already exists no longer stops the UI from starting.
- **`build/Dockerfile` installs `su-exec` and creates `openvpn-ui`** — `start.sh` needs both, so local images from `build/build.sh` could not start.

### Removed

- **Private email address in the API docs** — the contact is now the project page.
- **`build/go.mod`, `build/go.sum`** — outdated copies that only filled a cache layer.

### Added

- **Centralized app version** — single source of truth at `lib/version.go`
  (`const Version`). `BaseController.Prepare()` injects `AppVersion` into
  every template; footer, sidebar, and login page use `{{ .AppVersion }}`
  instead of hardcoded strings. `routers/router.go` annotation and
  `swagger/` files updated to match.

- **OpenAPI spec for `/api/v1/monitor/*`** — Swagger 2.0 documentation for
  all five monitor endpoints (`/sessions`, `/traffic`, `/disconnect`,
  `/retention`, `/influx`) with full schema definitions and `X-Monitor-Token`
  security definition. Served via Swagger UI at `/api/docs/`. A new "API"
  sidebar entry (visible to all logged-in users) embeds the Swagger UI in a
  full-screen iframe at `/api-docs`. `/retention` and `/influx` are admin-only;
  `/sessions` and `/traffic` scope results to the requesting user's assigned
  certificates for non-admins.

- **Unit test coverage for `lib/monitor` and `lib/certificates`** — 28
  table-driven tests covering the OpenVPN status-log parser (`ParseStatusLog`
  v2/v3 formats, IPv6 real addresses, `parseConnectedSince` with 5 timestamp
  layouts, `splitHostPort`, `FormatAddr`) and the certificate layer
  (`ReadCerts` happy path with valid + revoked fixture entries, `parseDetails`
  field coverage including `LocalIP`, `TFAName`, and Name-fallback-to-CN,
  `validateCertInputs` injection-prevention, `SafeNameRegex`, `trim`). All
  tests run via `go test ./...` with no external dependencies.

- **Per-user device visibility on home page** — non-admin users now only see connected
  devices (from the OpenVPN management interface `status.ClientList`) whose `CommonName`
  matches one of their assigned certificates. Admin users continue to see all connections.

- **Certificate renewal for own certs** — `CertificatesController.Renew()` previously
  rejected non-admin users unconditionally. The guard is now `canAccessCert(name)`, which
  permits renewal of any cert the requesting user owns. The Renew button in
  `certificates.html` is rendered for all authenticated users (ownership is enforced
  server-side); Revoke and Delete remain inside `{{if $.IsAdmin}}`.

- **Light/dark toggle re-enabled** — the navbar toggle switches between light
  and dark mode. Dark mode remains the default; the chosen theme is persisted
  in `localStorage`. CSS custom properties are now split into `:root` (light
  defaults) and `body.dark-mode` (dark overrides), so all components respect
  the active theme without JavaScript.

### Changed

- **Theme switcher upgraded to 3-state segment control** — the binary
  dark/light checkbox is replaced by a compact icon button group
  (☀ Light | ⊙ Auto | ☾ Dark). Auto mode follows the OS
  `prefers-color-scheme` media query and updates live when the OS
  setting changes. Auto is the new default for users with no stored
  preference; existing `'light'` and `'dark'` stored values are unchanged.

### Fixed

- **Server stat boxes hidden for non-admin users** — the four info boxes (Connected
  clients, Bytes in/out, Load Average, OS Uptime, Server Time) and the Memory usage
  section on the home page are now wrapped in an admin-only guard. Non-admin users
  see only the Connected clients table (already scoped to their assigned certificates).

- **Navbar user icon rendered as a solid rectangle** — `<i class="fa fa-user-circle">`
  failed because FontAwesome 4.5.0 (loaded after FA 5.15.3) overrides the `.fa` class to
  `font-family: FontAwesome`, and the codepoint `\f2bd` emitted by FA 5 for `user-circle`
  is absent from the FA 4 font. Replaced with an inline Bootstrap Icons SVG
  (`person-circle`, two paths with `fill-rule="evenodd"` to correctly punch the hole in
  the head silhouette).

- **FA-5-only icons rendered as blank rectangles** — `fa fa-user-cog` (profile dropdown)
  and `fa fa-sign-in-alt` (login button) are not in the FA 4 glyph set; the FA 4
  stylesheet shadowed `.fa` and mapped their codepoints to empty glyphs. Changed to
  `fas fa-user-cog` and `fas fa-sign-in-alt` (FA-5-only `.fas` class, not shadowed by
  the FA 4 override).

- **Duplicate email allowed on user creation** — `ProfileController.Create()` only
  checked for a duplicate login, not a duplicate email address. A second account created
  with an already-used email silently reloaded the page with no feedback. Added an ORM
  query for an existing email before insert; duplicates now produce a flash warning and
  re-render the form on the "Creating new Profiles" tab.

- **Profile page always reset to the first tab after any action** — the tab-persistence
  script used `$(function(){...})`, which ran before jQuery was loaded (jQuery loads in
  the shared footer). Changed to `window.addEventListener('load', ...)` so the script
  executes after the full page, including jQuery, is available. The active tab is saved to
  `localStorage` on every tab click and restored on load.

- **"Assign Certificate" dropdown showed already-assigned certs** — `populateAdminCertData()`
  sent all valid certs to `allCertNames`, making it possible to assign the same cert to
  multiple users. Now `allCertNames` contains only certs not currently assigned to any
  user; `assignedCertNames` contains already-assigned certs (fed to the Transfer form).

- **"Assign Certificate" allowed duplicate cross-user assignments** — `AssignCert()` in
  `models/user_certificate.go` did not check for cross-user duplicates. A cert could be
  assigned to multiple users simultaneously. Added a `Filter("CertName", …).Exist()`
  guard; `AssignCert()` now returns an error if the cert is already owned by any user.

- **"Transfer Certificate" dropdown was empty** — the Transfer form's `<select>` iterated
  over `allCertNames` (unassigned certs) instead of `assignedCertNames`. Changed the
  template to `{{range .assignedCertNames}}`.

---

### Added (Grafana dashboards)

- **Grafana monitoring dashboards** — three pre-configured dashboards ship with the
  repository under `grafana/provisioning/` and are auto-loaded at Grafana container
  start via a volume mount (no manual UI setup required):
  - *Aktive Verbindungen* (`openvpn-live`) — live view, 1 min auto-refresh: active
    connection count, traffic and session stats for today / this month / last month,
    longest active session, connections-over-time chart, active connection table.
  - *Traffic-Verlauf* (`openvpn-traffic`) — 30-day history: daily and monthly traffic
    charts, top-10 users by traffic, top-10 sessions by duration and bytes.
  - *Nutzer-Detail* (`openvpn-user`) — per-user drill-down with `$cn` template
    variable: all-time totals, monthly bar chart, LAG-based throughput time-series,
    IP history table, session log (last 100 sessions).
  All dashboards target the provisioned InfluxDB 3 Core datasource (`influxdb-openvpn`)
  using DataFusion SQL.

- **Grafana datasource provisioning** — `grafana/provisioning/datasources/influxdb.yaml`
  configures the InfluxDB 3 Core datasource automatically on container start. Uses SQL
  mode with `insecureGrpc: true` (h2c / HTTP/2 cleartext on port 8181). The InfluxDB
  token is injected via `${INFLUX_TOKEN}` environment variable substitution in Grafana.

---

## [0.9.7.2] - 2026-05-13

### Security

- **Non-root container process** (defense-in-depth against CVE-2026-31431 and
  similar local privilege escalation vectors). A dedicated `openvpn-ui` user
  (UID/GID 1000) is now created in the image. `start.sh` performs root-level
  provisioning (directory creation, volume permission setup) and then drops
  to `openvpn-ui` via `su-exec` before executing the web process. All shell
  scripts invoked by the Go binary (cert create/revoke/renew/burn/remove) run
  as `openvpn-ui` as well; `start.sh` pre-sets group write permissions on the
  mounted volumes (`/etc/openvpn`, `/usr/share/easy-rsa`) so the scripts
  continue to function without root.

### Added

- **Playwright screenshot automation** under `docs/screenshots/` — a small
  Node script (`capture.mjs`) plus `package.json`, `.env.example`, and a
  README. Logs into a running instance, walks every documented view
  (including the four Monitor tabs), and writes refreshed full-page PNGs
  into `docs/images/` using the same filenames the top-level README
  already references. Run with `npm install && npm run capture` after
  setting `UI_URL` / `UI_USER` / `UI_PASS`.

### Fixed

- **Missing user icon in the top navbar.** `<i class="fa fa-user-circle">`
  did not render because `font-awesome.min.4.5.0.css` is loaded after FA
  5.15.3 and overrides `.fa` → `font-family: FontAwesome`, while the
  codepoint emitted by FA 5 (`\f2bd`) does not exist in the FA 4 font
  (FA 4 maps user-circle to `\f2be`). Switched the navbar glyph to
  `fas fa-user-circle`, which uses the FA-5-only `.fas` class that isn't
  overridden by the FA 4 stylesheet. Other FA-5-only classes across the
  views (e.g. `fa fa-user-cog`) are likely affected by the same shadowing
  and will be migrated incrementally.

---

## [0.9.7.1] - 2026-04-22

### Fixed

- **Certificate actions failed with `exit status 1`** in the released
  container. The `easyrsa` helper scripts
  (`genclient.sh`, `revoke.sh`, `rmcert.sh`, `renew.sh`, `remove.sh`,
  `generate_ca_and_server_certs.sh`) read `EasyRsaPath` and `OpenVpnPath`
  through a relative path (`../openvpn-ui/conf/app.conf`) that only
  resolved when the working directory was `/opt/openvpn` — but Go invokes
  them with `cmd.Dir = /etc/openvpn`, so the grep came up empty and
  `sed` blew up on a zero-length path. `lib/certificates.go` now exports
  `EASY_RSA` and `OPENVPN_DIR` into the script environment via a new
  `buildOpenVPNEnv()` helper, and each script falls back to
  `/opt/openvpn-ui/conf/app.conf` (absolute) only when the env vars are
  absent (i.e. for manual CLI runs).

- **`Dockerfile.ci` COPY ordering** — `build/assets/app.conf` was copied
  *before* the builder stage's `/app/conf` tree, so the dev-time
  `conf/app.conf` (relative `OpenVpnPath="./openvpn"`) silently overwrote
  the container variant that uses absolute paths. Moved the `build/assets`
  COPY to after the builder COPY.

### Changed

- Top-bar **light/dark toggle hidden** — the switch in
  `views/layout/base.html` is commented out; dark mode is applied via the
  existing boot script so the forced default stays in effect. Remove the
  `{{/* … */}}` wrapper to restore the toggle.

---

## [0.9.7] - 2026-04-21

### Added

- **Long-term user monitoring** — new `Monitor` page and `/api/v1/monitor/*`
  endpoints track per-user transfer volume, connect/disconnect sessions, and
  real/virtual IP addresses.
  - A background scraper polls `openvpn-status.log` (default every 60s) and
    writes `TrafficSample`, `VpnSession` rows into SQLite.
  - A retention GC aggregates 1-minute samples into `TrafficHourly`
    (default 30-day cutover) and hourly rows into `TrafficDaily`
    (default 365-day cutover), then prunes the source table. Daily rows
    are kept indefinitely.
  - Optional **InfluxDB v3** backend: when `InfluxEnabled=true`, every
    sample and closed session is also pushed to InfluxDB (async buffer,
    best-effort — SQLite stays the source of truth).
  - Optional **OpenVPN client-disconnect webhook**
    (`build/assets/client-disconnect.sh`) closes sessions with authoritative
    byte counts; authenticated with a shared `MonitoringHookToken`.
  - All settings can be overridden per-container via env vars, e.g.
    `OPENVPN_UI_MONITORING_ENABLED`, `OPENVPN_UI_INFLUX_URL`,
    `OPENVPN_UI_INFLUX_TOKEN`, `OPENVPN_UI_MONITORING_HOOK_TOKEN`.

- **Monitor page with four live tabs** — Sessions, Users, Retention,
  InfluxDB. The Sessions tab lists active clients plus the last 50
  sessions. Users aggregates per-common-name totals (session count,
  cumulative bytes, last-seen) via a single SQL `GROUP BY` over
  `vpn_session` and exposes a per-user history drawer backed by
  `/api/v1/monitor/traffic`. Retention shows row counts for
  `traffic_sample`/`traffic_hourly`/`traffic_daily` with the active
  retention windows. InfluxDB shows live writer stats (buffered points,
  24 h flushed/errors) alongside the connection form.

- **Admin-editable InfluxDB settings** — the Monitor → InfluxDB tab now
  persists `InfluxURL` / `InfluxDatabase` / `InfluxToken` into SQLite
  (new singleton `InfluxSettings` model, Id=1), layered on top of the
  `app.conf` / `OPENVPN_UI_*` defaults. Saving from the UI hot-swaps
  the live writer via `InfluxWriter.Reconfigure()` — no restart needed.
  An empty token field leaves the existing secret untouched. Only admins
  can submit the form (XSRF-protected).

- **Rolling 24 h writer stats** — `InfluxWriter` now tracks flushed and
  failed point counts in a 24-slot ring buffer (bucket = `hour-of-epoch
  % 24`) plus an atomic depth counter, surfaced in the InfluxDB tab.

- **AdminLTE sidebar layout with dark-mode default** — the top navbar
  was replaced by a collapsible left sidebar (`views/common/sidebar.html`)
  with per-section icons and the Monitor entry pinned near the top.
  Dark mode is on by default (`body.dark-mode` applied from an inline
  boot script, persisted in `localStorage`). A toggle lives in the
  topbar. New stylesheet `static/css/v097-custom.css` layers the refreshed
  palette and tightens card/table spacing.

### Changed

- README shortened — the verbose forked-notice (security/bug/build bullets)
  collapsed into a one-paragraph summary pointing to this changelog.

- Login screen rewritten as a standalone page that renders outside the
  AdminLTE chrome, matching the new dark-mode palette.

### Removed

- `views/common/header-top-menu.html` — dead after the sidebar redesign.

---

## [0.9.6.1] - 2026-04-14

### Fixed

- **CRLF line endings in container scripts** — `start.sh`, `restart.sh`, and
  `easyrsa-tools.lib` had Windows-style CRLF line endings, causing
  `/bin/sh: /opt/start.sh: not found` on container start. Converted to LF.
  Added `.gitattributes` to enforce LF for all shell scripts and config files.

---

## [0.9.6] - 2026-04-14

### Security

- **Command Injection (Critical)** — All calls to EasyRSA and OpenVPN shell scripts in
  `lib/certificates.go` and `lib/dangerzone.go` were rewritten to pass arguments as
  separate `exec.Command` parameters instead of interpolating user input into a
  `bash -c` string via `fmt.Sprintf`. Environment variables are now set through
  `cmd.Env`, not through shell `export` statements. Static IP config files are written
  directly with `os.WriteFile` instead of a shell `echo` redirect. Input is validated
  against allowlist regexes (`^[a-zA-Z0-9._-]+$` for names, `^[a-zA-Z0-9 .,_-]+$`
  for text fields, `net.ParseIP` for IP addresses) before any command is executed.

- **Path Traversal in certificate download (Critical)** — `Download()` in
  `controllers/certificates.go` did not validate the `:key` route parameter
  before using it to construct file paths and the `Content-Disposition` header.
  Added `lib.SafeNameRegex` check; requests with invalid names are rejected
  with HTTP 400.

- **Path Traversal in image display (Critical)** — `DisplayImage()` in
  `controllers/certificates.go` now strips all path components from the image
  name with `filepath.Base()`, validates the result against an allowlist regex,
  and additionally verifies that the resolved path stays within the permitted
  `clients/` directory. Requests with directory traversal sequences are rejected
  with HTTP 403.

- **CSRF via static OAuth state (Critical)** — The hardcoded `oauthStateString =
  "random"` was removed. `GoogleLogin()` now generates a 16-byte cryptographically
  random state with `crypto/rand`, stores it in the server-side session, and passes it
  to the OAuth provider. `GoogleCallback()` validates the returned state against the
  session value and deletes it immediately after use, preventing replay.

- **OAuth error disclosure (High)** — `GoogleCallback()` in
  `controllers/login.go` returned raw `err.Error()` strings (containing
  internal network addresses and library details) directly to the browser.
  Errors are now logged server-side only; users receive a generic
  "Authentication failed" message.

- **LDAP Injection (High)** — `authenticateLdap()` in `lib/auth.go` now validates the
  login parameter against a strict allowlist regex before it is used in the DN bind
  string. The login value is additionally escaped with `ldap.EscapeFilter()` before
  being formatted into the bind DN.

- **ORM debug logging in production (High)** — `orm.Debug` in `models/models.go` is
  now only enabled when the environment variable `APP_ENV=development` is set.
  Previously all SQL queries (including password hashes) were written to the log in
  every environment.

- **Application running in development mode (High)** — `RunMode` in `conf/app.conf`
  changed from `dev` to `prod`. Development mode disables several Beego security
  hardening measures and exposes detailed error pages.

- **Race condition on global configuration (Medium)** — `state.GlobalCfg` was
  written in `controllers/settings.go` without synchronisation. Added
  `sync.RWMutex` in `state/state.go`; the write in `settings.go` is now
  protected by `Lock()/Unlock()`.

- **World-readable client configuration files (Medium)** — `SaveToFile()` in
  `controllers/certificates.go` now writes generated `.ovpn` files with permission
  `0600` instead of `0644`. These files contain private keys and must not be readable
  by other system users.

- **Weak password policy (Medium)** — Minimum password length increased from 6 to 12
  characters in `models/user.go`. The database column size was also widened from 32 to
  128 characters to accommodate stronger hashes.

- **World-readable static IP config (Low)** — `os.WriteFile` in
  `lib/certificates.go` wrote static client config files with mode `0644`.
  Changed to `0640`.

### Fixed

- **Unchecked database read in `GetLogin()`** — `controllers/base.go` called
  `u.Read("Id")` without checking the returned error. If the user record had
  been deleted since the session was created, a partially-initialised `User`
  struct was returned and could cause nil-pointer panics. The function now
  returns `nil` on any read error.

- **Nil pointer panic on log file open failure** — `controllers/logs.go` logged the
  error from `os.Open` but did not return, causing `bufio.NewScanner` to receive a nil
  file handle and panic. A `return` statement was added after the error log.

- **Variable shadowing in log viewer** — `var logs []string` in `controllers/logs.go`
  shadowed the imported `logs` package, making the logging package inaccessible for the
  remainder of the function. The local variable was renamed to `logLines`.

- **Always-true condition in certificate parser** — `strings.Contains(line, "")` in
  `lib/certificates.go` (`parseDetails`) is unconditionally true and was masking the
  intended empty-line check. Replaced with `if line == "" { continue }`.

- **Index out of bounds in certificate parser** — `parseDetails` in
  `lib/certificates.go` accessed `fields[1]` without verifying that the `=`-split
  produced at least two tokens, which would panic on malformed input lines. A
  `len(fields) < 2` guard was added.

- **Nil pointer panic in `GetLogin()`** — `controllers/base.go` performed an
  unconditional type assertion `c.GetSession("userinfo").(int64)`, which panics when
  the session key is absent. Replaced with the comma-ok form; `GetLogin()` now returns
  `nil` when no session is present.

- **Index out of bounds in `SetParams()`** — `controllers/base.go` accessed `v[0]` for
  every form value without checking whether the slice was non-empty. A `len(v) > 0`
  guard was added.

- **Redundant assignments in `EditUser()`** — `controllers/profile.go` assigned
  `user.Name` and `user.Email` unconditionally and then immediately re-assigned them
  inside `if username != ""` / `if email != ""` blocks. The unconditional assignments
  were removed.

- **Index out of bounds in OAuth email validation** — `controllers/login.go` called
  `strings.Split(email, "@")[1]` without checking the slice length, which panics for
  any email address that contains no `@`. The split result is now validated before use.
  The domain comparison was also changed to `strings.EqualFold` to be case-insensitive.

- **Compile error** — `strconv.Quote` calls remained in a `logs.Info` statement in
  `controllers/certificates.go` after the `strconv` import was removed. The calls were
  unnecessary and have been dropped.

### Build

- **Go updated to 1.25.0** — `go.mod` directive and all builder images
  (`Dockerfile-beego`, `build.sh`) updated from 1.23.4 to 1.25.0. Transitive
  dependencies updated to versions requiring Go 1.25.

- **Dependencies updated** — All direct dependencies bumped to latest releases:
  `beego/beego/v2` v2.3.10, `go-ldap/ldap/v3` v3.4.13,
  `mattn/go-sqlite3` v1.14.42, `cloudfoundry/gosigar` v1.3.117,
  `golang.org/x/oauth2` v0.36.0, `google.golang.org/api` v0.275.0.
  Indirect dependencies updated accordingly.

- **`beego/beego/v2` v2.3.10 breaking change** — `FlashData.Error()`,
  `FlashData.Warning()`, and `FlashData.Success()` became printf-style
  functions. All 42 call sites across 8 controller files updated to pass
  `"%s"` as the format string.

- **`OZON08/openvpn-server-config` updated to v0.4.0** — vendor directory
  and `go.mod` updated to the new release of the forked library.

- **`OZON08/qrencode` pinned to v0.2.0** — `Dockerfile-beego` and
  `standalone-install.sh` updated from `--branch main` to `--branch v0.2.0`.

- **Non-reproducible bee installation** — `Dockerfile-beego` installed
  `github.com/beego/bee/v2@develop` (HEAD of the develop branch), which could silently
  pick up incompatible changes between builds. Pinned to `@v2.3.0`.

- **Non-reproducible qrencode clone** — `Dockerfile-beego` cloned
  `github.com/OZON08/qrencode` without specifying a branch or commit. Changed to
  `--depth 1 --branch main` so the build is deterministic.

- **Dockerfiles left corrupted on build failure** — `build.sh` patched
  `Dockerfile` and `Dockerfile-beego` in-place with `sed -i` and never
  restored them. A failed build left the architecture baked into the files,
  causing all subsequent runs to fail silently (the placeholder `FROM DEFINE-YOUR-ARCH`
  was no longer present to be replaced). Added a `trap restore_dockerfiles EXIT` that
  restores the placeholder on both success and failure.

- **Inconsistent Go version on armv6** — `build.sh` used `golang:1.21-bookworm` for
  armv6 while all other platforms used `1.23.4`. Aligned to `1.25.0`.

- **Missing architecture prefix for arm64/aarch64** — `build.sh` specified
  `golang:1.23.4-bookworm` (amd64 image) for arm64 and aarch64 hosts instead of
  `arm64v8/golang:1.23.4-bookworm`. Fixed for both `arm64` and `aarch64` cases.

- **Missing `.dockerignore`** — The Docker build context included
  `vendor/` (~40 MB), `build/`, `.git/`, and other directories that are not
  needed in the final image. Added `.dockerignore` to exclude them and speed up
  `docker build`.

- **Placeholder OAuth credentials in image** — `build/assets/app.conf` contained
  `googleClientID = your-google-clientid` and related placeholder values that were
  baked into every built image. Replaced with empty values; a comment explains that
  these are read from environment variables at runtime.

- **Missing LocalIP in revoke index entry** — `build/assets/revoke.sh`
  appended `LocalIP=${CERT_IP}` to the `index.txt` entry on revocation, but
  `CERT_IP` is never set by the UI for revoke operations, resulting in `LocalIP=`
  (empty) in the database. The `LocalIP` field was removed from the revoke path;
  IP assignment is not relevant after a certificate is revoked.

### Changed

- **Repository rebranded to `OZON08/openvpn-ui`** — Go module path updated from
  `github.com/d3vilh/openvpn-ui` to `github.com/OZON08/openvpn-ui`. All internal
  import paths, Docker image references, build volume mounts, and documentation
  updated accordingly. The Go library dependency `d3vilh/openvpn-server-config`
  remains at its upstream path until that fork is published with an updated
  module name.

- `strconv.Quote` wrapping removed from the `City`, `Org`, and `OrgUnit` parameters
  passed to `lib.CreateCertificate()`. Shell-level quoting is no longer needed because
  values are passed as environment variables rather than embedded in a shell command
  string.

- `safeTextRegex` extended to allow `@` and `+` characters so that email addresses
  are accepted as valid input in certificate fields.

---

## [0.9.5.6] - 2024-12-29

### Fixed

- Updated `openssl-easyrsa.cnf` location
- Removed deprecated EasyRSA `req-cn` subject field following latest EasyRSA team
  recommendations
- Bugfix for issue [#114](https://github.com/OZON08/openvpn-ui/issues/114)
- More output during `gen-crl` process
- Password change dialog clarification
- Icon and UI updates

### Changed

- Exclamation symbols deprecated in configuration
- Workaround for renewed certificate process

---

## [0.9.5.5] - 2024-12-26

### Added

- Google OAuth 2.0 login support (client ID, secret and redirect URL configured via
  environment variables `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET`,
  `GOOGLE_REDIRECT_URL`, `ALLOWED_DOMAINS`)
- New login screen UI

### Changed

- Upgraded to Go 1.23.4 and Beego 2.3.4
