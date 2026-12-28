# Screenshots

The pictures of the UI in [../images/](../images/) come from a throwaway server with invented clients
and users. Never take them from a real server, they would show its addresses and names.

## Renew all pictures

You need Linux with Docker, Python 3, Node.js and a checkout of
[openvpn-server](https://github.com/OZON08/openvpn-server) next to this repository. With
[Pillow](https://pypi.org/project/pillow/), the files get much smaller.

```bash
cd docs/screenshots
npm install                         # also runs `playwright install chromium`
UI_IMAGE=ozon08/openvpn-ui:0.12 SERVER_IMAGE=ozon08/openvpn-server:latest \
  python3 demo.py /tmp/openvpn-demo ../../../openvpn-server
```

This takes about four minutes. [demo.py](demo.py) uses the containers of the
[stack test](../../tests/stack/stack.py), so do not run both at the same time. It creates certificates and
users, connects two VPN clients, takes the pictures and removes everything again. `KEEP=1` leaves the
containers running for a look at them.

## Change a picture

Each picture is one line in the list `views` of [capture.mjs](capture.mjs): the page, a dialog to open,
elements to mark, or the part of the page to show. File names match the references in the
[README](../../README.md), so a new run replaces the existing pictures.

To take the pictures from an environment that is already running, such as `KEEP=1`:

```bash
UI_URL=http://localhost:18080 UI_USER=admin UI_PASS=secret node capture.mjs
```

The password is in `stack.py`. The script only opens pages and dialogs, it changes nothing. It expects the clients of `demo.py`.

## Pictures that are not renewed

- `*-mobi-*` and `*-Palm_*` show apps on a phone.
- `*-Upgrade.*` show the upgrade from version 0.3 as it was.
