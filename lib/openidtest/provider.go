// Package openidtest is a small OpenID Connect provider for tests.
package openidtest

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/beego/beego/v2/server/web"
)

const (
	ClientID = "openvpn-ui"
	Secret   = "secret-of-the-client"
	Token    = "access-token-of-the-user"
)

// Provider answers like a real one. Change its fields before a login to test other answers.
type Provider struct {
	URL      string
	Claims   map[string]any // of the ID token, nil removes one
	UserInfo map[string]any
	Key      *rsa.PrivateKey // that signs the ID token
	Down     bool

	t      *testing.T
	mu     sync.Mutex
	known  *rsa.PrivateKey
	logins map[string]url.Values // by code
}

var encode = base64.RawURLEncoding.EncodeToString

// NewKey returns a key for signatures.
func NewKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

// New starts a provider with one user, whose address is confirmed.
func New(t *testing.T) *Provider {
	t.Helper()
	key := NewKey(t)
	p := &Provider{t: t, Key: key, known: key, logins: map[string]url.Values{}, UserInfo: map[string]any{"sub": "42"},
		Claims: map[string]any{"sub": "42", "email": "anna@example.org", "email_verified": true}}
	server := httptest.NewServer(p)
	t.Cleanup(server.Close)
	p.URL = server.URL
	return p
}

// Configure sets up the UI for a provider until the end of the test. More settings follow as pairs of name and value.
func Configure(t *testing.T, issuer string, more ...string) {
	t.Helper()
	settings := append([]string{"OpenIDIssuer", issuer, "OpenIDClientID", ClientID, "OpenIDClientSecret", Secret,
		"OpenIDRedirectURL", "https://ui.example.org/login/openid/callback"}, more...)
	for i := 0; i < len(settings); i += 2 {
		if err := web.AppConfig.Set(settings[i], settings[i+1]); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = web.AppConfig.Set(settings[i], "") })
	}
}

// Login does what the user does at the provider, and returns the parameters of the callback.
func (p *Provider) Login(authURL string) url.Values {
	p.t.Helper()
	p.mu.Lock()
	defer p.mu.Unlock()
	u, err := url.Parse(authURL)
	if err != nil {
		p.t.Fatal(err)
	}
	q := u.Query()
	if q.Get("client_id") != ClientID || q.Get("response_type") != "code" || q.Get("code_challenge_method") != "S256" || q.Get("nonce") == "" || q.Get("state") == "" {
		p.t.Fatalf("incomplete request: %s", authURL)
	}
	code := rand.Text()
	p.logins[code] = q
	return url.Values{"code": {code}, "state": {q.Get("state")}}
}

func (p *Provider) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	answer := func(value any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(value)
	}
	if p.Down {
		http.Error(w, "down", http.StatusServiceUnavailable)
		return
	}
	switch r.URL.Path {
	case "/.well-known/openid-configuration":
		answer(map[string]any{"issuer": p.URL, "authorization_endpoint": p.URL + "/auth", "token_endpoint": p.URL + "/token",
			"jwks_uri": p.URL + "/keys", "userinfo_endpoint": p.URL + "/userinfo", "id_token_signing_alg_values_supported": []string{"RS256"}})
	case "/keys":
		answer(map[string]any{"keys": []any{map[string]any{"kty": "RSA", "alg": "RS256", "use": "sig", "kid": "1",
			"n": encode(p.known.N.Bytes()), "e": encode(big.NewInt(int64(p.known.E)).Bytes())}}})
	case "/token":
		p.token(w, r, answer)
	case "/userinfo":
		if r.Header.Get("Authorization") != "Bearer "+Token {
			http.Error(w, "unknown token", http.StatusUnauthorized)
			return
		}
		answer(p.UserInfo)
	default:
		http.NotFound(w, r)
	}
}

func (p *Provider) token(w http.ResponseWriter, r *http.Request, answer func(any)) {
	login, ok := p.logins[r.FormValue("code")]
	delete(p.logins, r.FormValue("code"))
	challenge := sha256.Sum256([]byte(r.FormValue("code_verifier")))
	id, secret, _ := r.BasicAuth()
	if !ok || id != ClientID || secret != Secret || login.Get("code_challenge") != encode(challenge[:]) || login.Get("redirect_uri") != r.FormValue("redirect_uri") {
		w.WriteHeader(http.StatusBadRequest)
		answer(map[string]string{"error": "invalid_grant"})
		return
	}
	claims := map[string]any{"iss": p.URL, "aud": ClientID, "nonce": login.Get("nonce"), "iat": time.Now().Unix(), "exp": time.Now().Add(time.Minute).Unix()}
	for name, value := range p.Claims {
		if claims[name] = value; value == nil {
			delete(claims, name)
		}
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		panic(err)
	}
	signed := encode([]byte(`{"alg":"RS256","kid":"1"}`)) + "." + encode(payload)
	hash := sha256.Sum256([]byte(signed))
	signature, err := rsa.SignPKCS1v15(rand.Reader, p.Key, crypto.SHA256, hash[:])
	if err != nil {
		panic(err)
	}
	answer(map[string]any{"access_token": Token, "token_type": "Bearer", "expires_in": 60, "id_token": signed + "." + encode(signature)})
}
