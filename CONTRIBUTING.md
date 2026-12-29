# Contributing

Thank you for helping. Small fixes can go straight into a pull request. For anything larger, please open an issue first, so that we can agree on the approach before you invest time. Issues with the label [`good first issue`](https://github.com/OZON08/openvpn-ui/labels/good%20first%20issue) are a good start.

Found a security problem? Please do not open an issue, see [SECURITY.md](SECURITY.md).

## Development environment

You need Linux with Docker, Docker Compose, Git and OpenSSL. Go and Python 3 are only needed for the tests; the Go version is in `go.mod`.

```bash
git clone https://github.com/OZON08/openvpn-ui
cd openvpn-ui
dev/dev.sh up      # builds the UI, starts it with an OpenVPN server on http://localhost:8080
dev/dev.sh down    # stops both and keeps the data
dev/dev.sh reset   # stops both and deletes the test certificates and users
```

The first start takes some minutes, because it builds the image. Run `dev/dev.sh up` again after a change. The password of `admin` is in `dev/.env`. Both ports listen on `127.0.0.1` only.

## Where things are

| Path | Content |
|---|---|
| `controllers/`, `routers/` | pages and API |
| `lib/`, `lib/monitor/` | certificates, configuration, session monitoring |
| `models/` | SQLite tables |
| `views/`, `static/` | templates, styles and scripts |
| `conf/locale/` | translations |
| `build/assets/` | scripts inside the container |
| `tests/stack/` | test of both images with real VPN clients |
| `ci/` | scripts of the GitHub workflows |

The server image is developed in [openvpn-server](https://github.com/OZON08/openvpn-server).

## Tests

```bash
go vet ./... && go test -race ./...
python3 -m unittest discover ci

# Both images with real VPN clients, needs a checkout of openvpn-server next to this one
docker build -f Dockerfile.ci -t openvpn-ui:test .
UI_IMAGE=openvpn-ui:test SERVER_IMAGE=ozon08/openvpn-server:latest \
  python3 tests/stack/stack.py /tmp/openvpn-stack ../openvpn-server
```

The same tests run for each pull request, and all must pass before a merge.

## Rules

- **Tests:** a bug fix comes with a test that fails without it.
- **Languages:** the UI is available in German and English. Write the English text in the template with `{{t $.Lang "..."}}` and add the German text to `conf/locale/de.json`. If you do not speak German, say so in the pull request.
- **Accessibility:** each field has a label, everything works with the keyboard, and colors have enough contrast in the light and the dark theme.
- **Security:** each action that changes something uses `POST`, carries the token and checks the permission on the server. Hiding a button is not enough. No passwords or tokens in the code, in logs or in test data.
- **Code:** source and comments in English, short, and in the style of the file. Go modules are vendored, so run `go mod vendor` after a change of `go.mod`.
- **Changelog:** describe what users notice in `CHANGELOG.md`.

## Pull requests

1. Fork the repository and create a branch.
2. Make one change per pull request.
3. Choose `OZON08/openvpn-ui` as the base repository. GitHub may suggest `d3vilh/openvpn-ui`, the project this one is based on. With the GitHub CLI, run `gh repo set-default OZON08/openvpn-ui` once.
4. `main` is protected. OZON08 reviews and merges.

By contributing you agree that your work is published under the [MIT License](LICENSE).

## Releases

Each new minor version has a new image tag, and everybody has to change their Compose file for it. The former tag gets no more security fixes. So:

- **Features are collected** on `main` under `[Unreleased]` in `CHANGELOG.md` and released together, at most about once a month. Until then, the image `dev` has them for testing.
- **Security fixes and serious bugs** are released at once as a patch version, without the features that wait on `main`. The tag, such as `0.13`, stays the same. If features are waiting, branch from the last release tag.
