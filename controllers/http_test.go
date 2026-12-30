package controllers_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"html"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/beego/beego/v2/client/orm"
	"github.com/beego/beego/v2/server/web"
	"gopkg.in/hlandau/passlib.v1"

	"github.com/OZON08/openvpn-ui/lib"
	"github.com/OZON08/openvpn-ui/models"
	"github.com/OZON08/openvpn-ui/routers"
	"github.com/OZON08/openvpn-ui/state"
)

const testPassword = "correct-horse-battery"

var xsrfField = regexp.MustCompile(`name="_xsrf" value="([0-9a-f]+)"`)

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "openvpn-ui-test")
	if err != nil {
		panic(err)
	}
	for _, sub := range []string{"pki", "clients"} {
		must(os.MkdirAll(filepath.Join(dir, sub), 0o755))
	}
	must(os.WriteFile(filepath.Join(dir, "pki/index.txt"),
		[]byte("V\t350101000000Z\t\tAA01\tunknown\t/CN=alice/name=alice/LocalIP=dynamic.pool/2FAName=alice\n"), 0o600))
	must(os.WriteFile(filepath.Join(dir, "clients/alice.png"), []byte("qr of alice"), 0o600))
	conf := filepath.Join(dir, "app.conf")
	must(os.WriteFile(conf, []byte("SessionOn = true\nAuthType = password\ndbPath = "+filepath.Join(dir, "data.db")+"\n"), 0o600))

	must(web.LoadAppConfig("ini", conf))
	web.BConfig.WebConfig.ViewsPath = "../views"
	models.InitDB()
	models.CreateDefaultUsers() // takes the ID 1, which has special rules
	state.GlobalCfg = models.Settings{OVConfigPath: dir, EasyRSAPath: dir}
	lib.AddFuncMaps()
	routers.Init("../conf")
	web.InitBeegoBeforeTest(conf)

	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

func must2[T any](value T, err error) T {
	must(err)
	return value
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

// browser keeps the session cookie and sends the form token of the last page.
type browser struct {
	t       *testing.T
	cookies map[string]*http.Cookie
	token   string
	address string // of the client, if a test needs its own

	forwarded string // header X-Forwarded-For
}

func (b *browser) do(method, path string, form url.Values) *httptest.ResponseRecorder {
	b.t.Helper()
	if form == nil {
		form = url.Values{}
	}
	if method == http.MethodPost {
		form.Set("_xsrf", b.token)
	}
	r := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, c := range b.cookies {
		r.AddCookie(c)
	}
	if b.address != "" {
		r.RemoteAddr = b.address + ":1234"
	}
	if b.forwarded != "" {
		r.Header.Set("X-Forwarded-For", b.forwarded)
	}
	w := httptest.NewRecorder()
	web.BeeApp.Handlers.ServeHTTP(w, r)
	for _, c := range w.Result().Cookies() {
		b.cookies[c.Name] = c
	}
	if m := xsrfField.FindStringSubmatch(w.Body.String()); m != nil {
		b.token = m[1]
	}
	return w
}

func (b *browser) sessionID() string {
	if c := b.cookies[web.BConfig.WebConfig.Session.SessionName]; c != nil {
		return c.Value
	}
	return ""
}

func addUser(t *testing.T, login string, admin bool) *models.User {
	t.Helper()
	hash, err := passlib.Hash(testPassword)
	if err != nil {
		t.Fatal(err)
	}
	u := &models.User{Login: login, Name: login, Email: login + "@example.org", Password: hash, IsAdmin: admin}
	if err := u.Insert(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = models.DeleteUser(u) })
	return u
}

func loginAs(t *testing.T, login string) *browser {
	t.Helper()
	b := &browser{t: t, cookies: map[string]*http.Cookie{}}
	b.do(http.MethodGet, "/login", nil)
	if w := b.do(http.MethodPost, "/login", url.Values{"login": {login}, "password": {testPassword}}); w.Code != http.StatusSeeOther {
		t.Fatalf("login of %s: status %d", login, w.Code)
	}
	return b
}

func findUser(login string) (*models.User, error) {
	u := &models.User{Login: login}
	return u, u.Read("Login")
}

func newUserForm(login, password, repeated string) url.Values {
	return url.Values{"NewLogin": {login}, "NewName": {login}, "NewEmail": {login + "@example.org"},
		"NewPassword": {password}, "NewRepassword": {repeated}}
}

// The image holds the TOTP secret.
func TestQRCodeNeedsAccessToTheCertificate(t *testing.T) {
	owner := addUser(t, "qr-owner", false)
	addUser(t, "qr-other", false)
	if err := models.AssignCert(owner.Id, "alice"); err != nil {
		t.Fatal(err)
	}
	if w := loginAs(t, "qr-owner").do(http.MethodGet, "/displayimage/alice", nil); w.Code != http.StatusOK || w.Body.String() != "qr of alice" {
		t.Errorf("owner: status %d, body %q", w.Code, w.Body)
	}
	if w := loginAs(t, "qr-other").do(http.MethodGet, "/displayimage/alice", nil); w.Code != http.StatusForbidden {
		t.Errorf("other user: status %d, want 403", w.Code)
	}
}

func TestNewUserInheritsNothingFromADeletedOne(t *testing.T) {
	addUser(t, "inherit-admin", true)
	former := addUser(t, "former", false)
	if err := models.AssignCert(former.Id, "former-cert"); err != nil {
		t.Fatal(err)
	}
	formerSession := loginAs(t, "former")
	admin := loginAs(t, "inherit-admin")
	admin.do(http.MethodGet, "/profile", nil)
	admin.do(http.MethodPost, "/profile/delete/"+strconv.FormatInt(former.Id, 10), nil)
	admin.do(http.MethodPost, "/profile/create", newUserForm("successor", testPassword, testPassword))

	successor, err := findUser("successor")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = models.DeleteUser(successor) })
	if certs, _ := models.CertsForUser(successor.Id); len(certs) != 0 {
		t.Errorf("new user has the certificates %v", certs)
	}
	if n, _ := orm.NewOrm().QueryTable(new(models.UserCertificate)).Filter("UserId", former.Id).Count(); n != 0 {
		t.Errorf("%d assignments of the deleted user are left", n)
	}
	if w := formerSession.do(http.MethodGet, "/profile", nil); w.Code != http.StatusFound {
		t.Errorf("session of the deleted user still works: status %d", w.Code)
	}
}

func TestLoginChangesTheSessionID(t *testing.T) {
	addUser(t, "fixation", false)
	b := &browser{t: t, cookies: map[string]*http.Cookie{}}
	b.do(http.MethodGet, "/login", nil)
	before := b.sessionID()
	b.do(http.MethodPost, "/login", url.Values{"login": {"fixation"}, "password": {testPassword}})
	if before == "" || b.sessionID() == before {
		t.Errorf("session ID before %q and after the login %q", before, b.sessionID())
	}
	if w := b.do(http.MethodGet, "/profile", nil); w.Code != http.StatusOK {
		t.Errorf("not logged in with the new session: status %d", w.Code)
	}
}

// The scripts are missing here, so each action fails.
func TestFailedCertificateActionsAreReported(t *testing.T) {
	addUser(t, "cert-admin", true)
	admin := loginAs(t, "cert-admin")
	admin.do(http.MethodGet, "/certificates", nil)
	for _, path := range []string{"/certificates/revoke/alice/AA01/alice", "/certificates/burn/alice/AA01/alice", "/certificates/renew/alice/dynamic.pool/AA01/alice"} {
		admin.do(http.MethodPost, path, nil)
		if page := admin.do(http.MethodGet, "/certificates", nil); !strings.Contains(page.Body.String(), "alert-danger") {
			t.Errorf("%s failed without a message", path)
		}
	}
}

// serverFiles writes a server.conf with two networks and the files of the clients, and returns their directory.
func serverFiles(t *testing.T, clients map[string]string) string {
	t.Helper()
	conf := filepath.Join(state.GlobalCfg.OVConfigPath, "server.conf")
	dir := filepath.Join(state.GlobalCfg.OVConfigPath, "staticclients")
	must(os.WriteFile(conf, []byte("server 10.0.70.0 255.255.255.0\nroute 10.0.71.0 255.255.255.0\n"), 0o600))
	must(os.MkdirAll(dir, 0o755))
	for name, content := range clients {
		must(os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600))
	}
	t.Cleanup(func() { _ = os.Remove(conf); _ = os.RemoveAll(dir) })
	return dir
}

func fileText(path string) string {
	content, _ := os.ReadFile(path)
	return string(content)
}

func (b *browser) page(path string) string {
	b.t.Helper()
	return html.UnescapeString(b.do(http.MethodGet, path, nil).Body.String())
}

func TestCertificatePageNamesClientsWithoutGateway(t *testing.T) {
	serverFiles(t, map[string]string{"hatter": "ifconfig-push 10.0.71.33 255.255.255.0\n"})
	addUser(t, "gateway-admin", true)
	addUser(t, "gateway-user", false)
	page := loginAs(t, "gateway-admin").page("/certificates")
	if !strings.Contains(page, "staticclients/hatter") || !strings.Contains(page, `push "route-gateway 10.0.71.1"`) {
		t.Error("the administrator does not see the client and the missing line")
	}
	if strings.Contains(loginAs(t, "gateway-user").page("/certificates"), "hatter") {
		t.Error("another user sees the client")
	}
}

func TestCreateRefusesATakenAddress(t *testing.T) {
	dir := serverFiles(t, map[string]string{"hatter": "ifconfig-push 10.0.71.33 255.255.255.0\n"})
	addUser(t, "address-admin", true)
	admin := loginAs(t, "address-admin")
	for address, want := range map[string]string{
		"10.0.71.33": `The address is already used by "hatter".`,
		"10.0.99.1":  "The address is in no network of the server.",
	} {
		admin.page("/certificates")
		w := admin.do(http.MethodPost, "/certificates", url.Values{"Name": {"newcomer"}, "staticip": {address}})
		if page := html.UnescapeString(w.Body.String()); !strings.Contains(page, want) {
			t.Errorf("%s: no message %q", address, want)
		}
	}
	if fileText(filepath.Join(dir, "newcomer")) != "" {
		t.Error("the address was written")
	}
}

// The scripts for certificates only exist in the image, so every creation fails here.
func TestFailedCreationRestoresTheAddressFile(t *testing.T) {
	const before = "iroute 192.168.1.0 255.255.255.0\n"
	dir := serverFiles(t, map[string]string{"prepared": before, "alice": before})
	addUser(t, "restore-admin", true)
	admin := loginAs(t, "restore-admin")
	for _, name := range []string{"prepared", "alice", "newcomer"} { // alice already has a certificate
		admin.page("/certificates")
		admin.do(http.MethodPost, "/certificates", url.Values{"Name": {name}, "staticip": {"10.0.71.40"}})
	}
	files, _ := os.ReadDir(dir)
	if len(files) != 2 || fileText(filepath.Join(dir, "prepared")) != before || fileText(filepath.Join(dir, "alice")) != before {
		t.Errorf("left: %v", files)
	}
}

func TestListShowsTheAddressOfTheFile(t *testing.T) {
	addUser(t, "list-admin", true)
	admin := loginAs(t, "list-admin")
	for file, want := range map[string]string{"ifconfig-push 10.0.70.7 255.255.255.0\n": "10.0.70.7", "": "dynamic.pool"} {
		serverFiles(t, map[string]string{"alice": file})
		if page := admin.page("/certificates"); !strings.Contains(page, "/certificates/renew/alice/"+want+"/AA01/alice") {
			t.Errorf("the list does not use %s", want)
		}
	}
}

func TestCreateUserRejectsBadInput(t *testing.T) {
	addUser(t, "create-admin", true)
	admin := loginAs(t, "create-admin")
	admin.do(http.MethodGet, "/profile", nil)

	admin.do(http.MethodPost, "/profile/create", newUserForm("mistyped", testPassword, testPassword+"x"))
	if _, err := findUser("mistyped"); err == nil {
		t.Error("user created although the passwords differ")
	}
	admin.do(http.MethodPost, "/profile/create", newUserForm("short", "elevenchars", "elevenchars"))
	if _, err := findUser("short"); err == nil {
		t.Error("user created with a password the profile page would reject")
	}
	form := newUserForm("other-login", testPassword, testPassword)
	form.Set("NewName", "create-admin")
	if w := admin.do(http.MethodPost, "/profile/create", form); !strings.Contains(w.Body.String(), "alert-warning") {
		t.Error("no message for a name that is taken")
	}
}

func TestFailedUserEditIsReported(t *testing.T) {
	addUser(t, "edit-admin", true)
	u := addUser(t, "edit-user", false)
	admin := loginAs(t, "edit-admin")
	admin.do(http.MethodGet, "/profile", nil)
	w := admin.do(http.MethodPost, "/profile/edit/"+strconv.FormatInt(u.Id, 10), url.Values{"email": {"edit-admin@example.org"}})
	if !strings.Contains(w.Body.String(), "alert-danger") {
		t.Error("no message for an email address that is taken")
	}
}

func TestStartPageShowsTheVersionOfTheServerImage(t *testing.T) {
	addUser(t, "version-admin", true)
	b := loginAs(t, "version-admin")
	file := filepath.Join(state.GlobalCfg.OVConfigPath, "run", "version")
	must(os.MkdirAll(filepath.Dir(file), 0o755))
	t.Cleanup(func() { _ = os.RemoveAll(filepath.Dir(file)) })

	for _, tc := range []struct{ name, content, want string }{
		{"image before 0.6.5", "", "unknown"},
		{"release", "0.6.5\n", "0.6.5"},
		{"only a line break", "\n", "unknown"},
		{"no version", "<b>x</b>\n", "unknown"},
	} {
		if tc.content != "" {
			must(os.WriteFile(file, []byte(tc.content), 0o644))
		}
		body := b.do(http.MethodGet, "/", nil).Body.String()
		shown := regexp.MustCompile(`(?s)Server image version:</span>\s*<span[^>]*>([^<]*)</span>`).FindStringSubmatch(body)
		if shown == nil || shown[1] != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, shown, tc.want)
		}
	}
}

func TestLoginIsLockedAfterFiveFailures(t *testing.T) {
	must(lib.LoadTranslations("../conf/locale"))
	addUser(t, "lock-user", false)
	b := &browser{t: t, address: "198.51.100.1", cookies: map[string]*http.Cookie{"lang": {Name: "lang", Value: "de"}}}
	b.do(http.MethodGet, "/login", nil)
	try := func(password string) *httptest.ResponseRecorder {
		return b.do(http.MethodPost, "/login", url.Values{"login": {"lock-user"}, "password": {password}})
	}
	for i := range 4 {
		if w := try("wrong"); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Passwort ist falsch") {
			t.Fatalf("failure %d: status %d", i+1, w.Code)
		}
	}
	for _, password := range []string{"wrong", testPassword} {
		w := try(password)
		if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") == "" {
			t.Errorf("password %s: status %d, Retry-After %q", password, w.Code, w.Header().Get("Retry-After"))
		}
		if want := "Zu viele falsche Anmeldungen. Versuchen Sie es in 15 min erneut."; strings.Count(w.Body.String(), want) != 1 {
			t.Errorf("password %s: the page does not show %q once", password, want)
		}
	}
	var entries []*models.AuditLog
	if _, err := orm.NewOrm().QueryTable("audit_log").Filter("Action", "login.locked").All(&entries); err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Target != "lock-user" || entries[0].IPAddr != "198.51.100.1" {
		t.Errorf("audit log: %+v", entries)
	}

	b.address = "198.51.100.2"
	if w := try(testPassword); w.Code != http.StatusSeeOther {
		t.Errorf("another address is locked as well: status %d", w.Code)
	}
}

func TestAuditLogIgnoresForgedAddresses(t *testing.T) {
	addUser(t, "audit-user", false)
	b := &browser{t: t, address: "198.51.100.7", forwarded: "203.0.113.66", cookies: map[string]*http.Cookie{}}
	b.do(http.MethodGet, "/login", nil)
	b.do(http.MethodPost, "/login", url.Values{"login": {"audit-user"}, "password": {testPassword}})
	b.do(http.MethodGet, "/", nil)
	b.do(http.MethodPost, "/logout", nil)
	var entries []*models.AuditLog
	if _, err := orm.NewOrm().QueryTable("audit_log").Filter("UserLogin", "audit-user").All(&entries); err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("found %d entries, want login and logout", len(entries))
	}
	for _, entry := range entries {
		if entry.IPAddr != "198.51.100.7" {
			t.Errorf("%s: address %s comes from the header of the client", entry.Action, entry.IPAddr)
		}
	}
}

// Earlier versions created an administrator with an empty password if none was set.
func TestLoginNeedsAPassword(t *testing.T) {
	user := addUser(t, "no-password", true)
	hash, err := passlib.Hash("")
	must(err)
	user.Password = hash
	must(user.Update("Password"))
	b := &browser{t: t, cookies: map[string]*http.Cookie{}}
	b.do(http.MethodGet, "/login", nil)
	b.do(http.MethodPost, "/login", url.Values{"login": {"no-password"}, "password": {""}})
	if w := b.do(http.MethodGet, "/settings", nil); w.Code == http.StatusOK {
		t.Error("the login without a password works")
	}
}

func TestLoginErrorIsTranslated(t *testing.T) {
	must(lib.LoadTranslations("../conf/locale"))
	for lang, want := range map[string]string{
		"de": "Anmeldename oder Passwort ist falsch",
		"en": "invalid login or password",
	} {
		b := &browser{t: t, cookies: map[string]*http.Cookie{"lang": {Name: "lang", Value: lang}}}
		b.do(http.MethodGet, "/login", nil)
		w := b.do(http.MethodPost, "/login", url.Values{"login": {"nobody"}, "password": {"wrong"}})
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("%s: the page does not show %q", lang, want)
		}
	}
}

// The server refuses a revoked certificate at once. A restart only ends a connection that is still open.
func TestCertificatePageTellsWhenARevocationApplies(t *testing.T) {
	must(lib.LoadTranslations("../conf/locale"))
	addUser(t, "revoker", true)
	admin := loginAs(t, "revoker")
	for lang, want := range map[string]string{
		"de": "Ein Widerruf gilt sofort für neue Verbindungen.",
		"en": "A revocation applies to new connections at once.",
	} {
		admin.cookies["lang"] = &http.Cookie{Name: "lang", Value: lang}
		if !strings.Contains(admin.page("/certificates"), want) {
			t.Errorf("%s: the page does not show %q", lang, want)
		}
	}
}

func TestStartPageWarnsAboutTheCRL(t *testing.T) {
	serverFiles(t, nil)
	path := filepath.Join(state.GlobalCfg.OVConfigPath, "pki", "crl.pem")
	must(os.MkdirAll(filepath.Dir(path), 0o755))
	former, readErr := os.ReadFile(path)
	t.Cleanup(func() {
		if readErr != nil {
			_ = os.Remove(path)
		} else {
			must(os.WriteFile(path, former, 0o644))
		}
	})
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	must(err)
	ca := &x509.Certificate{KeyUsage: x509.KeyUsageCRLSign, SubjectKeyId: []byte{1}}
	issue := func(left int) {
		der, err := x509.CreateRevocationList(rand.Reader, &x509.RevocationList{Number: big.NewInt(1),
			ThisUpdate: time.Now().AddDate(0, 0, left-180), NextUpdate: time.Now().AddDate(0, 0, left)}, ca, key)
		must(err)
		must(os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "X509 CRL", Bytes: der}), 0o644))
	}
	addUser(t, "crl-admin", true)
	addUser(t, "crl-user", false)
	admin, user := loginAs(t, "crl-admin"), loginAs(t, "crl-user")
	const soon, expired = "The certificate revocation list ends on", "The certificate revocation list has expired"
	for left, want := range map[int]string{120: "", 40: soon, -1: expired} {
		issue(left)
		page := admin.page("/")
		if strings.Contains(page, soon) != (want == soon) || strings.Contains(page, expired) != (want == expired) {
			t.Errorf("%d days left: wrong warning", left)
		}
		if want != "" && !strings.Contains(page, time.Now().AddDate(0, 0, left).UTC().Format("2006-01-02")) {
			t.Errorf("%d days left: no date", left)
		}
		if strings.Contains(user.page("/"), "revocation list") {
			t.Error("users without rights see the warning")
		}
	}
}
