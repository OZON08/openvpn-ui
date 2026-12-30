package controllers_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/OZON08/openvpn-ui/lib/openidtest"
	"github.com/OZON08/openvpn-ui/models"
	"github.com/beego/beego/v2/client/orm"
	"github.com/beego/beego/v2/server/web"
)

const openIDCallback = "/login/openid/callback?"

func addOpenIDUser(t *testing.T, login string) *models.User {
	t.Helper()
	user := addUser(t, login, false)
	must(models.SwitchToOpenID(user))
	return user
}

// startOpenID goes to the provider and returns the parameters it sends back.
func startOpenID(t *testing.T, p *openidtest.Provider) (*browser, url.Values) {
	t.Helper()
	b := &browser{t: t, cookies: map[string]*http.Cookie{}}
	w := b.do(http.MethodGet, "/login/openid", nil)
	if w.Code != http.StatusFound {
		t.Fatalf("not sent to the provider: status %d", w.Code)
	}
	return b, p.Login(w.Header().Get("Location"))
}

func openIDLogin(t *testing.T, p *openidtest.Provider) (*browser, *httptest.ResponseRecorder) {
	t.Helper()
	b, answer := startOpenID(t, p)
	return b, b.do(http.MethodGet, openIDCallback+answer.Encode(), nil)
}

func refusedByOpenID(t *testing.T, name string, b *browser, w *httptest.ResponseRecorder) {
	t.Helper()
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/login" {
		t.Errorf("%s: status %d, location %q", name, w.Code, w.Header().Get("Location"))
	}
	if page := b.page("/login"); !strings.Contains(page, "alert-danger") && !strings.Contains(page, "alert-warning") {
		t.Errorf("%s: no message", name)
	}
	if isLoggedIn(b) {
		t.Errorf("%s: logged in", name)
	}
}

func auditActions(login string) (actions []string) {
	var entries []*models.AuditLog
	must2(orm.NewOrm().QueryTable("audit_log").OrderBy("Id").All(&entries))
	for _, e := range entries {
		if e.Target == login || e.UserLogin == login {
			actions = append(actions, e.Action)
		}
	}
	return actions
}

func TestLoginWithOpenID(t *testing.T) {
	p := openidtest.New(t)
	b := &browser{t: t, cookies: map[string]*http.Cookie{}}
	if strings.Contains(b.page("/login"), "/login/openid") || b.do(http.MethodGet, "/login/openid", nil).Code != http.StatusNotFound ||
		b.do(http.MethodGet, openIDCallback, nil).Code != http.StatusNotFound {
		t.Error("offered without settings")
	}
	openidtest.Configure(t, p.URL, "OpenIDName", "Family <ID>")
	if page := b.do(http.MethodGet, "/login", nil).Body.String(); !strings.Contains(page, `href="/login/openid"`) || !strings.Contains(page, "Family &lt;ID&gt;") {
		t.Error("no button on the login page")
	}

	user := addOpenIDUser(t, "oid-login")
	p.Claims["email"] = "OID-login@example.org"
	before := b.sessionID()
	b, w := openIDLogin(t, p)
	if w.Header().Get("Location") != "/" || !isLoggedIn(b) || b.sessionID() == before {
		t.Fatalf("status %d, location %q", w.Code, w.Header().Get("Location"))
	}
	p.Claims["email"], p.Claims["email_verified"] = "moved@example.org", false
	if b, _ := openIDLogin(t, p); !isLoggedIn(b) {
		t.Error("the second login depends on the address")
	}
	if got := auditActions("oid-login"); !slices.Equal(got, []string{"openid.connect", "login", "login"}) {
		t.Errorf("audit log: %v", got)
	}

	// Neither the tokens nor the secret may be stored.
	content := string(must2(os.ReadFile(must2(web.AppConfig.String("dbPath")))))
	for _, file := range must2(filepath.Glob(must2(web.AppConfig.String("dbPath")) + "-*")) {
		content += string(must2(os.ReadFile(file)))
	}
	if strings.Contains(content, openidtest.Token) || strings.Contains(content, openidtest.Secret) {
		t.Error("the database contains a secret of the login")
	}
	must(user.Read())
	if user.Password != "" {
		t.Error("the account has a password")
	}
}

func TestOpenIDAsksForTheSecondFactor(t *testing.T) {
	p := openidtest.New(t)
	openidtest.Configure(t, p.URL)
	user := addOpenIDUser(t, "anna")
	b, _ := openIDLogin(t, p)
	key, _ := setUpApp(t, b)
	allowCodes(t, user)

	b, w := openIDLogin(t, p)
	if w.Header().Get("Location") != "/login/code" || isLoggedIn(b) {
		t.Fatalf("logged in without the code, location %q", w.Header().Get("Location"))
	}
	b.do(http.MethodGet, "/login/code", nil)
	b.do(http.MethodPost, "/login/code", url.Values{"code": {appCode(key)}})
	if !isLoggedIn(b) {
		t.Error("not logged in with the code")
	}
}

func TestOpenIDRefusesForgedCallbacks(t *testing.T) {
	p := openidtest.New(t)
	openidtest.Configure(t, p.URL)
	addOpenIDUser(t, "anna")

	b, answer := startOpenID(t, p)
	answer.Set("state", "other")
	refusedByOpenID(t, "wrong state", b, b.do(http.MethodGet, openIDCallback+answer.Encode(), nil))

	_, answer = startOpenID(t, p)
	other := &browser{t: t, cookies: map[string]*http.Cookie{}}
	refusedByOpenID(t, "other browser", other, other.do(http.MethodGet, openIDCallback+answer.Encode(), nil))
	other = &browser{t: t, cookies: map[string]*http.Cookie{}}
	refusedByOpenID(t, "nothing", other, other.do(http.MethodGet, openIDCallback, nil))

	b = &browser{t: t, cookies: map[string]*http.Cookie{}}
	address := b.do(http.MethodGet, "/login/openid", nil).Header().Get("Location")
	b.do(http.MethodGet, openIDCallback+p.Login(address).Encode(), nil)
	b.page("/profile")
	b.do(http.MethodPost, "/logout", nil)
	refusedByOpenID(t, "used twice, with a new code", b, b.do(http.MethodGet, openIDCallback+p.Login(address).Encode(), nil))

	b, answer = startOpenID(t, p)
	refusedByOpenID(t, "cancelled", b, b.do(http.MethodGet, openIDCallback+url.Values{"error": {"access_denied"}, "state": answer["state"]}.Encode(), nil))

	b, answer = startOpenID(t, p)
	p.Down = true
	refusedByOpenID(t, "provider down", b, b.do(http.MethodGet, openIDCallback+answer.Encode(), nil))
}

func TestOpenIDUsers(t *testing.T) {
	p := openidtest.New(t)
	openidtest.Configure(t, p.URL)
	b, w := openIDLogin(t, p)
	refusedByOpenID(t, "unknown user", b, w)

	addUser(t, "anna", true) // logs in with a password
	openidtest.Configure(t, p.URL, "OpenIDCreateUsers", "true")
	b, w = openIDLogin(t, p)
	refusedByOpenID(t, "address of a password account", b, w)

	p.Claims["sub"], p.Claims["email"], p.Claims["email_verified"] = "43", "new@example.org", false
	b, w = openIDLogin(t, p)
	refusedByOpenID(t, "address not confirmed", b, w)

	p.Claims["email_verified"] = true
	if b, _ = openIDLogin(t, p); !isLoggedIn(b) {
		t.Fatal("no account was created")
	}
	created := must2(findUser("new@example.org"))
	t.Cleanup(func() { _ = models.DeleteUser(created) })
	if created.IsAdmin || created.Password != "" {
		t.Errorf("administrator: %v, has a password: %v", created.IsAdmin, created.Password != "")
	}
}

func TestOpenIDGroupDecidesAboutAdministrators(t *testing.T) {
	p := openidtest.New(t)
	openidtest.Configure(t, p.URL)
	user := addOpenIDUser(t, "oid-group")
	p.Claims["email"] = "oid-group@example.org"
	isAdmin := func(groups any) bool {
		t.Helper()
		p.Claims["groups"] = groups
		if b, _ := openIDLogin(t, p); !isLoggedIn(b) {
			t.Fatal("not logged in")
		}
		must(user.Read())
		return user.IsAdmin
	}
	if isAdmin([]string{"vpn-admins"}) {
		t.Error("a group decides without the setting")
	}
	openidtest.Configure(t, p.URL, "OpenIDAdminGroup", "vpn-admins")
	if !isAdmin([]string{"family", "vpn-admins"}) || isAdmin([]string{"family", "vpn-admins-2"}) || !isAdmin("vpn-admins") || isAdmin(nil) {
		t.Error("the group does not decide")
	}
	if got := auditActions("oid-group"); !slices.Contains(got, "user.admin") {
		t.Errorf("audit log: %v", got)
	}
}

func TestOpenIDAccountHasNoOtherLogin(t *testing.T) {
	addOpenIDUser(t, "anna")
	b := &browser{t: t, cookies: map[string]*http.Cookie{}}
	for _, password := range []string{testPassword, ""} {
		b.do(http.MethodGet, "/login", nil)
		b.do(http.MethodPost, "/login", url.Values{"login": {"anna"}, "password": {password}})
		if isLoggedIn(b) {
			t.Errorf("logged in with the password %q", password)
		}
	}
	useLdap(t)
	b.do(http.MethodGet, "/login", nil)
	w := b.do(http.MethodPost, "/login", url.Values{"login": {"anna"}, "password": {testPassword}})
	refusedByOpenID(t, "LDAP", b, w)
}
