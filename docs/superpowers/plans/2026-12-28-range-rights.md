# Access Rights per IP Range Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** An administrator chooses for each IP range whether its clients reach the home network and the internet, only the home network, or only the internet. The server applies it at once.

**Architecture:** The UI writes address ranges and one of two words into `config/access.conf`. `bin/access.sh` in `openvpn-server` checks this file every 2 seconds, builds the firewall rules itself and confirms them in `run/access.state`. The UI shows a right as active only after this confirmation.

**Tech Stack:** Bash, awk and iptables in `openvpn-server`; Go 1.27, Beego 2.3 with ORM and SQLite, AdminLTE templates in `openvpn-ui`; Python stack test. No new dependency.

**Spec:** [2026-12-28-range-rights-design.md](../specs/2026-12-28-range-rights-design.md)

**Order:** Tasks 1 and 2 in `openvpn-server`, then its release 0.7.0, because the checks of `openvpn-ui` use the published server image. Tasks 3 to 6 in `openvpn-ui`.

## Global Constraints

- Rights only restrict: allowed traffic uses `RETURN`, never `ACCEPT`.
- Without `config/access.conf` the server behaves like 0.6.5. After the update nothing changes until somebody chooses a right.
- Error messages about `access.conf` name the line number, never its content.
- No change of the Compose files except the image tags `0.7` and `0.12`. No kernel module that Docker does not use already.
- Certificates, `.ovpn` files and static IPs do not change. A changed right disconnects nobody.
- Pages need an administrator, POST needs the form token. Everything works without JavaScript.
- English in the templates, German in `conf/locale/de.json`. Every field has a label, errors stand at the field, states are words and not only colors.
- Source and comments in English, short, no personal names in files and commits. The changelog of `openvpn-server` is German, the one of `openvpn-ui` English.
- All trials run in own containers, never on the server of a user.

## Review Focus

1. The UI is compromised and `access.conf` is a link, a FIFO or huge: the loop does not hang, and no content of another file reaches the log or `access.state`. (Task 1)
2. The container starts again while `access.conf` is broken or missing: the last applied rights hold before the first client connects. (Task 2)
3. `HOME_SUB` holds several networks with commas: each one is the home network, for the rules and for the page. (Tasks 1 and 3)
4. The server image goes back to 0.6.5 and old `run/access.state` is left: the page does not say "active". (Task 3)
5. The database of 0.12 is used by 0.11 again: ranges can still be created and saved. (Task 6)
6. `access.conf` was written by hand before the UI came to 0.12: the UI does not replace it, so no restriction vanishes. The page says why no rights can be chosen. (Tasks 3 and 4, found while building)

---

## Repository `openvpn-server`, branch `feat/range-rights`

### Task 1: Check the file and build the rules

**Files:** Create `bin/access.sh`. Modify `tests/container.sh`, `tests/run.sh` (add `--cap-add NET_ADMIN`; the container keeps `--network none`).

**Interfaces, produced:**

- Input `/etc/openvpn/config/access.conf`: comment lines with `#`, empty lines, and `FIRST LAST RIGHT` with `RIGHT` = `home` or `internet`, separated by one space.
- `access.sh start`: applies the file, or else `run/access.conf`, or else nothing. Exit 1 only if `iptables` fails.
- `access.sh watch`: endless loop, looks every 2 seconds, applies a changed file.
- Chains `RIGHTS_FWD` and `RIGHTS_IN`, each with one jump from `FORWARD` and `INPUT`. `start` creates them.
- `/etc/openvpn/run/access.conf`: copy of the applied file, mode 0600.
- `/etc/openvpn/run/access.state`, mode 0644, written with a rename, one `KEY VALUE` per line:

```
version 0.7.0
trust 10.0.70.0/24
guest 10.0.71.0/24
home 192.168.88.0/24
file <sha256 of the applied file, or - >
error <"line 3", "file" or "firewall"; the line is missing without an error>
```

The script first copies the file with `timeout 2 head -c 65537` into a temporary file in `run`, and checks, hashes and applies only this copy.

- [ ] **Step 1: Failing tests** in `tests/container.sh` with a helper `rights accept|refuse NAME CONTENT`, which writes the file, runs `access.sh start` in a fresh state and looks for `error` in `access.state`:
  - accept: `10.0.70.50 10.0.70.99 home`; comments, empty lines and an empty file; one single address; CRLF line ends.
  - refuse: `10.0.70.99 10.0.70.50 home` (order); `10.0.70.300`; `010.0.70.5`; right `full` and `HOME`; a fourth word; a missing right; `10.0.70.5 10.0.70.6 home; id`; IPv6; 501 lines; more than 64 KiB; a null byte.
  - refuse: a link to `/etc/openvpn/pki/secret`, a directory, a FIFO. The run ends within 5 seconds, and the text of `secret` is neither in the output nor in `access.state`.
- [ ] **Step 2: Failing tests** of the rules with `iptables -S`:
  - `10.0.70.50`–`10.0.70.99` gives exactly the blocks `.50/31 .52/30 .56/29 .64/27 .96/30`; `0.0.0.0`–`255.255.255.255` ends without an endless loop; `10.0.71.2`–`10.0.71.254` gives 13 blocks and does not hold `.1` and `.255`.
  - The first rule of both chains is `-m conntrack --ctstate RELATED,ESTABLISHED --ctdir REPLY -j RETURN`.
  - `home` with `HOME_SUB=192.168.88.0/24,192.168.99.0/24`: drop to `tun+`, return for both networks, drop. No rule in `RIGHTS_IN`.
  - `internet`: drops as in the table of the spec, port 53 for UDP and TCP returns, rest of `RIGHTS_IN` drops.
  - No rule of both chains has the target `ACCEPT`.
- [ ] **Step 3: Run** `docker build -t openvpn-server:test . && tests/run.sh openvpn-server:test`. Expected: every new line is `FAIL`, all others `ok`.
- [ ] **Step 4: Implement** `bin/access.sh`. The check and the split into blocks are one awk program, which prints `BLOCK RIGHT` or `refuse LINE`. Split: from the first address take the largest block that starts there and does not pass the last one. The chains are replaced with one `iptables-restore --noflush`.
- [ ] **Step 5: Run** the command of step 3. Expected: `All tests passed`.
- [ ] **Step 6: Commit** `feat: build firewall rules for access rights per range`.

### Task 2: Start, loop and documentation

**Files:** Modify `docker-entrypoint.sh`, `tests/container.sh`, `README.md`, `CHANGELOG.md`, `Dockerfile` (0.7.0), `docker-compose.yml`, `docker-compose-no-ui.yml` and README (tag `0.7`), `DOCKER_HUB.md`, `.github/ISSUE_TEMPLATE/bug_report.yml`.

**Interfaces, consumed:** `access.sh start|watch` of Task 1.

`access.sh start` runs after the rules for `GUEST_SUB` and before `fw-rules.sh`. `run` therefore gets its owner and mode before that point. `access.sh watch &` stands directly before the last `exec`.

- [ ] **Step 1: Failing tests** in `tests/container.sh`:
  - After `start` with a good file, then a broken file and new chains: the rules of the good file are back, `error line 1` is in the state, and `file` is the checksum of the good one. The same with a missing file, without an error.
  - No file and no copy: both chains are empty, the state has `file -`.
  - `watch` applies a changed file within 5 seconds, keeps the rules after a broken one, and logs one refused file only once.
  - `iptables -I FORWARD` after `start` stands before the jump, `iptables -A FORWARD` behind it.
  - `docker-entrypoint.sh` calls `access.sh start` before `./fw-rules.sh` and `access.sh watch` before `exec`.
- [ ] **Step 2: Run** the tests. Expected: the new lines are `FAIL`.
- [ ] **Step 3: Implement**, then run again. Expected: `All tests passed`.
- [ ] **Step 4: Documentation.** README: a section "Access rights per IP range" with the table of the spec, the file format for use without the UI, exceptions with `iptables -I` in `fw-rules.sh`, and the limits. The section "Restrict the guest subnet" says that its rules are tested now and that a range with `internet` does the same. Changelog in German with an update note: all clients connect again once, nothing else changes.
- [ ] **Step 5: Trial with real clients** in throwaway containers: the table of the spec, a change without a new connection, `docker restart` with a broken file, `docker stop` within 10 seconds. Then the stack test of `openvpn-ui` 0.11 with this image: 68 checks pass.
- [ ] **Step 6: Commit** `feat: apply access rights without a restart`, own review of the whole diff, vulnerability scan of the image, pull request.

**Stop here:** the merge and the release 0.7.0 need approval.

---

## Repository `openvpn-ui`, branch `feat/range-rights`

### Task 3: Write the file and read the confirmation

**Files:** Create `lib/access.go`, `lib/access_test.go`. Modify `models/iprange.go`, `main.go`.

**Interfaces, produced:**

```go
// models: "" is full access, also for ranges from before 0.12
const AccessHome, AccessInternet = "home", "internet"
type IPRange struct { /* as before */ Access string `orm:"size(16);default()"` }

// lib
type AccessFiles struct{ dir string }             // OpenAccessFiles uses state.GlobalCfg
func (f AccessFiles) Write([]models.IPRange) error // ErrAccessByHand if somebody else wrote the file
func (f AccessFiles) Read() ServerAccess
func (f AccessFiles) Wait([]models.IPRange, time.Duration) bool // until the server confirms these rights
func SyncAccess() error                            // loads the ranges and writes them

type ServerAccess struct {
	Supported          bool           // access.state exists and has the version of run/version
	ByHand             bool           // config/access.conf is not from the UI
	Trust, Guest, Home []netip.Prefix // several with commas
	File, Error        string
}
func (a ServerAccess) Active([]models.IPRange) bool // checksum of our file
```

- [ ] **Step 1: Failing tests** in `lib/access_test.go`:
  - `TestAccessFile`: header line, `10.0.70.50 10.0.70.99 home` and `10.0.71.2 10.0.71.254 internet` in this order, no line for full access, a range with a broken address is left out, always the same text for the same ranges.
  - `TestSyncAccess`: the file has mode 0644, no temporary file is left, an unchanged file is not written again, a missing directory gives an error.
  - `TestReadServerAccess`: the example of Task 1; two home networks; missing file; version `0.7.0` in the state but `0.6.5` in `run/version` is not supported; unknown keys are ignored; text that is no network is ignored.
  - `TestAccessIsActive`: only with the checksum of the current ranges.
- [ ] **Step 2: Run** `go test ./lib -run Access`. Expected: FAIL, undefined names.
- [ ] **Step 3: Implement.** `SyncAccess` holds a mutex around loading and writing. `main.go` calls it after the database is ready and logs an error.
- [ ] **Step 4: Run** `go test -race ./lib ./models`. Expected: `ok`.
- [ ] **Step 5: Commit** `feat: hand over access rights to the server`.

### Task 4: Choose rights on the page "IP ranges"

**Files:** Modify `controllers/ranges.go`, `views/ranges.html`, `controllers/ranges_test.go`, `conf/locale/de.json`, `static/css/v097-custom.css` if needed. Use the skill ui-ux-pro-max.

**Interfaces, consumed:** everything of Task 3. **Produced:** form field `access` with `full`, `home`, `internet`; anything else is refused with status 400.

- [ ] **Step 1: Failing tests** in `controllers/ranges_test.go`:
  - Saving with `home` stores it, writes `config/access.conf` and the audit entry `range.save` with `10.0.70.50-10.0.70.99 home`. Deleting removes the line.
  - Radio buttons in a `fieldset` with `legend`, each with a label and its help text through `aria-describedby`. Without a choice, `full` is selected.
  - States as text: `active`, `not active yet`, and for an error "The server refused the rights (line 3). The last ones still apply."
  - Without support: `home` and `internet` are `disabled`, the page names version 0.7.0, a POST with `home` gives an error at the field and stores nothing. A range that already has `home` can still be saved.
  - The rights of the networks come from `access.state`, without it from `TrustSub` and `GuestSub` as before.
  - `full` in the guest network shows "The network blocks the home network".
  - Page and POST refuse users without administrator rights.
- [ ] **Step 2: Run** `go test ./controllers -run Range`. Expected: FAIL.
- [ ] **Step 3: Implement.** `Post` and `Delete` call `SyncAccess`, then `WaitForAccess(5 * time.Second)`. If the file cannot be written, the range is saved and the message is a warning.
- [ ] **Step 4: Run** all Go tests with `-race`. Expected: `ok`.
- [ ] **Step 5: Commit** `feat: choose the access rights of a range`.

### Task 5: Hints and the list of addresses

**Files:** Modify `lib/access.go`, `lib/access_test.go`, `controllers/ranges.go`, `controllers/address.go`, `views/ranges.html`, `views/common/address.html`, `controllers/ranges_test.go`, `conf/locale/de.json`.

**Interfaces, produced:** `func (s StaticClients) AccessHints(ranges []models.IPRange, a ServerAccess) AccessHints` with `DNS []string` (servers that clients of `home` cannot reach), `IPv6 bool`, `Behind []string` (clients with `iroute` in a restricted range).

- [ ] **Step 1: Failing tests** `TestAccessHints` with one `server.conf` each:
  - `push "dhcp-option DNS 8.8.8.8"` and a range with `home` names `8.8.8.8`; `10.0.70.1` and an address in the home network do not; without a range with `home` there is no hint.
  - `server-ipv6 fd00::/64` sets `IPv6` only with a restricted range.
  - A client with `iroute` and an address in a restricted range is named, others are not.
  - The groups in the address list read `Devices, only home network (49 free)`; full access keeps today's text.
  - The warning about dynamic addresses adds, for a restricted range, that such a client gets the rights of the range.
- [ ] **Step 2: Run**, expected FAIL. **Step 3: Implement**, run all Go tests, expected `ok`.
- [ ] **Step 4: Commit** `feat: hints for restricted ranges`.

### Task 6: Real clients, documentation, review

**Files:** Modify `tests/stack/stack.py`, `README.md`, `CHANGELOG.md`, `DOCKER_HUB.md`, `docs/screenshots/demo.py`, `docs/images/*`, version files for 0.12.0.

- [ ] **Step 1: Stack test** `check_rights`: a second network for the clients, and one container as home network and as internet with the address `203.0.113.5`. Two clients, `device` and `guest`.
  - Before a right is chosen, the device reaches home, internet and the other client.
  - After saving `home` and `internet` on the page, the page says `active`, the table of the spec holds for both, and the number of new connections in the log of the server did not change.
  - An open connection of the device to the internet gets no answer any more.
  - After a restart of the server container the table still holds.
  - The whole stack test stays below the limit of its CI job.
- [ ] **Step 2: Update test**: 0.11.0 → new → 0.11.0 → new with the same database, creating a range in each; the new UI with server 0.6.5; UI 0.11.0 with server 0.7.0.
- [ ] **Step 3: Page check** in a browser: German and English, light and dark, 1280 and 375 pixels, keyboard only, contrast at least 4.5:1, no sideways scrolling.
- [ ] **Step 4: Documentation**: README section "IP ranges" with the rights, the limits and new pictures; `TRUST_SUB` and `GUEST_SUB` only for servers before 0.7.0; changelog with upgrade notes that name `openvpn-server` 0.7.0.
- [ ] **Step 5: Checks**: `govulncheck`, licences unchanged, own review of the whole diff, all tests again.
- [ ] **Step 6: Commit** and pull request. The merge and the release 0.12.0 need approval, then the tag `0.12` in the templates of `openvpn-server`.
