# OpenVPN UI

> **Security-hardened fork of [d3vilh/openvpn-ui](https://github.com/d3vilh/openvpn-ui), maintained by [OZON08](https://github.com/OZON08).**
> Critical/high vulnerabilities fixed, dependencies updated, build reliability improved.
> Full details in [CHANGELOG.md](https://github.com/OZON08/openvpn-ui/blob/main/CHANGELOG.md).

OpenVPN server web administration interface — quick to deploy, easy to use.

<img src="https://raw.githubusercontent.com/OZON08/openvpn-ui/main/docs/images/OpenVPN-UI-Home.png" alt="OpenVPN-UI home screen"/>

[![latest version](https://img.shields.io/github/v/release/OZON08/openvpn-ui?color=%2344cc11&label=LATEST%20RELEASE&style=flat-square&logo=Github)](https://github.com/OZON08/openvpn-ui/releases/latest)
[![Docker Image Version](https://img.shields.io/docker/v/ozon08/openvpn-ui/latest?logo=docker&label=DOCKER%20IMAGE&color=2344cc11&style=flat-square&logoColor=white)](https://hub.docker.com/r/ozon08/openvpn-ui)
![Docker Image Size](https://img.shields.io/docker/image-size/ozon08/openvpn-ui/latest?logo=Docker&color=2344cc11&label=IMAGE%20SIZE&style=flat-square&logoColor=white)

## Features

- Status page with server statistics and connected clients list
- Supports **tunnel** (`dev tun`) and **bridge** (`dev tap`) server configurations
- Generate, download, renew, revoke, delete and view client certificates
- Client **passphrase** and **static IP**, picked from named **IP ranges** and changeable later
- Two-factor authentication (**2FA/MFA**) for VPN connections and for the login to the UI (authenticator app or email)
- The CA key can lie in a container of its own without a network, where the web interface cannot read it
- Access rights for each IP range: home network, internet, or both
- Change EasyRSA vars including certificate and CRL expiration time
- Maintain EasyRSA PKI infrastructure (init, build-ca, gen-dh, build-crl, gen-ta, revoke)
- Change OpenVPN Server configuration via web interface
- Preview OpenVPN Server logs
- **Grafana dashboards** — three pre-configured dashboards auto-provisioned for live connection monitoring, traffic history, and per-user drill-down (requires InfluxDB 3 Core)
- Restart OpenVPN Server and OpenVPN UI from web interface
- User management — Admins have full access, regular users access certificates, logs and status only
- Admin credentials passed via environment variables
- Login with any **OpenID Connect** provider, without a stored password, or with Google OAuth 2.0
- Alpine Linux base, Go 1.27.5, Beego 2.3.10, EasyRSA 3.x, OpenSSL 3.x
- **v0.13.1**: Security fix. If no administrator password was set at the first start, anybody could log in as administrator with an empty one.
- **v0.13.0**: The CA key can move to a container of its own without a network. OpenVPN UI can then only ask it to sign and to revoke, but never read the key. Optional, all certificates stay valid. **Change the image tag from `0.12` to `0.13`, the tag `0.12` gets no more updates.**
- **v0.12.1**: Bugfix release — OpenVPN UI renews the certificate revocation list in time. After its 180 days, the server refused every client.
- **v0.12.0**: Access rights for each IP range — home network and internet, only the home network, or only the internet. They apply within seconds and disconnect nobody. **Change the image tag from `0.11` to `0.12`, and the one of `openvpn-server` from `0.6` to `0.7`. The old tags get no more updates.**
- **v0.11.0**: IP ranges — named parts of the server networks, for example for family, devices and guests, to pick a free static IP from. The static IP of a client can be changed later without a new certificate, and no address is given out twice. **Change the image tag from `0.10` to `0.11`, the tag `0.10` gets no more updates.**
- **v0.10.1**: Security release — clients with a static IP in the guest network now use the VPN, before their traffic went past it. **Check the page "Certificates" after the update**, it lists existing clients that need one more line. The monitor shows one session for each connection.
- **v0.10.0**: Two-factor authentication for the login to the UI — authenticator app or codes by email, recovery codes, optional or required for all users. **Change the image tag from `0.9` to `0.10`, the tag `0.9` gets no more updates.** Back up the new file `2fa.key` together with `data.db`.
- **v0.9.11**: Security release — a login is locked for 15 minutes after 5 failures, and addresses in the audit log cannot be forged. **Behind a reverse proxy, set `OPENVPN_UI_TRUSTED_PROXIES` to its address.** From v0.9.10, only the image changes.
- **v0.9.10**: Bugfix release — the editor works on the pages "Logs" and "EasyRSA vars", follows the dark theme and can be used with the keyboard. New: the start page shows the version of the `openvpn-server` image, which needs v0.6.5. From v0.9.9, only the image changes.
- **v0.9.9**: Bugfix release — readable contrast and light and dark on all pages including the login, labels for screen readers, and a monitor that shows clients with status version 3 and IPv6-only clients. From v0.9.8, only the image changes.
- **v0.9.8**: Security release — management interface on a Unix socket instead of TCP port 2080, no `docker.sock`, own web user (UID/GID 61195), access checks for all admin actions, CSRF protection, and revocation that also covers renewed certificates. New: German and English, Grafana dashboards, SBOM and provenance on every image. **Needs `openvpn-server` v0.6.4 and changed mounts, see the upgrade notes in [CHANGELOG.md](https://github.com/OZON08/openvpn-ui/blob/main/CHANGELOG.md).**
- **v0.9.7.2**: Security hardening — container now runs as a dedicated non-root user (`openvpn-ui`, UID/GID 1000) via `su-exec`. Mitigates privilege-escalation impact from host kernel vulnerabilities (e.g. CVE-2026-31431). Group write permissions ensure EasyRSA scripts continue to function without root.
- **v0.9.7.1**: Bugfix — certificate create/revoke/renew/remove actions failed inside the container because the `easyrsa` helper scripts read `EasyRsaPath`/`OpenVpnPath` via a broken relative path. Paths are now injected as env vars from Go. Dockerfile COPY order also corrected so the container-variant `app.conf` is not overwritten by the dev-time copy. Light/dark toggle hidden in the topbar (dark mode forced).
- **v0.9.8**: Several UX and correctness fixes for non-admin users — connected devices on the home page are now scoped to the user's own assigned certificates; non-admins can renew their own certificates (Revoke/Delete remain admin-only); profile tab state is preserved across page reloads; duplicate email addresses are rejected on user creation with a flash warning; the "Assign Certificate" dropdown hides already-assigned certs and enforces one-cert-one-user; the "Transfer Certificate" dropdown is populated with currently assigned certs; navbar and login icons that rendered as blank rectangles (Font Awesome FA4/FA5 class conflict) are fixed.
- **v0.9.8**: Grafana monitoring dashboards — three pre-configured dashboards (`grafana/provisioning/`) auto-loaded at container start: *Aktive Verbindungen* (live, 1 min refresh), *Traffic-Verlauf* (30-day history), *Nutzer-Detail* (per-user drill-down). InfluxDB 3 Core datasource provisioned automatically via YAML; no manual Grafana setup required.
- **v0.9.7**: Long-term user monitoring — per-user transfer volume, real/virtual IPs and connect/disconnect sessions persisted in SQLite with retention policy, with optional InfluxDB v3 export for Grafana dashboards. New **Monitor** page (Sessions / Users / Retention / InfluxDB tabs, admin-editable InfluxDB settings with hot-reload) + `/api/v1/monitor/*` endpoints + optional OpenVPN `client-disconnect` webhook. UI refresh: AdminLTE sidebar layout with dark-mode default.
- **v0.9.6.1**: CRLF line ending fix — container now starts correctly on all Linux hosts
- AMD64 and ARM images available

## Security fixes in this fork

| Severity | Issue |
|----------|-------|
| Critical | Command injection in certificate/PKI management |
| Critical | Path traversal in certificate download endpoint |
| Critical | Path traversal in image display endpoint |
| Critical | CSRF via hardcoded OAuth state parameter |
| High | OAuth internal errors exposed to unauthenticated users |
| High | LDAP injection in authentication |
| High | SQL query logging of sensitive data in production |
| Medium | Race condition on global configuration state |
| Medium | World-readable client config files containing private keys |
| Medium | Weak password policy (minimum length raised 6 → 12) |
| Low | World-readable static IP config files |

## Quick Start

### docker-compose (recommended)

```yaml
---
services:
  openvpn:
    container_name: openvpn
    image: ozon08/openvpn-server:0.7
    ports:
      - "1194:1194/udp"
    environment:
      TRUST_SUB: 10.0.70.0/24
      GUEST_SUB: 10.0.71.0/24
      HOME_SUB: 192.168.88.0/24
    volumes:
      - ./pki:/etc/openvpn/pki
      - ./clients:/etc/openvpn/clients
      - ./config:/etc/openvpn/config
      - ./staticclients:/etc/openvpn/staticclients
      - ./log:/var/log/openvpn
      - ./fw-rules.sh:/opt/app/fw-rules.sh
      - ./server.conf:/etc/openvpn/server.conf
      - ./run:/etc/openvpn/run
    cap_add:
      - NET_ADMIN
    devices:
      - /dev/net/tun:/dev/net/tun
    sysctls:
      net.ipv4.ip_forward: "1"
    restart: always

  openvpn-ui:
    container_name: openvpn-ui
    image: ozon08/openvpn-ui:0.13
    environment:
      - OPENVPN_ADMIN_USERNAME=admin
      - OPENVPN_ADMIN_PASSWORD=changeme
    ports:
      - "8080:8080/tcp"
    volumes:
      - ./server.conf:/etc/openvpn/server.conf
      - ./config:/etc/openvpn/config
      - ./clients:/etc/openvpn/clients
      - ./staticclients:/etc/openvpn/staticclients
      - ./pki:/etc/openvpn/pki
      - ./run:/etc/openvpn/run
      - ./log:/etc/openvpn/log:ro
      - ./log:/var/log/openvpn:ro
      - ./db:/opt/openvpn-ui/db
      - ./pki:/usr/share/easy-rsa/pki
    restart: always
```

```shell
git clone https://github.com/OZON08/openvpn-server ~/openvpn-server
cd ~/openvpn-server
docker compose up -d
```

### docker run

```shell
docker run \
  -v /etc/openvpn/server.conf:/etc/openvpn/server.conf \
  -v /etc/openvpn/config:/etc/openvpn/config \
  -v /etc/openvpn/clients:/etc/openvpn/clients \
  -v /etc/openvpn/staticclients:/etc/openvpn/staticclients \
  -v /etc/openvpn/pki:/etc/openvpn/pki \
  -v /etc/openvpn/run:/etc/openvpn/run \
  -v /etc/openvpn/log:/etc/openvpn/log:ro \
  -v /etc/openvpn/log:/var/log/openvpn:ro \
  -v /etc/openvpn/db:/opt/openvpn-ui/db \
  -v /etc/openvpn/pki:/usr/share/easy-rsa/pki \
  -e OPENVPN_ADMIN_USERNAME='admin' \
  -e OPENVPN_ADMIN_PASSWORD='changeme' \
  -p 8080:8080/tcp \
  ozon08/openvpn-ui:0.13
```

## Environment Variables

| Variable | Description |
|----------|-------------|
| `OPENVPN_ADMIN_USERNAME` | Admin username (set on first start) |
| `OPENVPN_ADMIN_PASSWORD` | Admin password — min 12 characters (set on first start) |
| `OPENVPN_MI_GID` | Group with access to the management socket, same value as on `openvpn` (default: 61194) |
| `OPENVPN_UI_TRUSTED_PROXIES` | Addresses or networks of your reverse proxies, needed behind nginx, Traefik or Caddy (optional) |
| `SIGNER_SOCKET` | Socket of the container that keeps the CA key (optional) |
| `OPENVPN_UI_OIDC_ISSUER`, `_CLIENT_ID`, `_CLIENT_SECRET`, `_REDIRECT_URL` | Login with OpenID Connect (optional), see the README |
| `GOOGLE_CLIENT_ID` | Google OAuth 2.0 client ID (optional) |
| `GOOGLE_CLIENT_SECRET` | Google OAuth 2.0 client secret (optional) |
| `GOOGLE_REDIRECT_URL` | Google OAuth 2.0 redirect URL (optional) |
| `ALLOWED_DOMAINS` | Comma-separated list of allowed email domains for OAuth (optional) |
| `APP_ENV` | Set to `development` to enable ORM debug logging (default: production) |

## Configuration

OpenVPN UI is accessible at `http://localhost:8080` (default).

After the first start:
1. Log in with the credentials set via environment variables.
2. Go to **Configuration > OpenVPN Server** and set your server options.
3. Go to **Configuration > EasyRSA vars** and review PKI settings.
4. Unset `OPENVPN_ADMIN_USERNAME` / `OPENVPN_ADMIN_PASSWORD` env vars after the first successful login.

## Upgrade

```shell
docker pull ozon08/openvpn-ui:0.13
docker rm openvpn-ui --force
docker compose up -d
```

The database schema is updated automatically on first start after upgrade.

## Links

- **GitHub:** [OZON08/openvpn-ui](https://github.com/OZON08/openvpn-ui)
- **OpenVPN Server image:** [OZON08/openvpn-server](https://hub.docker.com/r/ozon08/openvpn-server)
- **Changelog:** [CHANGELOG.md](https://github.com/OZON08/openvpn-ui/blob/main/CHANGELOG.md)
- **License:** [MIT](https://github.com/OZON08/openvpn-ui/blob/main/LICENSE)

[!["Buy Me A Coffee"](https://www.buymeacoffee.com/assets/img/custom_images/orange_img.png)](https://www.buymeacoffee.com/ozon)
