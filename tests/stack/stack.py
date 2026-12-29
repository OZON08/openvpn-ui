"""Stack test: runs both images together and connects real VPN clients.

Usage: UI_IMAGE=... SERVER_IMAGE=... python3 stack.py WORKDIR SERVER_REPO
WORKDIR is emptied. SERVER_REPO is a checkout of openvpn-server, used for its default files.
"""
import base64
import hmac
import http.cookiejar
import os
import re
import shutil
import struct
import subprocess
import sys
import time
import urllib.error
import urllib.parse
import urllib.request
from concurrent.futures import ThreadPoolExecutor
from html.parser import HTMLParser
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
NETWORK = 'stacktest'
SERVER, UI, CLIENT, SIGNER, GATE = 'stacktest-openvpn', 'stacktest-ui', 'stacktest-client', 'stacktest-signer', 'stacktest-gate'
# As in docs/docker-compose.yml and docs/docker-compose.signer.yml
LIMITS = ('--read-only', '--cap-drop', 'ALL', '--security-opt', 'no-new-privileges', '--entrypoint', 'openvpn-signer')
SIGNER_LIMITS = (*LIMITS, '--network', 'none', '--user', '61196:61195')
GATE_LIMITS = (*LIMITS, '--user', '61197:61195')
# The network of the machine that keeps the CA key
ZONE, ZONE_SUB, GATE_HOST = 'stacktest-zone', '198.18.50.0/24', '198.18.50.10'
# A second network for the access rights. Its host also plays the internet.
HOME, DEVICE, GUEST = 'stacktest-home', 'stacktest-device', 'stacktest-guest'
HOME_SUB, HOME_GATEWAY, HOME_HOST, INTERNET = '198.18.88.0/24', '198.18.88.2', '198.18.88.5', '203.0.113.5'
URL = 'http://127.0.0.1:18080'
PASSWORD = 'Stack-Test-Passw0rd'  # only used by the containers of this test
CONNECTED = 'Initialization Sequence Completed'
PAGES = ('/ranges', '/certificates', '/profile', '/2fa', '/settings', '/ov/config', '/ov/clientconfig', '/easyrsa/config', '/dangerzone',
         '/monitor', '/auditlog', '/logs', '/api-docs', '/api/docs/index.html')


def docker(*args, check=False):
    result = subprocess.run(('docker', *args), capture_output=True, text=True, timeout=300)
    if check and result.returncode:
        raise RuntimeError(f'docker {args[0]}: {result.stderr}')
    return result


def logs(name, *options):
    result = docker('logs', *options, name)
    return result.stdout + result.stderr


def wait(condition, seconds):
    end = time.time() + seconds
    while time.time() < end:
        if condition():
            return True
        time.sleep(1)
    return False


def alerts(body):
    return re.findall(rb'alert-\w+', body)


class Forms(HTMLParser):
    """Collects the forms of a page with the values a browser would send."""

    def __init__(self, page):
        super().__init__()
        self.forms, self.form, self.select, self.textarea = [], None, None, None
        self.feed(page.decode())

    def handle_starttag(self, tag, attrs):
        attrs = dict(attrs)
        name = attrs.get('name')
        if tag == 'form':
            self.form = {}
            self.forms.append(self.form)
        if self.form is None:
            return
        if tag == 'input' and name and (attrs.get('type') not in ('checkbox', 'radio') or 'checked' in attrs):
            self.form[name] = attrs.get('value') or ''
        elif tag == 'select':
            self.select = name
        elif tag == 'option' and self.select and ('selected' in attrs or self.select not in self.form):
            self.form[self.select] = attrs.get('value') or ''
        elif tag == 'textarea' and name:
            self.textarea = name
            self.form[name] = ''

    def handle_endtag(self, tag):
        if tag in ('form', 'select', 'textarea'):
            setattr(self, tag, None)

    def handle_data(self, data):
        if self.form is not None and self.textarea:
            self.form[self.textarea] += data

    def having(self, field):
        return next(form for form in self.forms if field in form)


def totp(key, steps=0):
    """The code of an authenticator app, now or some steps of 30 seconds later."""
    digest = hmac.digest(base64.b32decode(key), struct.pack('>Q', int(time.time()) // 30 + steps), 'sha1')
    offset = digest[-1] & 15
    return f'{(struct.unpack_from(">I", digest, offset)[0] & 0x7fffffff) % 1000000:06}'


class Browser:
    """A session in the UI. Sends the token of the last page with every POST."""

    def __init__(self, user=None):
        self.opener = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))
        self.token = self.url = ''
        self.status = 0
        if user:
            self.open('/login')
            self.open('/login', {'login': user, 'password': PASSWORD})

    def open(self, path, data=None):
        if data is not None:
            data = urllib.parse.urlencode({**data, '_xsrf': self.token}).encode()
        try:
            response = self.opener.open(URL + urllib.parse.quote(path, safe='/?=&%'), data, timeout=120)
        except urllib.error.HTTPError as error:
            response = error
        body = response.read()
        self.status, self.url = response.status, response.geturl()
        token = re.search(rb'name="_xsrf" value="([0-9a-f]+)"', body)
        if token:
            self.token = token[1].decode()
        return body


class Stack:
    def __init__(self, work, server_repo):
        self.work, self.repo = Path(work).resolve(), Path(server_repo).resolve()
        self.ui_image, self.server_image = os.environ['UI_IMAGE'], os.environ['SERVER_IMAGE']
        self.failed = 0
        self.admin = None

    def check(self, name, passed, info=''):
        print(f'PASS {name}' if passed else f'FAIL {name}  [{str(info)[:300]}]', flush=True)
        self.failed += not passed

    # --- containers ---

    def cleanup(self):
        docker('rm', '-f', SERVER, UI, CLIENT, SIGNER, GATE, HOME, DEVICE, GUEST, *(f'{CLIENT}-{i}' for i in range(5)))
        docker('network', 'rm', NETWORK, HOME, ZONE)
        if self.work.is_dir():  # the files belong to the users of the containers
            docker('run', '--rm', '-v', f'{self.work}:/work', '--entrypoint', 'find', self.ui_image,
                   '/work', '-mindepth', '1', '-delete')

    def prepare(self):
        for name in ('pki', 'clients', 'config', 'staticclients', 'log', 'run', 'db', 'profiles'):
            (self.work / name).mkdir(parents=True, exist_ok=True)
        shutil.copy(self.repo / 'server.conf', self.work)
        shutil.copy(self.repo / 'config/client.conf', self.work / 'config')
        variables = (self.repo / 'config/easy-rsa.vars').read_text()
        (self.work / 'config/easy-rsa.vars').write_text(variables.replace('4096', '2048'))  # faster DH parameters
        (self.work / 'fw-rules.sh').touch()
        docker('network', 'create', NETWORK, check=True)

    def mounts(self, *extra):
        shared = [(name, f'/etc/openvpn/{name}')
                  for name in ('pki', 'clients', 'config', 'staticclients', 'server.conf', 'run')]
        return [arg for source, target in (*shared, *extra) for arg in ('-v', f'{self.work}/{source}:{target}')]

    def server_ready(self):
        return docker('exec', SERVER, 'sh', '-c',
                      'test -S /etc/openvpn/run/mi.sock && pgrep openvpn').returncode == 0

    @staticmethod
    def ui_ready():
        try:
            return urllib.request.urlopen(URL + '/login', timeout=3).status == 200
        except OSError:
            return False

    def start(self):
        docker('run', '-d', '--name', SERVER, '--network', NETWORK, '--restart', 'always',
               '--cap-add', 'NET_ADMIN', '--device', '/dev/net/tun', '--sysctl', 'net.ipv4.ip_forward=1',
               '-e', 'TRUST_SUB=10.0.70.0/24', '-e', 'GUEST_SUB=10.0.71.0/24', '-e', f'HOME_SUB={HOME_SUB}',
               *self.mounts(('log', '/var/log/openvpn'), ('fw-rules.sh', '/opt/app/fw-rules.sh:ro')),
               self.server_image, check=True)
        self.check('server starts with a new PKI', wait(self.server_ready, 240), logs(SERVER, '--tail', '15'))
        self.start_ui()

    def start_ui(self, *extra):
        docker('rm', '-f', UI)
        docker('run', '-d', '--name', UI, '--network', NETWORK, '--restart', 'always', '-p', '127.0.0.1:18080:8080',
               '-e', 'OPENVPN_ADMIN_USERNAME=admin', '-e', f'OPENVPN_ADMIN_PASSWORD={PASSWORD}',
               '-e', 'TRUST_SUB=10.0.70.0/24', '-e', 'GUEST_SUB=10.0.71.0/24',
               *self.mounts(('log', '/etc/openvpn/log:ro'), ('log', '/var/log/openvpn:ro'),
                            ('db', '/opt/openvpn-ui/db'), ('pki', '/usr/share/easy-rsa/pki')),
               *extra, self.ui_image, check=True)
        self.check('UI answers', wait(self.ui_ready, 40), logs(UI, '--tail', '15'))

    def start_client(self, profile, name=CLIENT):
        docker('rm', '-f', name)
        docker('run', '-d', '--name', name, '--network', NETWORK, '--cap-add', 'NET_ADMIN',
               '--device', '/dev/net/tun', '-v', f'{profile}:/client.ovpn:ro', '--entrypoint', 'openvpn',
               self.server_image, '--config', '/client.ovpn', '--connect-retry-max', '2', '--connect-timeout', '8',
               check=True)

    def connects(self, profile, *command, name=CLIENT):
        """Starts a VPN client and returns whether it connects, and the output of the command in it or the end of its log."""
        self.start_client(profile, name)
        connected = wait(lambda: CONNECTED in logs(name), 20)
        log = docker('exec', name, *command).stdout if connected and command else logs(name)[-600:]
        docker('rm', '-f', name)
        return connected, log

    def refused(self, *profiles):
        with ThreadPoolExecutor() as pool:
            results = list(pool.map(lambda p: self.connects(p[1], name=f'{CLIENT}-{p[0]}'), enumerate(profiles)))
        return not any(connected for connected, _ in results), [log[-150:] for _, log in results]

    # --- actions in the UI ---

    def create_certificate(self, name, address=''):
        form = Forms(self.admin.open('/certificates')).having('Name')
        form.update(Name=name, staticip='other' if address else '', otherip=address, passphrase='', TFAName=name, TFAIssuer='Test')
        return self.admin.open('/certificates', form)

    def certificate_action(self, action, name):
        page = self.admin.open('/certificates').decode()
        path = re.search(rf'action="(/certificates/{action}/{name}/[^"]+)"', page)
        return self.admin.open(path[1], {}) if path else b'no form'

    def revoke(self, name, directory='issued'):
        """After a renewal there are two certificates: "issued" and "renewed/issued"."""
        serial = docker('exec', UI, 'openssl', 'x509', '-noout', '-serial', '-in', f'/etc/openvpn/pki/{directory}/{name}.crt').stdout.strip()[7:]
        return self.admin.open(f'/certificates/revoke/{name}/{serial}/{name}', {})

    def profile(self, name, browser=None):
        body = (browser or self.admin).open(f'/certificates/{name}').decode(errors='replace')
        path = self.work / 'profiles' / f'{name}.ovpn'
        path.write_text(re.sub(r'(?m)^remote .*', f'remote {SERVER} 1194', body))
        return path

    def create_user(self, name):
        self.admin.open('/profile/create', dict(NewLogin=name, NewName=name, NewEmail=f'{name}@example.org',
                                                NewPassword=PASSWORD, NewRepassword=PASSWORD))
        return self.user_id(name)

    def user_id(self, name):
        found = re.search(rf'/profile/edit/(\d+)"(?:(?!/profile/edit/).)*?{name}@example\.org',
                          self.admin.open('/profile').decode(), re.S)
        return found and found[1]

    # --- checks ---

    def check_pages(self):
        self.admin = Browser('admin')
        self.check('admin logs in', self.admin.url.endswith('/'), self.admin.url)
        self.check('start page shows the OpenVPN version', re.search(rb'OpenVPN 2\.\d', self.admin.open('/')))
        version = docker('exec', SERVER, 'cat', '/opt/app/version').stdout.strip() or 'unknown'  # since 0.6.5
        shown = re.search(r'Server image version:</span>\s*<span[^>]*>([^<]*)<', self.admin.open('/').decode())
        self.check('start page shows the version of the server image', shown and shown[1] == version, (shown, version))
        for path in PAGES:
            body = self.admin.open(path)
            self.check(f'page {path}', self.admin.status == 200 and self.admin.url.endswith(path)
                       and b'template:' not in body, (self.admin.status, self.admin.url))
        self.check('log page has lines', CONNECTED.encode() in self.admin.open('/logs'))

    def check_login_limit(self):
        guest, statuses = Browser(), []
        for number in range(6):  # the last one with another forged address
            guest.opener.addheaders = [('X-Forwarded-For', f'192.0.2.{number}')]
            guest.open('/login')
            guest.open('/login', {'login': 'guess', 'password': 'wrong'})
            statuses.append(guest.status)
        self.check('login is locked after five failures', statuses == [200] * 4 + [429] * 2, statuses)
        self.check('other logins are not locked', Browser('admin').url.endswith('/'))
        self.check('audit log shows the lock', b'login.locked' in self.admin.open('/auditlog'))
        guest.open('/login')
        guest.open('/login', {'login': 'admin', 'password': PASSWORD})
        self.check('audit log has no forged address',
                   guest.url.endswith('/') and b'192.0.2.' not in self.admin.open('/auditlog'), guest.url)

    def check_second_factor(self):
        self.create_user('u-2fa')
        user = Browser('u-2fa')
        found = re.search(rb'id="totp-key"[^>]*>([A-Z2-7]+)<', user.open('/2fa'))
        if not found:
            return self.check('2FA page shows a key', False, user.url)
        key = found[1]
        body = user.open('/2fa/enable', {'method': 'app', 'code': totp(key)})
        self.check('2FA is on', body.count(b'class="recovery-code"') == 10, alerts(body))
        self.check('recovery codes are shown once', b'class="recovery-code"' not in user.open('/2fa'))
        files = docker('exec', UI, 'sh', '-c', 'stat -c "%a %U" /opt/openvpn-ui/db/2fa.key').stdout.strip()
        self.check('only the web user reads the key file', files == '600 openvpn-ui', files)

        user = Browser('u-2fa')
        waiting = user.url
        user.open('/profile')
        self.check('password alone does not log in', waiting.endswith('/login/code') and user.url.endswith('/login'),
                   (waiting, user.url))
        user.open('/login/code')
        user.open('/login/code', {'code': totp(key, 1)})  # the code of the setup must not work again
        self.check('code logs in', user.url.endswith(':18080/'), user.url)

        command = ('exec', '-u', 'openvpn-ui', '-w', '/opt/openvpn-ui', UI, './openvpn-ui', '-reset-2fa')
        result = docker(*command, 'nobody-here')
        self.check('reset of an unknown user fails', result.returncode == 1, result.stdout[-200:])
        result = docker(*command, 'u-2fa')
        self.check('command resets 2FA', result.returncode == 0 and Browser('u-2fa').url.endswith(':18080/'),
                   result.stdout[-200:])

    def check_access(self):
        for name in ('alice', 'bob', 'bob2'):
            body = self.create_certificate(name)
            self.check(f'create certificate {name}', b'alert-success' in body, alerts(body))
        owner_id, other_id = self.create_user('u-alice'), self.create_user('u-other')
        self.check('users created', owner_id and other_id)
        body = self.admin.open('/profile/cert/assign', {'userID': owner_id, 'certName': 'alice'})
        self.check('assign certificate', b'alert-success' in body, alerts(body))

        owner, other = Browser('u-alice'), Browser('u-other')
        body = owner.open('/displayimage/alice')
        self.check('owner gets the QR code', owner.status == 200 and body.startswith(b'\x89PNG'), owner.status)
        body = other.open('/displayimage/alice')
        self.check('other user gets no QR code', other.status == 403 and b'PNG' not in body, other.status)
        other.open('/certificates/alice')
        self.check('other user gets no profile', other.status == 403, other.status)
        self.check('client connects', *self.connects(self.profile('alice', owner)))

        self.admin.open(f'/profile/delete/{owner_id}', {})
        owner.open('/profile')
        self.check('session of the deleted user ends', owner.url.endswith('/login'), owner.url)
        next_id = self.create_user('u-next')
        self.check('new user has a new ID', next_id and next_id != owner_id, (owner_id, next_id))
        owner.open('/profile')
        self.check('old session does not become the new user', owner.url.endswith('/login'), owner.url)
        new = Browser('u-next')
        new.open('/certificates/alice')
        self.check('new user does not get the certificate', new.status == 403, new.status)

    def client_route(self):
        return docker('exec', CLIENT, 'ip', 'route', 'get', '203.0.113.1').stdout

    def check_addresses(self):
        page = self.admin.open('/ranges')
        self.check('rights of the networks', b'Full access' in page and b'Guests: internet' in page)
        body = self.admin.open('/ranges', dict(name='Guests', first='10.0.71.10', last='10.0.71.19', description=''))
        self.check('create a range', b'alert-success' in body and b'10.0.71.10' in body, alerts(body))
        self.check('free addresses of the range are offered', b'<option value="10.0.71.10"' in self.admin.open('/certificates'))
        self.create_certificate('ranged', '10.0.71.10')
        body = self.create_certificate('twin', '10.0.71.10')
        self.check('address is not given out twice', b'alert-danger' in body and b'/certificates/twin"' not in body, alerts(body))

        self.start_client(self.profile('ranged'))
        self.check('client has the address of the range', wait(lambda: 'src 10.0.71.10' in self.client_route(), 20), self.client_route())
        path = '/certificates/address/ranged'
        self.admin.open(path)
        body = self.admin.open(path, {'staticip': '10.0.71.11', 'otherip': '', 'disconnect': '1'})
        self.check('change the address', b'alert-success' in body, alerts(body))
        self.check('client is back with the new address in the tunnel',
                   wait(lambda: 'dev tun0 src 10.0.71.11' in self.client_route(), 15), self.client_route())
        docker('rm', '-f', CLIENT)
        # The server keeps the session of a vanished client for minutes, or for seconds after this
        self.admin.open(path, {'staticip': '10.0.71.12', 'otherip': '', 'disconnect': '1'})
        free = b'<option value="10.0.71.12"'
        taken = free not in self.admin.open('/certificates')
        self.certificate_action('revoke', 'ranged')
        self.certificate_action('burn', 'ranged')
        self.check('a removed certificate frees its address', taken and free in self.admin.open('/certificates'))
        self.check('an ended session frees its address',
                   wait(lambda: b'<option value="10.0.71.11"' in self.admin.open('/certificates'), 15))

    # --- access rights ---

    @staticmethod
    def listen(container, port, answer):
        docker('exec', '-d', container, 'nc', '-lk', '-p', str(port), '-e', *answer, check=True)

    def start_rights(self):
        """Connects the server to the home network and starts both clients. A restart of the server removes its routes."""
        docker('exec', SERVER, 'ip', 'route', 'replace', INTERNET, 'via', HOME_HOST, check=True)
        self.listen(SERVER, 53, ['echo', 'dns'])
        self.listen(SERVER, 81, ['echo', 'admin'])
        for name in ('device', 'visitor'):
            self.start_client(self.work / 'profiles' / f'{name}.ovpn', {'device': DEVICE, 'visitor': GUEST}[name])
        connected = all([wait(lambda: CONNECTED in logs(name), 25) for name in (DEVICE, GUEST)])
        self.listen(DEVICE, 80, ['echo', 'client'])
        self.listen(GUEST, 80, ['echo', 'client'])
        return connected

    @staticmethod
    def reaches(client, address, port):
        return docker('exec', client, 'timeout', '2', 'bash', '-c', f'</dev/tcp/{address}/{port}').returncode == 0

    def rights(self):
        """What device and guest reach: home network, internet, the other client, DNS and another port of the server."""
        probes = [(client, *target) for client, other in ((DEVICE, '10.0.71.15'), (GUEST, '10.0.70.50'))
                  for target in ((HOME_HOST, 80), (INTERNET, 80), (other, 80), ('10.0.70.1', 53), ('10.0.70.1', 81))]
        with ThreadPoolExecutor(len(probes)) as pool:
            found = ''.join('y' if ok else 'n' for ok in pool.map(lambda probe: self.reaches(*probe), probes))
        return found[:5], found[5:]

    @staticmethod
    def connections():
        return docker('exec', SERVER, 'grep', '-c', 'Peer Connection Initiated', '/var/log/openvpn/openvpn.log').stdout.strip()

    def save_range(self, name, first, last, access):
        page = self.admin.open('/ranges').decode()
        found = re.search(rf'>{name}</th>.*?edit=(\d+)', page, re.S)
        return self.admin.open('/ranges', dict(id=found[1] if found else '', name=name, first=first, last=last, description='', access=access))

    def check_rights(self):
        docker('network', 'create', '--subnet', HOME_SUB, HOME, check=True)
        docker('network', 'connect', '--ip', HOME_GATEWAY, HOME, SERVER, check=True)
        docker('run', '-d', '--name', HOME, '--network', HOME, '--ip', HOME_HOST, '--cap-add', 'NET_ADMIN', '--entrypoint', 'sh',
               self.server_image, '-c', f'ip addr add {INTERNET}/32 dev eth0 && ip route add 10.0.70.0/23 via {HOME_GATEWAY} && '
               'nc -lk -p 80 -e echo home & nc -lk -p 81 -e cat & sleep 600', check=True)
        for name, address in (('device', '10.0.70.50'), ('visitor', '10.0.71.15')):
            self.create_certificate(name, address)
            self.profile(name)
        self.check('clients for the access rights connect', self.start_rights(), logs(DEVICE, '--tail', '5'))
        found = self.rights()
        self.check('without restrictions the rights of the networks apply', found == ('yyyyy', 'nyyyy'), found)

        # The device keeps a connection to the internet open and notes each answer
        docker('exec', '-d', DEVICE, 'bash', '-c', f'exec 3<>/dev/tcp/{INTERNET}/81; while sleep 1; do echo x >&3; '
               'read -t 1 -u 3 answer && date +%s >> /tmp/answers; done')
        time.sleep(3)
        before = self.connections()
        for name, first, last, access in (('Devices', '10.0.70.50', '10.0.70.59', 'home'), ('Guests', '10.0.71.10', '10.0.71.19', 'internet')):
            body = self.save_range(name, first, last, access)
            active = re.search(rf'>{name}</th>.*?bg-success">active<', body.decode(), re.S)
            self.check(f'server confirms the rights of {name}', b'alert-success' in body and active, alerts(body))
        changed = time.time()
        found = self.rights()
        self.check('rights apply to both clients', found == ('ynnyy', 'nynyn'), found)
        time.sleep(3)
        self.check('changed rights disconnect nobody', self.connections() == before, (before, self.connections()))
        answers = docker('exec', DEVICE, 'cat', '/tmp/answers').stdout.split()
        self.check('an open connection ends', answers and int(answers[-1]) <= changed + 1, (changed, answers[-3:]))

        docker('restart', SERVER, check=True)
        self.check('server is back', wait(self.server_ready, 40), logs(SERVER, '--tail', '8'))
        self.check('clients are back', self.start_rights(), logs(DEVICE, '--tail', '5'))
        found = self.rights()
        self.check('rights apply after a restart', found == ('ynnyy', 'nynyn'), found)
        self.save_range('Devices', '10.0.70.50', '10.0.70.59', 'full')
        found = self.rights()
        self.check('restrictions of one range can be removed', found == ('yyyyy', 'nynyn'), found)
        docker('rm', '-f', DEVICE, GUEST, HOME)

    def check_guest_network(self):
        self.create_certificate('guest', '10.0.71.33')
        connected, route = self.connects(self.profile('guest'), 'ip', 'route', 'get', '203.0.113.1')
        self.check('traffic of a guest uses the tunnel', connected and 'dev tun0 src 10.0.71.33' in route, route)

    def check_revocation(self):
        body = self.certificate_action('renew', 'alice')
        self.check('renew', b'alert-success' in body, alerts(body))
        self.check('renewed client connects', *self.connects(self.profile('alice')))
        bob = self.profile('bob')
        self.check('bob connects before revocation', *self.connects(bob))
        body = self.certificate_action('revoke', 'bob')
        self.check('revoke', b'alert-success' in body, alerts(body))
        connected, log = self.connects(bob)
        self.check('revoked client is rejected', not connected, log)
        body = self.certificate_action('burn', 'bob')
        self.check('remove', b'alert-success' in body, alerts(body))
        secrets = docker('exec', UI, 'cat', '/etc/openvpn/clients/oath.secrets').stdout.split()
        names = [line.split(':')[0] for line in secrets]
        self.check('only the 2FA secret of bob is gone', names == ['alice', 'bob2'], names)
        connected, log = self.connects(bob)
        self.check('revoked client is rejected after removal', not connected, log)
        body = self.admin.open('/certificates/revoke/bob2/FFFF/bob2', {})
        self.check('failed revocation is reported', b'alert-danger' in body, alerts(body))

    def check_expired_crl(self):
        """bob is revoked and removed. Earlier versions also deleted his lines from index.txt."""
        docker('exec', UI, 'sh', '-c', r"""set -e; cd /etc/openvpn/pki; c=$(mktemp); n=$(mktemp)
            printf '[ca]\ndefault_ca=o\n[o]\ndatabase=index.txt\ncertificate=ca.crt\n' > $c
            printf 'private_key=private/ca.key\ndefault_md=sha256\ncrl_extensions=e\n[e]\nauthorityKeyIdentifier=keyid\n' >> $c
            openssl ca -config $c -gencrl -crl_lastupdate 20250101000000Z -crl_nextupdate 20250630000000Z -out $n
            cat $n > crl.pem; sed -i '/CN=bob\//d' index.txt""", check=True)
        profiles = [self.profile('alice'), self.work / 'profiles/bob.ovpn']  # bob can no longer be downloaded
        connected, log = self.connects(profiles[0])
        self.check('an expired revocation list blocks every client', not connected, log)
        self.check('start page warns about it', b'revocation list has expired' in self.admin.open('/'))
        docker('restart', UI, check=True)
        self.check('UI is back', wait(self.ui_ready, 40), logs(UI, '--tail', '15'))
        self.admin = Browser('admin')
        self.check('UI renews the list', wait(lambda: b'revocation list' not in self.admin.open('/'), 10), logs(UI, '--tail', '8'))
        self.check('client connects again', *self.connects(profiles[0]))
        connected, log = self.connects(profiles[1])
        self.check('revoked client stays revoked', not connected, log)

    def as_root(self, command):
        return docker('run', '--rm', '-u', '0', '-v', f'{self.work}:/work', '-w', '/work', '--entrypoint', 'sh',
                      self.ui_image, '-ec', command, check=True).stdout

    def start_signer(self):
        docker('restart', UI)  # lets the signer read files that easyrsa has created since the last start
        self.check('UI is back', wait(self.ui_ready, 40), logs(UI, '--tail', '15'))
        self.as_root('install -d -o 61196 -g 61195 -m 700 ca; install -d -o 61196 -g 61195 -m 750 signer; mkdir -p safe')
        result = docker('run', '--rm', *SIGNER_LIMITS, '-v', f'{self.work}/ca:/ca', '-v', f'{self.work}/pki:/import:ro',
                        self.ui_image, 'import', '/import')
        self.check('signer takes over the authority', result.returncode == 0, result.stderr)
        self.use_socket()

    def run_signer(self, directory):
        docker('rm', '-f', SIGNER)
        docker('run', '-d', '--name', SIGNER, *SIGNER_LIMITS, '-v', f'{directory}/ca:/ca',
               '-v', f'{directory}/signer:/run/signer', self.ui_image, check=True)
        networks = docker('exec', SIGNER, 'ls', '/sys/class/net').stdout.split()
        self.check('signer has no network', networks == ['lo'], networks)

    def use_socket(self):
        self.run_signer(self.work)
        self.start_ui('-e', 'SIGNER_SOCKET=/run/signer/signer.sock', '-v', f'{self.work}/signer:/run/signer')
        self.admin = Browser('admin')

    def run_gate(self, pin):
        docker('rm', '-f', GATE)
        docker('run', '-d', '--name', GATE, *GATE_LIMITS, '--network', ZONE, '--ip', GATE_HOST, '-e', f'GATE_CLIENT_PIN={pin}',
               '-v', f'{self.work}/zone/gate:/gate', '-v', f'{self.work}/zone/signer:/run/signer:ro', self.ui_image, 'gate', check=True)
        healthy = wait(lambda: docker('exec', GATE, 'openvpn-signer', 'gate', 'status').returncode == 0, 10)
        self.check('gate reaches the signer', healthy, logs(GATE))

    def use_gate(self, pin):
        self.start_ui('-e', f'SIGNER_ADDRESS={GATE_HOST}:8443', '-e', f'SIGNER_PIN={pin}')
        docker('network', 'connect', ZONE, UI, check=True)
        self.admin = Browser('admin')

    def own_fingerprint(self):
        found = re.search(r'data-clipboard-text="(sha256:[0-9a-f]{64})"', self.admin.open('/').decode())
        return found and found[1]

    def prepare_zone(self):
        """The signer moves to another machine, here to the directory and network "zone". Returns the fingerprint of the gate."""
        docker('rm', '-f', SIGNER)
        docker('network', 'create', '--subnet', ZONE_SUB, ZONE, check=True)
        self.as_root('mkdir -p zone; mv ca zone/; install -d -o 61196 -g 61195 -m 750 zone/signer; install -d -o 61197 -g 61195 -m 700 zone/gate')
        return docker('run', '--rm', *GATE_LIMITS, '-v', f'{self.work}/zone/gate:/gate', self.ui_image, 'gate', 'fingerprint').stdout.strip()

    def check_gate(self, alice, revoked):
        """To another machine and back."""
        gate = self.prepare_zone()
        self.check('gate shows its fingerprint', re.fullmatch('sha256:[0-9a-f]{64}', gate), gate)
        result = docker('run', '--rm', *GATE_LIMITS, '-v', f'{self.work}/zone/gate:/gate', self.ui_image, 'gate')
        self.check('gate does not start without a fingerprint', result.returncode == 1 and gate in result.stderr, result.stderr)

        self.use_gate('')
        own = self.own_fingerprint()
        self.check('start page asks for the fingerprint and shows its own', own and b'SIGNER_PIN needs' in self.admin.open('/'))
        body = self.create_certificate('frida')
        self.check('with a wrong setting, nothing is signed', b'cannot use the signer' in body, alerts(body))
        self.run_signer(self.work / 'zone')
        self.run_gate(gate)  # any other than the one of the UI
        self.use_gate(gate)
        self.check('gate refuses an unknown UI', b'does not know this OpenVPN UI' in self.admin.open('/'))
        self.run_gate(own)
        page = self.admin.open('/')
        self.check('start page names the other machine', b'on another machine' in page and b'alert-danger' not in page, alerts(page))
        found = docker('exec', GATE, 'sh', '-c', 'find / -name "ca.key" -not -path "/proc/*" 2>/dev/null; ls /ca').stdout
        self.check('gate has no CA key', not found, found)

        body = self.create_certificate('frida')
        self.check('certificate over the network', b'alert-success' in body, alerts(body))
        former = self.profile('frida').rename(self.work / 'profiles/frida-former.ovpn')
        body = self.certificate_action('renew', 'frida')
        self.check('renewal over the network', b'alert-success' in body, alerts(body))
        frida = self.profile('frida')
        body = self.revoke('frida', 'renewed/issued')
        self.check('revocation of the former certificate over the network', b'alert-success' in body, alerts(body))
        self.check('only the former one is refused', *self.refused(former))
        self.check('the renewed one connects', *self.connects(frida))
        body = self.revoke('frida')
        self.check('revocation over the network', b'alert-success' in body, alerts(body))
        revoked = (*revoked, frida, former)
        self.check('revoked clients are refused, also from before the move', *self.refused(*revoked))

        docker('stop', GATE, check=True)
        body = self.create_certificate('greta')
        self.check('without the gate, nothing is created', b'on the other machine does not answer' in self.admin.open('/')
                   and b'alert-danger' in body, alerts(body))
        self.check('clients connect without the gate', *self.connects(alice))
        docker('start', GATE, check=True)
        self.check('gate is back', wait(lambda: b'alert-danger' not in self.admin.open('/'), 10))
        self.check_zone(alice)

        docker('rm', '-f', SIGNER, GATE)
        self.as_root('mv zone/ca .')
        self.use_socket()
        page = self.admin.open('/')
        self.check('back to the socket', b'in the container of the signer' in page and b'alert-danger' not in page, alerts(page))
        return revoked

    def check_zone(self, profile):
        """VPN clients can look like the VPN host. The rule is the one of the README."""
        docker('network', 'connect', ZONE, SERVER, check=True)
        docker('exec', SERVER, 'iptables', '-t', 'nat', '-A', 'POSTROUTING', '-d', ZONE_SUB, '-j', 'MASQUERADE', check=True)
        self.start_client(profile)
        self.check('client for the zone connects', wait(lambda: CONNECTED in logs(CLIENT), 20), logs(CLIENT, '--tail', '5'))
        before = self.reaches(CLIENT, GATE_HOST, 8443)
        rule = re.search(r'iptables -I FORWARD -i tun0 -d 10\.0\.50\.10 -j DROP', (ROOT / 'README.md').read_text())
        docker('exec', SERVER, 'sh', '-c', rule[0].replace('10.0.50.10', GATE_HOST), check=True)
        self.check('the documented rule keeps VPN clients away from the gate', before and not self.reaches(CLIENT, GATE_HOST, 8443), before)
        docker('rm', '-f', CLIENT)
        docker('network', 'disconnect', ZONE, SERVER, check=True)

    def check_signer(self):
        self.start_signer()
        self.check('start page warns about the copy of the key', b'is still in the PKI' in self.admin.open('/'))
        self.as_root('mv pki/private/ca.key safe/')
        page = self.admin.open('/')
        self.check('start page names the signer', b'in the container of the signer' in page and b'is still in the PKI' not in page
                   and b'signer does not answer' not in page)
        found = docker('exec', UI, 'sh', '-c', 'find / -name ca.key -not -path "/proc/*" 2>/dev/null').stdout
        self.check('UI cannot find the key', not found, found)

        alice, bob = self.profile('alice'), self.work / 'profiles/bob.ovpn'
        self.check('former client connects with a signer', *self.connects(alice))
        body = self.create_certificate('dora')
        self.check('signer issues a certificate', b'alert-success' in body, alerts(body))
        former = self.profile('dora').rename(self.work / 'profiles/dora-former.ovpn')
        self.check('new client connects', *self.connects(former))
        body = self.certificate_action('renew', 'dora')
        self.check('signer renews', b'alert-success' in body, alerts(body))
        dora = self.profile('dora')
        self.check('new certificate differs', dora.read_text() != former.read_text())
        self.check('client renewed by the signer connects', *self.connects(dora))
        body = self.revoke('dora')
        self.check('signer revokes', b'alert-success' in body, alerts(body))
        self.check('revoked clients are refused, also from before the signer', *self.refused(dora, former, bob))
        body = self.admin.open('/pki/delete/remove_pki', {})
        self.check('the PKI cannot be removed', b'alert-danger' in body and (self.work / 'pki/ca.crt').exists(), alerts(body))

        docker('stop', SIGNER, check=True)
        body = self.create_certificate('emil')
        self.check('without the signer, nothing is created', b'signer does not answer' in body
                   and b'/certificates/revoke/emil/' not in self.admin.open('/certificates'), alerts(body))
        left = self.as_root('find pki clients staticclients -name "emil*"')
        self.check('nothing is left behind', not left, left)
        self.check('clients connect without the signer', *self.connects(alice))
        docker('start', SIGNER, check=True)
        body = self.create_certificate('emil')
        self.check('the name can be used again', b'alert-success' in body, alerts(body))

        revoked = self.check_gate(alice, (dora, former, bob))

        # The way back
        self.as_root('mv safe/ca.key pki/private/')
        docker('rm', '-f', SIGNER)
        self.start_ui()
        self.admin = Browser('admin')
        body = self.admin.open('/pki/init/gen_crl', {})
        self.check('easyrsa writes a list again', b'alert-success' in body, alerts(body))
        self.check('revocations of the signer stay', *self.refused(*revoked))
        self.check('certificates of the signer stay valid', *self.connects(self.profile('emil')))
        body = self.certificate_action('revoke', 'emil')
        self.check('easyrsa revokes a certificate of the signer', b'alert-success' in body, alerts(body))

    def check_server_config(self):
        body = self.admin.open('/ov/config', Forms(self.admin.open('/ov/config')).having('Port'))
        self.check('save server config', b'alert-success' in body, alerts(body))
        time.sleep(3)  # the UI stops the server, then Docker starts it again
        self.check('server accepts the config of the UI', wait(self.server_ready, 40), logs(SERVER, '--tail', '8'))
        self.check('client connects after saving', *self.connects(self.profile('alice')))

    def check_process(self):
        leak = re.search(r'panic|goroutine|\$2[aby]\$|\$s2\$|\$argon|' + re.escape(PASSWORD), logs(UI))
        self.check('no secrets or panics in the UI log', not leak, 'a pattern matched, see the container log')
        users = docker('exec', UI, 'sh', '-c', "ps -o user,args | grep '[.]/openvpn-ui$'").stdout.split('\n')[:-1]
        self.check('web process is unprivileged', users and not any(line.startswith('root') for line in users), users)

    def run(self):
        try:
            self.cleanup()
            self.prepare()
            self.start()
            self.check_pages()
            self.check_login_limit()
            self.check_second_factor()
            self.check_access()
            self.check_revocation()
            self.check_expired_crl()
            self.check_signer()
            self.check_guest_network()
            self.check_addresses()
            self.check_rights()
            self.check_server_config()
            self.check_process()
        except Exception as error:  # a stopped test is a failed test
            self.check('test runs to the end', False, repr(error))
        finally:
            self.cleanup()
        print('FAILS', self.failed)
        return bool(self.failed)


if __name__ == '__main__':
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    sys.exit(Stack(*sys.argv[1:]).run())
