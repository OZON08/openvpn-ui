import http.cookiejar, os, re, shutil, subprocess, sys, time, urllib.error, urllib.parse, urllib.request
from html.parser import HTMLParser
D=sys.argv[1]; SRV=sys.argv[2]; UI=os.environ['UI_IMAGE']
NET='relstack'; URL='http://127.0.0.1:18080'; PW='Stack-Test-Passw0rd'
fails=0
def sh(*a,check=False,t=120):
    r=subprocess.run(a,capture_output=True,text=True,timeout=t)
    if check and r.returncode: sys.exit(f'{a}: {r.stderr}')
    return r
def ok(name,cond,info=''):
    global fails
    print(('PASS ' if cond else 'FAIL ')+name+('' if cond else f'  [{str(info)[:300]}]'),flush=True); fails+=not cond
def wait(f,t):
    e=time.time()+t
    while time.time()<e:
        if f(): return True
        time.sleep(1)
    return False
def cleanup():
    sh('docker','rm','-f','rel-ovpn','rel-ui','rel-client'); sh('docker','network','rm',NET)
    if os.path.isdir(D): sh('docker','run','--rm','-v',f'{D}:/d','--entrypoint','sh',UI,'-c','rm -rf /d/* /d/.[a-z]*')
class Forms(HTMLParser):
    def __init__(s,html): super().__init__(); s.forms=[]; s.f=None; s.sel=None; s.ta=None; s.feed(html)
    def handle_starttag(s,t,a):
        a=dict(a)
        if t=='form': s.f={'action':a.get('action',''),'f':{}}; s.forms.append(s.f)
        if s.f is None: return
        if t=='input' and a.get('name'):
            if a.get('type') in('checkbox','radio') and 'checked' not in a: return
            s.f['f'][a['name']]=a.get('value') or ''
        if t=='select': s.sel=a.get('name')
        if t=='option' and s.sel and ('selected' in a or s.sel not in s.f['f']): s.f['f'][s.sel]=a.get('value') or ''
        if t=='textarea' and a.get('name'): s.ta=a['name']; s.f['f'][s.ta]=''
    def handle_endtag(s,t):
        if t=='form': s.f=None
        if t=='select': s.sel=None
        if t=='textarea': s.ta=None
    def handle_data(s,d):
        if s.f and s.ta: s.f['f'][s.ta]+=d
class B:
    def __init__(s): s.j=http.cookiejar.CookieJar(); s.o=urllib.request.build_opener(urllib.request.HTTPCookieProcessor(s.j)); s.tok=''
    def req(s,p,data=None):
        if data is not None: data=urllib.parse.urlencode({**data,'_xsrf':s.tok}).encode()
        try: r=s.o.open(URL+urllib.parse.quote(p,safe='/?=&%'),data,timeout=120)
        except urllib.error.HTTPError as e: r=e
        b=r.read(); m=re.search(rb'name="_xsrf" value="([0-9a-f]+)"',b)
        if m: s.tok=m[1].decode()
        return r.status,b,r.geturl()
    def login(s,u,p=PW): s.req('/login'); return s.req('/login',{'login':u,'password':p})
def tun(profile,name='rel-client'):
    sh('docker','rm','-f',name)
    sh('docker','run','-d','--name',name,'--network',NET,'--cap-add','NET_ADMIN','--device','/dev/net/tun','-v',f'{profile}:/c.ovpn:ro','--entrypoint','openvpn',SRV_IMG,'--config','/c.ovpn','--connect-retry-max','2','--connect-timeout','8',check=True)
    def up(): return 'Initialization Sequence Completed' in sh('docker','logs',name).stdout
    r=wait(up,20); log=sh('docker','logs',name).stdout[-600:]; sh('docker','rm','-f',name); return r,log
SRV_IMG=os.environ['SERVER_IMAGE']
cleanup(); os.makedirs(D,exist_ok=True)
for d in('pki','clients','config','staticclients','log','run','db','prof'): os.makedirs(f'{D}/{d}',exist_ok=True)
shutil.copy(SRV+'/server.conf',D); shutil.copy(SRV+'/config/client.conf',D+'/config')
v=open(SRV+'/config/easy-rsa.vars').read().replace('4096','2048'); open(D+'/config/easy-rsa.vars','w').write(v)
open(D+'/fw-rules.sh','w').close()
sh('docker','network','create',NET,check=True)
m=lambda s,t,o='':['-v',f'{D}/{s}:{t}{o}']
common=m('pki','/etc/openvpn/pki')+m('clients','/etc/openvpn/clients')+m('config','/etc/openvpn/config')+m('staticclients','/etc/openvpn/staticclients')+m('server.conf','/etc/openvpn/server.conf')+m('run','/etc/openvpn/run')
sh('docker','run','-d','--name','rel-ovpn','--network',NET,'--cap-add','NET_ADMIN','--device','/dev/net/tun','--sysctl','net.ipv4.ip_forward=1','--restart','always','-e','TRUST_SUB=10.0.70.0/24','-e','GUEST_SUB=10.0.71.0/24','-e','HOME_SUB=192.168.88.0/24',*common,*m('log','/var/log/openvpn'),*m('fw-rules.sh','/opt/app/fw-rules.sh'),SRV_IMG,check=True)
sock=lambda: sh('docker','exec','rel-ovpn','sh','-c','test -S /etc/openvpn/run/mi.sock && pgrep openvpn').returncode==0
ok('server starts with a new PKI',wait(sock,240),sh('docker','logs','--tail','15','rel-ovpn').stdout)
sh('docker','run','-d','--name','rel-ui','--network',NET,'--restart','always','-p','127.0.0.1:18080:8080','-e','OPENVPN_ADMIN_USERNAME=admin','-e','OPENVPN_ADMIN_PASSWORD='+PW,*common,*m('log','/etc/openvpn/log',':ro'),*m('log','/var/log/openvpn',':ro'),*m('db','/opt/openvpn-ui/db'),*m('pki','/usr/share/easy-rsa/pki'),UI,check=True)
def alive():
    try: return urllib.request.urlopen(URL+'/login',timeout=3).status==200
    except Exception: return False
ok('UI answers',wait(alive,40),sh('docker','logs','--tail','15','rel-ui').stdout)
a=B(); s,b,u=a.login('admin'); ok('admin logs in',u.endswith('/'),u)
ok('start page shows the OpenVPN version',re.search(rb'OpenVPN 2\.\d',b),'')
for p in('/certificates','/profile','/settings','/ov/config','/ov/clientconfig','/easyrsa/config','/dangerzone','/monitor','/auditlog','/logs','/api-docs','/api/docs/index.html'):
    s,b,u=a.req(p); ok('page '+p,s==200 and u.endswith(p) and b'template:' not in b,(s,u))
s,b,_=a.req('/logs'); ok('log page has lines',b'Initialization Sequence Completed' in b)
def create_cert(n,tfa=''):
    f=next(f for f in Forms(a.req('/certificates')[1].decode()).forms if 'Name' in f['f'])['f']
    f.update(Name=n,staticip='',passphrase='',TFAName=tfa,TFAIssuer='Test' if tfa else '')
    s,b,_=a.req('/certificates',f); return b
def profile(n,who=None):
    s,b,_=(who or a).req('/certificates/'+n)
    t=re.sub(r'(?m)^remote .*','remote rel-ovpn 1194',b.decode(errors='replace')); p=f'{D}/prof/{n}.ovpn'; open(p,'w').write(t); return p,s
for n,t in(('alice','alice'),('bob','bob'),('bob2','bob2')):
    b=create_cert(n,t); ok('create certificate '+n,b'alert-success' in b,re.findall(rb'alert-\w+',b))
def new_user(n,pw=PW,rep=None): return a.req('/profile/create',dict(NewLogin=n,NewName=n,NewEmail=n+'@example.org',NewPassword=pw,NewRepassword=rep or pw))[1]
def uid(n): return re.search(r'/profile/edit/(\d+)"(?:(?!/profile/edit/).)*?'+n+'@example.org',a.req('/profile')[1].decode(),re.S)
new_user('u-alice'); new_user('u-other')
i=uid('u-alice'); ok('users created',i and uid('u-other'))
s,b,_=a.req('/profile/cert/assign',{'userID':i[1],'certName':'alice'}); ok('assign certificate',b'alert-success' in b)
al=B(); al.login('u-alice'); ot=B(); ot.login('u-other')
s,b,_=al.req('/displayimage/alice'); ok('owner gets the QR code',s==200 and b[:4]==b'\x89PNG',(s,b[:20]))
s,b,_=ot.req('/displayimage/alice'); ok('other user gets no QR code',s==403 and b'PNG' not in b,(s,b[:20]))
s,b,_=ot.req('/certificates/alice'); ok('other user gets no profile',s==403,s)
p,s=profile('alice',al); r,l=tun(p); ok('client connects',r,l)
old=i[1]; a.req('/profile/delete/'+old,{}); s,b,u=al.req('/profile'); ok('session of the deleted user ends',u.endswith('/login'),u)
new_user('u-next'); n=uid('u-next'); ok('new user has a new ID',n and n[1]!=old,(old,n and n[1]))
s,b,u=al.req('/profile'); ok('old session does not become the new user',u.endswith('/login'),u)
nx=B(); nx.login('u-next'); s,b,_=nx.req('/certificates/alice'); ok('new user does not get the certificate',s==403,s)
def act(kind,n):
    h=a.req('/certificates')[1].decode(); m=re.search(rf'action="(/certificates/{kind}/{n}/[^"]+)"',h)
    return a.req(m[1],{})[1] if m else b'no form'
b=act('renew','alice'); ok('renew',b'alert-success' in b,b[:80] if len(b)<100 else re.findall(rb'alert-\w+',b)); p2,_=profile('alice'); r,l=tun(p2); ok('renewed client connects',r,l)
bp,_=profile('bob'); r,l=tun(bp); ok('bob connects before revocation',r,l)
b=act('revoke','bob'); ok('revoke',b'alert-success' in b,re.findall(rb'alert-\w+',b)); r,l=tun(bp); ok('revoked client is rejected',not r,l)
b=act('burn','bob'); ok('remove',b'alert-success' in b,re.findall(rb'alert-\w+',b))
sec=sh('docker','exec','rel-ui','cat','/etc/openvpn/clients/oath.secrets').stdout; names=[x.split(':')[0] for x in sec.split()]
ok('only the 2FA secret of bob is gone',names==['alice','bob2'],names)
r,l=tun(bp); ok('revoked client is rejected after removal',not r,l)
s,b,_=a.req('/certificates/revoke/bob2/FFFF/bob2',{}); ok('failed revocation is reported',b'alert-danger' in b,re.findall(rb'alert-\w+',b))
f=next(f for f in Forms(a.req('/ov/config')[1].decode()).forms if 'Port' in f['f'])['f']
s,b,_=a.req('/ov/config',f); ok('save server config',b'alert-success' in b,re.findall(rb'alert-\w+[^<]*',b)); time.sleep(3)
ok('server accepts the config of the UI',wait(sock,40),sh('docker','logs','--tail','8','rel-ovpn').stderr)
p2,_=profile('alice'); r,l=tun(p2); ok('client connects after saving',r,l)
log=sh('docker','logs','rel-ui'); log=log.stdout+log.stderr
ok('no secrets or panics in the UI log',not re.search(r'panic|goroutine|\$2[aby]\$|\$s2\$|\$argon|'+re.escape(PW),log),re.findall(r'.*(?:panic|goroutine).*',log)[:3])
ok('web process is unprivileged',sh('docker','exec','rel-ui','sh','-c',"ps -o user,comm | grep openvpn-ui").stdout.split()[:1]==['openvpn-'] or 'root' not in sh('docker','exec','rel-ui','sh','-c',"ps -o user,comm | grep '[o]penvpn-ui$'").stdout)
print('FAILS',fails); cleanup(); sys.exit(bool(fails))
