package controllers_test

import (
	"html"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/OZON08/openvpn-ui/lib"
	"github.com/OZON08/openvpn-ui/state"
)

var (
	htmlComment = regexp.MustCompile(`(?s)<!--.*?-->`)
	heading     = regexp.MustCompile(`(?s)<h([1-6])\b[^>]*>(.*?)</h[1-6]>`)
	headingTag  = regexp.MustCompile(`</?h[1-6]\b`)
	pageTitle   = regexp.MustCompile(`(?s)<title>(.*?)</title>`)
	htmlTag     = regexp.MustCompile(`<[^>]*>`)
)

func plainText(markup string) string {
	return strings.Join(strings.Fields(html.UnescapeString(htmlTag.ReplaceAllString(markup, ""))), " ")
}

// Screen reader users find the content by its headings (WCAG 1.3.1, 2.4.2 and 2.4.6).
func TestPagesHaveOneMainHeading(t *testing.T) {
	must(lib.LoadTranslations("../conf/locale"))
	for _, name := range []string{"server.conf", "config/client.conf"} { // these pages need their file
		path := filepath.Join(state.GlobalCfg.OVConfigPath, name)
		must(os.MkdirAll(filepath.Dir(path), 0o755))
		must(os.WriteFile(path, nil, 0o600))
		t.Cleanup(func() { _ = os.Remove(path) })
	}
	addUser(t, "heading-admin", true)
	admin, guest := loginAs(t, "heading-admin"), &browser{t: t, cookies: map[string]*http.Cookie{}}
	for _, page := range []struct {
		b            *browser
		path, en, de string
	}{
		{guest, "/login", "Sign in to start your session", "Melden Sie sich an, um die Sitzung zu starten"},
		{admin, "/", "Home", "Start"},
		{admin, "/certificates", "Certificates", "Zertifikate"},
		{admin, "/certificates/address/alice", "Change the static IP", "Statische IP ändern"},
		{admin, "/logs", "Logs", "Protokolle"},
		{admin, "/api-docs", "API documentation", "API-Dokumentation"},
		{admin, "/monitor", "Monitor", "Monitor"},
		{admin, "/auditlog", "Audit Log", "Audit-Log"},
		{admin, "/settings", "OpenVPN UI settings", "Einstellungen von OpenVPN UI"},
		{admin, "/ov/config", "OpenVPN server configuration", "Konfiguration des OpenVPN-Servers"},
		{admin, "/ov/clientconfig", "OpenVPN client configuration", "Konfiguration der OpenVPN-Clients"},
		{admin, "/ranges", "IP ranges", "IP-Bereiche"},
		{admin, "/easyrsa/config", "EasyRSA vars", "EasyRSA-Variablen"},
		{admin, "/dangerzone", "Maintenance", "Wartung"},
		{admin, "/profile", "Profile", "Profil"},
		{admin, "/2fa", "Two-factor authentication", "Zwei-Faktor-Anmeldung"},
	} {
		for lang, want := range map[string]string{"en": page.en, "de": page.de} {
			page.b.cookies["lang"] = &http.Cookie{Name: "lang", Value: lang}
			body := htmlComment.ReplaceAllString(page.b.do(http.MethodGet, page.path, nil).Body.String(), "")
			var main []string
			last := 1
			for _, found := range heading.FindAllStringSubmatch(body, -1) {
				level := int(found[1][0] - '0')
				if level == 1 {
					main = append(main, plainText(found[2]))
				}
				if level > last+1 {
					t.Errorf("%s (%s): h%d %q follows h%d", page.path, lang, level, plainText(found[2]), last)
				}
				last = level
			}
			if tags := len(headingTag.FindAllString(body, -1)); tags != 2*len(heading.FindAllString(body, -1)) {
				t.Errorf("%s (%s): a heading is not closed or contains another one", page.path, lang)
			}
			if len(main) != 1 || main[0] != want {
				t.Errorf("%s (%s): main headings %q, want %q", page.path, lang, main, want)
			}
			if page.b == guest {
				continue // the login page has a shorter title
			}
			if title := pageTitle.FindStringSubmatch(body); title == nil || plainText(title[1]) != want+" – OpenVPN UI" {
				t.Errorf("%s (%s): title %q", page.path, lang, title)
			}
		}
	}
}
