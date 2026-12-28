# Access Rights per IP Range Design

Status: approved on 2026-12-28, plan in [2026-12-28-range-rights.md](../plans/2026-12-28-range-rights.md). Continues approach C of
[2026-12-28-ip-ranges-design.md](2026-12-28-ip-ranges-design.md).

## Intent

Ranges only give order today. The rights belong to the whole network: `TRUST_SUB` may do everything, `GUEST_SUB`
everything except the home network. An administrator shall choose for each range what its clients may reach:

| Range | Home network | Internet | Other VPN clients | Services on the VPN server |
|---|---|---|---|---|
| Family: `full` | yes | yes | yes | yes |
| Devices: `home` | yes | no | no | yes |
| Guests: `internet` | no | yes | no | only DNS |

All traffic of the clients goes through the VPN, and the VPN server is their gateway. Devices therefore have no
internet while they are connected. This is wanted. Without the VPN connection the rights do not apply.

## Goals

- A changed right applies within a few seconds. The server does not restart, and all clients stay connected.
- The server builds the firewall rules. The UI only hands over addresses and one of three words.
- Rights only restrict. What `GUEST_SUB` or `fw-rules.sh` blocks stays blocked.
- The UI only shows a right as active after the server has confirmed it.
- After the update nothing changes until an administrator chooses a right.

## Non-goals

- Own rules, ports or single targets per range. `fw-rules.sh` stays the place for them.
- Split tunnel, other DNS servers per range, IPv6, new networks.
- Rights for clients with a dynamic address. They keep the rights of their network.

## Approaches

| Approach | Trade-off |
|---|---|
| **1: the server watches a file and applies it at once (chosen)** | most work, changes both images, nobody is disconnected |
| 2: the server reads the file when it starts | less work, every change disconnects all clients |
| 3: the UI shows lines for `fw-rules.sh` | only the UI changes, but it could show rights that nobody applied |

## What the trial showed

`openvpn-server` 0.6.5 with kernel module (DCO), three Linux clients, a host as home network and as internet.

| Client | Home | Internet | Other client | DNS on the server | Other port on the server |
|---|---|---|---|---|---|
| Family, before and after | yes | yes | yes | yes | yes |
| Device, before → after | yes | yes → **no** | yes → **no** | yes | yes |
| Guest, before → after | no | yes | yes → **no** | yes | yes → **no** |

- **Guests reach other clients and all services on the server today.** The README of `openvpn-server` has rules for
  `fw-rules.sh` against it. They were not tested so far.
- The rules applied without a restart. No client connected again.
- An open connection of the device to the internet got no more answers after the change.
- The home network can still open connections to a device, such as to a camera.
- A device with a forged address of the family got 0 of 3 packets through the tunnel, with its own address 3 of 3.
- A loop that the start script leaves behind keeps running as root after OpenVPN took over, and the container
  still stops within 3 seconds.

## The file from the UI: `config/access.conf`

Both containers already share `config`, so no Compose file changes.

```
# Written by openvpn-ui
10.0.70.50 10.0.70.99 home
10.0.71.2 10.0.71.254 internet
```

- One line for each range with `home` or `internet`. `full` needs no rule and has no line.
- The UI writes it when a range is saved or deleted, and when it starts, through a temporary file and a rename.
- A file that somebody wrote by hand is never replaced, otherwise its restrictions would vanish with the update. The page
  says so, and offers no rights until the file is removed.
- Ranges without a network of the server are written too: their clients can still have these addresses.

## The server: `bin/access.sh`

One script for the start and for the loop. OpenVPN only starts after the first run.

1. **Check.** The file must be a regular file, no link, at most 64 KiB and 500 lines. Each line is a comment or
   matches address, address, right. The first address is not after the last one. One wrong line refuses the whole file.
   Error messages name the line number, never its content, because the UI could point to another file.
2. **Build.** Each range is split into blocks such as `10.0.70.64/27`. This needs no kernel module that Docker
   does not use already.
3. **Apply.** `iptables-restore --noflush` replaces the chains `RIGHTS_FWD` and `RIGHTS_IN` in one step.
4. **Confirm.** Write `run/access.state`. The UI can read `run` but not write there.

Rules for each block, in this order. Allowed traffic uses `RETURN`, never `ACCEPT`, so later rules still apply.

| Right | Forwarded traffic | Traffic to the server itself |
|---|---|---|
| both | answers to connections that others opened: return | the same |
| `home` | to other clients (`tun+`): drop; to `HOME_SUB`: return; rest: drop | no rule |
| `internet` | to other clients, `HOME_SUB` and private networks (10/8, 172.16/12, 192.168/16, 100.64/10, 169.254/16): drop | port 53: return; rest: drop |

The jumps to both chains are inserted before `fw-rules.sh` runs. Lines there with `-A` restrict further, and a
line with `-I` comes first, so the owner of the server can make an exception on purpose.

**If something is wrong**

| Case | Behavior |
|---|---|
| File refused while running | the last rules stay, `access.state` names the line |
| File refused or missing at the start | the last applied copy in `run/access.conf` is used |
| No file and no copy | no rights per range, as today |
| File refused at the start, and no valid copy | the container stops with a message, because clients would have more access than intended |
| `iptables` fails at the start | the container stops with a message, as with the existing rules |
| `iptables` fails while running | the last rules stay, `access.state` says so |

`run/access.state` holds the version of the server image, `TRUST_SUB`, `GUEST_SUB`, `HOME_SUB`, the SHA-256 of the
applied file, and an error if there is one. The loop compares the file every 2 seconds.

## The UI

The form of a range gets the field "Access rights" with a help text for each choice:

```
Access rights
  (o) Home network and internet     No additional restriction. The network can still restrict.
  ( ) Only home network             No internet while connected, no other VPN clients.
  ( ) Only internet                 No home network, no other VPN clients, on the server only DNS.
```

The table gets a column with the right and its state, in words and not only by color:

```
Family    10.0.70.10 – 10.0.70.49    Home network and internet
Devices   10.0.70.50 – 10.0.70.99    Only home network          active
Guests    10.0.71.2 – 10.0.71.254    Only internet              not active yet
```

- **Active** means: the checksum in `access.state` is the one of our file, and its version is the one in
  `run/version`. An older server after a downgrade does not count as active.
- After saving, the page waits up to 5 seconds for the server, so that it normally shows "active" at once.
- With a server before 0.7.0 the two restricting choices are disabled, with the reason next to them.
- `full` in `GUEST_SUB` shows "The network blocks the home network", as the network wins.
- The rights of a network come from `access.state`. `TRUST_SUB` and `GUEST_SUB` in the UI container stay as a
  fallback for older servers.
- Hints on the page: a restricted range overlaps the dynamic addresses; clients of `home` get a DNS server outside
  the home network and the VPN server, so names do not resolve; `server-ipv6` is set, and rights only cover IPv4.
- When picking an address for a certificate, the list names the right of each range.

The table `ip_range` gets the column `access`, empty for existing ranges, which means `full`. The audit log entry
`range.save` names the right. All texts are in English and German, with labels, for keyboard, light and dark (BITV).

## Tests

- **Server** (`tests/container.sh`): valid and refused files, link, directory, too long, blocks for uneven borders, last copy
  after a refused file, order with `fw-rules.sh`, no rules without a file.
- **Go**: content of the file, states active, not active, error, old server, downgrade; the form; hints.
- **Stack test**: the table of the trial with real clients, change without a new connection, open connection ends.
- **Update**: 0.11 to 0.12 and back, new UI with server 0.6.5, old UI with server 0.7.0.

## Order of work

1. `openvpn-server` 0.7.0: script, loop, tests, documentation. Without a file it behaves like 0.6.5.
2. `openvpn-ui` 0.12.0: file, field, state, hints, tests, pictures. The logo for the dark theme comes with it.
3. Code review and vulnerability check for both, then the releases, server first.

The update of the server image restarts OpenVPN once, and all clients connect again. Certificates, `.ovpn` files, static
IPs and the Compose file stay, except for the image tags `0.7` and `0.12`.

## Limits

- Rights follow the address. A client with a new address gets its rights with the next connection.
- Networks behind a client (`iroute`) have other addresses and are not covered. The page marks such clients.
- `HOME_SUB` decides what the home network is. If it is too wide or too narrow, the rights are too.
- `home` blocks the direct way to the internet. A proxy in the home network or on the server can still lead there.
- `internet` blocks private addresses. Services at home that are open to the internet stay reachable like for everybody.
- The page trusts the last confirmation. It does not notice rules that somebody removes by hand in the container.
- Not tested: Windows, macOS and phones as clients, and hosts other than Linux with Docker.
