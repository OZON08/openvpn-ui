# Automated Security Rebuilds Design

## Intent

Release images are built only when a tag is pushed. Known vulnerabilities in Alpine packages, such
as the `busybox` found before v0.9.8, stay in the published images until somebody looks. Images of
`openvpn-ui` and `openvpn-server` shall receive fixes without manual work, and code shall never
change without the approval of OZON08.

## Goals

- A fixable vulnerability in an Alpine package is gone from the published images by the next night.
- A fix in Go or a Go module needs one action by OZON08: merging the pull request.
- Nothing is published that did not pass the tests, and the tested image is the published one.
- A failure is reported and leaves the published images as they are.

## Non-goals

- Updating the servers that run the images. This is a separate second step.
- Merging pull requests automatically.
- Faster ARM builds. About 30 minutes at night are acceptable.

## Approaches

| Approach | Trade-off |
|---|---|
| A: rebuild weekly without a scan | simple, but up to 7 days late and changes without a reason |
| **B: nightly scan, packages automatic, Go after approval (chosen)** | Go fixes wait for the merge |
| C: everything automatic | a broken or manipulated module would reach a VPN server unseen |

## Flow

```mermaid
flowchart TD
  N[Nightly run] --> S[Scan published images, 3 architectures]
  S -->|no fixable finding| E[End]
  S -->|Alpine package| B[Rebuild last release tag without cache]
  S -->|Go| M{Fix merged to main?}
  M -->|no| I[Issue]
  M -->|yes, only dependencies changed since the tag| V[Patch release, e.g. v0.9.8.1]
  M -->|yes, but other changes too| I
  V --> B
  B --> C[Push as tag candidate]
  C --> T[Scan, stack test, ARM start test]
  T -->|pass| P[Point the release tags to the candidate]
  T -->|fail| I
```

## Parts

### 1. Tests on GitHub (both repositories)

- `openvpn-ui`: `go vet`, `go test -race`, `govulncheck` and the stack test. The stack test is the
  script used for the v0.9.8 release. It moves to `tests/stack/` and runs both images with real VPN
  clients.
- `openvpn-server`: the existing `tests/run.sh`.
- They run on pull requests and `main`, and before a release tag is published.

### 2. Nightly run (`openvpn-ui` only, for both images)

One workflow covers both images, because the stack test needs the pair anyway.

- **Trigger:** a fixable finding of severity MEDIUM or higher.
- **Source:** the last release tag of each repository, so unfinished work on `main` is not published.
- **Cache:** none, because a cached `apk upgrade` layer would keep the old packages.
- **Candidate:** pushed as tag `candidate`, tested by digest, then promoted by digest.
- **Tags after success:** `0.9.8`, `0.9` and `latest` move. A fixed tag such as `0.9.8-20270103` is
  added for going back. SBOM and provenance stay attached.
- **Failure:** one issue in `openvpn-ui`. It is updated while the problem lasts, and closed by the
  next good run.

### 3. Go fixes

- Dependabot checks the base images daily instead of weekly. Its security updates are already on.
- After the merge, the nightly run creates the patch release if only dependency files, Dockerfiles or
  workflows changed since the last tag. Otherwise it opens an issue, because `main` holds other work.
- The run sets the version in all files, adds a changelog entry, commits and tags.
- `qrencode` is cloned by tag in `Dockerfile.ci`, which Dependabot does not see. A finding there opens
  an issue.

## Security of the pipeline

- The scanner gets no secrets and no write access. Its image is pinned by digest, because release
  tags of the Trivy action were replaced by malicious code in March 2026 (GHSA-69fq-xp46-6x23).
- Only the jobs that push to Docker Hub get its token. The test jobs run the images without it.
- Workflows declare their permissions, and the default of both repositories changes to read-only.
- Actions stay pinned to commit SHAs.

## To verify first

These points are not proven yet. Each gets a short trial before the rest is built.

1. The stack test works on a GitHub runner (`/dev/net/tun`, `NET_ADMIN`). If it does not, there is no
   automatic publishing without a new decision.
2. Promoting by digest keeps the SBOM and provenance.
3. The Docker Hub token of `openvpn-ui` may push `openvpn-server`.
4. GitHub disables schedules of public repositories after 60 days without activity. The run needs a
   way to stay enabled, or a reminder.

## Order

1. Trials, then tests on GitHub.
2. Nightly run for Alpine packages, first without publishing.
3. Patch releases for Go fixes.
4. README and docs of both repositories.

## Calls made by the builder

Severity limit MEDIUM, tag names, the single nightly workflow in `openvpn-ui`, the version scheme with
a fourth number, and the rule that only pure dependency changes are released automatically.
