package controllers_test

import (
	"bufio"
	"encoding/base32"
	"io"
	"net"
	"net/http"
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

	"github.com/OZON08/openvpn-ui/lib"
	"github.com/OZON08/openvpn-ui/models"
)

var (
	keyField      = regexp.MustCompile(`id="totp-key"[^>]*>([A-Z2-7 ]+)<`)
	recoveryField = regexp.MustCompile(`<code class="recovery-code">([a-z2-7-]+)</code>`)
)

// passwordStep enters the correct password and expects the page for the code.
func passwordStep(t *testing.T, login string) *browser {
	t.Helper()
	b := &browser{t: t, cookies: map[string]*http.Cookie{}}
	b.do(http.MethodGet, "/login", nil)
	w := b.do(http.MethodPost, "/login", url.Values{"login": {login}, "password": {testPassword}})
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/login/code" {
		t.Fatalf("password of %s: status %d, location %q", login, w.Code, w.Header().Get("Location"))
	}
	b.do(http.MethodGet, "/login/code", nil)
	return b
}

func appCode(key []byte) string { return lib.TOTPCode(key, time.Now().Unix()/30) }

func isLoggedIn(b *browser) bool {
	return b.do(http.MethodGet, "/profile", nil).Code == http.StatusOK
}

// setUpApp switches 2FA on in the UI and returns the key and the recovery codes.
func setUpApp(t *testing.T, b *browser) (key []byte, recovery []string) {
	t.Helper()
	page := b.do(http.MethodGet, "/2fa", nil).Body.String()
	m := keyField.FindStringSubmatch(page)
	if m == nil || !strings.Contains(page, "data:image/png;base64,") {
		t.Fatalf("no key or QR code on the page: %.3000s", page)
	}
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ReplaceAll(m[1], " ", ""))
	if err != nil {
		t.Fatal(err)
	}
	b.do(http.MethodPost, "/2fa/enable", url.Values{"method": {"app"}, "code": {appCode(key)}})
	for _, m := range recoveryField.FindAllStringSubmatch(b.do(http.MethodGet, "/2fa", nil).Body.String(), -1) {
		recovery = append(recovery, m[1])
	}
	if len(recovery) != 10 {
		t.Fatalf("%d recovery codes", len(recovery))
	}
	return key, recovery
}

// allowCodes makes the current code usable again, as if 30 seconds had passed.
func allowCodes(t *testing.T, user *models.User) {
	t.Helper()
	if _, err := orm.NewOrm().Raw("UPDATE second_factor SET last_step = 0 WHERE user_id = ?", user.Id).Exec(); err != nil {
		t.Fatal(err)
	}
}

func TestLoginWithTheApp(t *testing.T) {
	user := addUser(t, "app-user", false)
	key, _ := setUpApp(t, loginAs(t, "app-user"))

	stored, _ := models.GetSecondFactor(user.Id)
	if stored == nil || strings.Contains(stored.Secret, lib.TOTPKeyText(key)) {
		t.Fatalf("stored %+v", stored)
	}
	code := appCode(key)
	b := passwordStep(t, "app-user")
	before := b.sessionID()
	if w := b.do(http.MethodPost, "/login/code", url.Values{"code": {code}}); w.Code != http.StatusOK || isLoggedIn(b) {
		t.Error("the code of the setup works again")
	}
	allowCodes(t, user)
	b.do(http.MethodPost, "/login/code", url.Values{"code": {" " + code[:3] + " " + code[3:]}})
	if !isLoggedIn(b) {
		t.Fatal("the correct code does not log in")
	}
	if b.sessionID() == before {
		t.Error("the session ID did not change with the login")
	}
}

func TestPasswordAloneOpensNothing(t *testing.T) {
	addUser(t, "waiting", true)
	setUpApp(t, loginAs(t, "waiting"))
	b := passwordStep(t, "waiting")
	for _, path := range []string{"/", "/profile", "/2fa", "/certificates", "/settings", "/logs", "/auditlog", "/grafana", "/monitor"} {
		if w := b.do(http.MethodGet, path, nil); w.Code != http.StatusFound || w.Header().Get("Location") != "/login" {
			t.Errorf("%s: status %d, location %q", path, w.Code, w.Header().Get("Location"))
		}
	}
	for _, path := range []string{"/api/v1/session", "/api/v1/monitor/sessions"} {
		if body := b.do(http.MethodGet, path, nil).Body.String(); !strings.Contains(body, "not authorized") {
			t.Errorf("%s: %.200s", path, body)
		}
	}
	for _, path := range []string{"/2fa/enable", "/2fa/change", "/profile/2fa/require"} {
		if w := b.do(http.MethodPost, path, url.Values{"action": {"off"}}); w.Code != http.StatusFound {
			t.Errorf("%s: status %d", path, w.Code)
		}
	}
}

func TestCodePageNeedsThePassword(t *testing.T) {
	addUser(t, "code-only", false)
	setUpApp(t, loginAs(t, "code-only"))
	b := &browser{t: t, cookies: map[string]*http.Cookie{}}
	b.do(http.MethodGet, "/login", nil)
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		if w := b.do(method, "/login/code", url.Values{"login": {"code-only"}, "code": {"123456"}}); w.Header().Get("Location") != "/login" {
			t.Errorf("%s: status %d, location %q", method, w.Code, w.Header().Get("Location"))
		}
	}
}

func TestCodesAreLimitedForAllAddresses(t *testing.T) {
	user := addUser(t, "guessed", false)
	key, recovery := setUpApp(t, loginAs(t, "guessed"))
	allowCodes(t, user)
	var last *browser
	for i := range 5 {
		last = passwordStep(t, "guessed") // the correct password must not reset the count
		last.address = "198.51.100." + strconv.Itoa(50+i)
		want := http.StatusOK
		if i == 4 {
			want = http.StatusTooManyRequests
		}
		if w := last.do(http.MethodPost, "/login/code", url.Values{"code": {"000000"}}); w.Code != want {
			t.Fatalf("wrong code %d: status %d", i+1, w.Code)
		}
	}
	last.address = "198.51.100.60"
	for name, form := range map[string]url.Values{"code": {"code": {appCode(key)}}, "recovery code": {"recovery": {recovery[0]}}} {
		if w := last.do(http.MethodPost, "/login/code", form); w.Code != http.StatusTooManyRequests || isLoggedIn(last) {
			t.Errorf("%s while locked: status %d", name, w.Code)
		}
	}
	addUser(t, "not-guessed", false)
	setUpApp(t, loginAs(t, "not-guessed"))
	if w := passwordStep(t, "not-guessed").do(http.MethodPost, "/login/code", url.Values{"code": {"000000"}}); w.Code != http.StatusOK {
		t.Errorf("another account is locked as well: status %d", w.Code)
	}
}

func TestRecoveryCodeWorksOnce(t *testing.T) {
	addUser(t, "recovery", false)
	_, recovery := setUpApp(t, loginAs(t, "recovery"))
	b := passwordStep(t, "recovery")
	b.do(http.MethodPost, "/login/code", url.Values{"recovery": {strings.ToUpper(recovery[3]) + " "}})
	if !isLoggedIn(b) {
		t.Fatal("the recovery code does not log in")
	}
	if page := b.do(http.MethodGet, "/2fa", nil).Body.String(); !strings.Contains(page, "Recovery codes left: 9") || strings.Contains(page, "recovery-code\">") {
		t.Error("the page must show how many codes are left, and never the codes again")
	}
	b = passwordStep(t, "recovery")
	if b.do(http.MethodPost, "/login/code", url.Values{"recovery": {recovery[3]}}); isLoggedIn(b) {
		t.Error("the recovery code works twice")
	}
}

// Without the key, the login must fail and not skip the second factor.
func TestMissingKeyFileRefusesTheCode(t *testing.T) {
	user := addUser(t, "lost-key", false)
	key, recovery := setUpApp(t, loginAs(t, "lost-key"))
	allowCodes(t, user)
	dbPath, _ := web.AppConfig.String("dbPath")
	file := filepath.Join(filepath.Dir(dbPath), "2fa.key")
	must(os.Rename(file, file+".away"))
	t.Cleanup(func() { must(os.Rename(file+".away", file)) })
	b := passwordStep(t, "lost-key")
	if b.do(http.MethodPost, "/login/code", url.Values{"code": {appCode(key)}}); isLoggedIn(b) {
		t.Error("logged in without checking the code")
	}
	if b.do(http.MethodPost, "/login/code", url.Values{"recovery": {recovery[0]}}); !isLoggedIn(b) {
		t.Error("the recovery code does not work without the key")
	}
}

func TestResetEndsTheWaitingLogin(t *testing.T) {
	user := addUser(t, "reset-meanwhile", false)
	setUpApp(t, loginAs(t, "reset-meanwhile"))
	b := passwordStep(t, "reset-meanwhile")
	if _, err := models.RemoveSecondFactor(user.Id); err != nil {
		t.Fatal(err)
	}
	if w := b.do(http.MethodPost, "/login/code", url.Values{"code": {"000000"}}); w.Header().Get("Location") != "/login" || isLoggedIn(b) {
		t.Errorf("status %d, location %q", w.Code, w.Header().Get("Location"))
	}
}

// mailServer accepts messages without encryption and returns the code of each one.
func mailServer(t *testing.T) (codes chan string) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	codes = make(chan string, 20)
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			_, _ = io.WriteString(conn, "220 test\r\n")
			lines := bufio.NewScanner(conn)
			for lines.Scan() {
				if m := regexp.MustCompile(`OpenVPN UI: (\d{6})$`).FindStringSubmatch(lines.Text()); m != nil {
					codes <- m[1]
				}
				switch line := lines.Text(); {
				case line == "DATA":
					_, _ = io.WriteString(conn, "354 go\r\n")
				case line == "." || strings.HasPrefix(line, "MAIL") || strings.HasPrefix(line, "RCPT") || strings.HasPrefix(line, "EHLO") || line == "QUIT":
					_, _ = io.WriteString(conn, "250 ok\r\n")
				}
			}
			_ = conn.Close()
		}
	}()
	host, port, _ := net.SplitHostPort(listener.Addr().String())
	for name, value := range map[string]string{"SmtpHost": host, "SmtpPort": port, "SmtpFrom": "ui@example.org", "SmtpTLS": "none"} {
		must(web.AppConfig.Set(name, value))
	}
	t.Cleanup(func() { _ = listener.Close(); must(web.AppConfig.Set("SmtpHost", "")) })
	return codes
}

func nextCode(t *testing.T, codes chan string) string {
	t.Helper()
	select {
	case code := <-codes:
		return code
	case <-time.After(5 * time.Second):
		t.Fatal("no email")
		return ""
	}
}

func TestLoginWithEmail(t *testing.T) {
	user := addUser(t, "mail-user", false)
	b := loginAs(t, "mail-user")
	if page := b.do(http.MethodGet, "/2fa", nil).Body.String(); strings.Contains(page, "/2fa/mail") {
		t.Error("email is offered without a mail server")
	}
	codes := mailServer(t)
	b.do(http.MethodPost, "/2fa/mail", url.Values{"address": {"codes@example.org"}})
	b.do(http.MethodPost, "/2fa/enable", url.Values{"method": {"email"}, "code": {nextCode(t, codes)}})
	stored, _ := models.GetSecondFactor(user.Id)
	if stored == nil || stored.Method != models.FactorMail || stored.Secret != "codes@example.org" {
		t.Fatalf("stored %+v", stored)
	}

	b = passwordStep(t, "mail-user")
	code := nextCode(t, codes)
	b.do(http.MethodPost, "/login/code", url.Values{"action": {"send"}})
	page := b.do(http.MethodGet, "/login/code", nil).Body.String()
	if len(codes) != 0 || !strings.Contains(page, "less than a minute ago") {
		t.Errorf("%d more emails within a minute: %.2000s", len(codes), page)
	}
	if strings.Contains(page, "codes@example.org") {
		t.Error("the password alone reveals the address")
	}
	b.do(http.MethodPost, "/login/code", url.Values{"code": {code}})
	if !isLoggedIn(b) {
		t.Fatal("the code of the email does not log in")
	}
	b = passwordStep(t, "mail-user")
	nextCode(t, codes)
	if b.do(http.MethodPost, "/login/code", url.Values{"code": {code}}); isLoggedIn(b) {
		t.Error("the code of the email works twice")
	}
}

// Otherwise the first user of a shared browser would know the key of the second one.
func TestNextUserOfTheBrowserGetsAnotherKey(t *testing.T) {
	addUser(t, "shared-first", false)
	addUser(t, "shared-second", false)
	b := loginAs(t, "shared-first")
	first := keyField.FindStringSubmatch(b.do(http.MethodGet, "/2fa", nil).Body.String())
	b.do(http.MethodPost, "/logout", nil)
	b.do(http.MethodGet, "/login", nil)
	if isLoggedIn(b) {
		t.Fatal("still logged in")
	}
	b.do(http.MethodPost, "/login", url.Values{"login": {"shared-second"}, "password": {testPassword}})
	page := b.do(http.MethodGet, "/2fa", nil).Body.String()
	if second := keyField.FindStringSubmatch(page); first == nil || second == nil || second[1] == first[1] {
		t.Errorf("first user %v, second user %v", first, second)
	}
}

func TestSetupPageIsNotCached(t *testing.T) {
	addUser(t, "no-cache", false)
	if got := loginAs(t, "no-cache").do(http.MethodGet, "/2fa", nil).Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("the page with the key has Cache-Control %q", got)
	}
}

func TestEmailsAreLimited(t *testing.T) {
	must(web.AppConfig.Set("LoginMaxFailures", "50")) // must not raise the number of emails
	t.Cleanup(func() { must(web.AppConfig.Set("LoginMaxFailures", "5")) })
	addUser(t, "mail-spam", false)
	b, codes := loginAs(t, "mail-spam"), mailServer(t)
	b.do(http.MethodGet, "/2fa", nil)
	for i := range 8 {
		b.do(http.MethodPost, "/2fa/mail", url.Values{"address": {"a" + strconv.Itoa(i) + "@example.org"}})
	}
	for range 5 {
		nextCode(t, codes)
	}
	if len(codes) != 0 || !strings.Contains(b.do(http.MethodGet, "/2fa", nil).Body.String(), "Too many emails") {
		t.Errorf("%d emails too many", len(codes))
	}
}

func TestBrokenMailServerIsReported(t *testing.T) {
	user := addUser(t, "mail-broken", false)
	if err := models.SaveSecondFactor(&models.SecondFactor{UserId: user.Id, Method: models.FactorMail, Secret: "x@example.org"},
		[]string{lib.HashRecoveryCode("abcd-efgh-abcd-efgh")}); err != nil {
		t.Fatal(err)
	}
	b := &browser{t: t, cookies: map[string]*http.Cookie{}}
	b.do(http.MethodGet, "/login", nil)
	b.do(http.MethodPost, "/login", url.Values{"login": {"mail-broken"}, "password": {testPassword}})
	if page := b.do(http.MethodGet, "/login/code", nil).Body.String(); !strings.Contains(page, "could not be sent") {
		t.Errorf("no message: %.2000s", page)
	}
	if b.do(http.MethodPost, "/login/code", url.Values{"recovery": {"abcd-efgh-abcd-efgh"}}); !isLoggedIn(b) {
		t.Error("the recovery code does not work without email")
	}
}

func TestChangesNeedACurrentCode(t *testing.T) {
	user := addUser(t, "changer", false)
	b := loginAs(t, "changer")
	_, recovery := setUpApp(t, b)
	unchanged := func(when string) {
		t.Helper()
		if n, _ := models.CountRecoveryCodes(user.Id); n != 10 {
			t.Errorf("%s: %d recovery codes", when, n)
		}
		if f, _ := models.GetSecondFactor(user.Id); f == nil {
			t.Fatalf("%s: 2FA is off", when)
		}
	}
	for _, action := range []string{"off", "change", "recovery"} {
		b.do(http.MethodPost, "/2fa/change", url.Values{"action": {action}, "code": {"000000"}})
		unchanged(action + " with a wrong code")
	}
	if page := b.do(http.MethodGet, "/2fa", nil).Body.String(); keyField.MatchString(page) {
		t.Error("a new app can be set up without a code")
	}
	b.do(http.MethodPost, "/2fa/enable", url.Values{"method": {"app"}, "code": {"000000"}})
	unchanged("enable without permission")

	b.do(http.MethodPost, "/2fa/change", url.Values{"action": {"recovery"}, "recovery": {recovery[0]}})
	fresh := recoveryField.FindAllStringSubmatch(b.do(http.MethodGet, "/2fa", nil).Body.String(), -1)
	if len(fresh) != 10 {
		t.Fatalf("%d new recovery codes", len(fresh))
	}
	b.do(http.MethodPost, "/2fa/change", url.Values{"action": {"change"}, "recovery": {recovery[1]}})
	unchanged("change with a replaced recovery code")
	before, _ := models.GetSecondFactor(user.Id)
	b.do(http.MethodPost, "/2fa/change", url.Values{"action": {"change"}, "recovery": {fresh[1][1]}})
	_, recovery = setUpApp(t, b)
	if after, _ := models.GetSecondFactor(user.Id); after.Secret == before.Secret {
		t.Error("the app was not changed")
	}
	b.do(http.MethodPost, "/2fa/change", url.Values{"action": {"off"}, "recovery": {recovery[0]}})
	if f, _ := models.GetSecondFactor(user.Id); f != nil {
		t.Error("2FA is still on")
	}
	loginAs(t, "changer")
}

func TestRequiredSecondFactor(t *testing.T) {
	admin := addUser(t, "require-admin", true)
	addUser(t, "require-user", false)
	t.Cleanup(func() { must(models.RequireSecondFactor(false)) })
	a, u := loginAs(t, "require-admin"), loginAs(t, "require-user")
	a.do(http.MethodGet, "/profile", nil)
	u.do(http.MethodGet, "/profile", nil)
	require := func(b *browser, value string) bool {
		b.do(http.MethodPost, "/profile/2fa/require", url.Values{"required": {value}})
		required, err := models.SecondFactorRequired()
		must(err)
		return required
	}
	if require(a, "on") {
		t.Error("an administrator without 2FA can require it")
	}
	_, recovery := setUpApp(t, a)
	if require(u, "on") {
		t.Error("a user without admin rights can require 2FA")
	}
	if !require(a, "on") {
		t.Fatal("2FA is not required")
	}

	for _, path := range []string{"/", "/profile", "/certificates"} {
		if w := u.do(http.MethodGet, path, nil); w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/2fa" {
			t.Errorf("%s without 2FA: status %d, location %q", path, w.Code, w.Header().Get("Location"))
		}
	}
	if body := u.do(http.MethodGet, "/api/v1/session", nil).Body.String(); !strings.Contains(body, "not authorized") {
		t.Errorf("API without 2FA: %.200s", body)
	}
	if !isLoggedIn(a) {
		t.Error("the administrator with 2FA is stopped as well")
	}
	setUpApp(t, u)
	if !isLoggedIn(u) {
		t.Error("the user cannot continue after the setup")
	}
	a.do(http.MethodPost, "/2fa/change", url.Values{"action": {"off"}, "recovery": {recovery[0]}})
	if f, _ := models.GetSecondFactor(admin.Id); f == nil {
		t.Error("2FA can be switched off although it is required")
	}
	if require(a, "") {
		t.Error("the requirement cannot be switched off")
	}
}

func TestAdministratorResetsTheSecondFactor(t *testing.T) {
	admin, user := addUser(t, "resetting-admin", true), addUser(t, "locked-out", false)
	a := loginAs(t, "resetting-admin")
	setUpApp(t, a)
	u := loginAs(t, "locked-out")
	setUpApp(t, u)
	reset := func(b *browser, id int64) *models.SecondFactor {
		b.do(http.MethodPost, "/profile/2fa/reset/"+strconv.FormatInt(id, 10), nil)
		f, err := models.GetSecondFactor(id)
		must(err)
		return f
	}
	if reset(u, user.Id) == nil {
		t.Error("a user without admin rights can reset 2FA without a code")
	}
	if reset(a, admin.Id) == nil {
		t.Error("the reset skips the code for the own account")
	}
	if reset(a, user.Id) != nil {
		t.Error("2FA was not reset")
	}
	loginAs(t, "locked-out")

	var entries []*models.AuditLog
	if _, err := orm.NewOrm().QueryTable("audit_log").Filter("Action__startswith", "2fa.").Filter("UserLogin", "resetting-admin").All(&entries); err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[1].Action != "2fa.reset" || entries[1].Target != "locked-out" {
		t.Errorf("audit log: %+v", entries)
	}
}
