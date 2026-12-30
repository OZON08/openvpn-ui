package lib

import (
	"net"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/OZON08/openvpn-ui/lib/openidtest"
	"github.com/beego/beego/v2/server/web"
)

func useProvider(t *testing.T, issuer string) {
	t.Helper()
	for name, value := range map[string]string{"OpenIDIssuer": issuer, "OpenIDClientID": openidtest.ClientID, "OpenIDClientSecret": openidtest.Secret,
		"OpenIDRedirectURL": "https://ui.example.org/login/openid/callback", "OpenIDAdminGroup": "vpn-admins"} {
		if err := web.AppConfig.Set(name, value); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = web.AppConfig.Set(name, "") })
	}
}

func identify(t *testing.T, p *openidtest.Provider) (*Identity, error) {
	t.Helper()
	address, err := OpenIDAuthURL("state", "nonce", strings.Repeat("v", 43))
	if err != nil {
		return nil, err
	}
	return OpenIDIdentity(p.Login(address).Get("code"), "nonce", strings.Repeat("v", 43))
}

func TestOpenIDIdentity(t *testing.T) {
	p := openidtest.New(t)
	useProvider(t, p.URL)
	p.Claims["groups"] = []string{"family", "vpn-admins"}
	id, err := identify(t, p)
	if err != nil || id.ID != p.URL+" 42" || id.Email != "anna@example.org" || !id.Verified || !slices.Equal(id.Groups, []string{"family", "vpn-admins"}) {
		t.Fatalf("got %+v, %v", id, err)
	}

	for name, c := range map[string]struct {
		claims, info map[string]any
		verified     bool
		groups       int
	}{
		"address not confirmed":        {map[string]any{"email": "a@example.org", "email_verified": false, "groups": []string{}}, nil, false, 0},
		"nothing about confirmation":   {map[string]any{"email": "a@example.org", "groups": []string{}}, nil, false, 0},
		"confirmed as text":            {map[string]any{"email": "a@example.org", "email_verified": "true", "groups": []string{}}, nil, true, 0},
		"one group as text":            {map[string]any{"email": "a@example.org", "email_verified": true, "groups": "vpn-admins"}, nil, true, 1},
		"only in the user info":        {map[string]any{}, map[string]any{"email": "a@example.org", "email_verified": true, "groups": []string{"one", "two"}}, true, 2},
		"confirmed in the wrong place": {map[string]any{"email": "a@example.org"}, map[string]any{"email": "b@example.org", "email_verified": true}, false, 0},
	} {
		p.Claims, p.UserInfo = c.claims, map[string]any{"sub": "42"}
		p.Claims["sub"] = "42"
		for k, v := range c.info {
			p.UserInfo[k] = v
		}
		if id, err := identify(t, p); err != nil || id.Email != "a@example.org" || id.Verified != c.verified || len(id.Groups) != c.groups {
			t.Errorf("%s: got %+v, %v", name, id, err)
		}
	}
}

func TestOpenIDRefusesWrongTokens(t *testing.T) {
	p := openidtest.New(t)
	useProvider(t, p.URL)
	for name, claims := range map[string]map[string]any{
		"nonce":              {"nonce": "other"},
		"no nonce":           {"nonce": nil},
		"audience":           {"aud": "other"},
		"issued for another": {"aud": []string{openidtest.ClientID, "other"}, "azp": "other"},
		"issuer":             {"iss": "https://other.example.org"},
		"expired":            {"exp": time.Now().Add(-time.Minute).Unix()},
		"no subject":         {"sub": nil},
		"other user info":    {"sub": "43"},
	} {
		p.Claims = map[string]any{"sub": "42"}
		for k, v := range claims {
			p.Claims[k] = v
		}
		if id, err := identify(t, p); err == nil {
			t.Errorf("%s: accepted as %+v", name, id)
		}
	}
	p.Claims, p.Key = map[string]any{"sub": "42"}, openidtest.NewKey(t)
	if _, err := identify(t, p); err == nil {
		t.Error("accepted the signature of another key")
	}
}

func TestOpenIDSettings(t *testing.T) {
	if OpenIDEnabled() {
		t.Error("switched on without settings")
	}
	for _, issuer := range []string{"http://id.example.org", "id.example.org", "ftp://localhost"} {
		useProvider(t, issuer)
		if _, err := OpenIDAuthURL("s", "n", "v"); err == nil || !strings.Contains(err.Error(), "https") {
			t.Errorf("%s: %v", issuer, err)
		}
	}
	p := openidtest.New(t)
	useProvider(t, p.URL)
	address, err := OpenIDAuthURL("s", "n", "v")
	if err != nil {
		t.Fatal(err)
	}
	if u, _ := url.Parse(address); u.Query().Get("scope") != "openid email profile" || OpenIDName() != "OpenID" || !OpenIDEnabled() {
		t.Errorf("address %s, name %q", address, OpenIDName())
	}
}

func TestOpenIDProviderComesBack(t *testing.T) {
	p := openidtest.New(t)
	useProvider(t, p.URL)
	p.Down = true
	if _, err := identify(t, p); err == nil {
		t.Fatal("no error although the provider is down")
	}
	p.Down = false
	if _, err := identify(t, p); err != nil {
		t.Errorf("still refused after the provider is back: %v", err)
	}

	silent, err := net.Listen("tcp", "127.0.0.1:0") // accepts and never answers
	if err != nil {
		t.Fatal(err)
	}
	defer silent.Close()
	useProvider(t, "http://"+silent.Addr().String())
	openIDTimeout = 200 * time.Millisecond
	defer func() { openIDTimeout = 10 * time.Second }()
	start := time.Now()
	if _, err := OpenIDAuthURL("s", "n", "v"); err == nil || time.Since(start) > 2*time.Second {
		t.Errorf("no answer: %v after %v", err, time.Since(start))
	}
}
