package controllers_test

import (
	"net"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/OZON08/openvpn-ui/models"
	"github.com/beego/beego/v2/server/web"
	ber "github.com/go-asn1-ber/asn1-ber"
	"github.com/go-ldap/ldap/v3"
	"gopkg.in/hlandau/passlib.v1"
)

func TestProfileKeepsThePassword(t *testing.T) {
	user := addUser(t, "keeper", false)
	b := loginAs(t, "keeper")
	save := func(name, password, repeated string) (*models.User, string) {
		t.Helper()
		b.do(http.MethodGet, "/profile", nil)
		w := b.do(http.MethodPost, "/profile", url.Values{"Name": {name}, "Email": {"keeper@example.org"}, "Password": {password}, "Repassword": {repeated}})
		saved := must2(findUser("keeper"))
		return saved, w.Body.String()
	}

	if saved, _ := save("Renamed", "", ""); saved.Name != "Renamed" || saved.Password != user.Password {
		t.Errorf("without a new password: name %q, password changed: %v", saved.Name, saved.Password != user.Password)
	}
	for _, bad := range [][2]string{{"elevenchars", "elevenchars"}, {testPassword + "1", testPassword + "2"}, {"", testPassword}, {testPassword + "1", ""}} {
		if saved, page := save("Refused", bad[0], bad[1]); saved.Name != "Renamed" || saved.Password != user.Password || !strings.Contains(page, `class="field-error"`) {
			t.Errorf("the passwords %q are accepted, or without a message", bad)
		}
	}
	saved, _ := save("Renamed", testPassword+"2", testPassword+"2")
	if _, err := passlib.Verify(testPassword+"2", saved.Password); err != nil {
		t.Errorf("the new password is not stored: %v", err)
	}

	// For example an account of the Google login
	saved.Password = ""
	must(saved.Update("Password"))
	if saved, page := save("No password", testPassword, testPassword); saved.Name != "No password" || saved.Password != "" || strings.Contains(page, `name="Password"`) {
		t.Errorf("name %q, has a password: %v, page asks for one: %v", saved.Name, saved.Password != "", strings.Contains(page, `name="Password"`))
	}
}

// ldapServer accepts every password.
func ldapServer(t *testing.T) string {
	listener := must2(net.Listen("tcp", "127.0.0.1:0"))
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				request, err := ber.ReadPacket(conn)
				if err != nil {
					return
				}
				answer := ber.NewSequence("")
				answer.AppendChild(request.Children[0]) // ID of the message
				bind := ber.Encode(ber.ClassApplication, ber.TypeConstructed, ldap.ApplicationBindResponse, nil, "")
				bind.AppendChild(ber.NewInteger(ber.ClassUniversal, ber.TypePrimitive, ber.TagEnumerated, 0, ""))
				bind.AppendChild(ber.NewString(ber.ClassUniversal, ber.TypePrimitive, ber.TagOctetString, "", ""))
				bind.AppendChild(ber.NewString(ber.ClassUniversal, ber.TypePrimitive, ber.TagOctetString, "", ""))
				answer.AppendChild(bind)
				_, _ = conn.Write(answer.Bytes())
			}()
		}
	}()
	return listener.Addr().String()
}

func useLdap(t *testing.T) {
	t.Helper()
	for key, value := range map[string]string{"AuthType": "ldap", "LdapAddress": ldapServer(t), "LdapBindDn": "cn=%s,dc=example", "LdapTransport": "plain", "LdapInsecureSkipVerify": "false"} {
		former := web.AppConfig.DefaultString(key, "")
		must(web.AppConfig.Set(key, value))
		t.Cleanup(func() { must(web.AppConfig.Set(key, former)) })
	}
}

func TestEveryNewLdapUserCanLogIn(t *testing.T) {
	useLdap(t)
	for login, email := range map[string]string{"ldap-one": "ldap-one@localhost", "ldap-two": "ldap-two@localhost", "ldap@example.org": "ldap@example.org"} {
		if !isLoggedIn(loginAs(t, login)) {
			t.Errorf("%s is not logged in", login)
		}
		user, err := findUser(login)
		if err != nil {
			t.Errorf("%s: %v", login, err)
			continue
		}
		t.Cleanup(func() { _ = models.DeleteUser(user) })
		if user.Name != login || user.Email != email || user.IsAdmin || user.Password != "" {
			t.Errorf("%s has name %q, address %q, administrator %v", login, user.Name, user.Email, user.IsAdmin)
		}
	}
}
