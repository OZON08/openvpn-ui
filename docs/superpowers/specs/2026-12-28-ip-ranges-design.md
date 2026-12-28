# IP Ranges for Clients Design

Status: approved on 2026-12-28, plan in [2026-12-28-ip-ranges.md](../plans/2026-12-28-ip-ranges.md)

## Intent

Today the fixed address of a client is a free text field. Nothing checks whether it is taken or belongs to a
network of the server, and it can only be changed by hand in `staticclients/<name>`.
An administrator shall divide the networks of the server into named ranges, pick a free address from them, and
change it later. The ranges serve order (family, devices, guests) and access rights.

## Goals

- The networks come from `server.conf`: the lines `server` and `route`. They are never typed in or stored.
- A new certificate gets a free address from a range, or a dynamic one as today.
- The address of an existing client can be changed. The certificate and the `.ovpn` file stay as they are.
- No address is given out twice.

## Non-goals

- Access rights per range in the UI. That is the next step, see "Later".
- New networks. They need changes in `server.conf` and in the firewall of `openvpn-server`.
- IPv6 addresses, and automatic changes to `server.conf`.

## Approaches

| Approach | Trade-off |
|---|---|
| A: a network is a range | small, but only two groups with the default configuration |
| **B: named ranges inside the networks (chosen)** | order and the two existing levels of access, only the UI changes |
| C: B plus rights for each range | also changes `openvpn-server` and its firewall, builds on B |

## What the tests on a real server showed

Tested with `openvpn-server` 0.6.5 (OpenVPN 2.7.10, kernel module) and Linux clients.

| Test | Result |
|---|---|
| Fixed address that a connected client already has | the second client is refused with `AUTH_FAILED` |
| `server ... nopool` with `ifconfig-pool 10.0.70.100 10.0.70.254 255.255.255.0` | works, old leases outside the pool are dropped, fixed addresses below 100 are safe |
| Address in `10.0.71.0/24`, written as today | **the client connects, but cannot set any route: its traffic does not use the VPN** |
| The same with `push "route-gateway 10.0.71.1"` in the file of the client | all routes use the tunnel |
| Session ended with `kill`, as the API does today | the client did not notice it within 20 seconds, `ping-restart` is 120 seconds |
| Session ended with `client-kill` | the client is back with the new address after 4 seconds |

The third line is a bug of the current version. It is fixed first and on its own, see "Order of work".

## Ranges

- A range has a name, a first and a last address, and an optional description. It lies in one network, has at
  most 512 addresses and does not overlap another range.
- Network address, broadcast address and the first host (gateway) of a network are never given out.
- A `route` line can also lead to a network behind a client. Networks that a file in `staticclients` names with
  `iroute` are therefore not offered.
- If `server.conf` changes and a range no longer lies in a network, it is marked and offers no addresses.
  Clients keep their addresses.
- Deleting a range changes no client.

```
Network 10.0.70.0/24 (server network)
  Family    10.0.70.10 – 10.0.70.49     12 of 40 taken   [Edit] [Delete]
  Devices   10.0.70.50 – 10.0.70.99      3 of 50 taken   [Edit] [Delete]
Network 10.0.71.0/24 (additional network)
  Guests    10.0.71.2 – 10.0.71.254      5 of 253 taken  [Edit] [Delete]
```

**Access rights** still come from the network, through `TRUST_SUB` and `GUEST_SUB` of the server container. The UI
does not know these values. It shows "full access" or "guest" only if the same variables are set for its own
container, and otherwise only where the network comes from. A wrong label would promise a restriction that does not exist.

## Dynamic pool

By default the server gives out all addresses of the `server` network dynamically, so every range in it can
collide. The page reads the pool from `server.conf`. If a range overlaps it, the page shows a warning and the two
lines that make the pool smaller. The administrator puts them into the server configuration, which restarts the
server. The UI never does this by itself.

Until then the address can still be assigned, except when another client is connected with it.

## Addresses of clients

The file in `staticclients` is the only truth. The list of certificates shows the address from there, not the
`LocalIP` in `index.txt`, which stays the value from the creation. Renewing a certificate writes the current address.

- **Create:** one list with "Dynamic", the free addresses grouped by range, and "Other address". Another address must lie
  in a network of the server and be free. Without ranges the form works as today, plus these checks.
- **Change:** a button at the certificate opens a page with the same list. The new address applies to the next
  connection. A checkbox, off by default, ends the current session with `client-kill`. The existing
  management client already returns the client number for it.
- Only the lines `ifconfig-push` and our `route-gateway` are replaced. All other lines, such as `iroute`, stay.
- "Dynamic" removes these lines, and the file if nothing is left.
- An address is taken while any file names it. Checking and writing happen under one lock.
- Removing the last certificate of a name frees its address. Today the file stays, and a new certificate of
  the same name gets the old address without anyone noticing.

## Structure

| Part | Task |
|---|---|
| `lib/network.go` | reads networks, gateway and pool from the text of `server.conf` |
| `lib/staticclient.go` | reads and writes the file of a client, lists taken addresses |
| `models/iprange.go`, `lib/iprange.go` | table `ip_range`, checks and free addresses of a range |
| `controllers/ranges.go`, `views/ranges.html` | page "IP ranges" in the menu, for administrators |
| `controllers/certificates.go`, `controllers/address.go`, `views/address.html` | list when creating, page to change the address |

Everything needs an administrator and the form token. The audit log gets `range.save`, `range.delete` and
`cert.address`. The page is in English and German, works in light and dark, without JavaScript, with labels and errors
at the fields (BITV). The update only adds a table, so the way back to 0.10 works.

## Tests

- Go: networks from different configurations, borders of a range, overlaps, taken addresses, two requests at the same
  time, other lines of a file stay, no access without administrator rights.
- Stack test with real clients: address from a range, change with a new connection, guest traffic uses the tunnel, a refused
  duplicate, and removal frees the address.

## Order of work

1. Bug fix on its own: `route-gateway` for addresses outside the `server` network. Existing files are not changed
   silently, the certificate list marks them. README of `openvpn-server` for files written by hand.
2. Files of clients as the only truth, checks for duplicates, change of the address.
3. Ranges and the list for picking an address.
4. Documentation, pictures and code review.

## Limits

- Windows, macOS and phones are not tested yet with the changed gateway.
- An own file for a client replaces a `DEFAULT` file in `staticclients`. The page says so if there is one.

## Later

Approach C: each range gets rights such as internet, home network and other clients. The UI writes them into a file, and
`openvpn-server` checks it and creates the firewall rules. Nothing here has to change for it.
