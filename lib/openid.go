package lib

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/beego/beego/v2/server/web"
	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

// Identity is a user whom the OpenID provider has confirmed.
type Identity struct {
	ID       string // issuer and subject, never changes
	Email    string
	Verified bool // the provider confirms the address
	Groups   []string
}

var (
	openIDTimeout = 10 * time.Second // for all requests of one step of the login

	// The provider is read at the first login, and kept only on success.
	openIDProvider struct {
		sync.Mutex
		issuer string
		*oidc.Provider
	}
)

func openIDSetting(name, fallback string) string {
	if value := strings.TrimSpace(web.AppConfig.DefaultString("OpenID"+name, "")); value != "" {
		return value
	}
	return fallback
}

// OpenIDEnabled reports whether a provider is configured.
func OpenIDEnabled() bool { return openIDSetting("Issuer", "") != "" }

// OpenIDName is the name of the provider on the button.
func OpenIDName() string { return openIDSetting("Name", "OpenID") }

// OpenIDAdminGroup returns the group whose members are administrators, or "" if the UI decides.
func OpenIDAdminGroup() string { return openIDSetting("AdminGroup", "") }

// OpenIDCreatesUsers reports whether unknown users get an account.
func OpenIDCreatesUsers() bool { return web.AppConfig.DefaultBool("OpenIDCreateUsers", false) }

func openIDConfig(ctx context.Context) (*oidc.Provider, *oauth2.Config, error) {
	issuer := openIDSetting("Issuer", "")
	u, err := url.Parse(issuer)
	if err != nil {
		return nil, nil, err
	}
	local := u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1"
	if u.Host == "" || u.Scheme != "https" && !(u.Scheme == "http" && local) {
		return nil, nil, fmt.Errorf("OpenIDIssuer %q must begin with https://", issuer)
	}

	openIDProvider.Lock()
	provider := openIDProvider.Provider
	if openIDProvider.issuer != issuer {
		provider = nil
	}
	openIDProvider.Unlock()
	if provider == nil { // without the lock, or everybody waits for a provider that does not answer
		if provider, err = oidc.NewProvider(ctx, issuer); err != nil {
			return nil, nil, err
		}
		openIDProvider.Lock()
		openIDProvider.issuer, openIDProvider.Provider = issuer, provider
		openIDProvider.Unlock()
	}
	return provider, &oauth2.Config{ClientID: openIDSetting("ClientID", ""), ClientSecret: openIDSetting("ClientSecret", ""),
		RedirectURL: openIDSetting("RedirectURL", ""), Endpoint: provider.Endpoint(),
		Scopes: strings.Fields(openIDSetting("Scopes", "openid email profile"))}, nil
}

func openIDContext() (context.Context, context.CancelFunc) {
	ctx := oidc.ClientContext(context.Background(), &http.Client{Timeout: openIDTimeout})
	return context.WithTimeout(ctx, openIDTimeout)
}

// OpenIDAuthURL returns the page of the provider where the user logs in.
func OpenIDAuthURL(state, nonce, verifier string) (string, error) {
	ctx, cancel := openIDContext()
	defer cancel()
	_, config, err := openIDConfig(ctx)
	if err != nil {
		return "", err
	}
	return config.AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier)), nil
}

// openIDClaims are what we use of the ID token or the user info. Providers differ in the types.
type openIDClaims struct {
	Email    string `json:"email"`
	Verified any    `json:"email_verified"`
	Groups   any    `json:"groups"`
	Party    string `json:"azp"`
}

// OpenIDIdentity exchanges the code of the callback for the checked identity of the user.
func OpenIDIdentity(code, nonce, verifier string) (*Identity, error) {
	ctx, cancel := openIDContext()
	defer cancel()
	provider, config, err := openIDConfig(ctx)
	if err != nil {
		return nil, err
	}
	token, err := config.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return nil, err
	}
	raw, _ := token.Extra("id_token").(string)
	idToken, err := provider.Verifier(&oidc.Config{ClientID: config.ClientID}).Verify(ctx, raw)
	if err != nil {
		return nil, err
	}
	var claims openIDClaims
	if err := idToken.Claims(&claims); err != nil {
		return nil, err
	}
	switch {
	case nonce == "" || subtle.ConstantTimeCompare([]byte(idToken.Nonce), []byte(nonce)) != 1:
		return nil, errors.New("the ID token belongs to another login")
	case len(idToken.Audience) > 1 && claims.Party != config.ClientID:
		return nil, errors.New("the ID token was issued for another application")
	case idToken.Subject == "":
		return nil, errors.New("the ID token names no user")
	}

	// Some providers put the address or the groups only there.
	if missing := claims.Email == "" || claims.Groups == nil && OpenIDAdminGroup() != ""; missing && provider.UserInfoEndpoint() != "" {
		info, err := provider.UserInfo(ctx, oauth2.StaticTokenSource(token))
		if err != nil {
			return nil, err
		}
		var more openIDClaims
		if err := info.Claims(&more); err != nil {
			return nil, err
		}
		if info.Subject != idToken.Subject {
			return nil, errors.New("the user info belongs to another user")
		}
		if claims.Email == "" {
			claims.Email, claims.Verified = more.Email, more.Verified
		}
		if claims.Groups == nil {
			claims.Groups = more.Groups
		}
	}

	id := &Identity{ID: openIDSetting("Issuer", "") + " " + idToken.Subject, Email: claims.Email,
		Verified: claims.Verified == true || claims.Verified == "true"}
	switch groups := claims.Groups.(type) {
	case string:
		id.Groups = []string{groups}
	case []any:
		for _, group := range groups {
			if name, ok := group.(string); ok {
				id.Groups = append(id.Groups, name)
			}
		}
	}
	return id, nil
}
