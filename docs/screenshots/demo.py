"""Takes all pictures of docs/images from a throwaway server with invented clients and users.

Usage: UI_IMAGE=... SERVER_IMAGE=... python3 demo.py WORKDIR SERVER_REPO
WORKDIR is emptied. SERVER_REPO is a checkout of openvpn-server. Run `npm install` here first.
Pillow is optional, it makes the files much smaller.
"""
import os
import subprocess
import sys
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parent.parent / 'tests/stack'))

from stack import CONNECTED, NETWORK, PASSWORD, URL, Browser, Forms, Stack, docker, logs, wait  # noqa: E402

# name, static IP and days until the certificate expires
CERTIFICATES = (('Alice', '10.0.70.7', 825), ('The-Mad-Hatter', '10.0.71.33', 825), ('The-March-Hare', '', 825),
                ('Dormouse', '', 20), ('White-Rabbit', '', 825))
RANGES = (('Family', '10.0.70.5', '10.0.70.49', 'Phones and laptops at home', 'full'), ('Devices', '10.0.70.50', '10.0.70.99', 'Cameras and sensors', 'home'),
          ('Guests', '10.0.71.10', '10.0.71.59', 'Friends on a visit', 'internet'))
CONNECTED_CLIENTS = {'Alice': 4000, 'The-March-Hare': 1500}  # packets to send


def compress():
    try:
        from PIL import Image
    except ImportError:
        return print('Pillow is missing, the pictures stay large')
    for path in (HERE.parent / 'images').glob('OpenVPN-UI-*.png'):
        with Image.open(path) as picture:
            if picture.mode != 'P':  # pictures with a palette are small already
                picture.convert('RGB').quantize(256).save(path, optimize=True)


class Demo(Stack):
    def cleanup(self):
        docker('rm', '-f', *(f'demo-{name}' for name in CONNECTED_CLIENTS))
        super().cleanup()

    def expect(self, name, passed, info=''):
        self.check(name, passed, info)
        if not passed:
            raise RuntimeError(name)

    def create(self, name, address, days):
        form = Forms(self.admin.open('/certificates')).having('Name')
        form.update(Name=name, staticip=address, passphrase='', EasyRSACertExpire=days,
                    TFAName=f'{name.lower()}@example.org', TFAIssuer='OpenVPN-UI')
        self.expect(f'create {name}', b'alert-success' in self.admin.open('/certificates', form))

    def connect(self, name, packets):
        client = f'demo-{name}'
        docker('run', '-d', '--name', client, '--network', NETWORK, '--cap-add', 'NET_ADMIN', '--device', '/dev/net/tun',
               '-v', f'{self.profile(name)}:/client.ovpn:ro', '--entrypoint', 'openvpn', self.server_image,
               '--config', '/client.ovpn', check=True)
        self.expect(f'connect {name}', wait(lambda: CONNECTED in logs(client), 20), logs(client)[-300:])
        docker('exec', client, 'ping', '-q', '-c', str(packets), '-i', '0.002', '-s', '1300', '10.0.70.1')  # some traffic

    def fill(self):
        self.admin = Browser('admin')
        self.admin.open('/ranges')
        for name, first, last, text, access in RANGES:
            page = self.admin.open('/ranges', dict(name=name, first=first, last=last, description=text, access=access))
            self.expect(f'range {name}', b'alert-success' in page)
        for certificate in CERTIFICATES:
            self.create(*certificate)
        self.expect('revoke', b'alert-success' in self.certificate_action('revoke', 'White-Rabbit'))
        for user in ('dodo', 'duchess'):
            self.expect(f'user {user}', self.create_user(user))
        self.set_client_config(ServerAddress='vpn.example.org')
        for client in CONNECTED_CLIENTS.items():
            self.connect(*client)

    def monitor_ready(self):
        page = self.admin.open('/monitor')
        return all(name.encode() in page for name in CONNECTED_CLIENTS)

    def capture(self, second=''):
        environment = {**os.environ, 'UI_URL': URL, 'UI_USER': 'admin', 'UI_PASS': PASSWORD, 'UI_SECOND': second}
        subprocess.run(['node', HERE / 'capture.mjs'], env=environment, check=True)

    def set_client_config(self, **values):
        form = Forms(self.admin.open('/ov/clientconfig')).having('FuncMode')
        self.expect('save client config', b'alert-success' in self.admin.open('/ov/clientconfig', {**form, **values}))

    def run(self):
        try:
            self.cleanup()
            self.prepare()
            self.start()
            self.fill()
            self.capture()
            self.set_client_config(FuncMode='1', TFAIssuer='OpenVPN-UI')
            # Saving makes the clients connect again. Then the server writes its status each minute, and the UI reads it each minute
            self.expect('monitor shows the clients', wait(self.monitor_ready, 180))
            self.capture('1')
            self.start_signer()
            self.as_root('rm pki/private/ca.key')  # the signer has the only copy now
            self.capture('2')
            gate = self.prepare_zone()
            self.run_signer(self.work / 'zone')
            self.use_gate(gate)
            self.run_gate(self.own_fingerprint())
            self.capture('3')
            self.start_ui('-e', 'OPENVPN_UI_OIDC_ISSUER=https://id.example.org', '-e', 'OPENVPN_UI_OIDC_NAME=Example ID')
            self.capture('4')
            compress()
        finally:
            if not os.environ.get('KEEP'):  # KEEP=1 leaves the containers for a look at them
                self.cleanup()
        return bool(self.failed)


if __name__ == '__main__':
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    sys.exit(Demo(*sys.argv[1:]).run())
