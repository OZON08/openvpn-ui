# Automated Security Rebuilds Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Published images of `openvpn-ui` and `openvpn-server` get fixes for known vulnerabilities at night, tested, and without a code change that OZON08 did not approve.

**Architecture:** One reusable workflow builds a candidate, tests it by digest and promotes the same digest. Release tags and the nightly run both use it. All decisions are pure Python functions in `ci/`, so they are tested without GitHub.

**Tech Stack:** GitHub Actions, Docker Buildx, Trivy 0.77.0, Python 3 standard library, Go.

**Spec:** `docs/superpowers/specs/2026-12-27-security-rebuilds-design.md`

## Results of the trials (2026-12-27, run 52039337951)

| Question | Result |
|---|---|
| Stack test on a GitHub runner | works, 44 checks in 90 seconds, `/dev/net/tun` exists |
| Promotion by digest | `imagetools create` keeps the digest, so SBOM and provenance stay for all 3 architectures |
| Token of `openvpn-ui` pushes `openvpn-server` | works |
| Schedule after 60 days without activity | no documented way without a commit, see Task 5 |
| ARM images under QEMU | OpenVPN starts and the login page of the UI answers on arm64 and arm/v7 |

## Global Constraints

- Trigger: fixable findings of severity MEDIUM, HIGH or CRITICAL, on amd64, arm64 or arm/v7.
- Tags after success for `0.9.8`: `0.9.8`, `0.9`, `latest`, and the fixed tag `0.9.8-YYYYMMDD`.
- Patch versions add a fourth number: `0.9.8` → `0.9.8.1` → `0.9.8.2`. Never 1.0.0 without OZON08.
- The scan and test jobs have no secrets and `contents: read`. The Trivy image is pinned by digest.
- Actions are pinned to commit SHAs. SBOM and `provenance: mode=max` on every pushed image.
- No real names or private email addresses. Source and comments in English.
- Nothing moves a release tag until OZON08 sets the repository variable `NIGHTLY_PUBLISH` to `true`.

## Review Focus

- Trivy fails or cannot load its database: the run fails, it never counts as "no findings".
- A package is fixed for amd64 but not for ARM yet, so a rebuild changes nothing: no publishing and no endless rebuilds, one issue.
- A new release appears during the nightly run: the older version must not take over `latest`.
- `main` moves while a patch release is tested: the push is refused and no tag moves.
- An open Go finding must not block the fix of an Alpine package.

## Files

| File | Purpose |
|---|---|
| `tests/stack/stack.py` | stack test, exists since the trial |
| `ci/scan/Dockerfile` | pins Trivy, so that Dependabot updates it |
| `ci/scan/scan.sh` | scans one image for 3 architectures into JSON files |
| `ci/security.py`, `ci/test_security.py` | decisions of the nightly run |
| `ci/release.py`, `ci/test_release.py` | version and changelog of a patch release |
| `.github/workflows/test.yml` | tests for pull requests and `main` |
| `.github/workflows/publish.yml` | reusable: build candidate, test, promote |
| `.github/workflows/nightly.yml` | nightly run |
| `.github/workflows/docker-build.yml` | release tag, calls `publish.yml` |
| `../openvpn-server/.github/workflows/` | `test.yml`, and tests before `docker-build.yml` publishes |

---

### Task 1: Tests on GitHub in both repositories

**Files:** Create `.github/workflows/test.yml` in both repositories. Modify `tests/stack/stack.py`, `../openvpn-server/.github/workflows/docker-build.yml`. Delete `.github/workflows/trial.yml`.

**Interfaces:** Produces `python3 tests/stack/stack.py WORKDIR SERVER_REPO` with `UI_IMAGE` and `SERVER_IMAGE` from the environment. Exit code 0 only if all checks pass.

- [ ] Make `stack.py` readable: one statement per line, functions for start, certificates, users and revocation. The 44 check names stay the same.
- [ ] Run it locally with `ozon08/openvpn-ui:0.9.8` and `ozon08/openvpn-server:0.6.4`. Expected: 44 `PASS`, `FAILS 0`.
- [ ] Run it with `ozon08/openvpn-ui:0.9.7.2`. Expected: exit code 1, so the test can fail.
- [ ] UI `test.yml` on `pull_request`, `push` to `main` and `workflow_call`, with three parallel jobs: `go` (vet, `go test -race ./...`), `vuln` (`govulncheck` at a fixed version), `stack` (builds `Dockerfile.ci`, server image `latest`).
- [ ] Server `test.yml` with the same triggers: builds the image and runs `tests/run.sh IMAGE`. Its `docker-build.yml` gets `needs: test`.
- [ ] Push the branch and open a draft pull request in each repository. Expected: all jobs green.
- [ ] Commit `ci: run the tests on GitHub`.

### Task 2: Scan and decision

**Files:** Create `ci/scan/Dockerfile`, `ci/scan/scan.sh`, `ci/security.py`, `ci/test_security.py`. Modify `.github/dependabot.yml`.

**Interfaces:** Produces
- `scan.sh IMAGE OUTDIR` writes `amd64.json`, `arm64.json`, `armv7.json`; any failure ends with a non-zero exit code.
- `findings(reports: list[dict]) -> set[Finding]`, `Finding = (kind, target, package, cve)`, `kind` is `alpine`, `go` or `qrencode`.
- `decide(found: set[Finding], changed: list[str]) -> str`: `none`, `rebuild`, `patch` or `issue`. `changed` are the files changed on `main` since the release tag.
- `candidate_ok(old: set[Finding], new: set[Finding]) -> bool`

- [ ] Write the failing tests:

```python
APK = Finding('alpine', 'os', 'busybox', 'CVE-1')
GO = Finding('go', 'openvpn-ui', 'stdlib', 'CVE-2')
QR = Finding('qrencode', 'qrencode', 'stdlib', 'CVE-3')

assert decide(set(), []) == 'none'
assert decide({APK}, ['controllers/login.go']) == 'rebuild'
assert decide({GO}, []) == 'issue'                                # fix not merged yet
assert decide({GO}, ['go.mod', 'vendor/x/y.go', 'Dockerfile.ci']) == 'patch'
assert decide({GO}, ['go.mod', 'controllers/login.go']) == 'issue'
assert decide({GO, APK}, []) == 'rebuild'                         # Go does not block Alpine
assert decide({QR}, []) == 'issue'
assert candidate_ok({APK, GO}, {GO})
assert not candidate_ok({APK}, {APK})                             # rebuild changed nothing
assert not candidate_ok({APK}, {GO})                              # new finding
with self.assertRaises(ValueError): findings([{}])                # report without Results
```

- [ ] Run `python3 -m unittest discover ci`. Expected: FAIL, module missing.
- [ ] Implement `ci/security.py`. Files that allow a patch release: `go.mod`, `go.sum`, `vendor/`, `Dockerfile.ci`, `build/Dockerfile`, and files that are not part of the image: `.github/`, `ci/`, `tests/`, `docs/`, `*.md`.
- [ ] Run the tests again. Expected: PASS. Add them to the `go` job of `test.yml`.
- [ ] Scan `ozon08/openvpn-ui:0.9.7.2`. Expected: findings of all three kinds. Scan `0.9.8`. Expected: none, unless something new was published since.
- [ ] Dependabot: `docker` daily, with the directory `/ci/scan`.
- [ ] Commit `ci: scan images and decide on a rebuild`.

### Task 3: Build, test and promote

**Files:** Create `.github/workflows/publish.yml`. Modify `.github/workflows/docker-build.yml`.

**Interfaces:** Consumes Tasks 1 and 2. Produces a reusable workflow with the inputs `image` (`openvpn-ui` or `openvpn-server`), `ref`, `version`, `patch` (bool) and `publish` (bool).

- [ ] Job `build`: checkout of `ref`, `no-cache: true`, 3 architectures, SBOM and provenance, pushes only the tag `candidate`. Output: the digest.
- [ ] Jobs `scan`, `stack` and `arm` in parallel, by digest and without secrets. The partner image of the stack test is its `latest`. The ARM job starts OpenVPN and requests `/login`, as in the trial.
- [ ] Job `promote`, only with `publish`: read the latest GitHub release again and stop if it is newer than `version`; then `imagetools create` for the fixed tag first, `latest` last.
- [ ] `concurrency: publish-<image>`, without cancelling a running job.
- [ ] `docker-build.yml` calls `publish.yml` for a pushed tag, with `publish: true`.
- [ ] Run it by hand for both images with `publish: false`. Expected: all jobs green, digests of `latest` unchanged, SBOM and provenance on the candidate.
- [ ] Commit `ci: publish only tested images`.

### Task 4: Nightly run and issue

**Files:** Create `.github/workflows/nightly.yml`.

- [ ] Triggers: `schedule` at 01:17 UTC and `workflow_dispatch` with the input `force_rebuild`.
- [ ] Per image: read the latest release, scan `latest`, `decide`, then call `publish.yml` with `publish` from `vars.NIGHTLY_PUBLISH == 'true'`.
- [ ] Before the first promotion, give the current image its fixed tag, so that going back is possible.
- [ ] Job `report` with `issues: write`: one open issue with the label `security-rebuild` holds the findings, the reason and the link to the run. It is updated, not repeated, and closed by the next good run.
- [ ] Run it with `force_rebuild` for both images. Expected: candidates tested, no release tag moved.
- [ ] Break the stack test on a trial branch. Expected: one issue after two runs, no release tag moved. Undo it. Expected: issue closed.
- [ ] Commit `ci: rebuild images with security fixes at night`.

### Task 5: Patch release and activity

**Files:** Create `ci/release.py`, `ci/test_release.py`. Modify `nightly.yml`, `publish.yml`.

**Interfaces:** Produces `next_version(v: str) -> str` and `prepare(root: Path, new: str, date: str, updates: list[str]) -> None`.

- [ ] Write the failing tests: `next_version('0.9.8') == '0.9.8.1'`, `next_version('0.9.8.1') == '0.9.8.2'`. `prepare` on a copy of the files sets the version in `lib/version.go`, `routers/router.go`, `swagger/swagger.json`, `swagger/swagger.yml` and `build/Dockerfile`, puts `## [0.9.8.1] - 2027-01-03` above `## [0.9.8]`, keeps CRLF, and raises an error if a file does not hold the old version.
- [ ] Run them, implement, run them again. Expected: FAIL, then PASS.
- [ ] `decide` returns `patch`: prepare the commit on the runner, pass it as a git bundle, build and test it. After the tests push commit and tag together (`git push --atomic`), then promote, then create the GitHub release.
- [ ] If the last commit on `main` is older than 45 days, the nightly run commits the date to `.github/last-scan`. This is the only known reliable way to keep the schedule.
- [ ] Trial with a temporary branch instead of `main` and `publish: false`. Expected: commit with the right files, no tag pushed.
- [ ] Commit `ci: create patch releases for dependency fixes`.

### Task 6: Documentation, settings and start

- [ ] README and Compose examples of both repositories: recommend `openvpn-ui:0.9` and `openvpn-server:0.6`. A server pinned to `0.9.8` gets rebuilt Alpine packages, but never a Go fix, because that is released as `0.9.8.1`.
- [ ] README of both repositories: tags and what they mean, how to go back to a fixed tag, how to switch `NIGHTLY_PUBLISH` off, diagram of the flow. Changelog entries.
- [ ] Default workflow permission of both repositories to read-only. Run each workflow once afterwards. Expected: green.
- [ ] Code review of the whole branch, then merge.
- [ ] Three nights without publishing. Expected: runs green or a justified issue.
- [ ] OZON08 decides on `NIGHTLY_PUBLISH=true`. The next run is checked by hand: tags, digests, SBOM.
