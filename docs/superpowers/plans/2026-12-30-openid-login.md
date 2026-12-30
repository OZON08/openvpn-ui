# Login with OpenID Connect Implementation Plan

> Execution: natively in one session with superpowers:executing-plans, test first, with a self-review at the end.

**Goal:** Users log in to the UI at any OpenID Connect provider, and the UI stores no password for them.

**Architecture:** `lib/openid.go` talks to the provider and returns a checked identity. `models/openid.go` decides which
account belongs to it. `controllers/openid.go` connects both with the session, and ends in the existing second factor step.

**Tech stack:** Go 1.27.5, Beego 2.3.10, SQLite, `github.com/coreos/go-oidc/v3` v3.22.0 with the existing `golang.org/x/oauth2`.

**Spec:** [2026-12-30-openid-login-design.md](../specs/2026-12-30-openid-login-design.md)

## Global constraints

- An OpenID account has the stored password `""`, and no way in besides OpenID. User 1 always keeps a password.
- Tokens, codes and the client secret appear neither in the database, a page nor the log.
- An error of the database or the provider refuses the login, it never skips a check.
- Without `OPENVPN_UI_OIDC_ISSUER`, nothing changes and no provider is contacted.
- UI texts in English in the template, German ("Sie") in `conf/locale/de.json`. Light and dark theme, labels, keyboard.
- New modules: go-oidc and go-jose, both Apache 2.0. `vendor/` includes them with their licences.

## Review focus

- LDAP or Google logs in to an account that uses OpenID → refused.
- Two accounts whose addresses differ only in capital letters → refused, no guess.
- Two callbacks connect the same account at the same time → only one wins.
- The callback is opened twice, or in another browser → refused, back to the login page.
- The provider was not reachable at the first try and is now → the login works without a restart.

## Tasks

### 1. Profile page without a new password (#77)

**Files:** `controllers/profile.go` (`Post`), `views/profile.html` (tab 1), `controllers/http_test.go`

- [x] Failing test `TestProfileKeepsThePassword`: name changed with empty password fields → the hash is unchanged; new password with
  repetition → changed; 11 characters or a different repetition → error, unchanged; account with password `""` that sends one anyway → stays `""`.
- [x] Password fields are optional, with the hint "Leave it empty to keep your password". Hidden if the account has none. Update only the changed columns.
- [x] Commit `fix: change the profile without a new password`, `Closes #77`. **This is a pull request of its own.**

### 2. Provider

**Files:** `lib/openid.go`, `lib/openid_test.go`, `go.mod`, `vendor/`, `conf/app.conf`, `build/assets/app.conf`

**Produces:**
`type Identity struct { ID, Email string; Verified bool; Groups []string }`, where `ID` is issuer, space, subject.
`func OpenIDEnabled() bool`, `func OpenIDName() string`
`func OpenIDAuthURL(state, nonce, verifier string) (string, error)`
`func OpenIDIdentity(code, nonce, verifier string) (*Identity, error)`

- [x] Test provider `openidtest.New(t)` in `lib/openidtest/provider.go` (`httptest`, RSA key, discovery, keys, token, user info). It checks PKCE
  and the client secret, and its claims and signing key can be changed by a test. Used here and in task 4.
- [x] Failing tests: valid token; wrong nonce, key, audience, issuer; expired; `email_verified` missing, `false`, `"true"`; address and
  groups only in the user info; user info with another subject; `groups` as one string; issuer with `http` outside `localhost`;
  provider without an answer ends after 10 seconds (shorter in the test); down at first, later up.
- [x] Implementation: provider read at the first login and kept only on success. HTTP client with 10 seconds through `oidc.ClientContext`
  and `context.Background()`, since the key set outlives the request. PKCE with `oauth2.S256ChallengeOption`.
- [x] Commit `feat: check the identity of an OpenID provider`.

### 3. Accounts

**Files:** `models/openid.go`, `models/openid_test.go`, `models/models.go` (register), `models/user.go` (`DeleteUser`)

**Produces:**
`type OpenIDAccount struct { UserId int64 (pk); Identity *string (null, unique, size 512) }`, table `openid_account`
`func OpenIDAccounts() (map[int64]bool, error)`: accounts that use OpenID, `true` if connected
`func UsesOpenID(userID int64) (bool, error)`
`func SwitchToOpenID(user *User) error`: deletes password and old connection in one transaction, refuses user 1
`func SwitchToPassword(user *User, hash string) error`
`func FindOpenIDUser(id, email string, verified bool) (user *User, connected bool, err error)`: `connected` for a new connection
`func CreateOpenIDUser(id, email string) (*User, error)`
`var ErrOpenIDRefused, ErrOpenIDAddressTaken`

- [x] Failing tests: password is `""` after the switch; user 1 refused; several accounts not yet connected (that is why `Identity` can be null);
  known ID finds the account after a change of the address; unverified address refused; password account refused with `ErrOpenIDAddressTaken`;
  account already connected to another ID refused; ambiguous addresses refused; 10 parallel connections, one wins; deleting removes the row.
- [x] Connect with `UPDATE … WHERE user_id = ? AND identity IS NULL` and check the number of rows.
- [x] Commit `feat: accounts that log in with OpenID`.

### 4. Login

**Files:** `controllers/openid.go`, `controllers/openid_test.go`, `controllers/login.go`, `views/login.html`, `routers/router.go`

**Routes:** `GET /login/openid`, `GET /login/openid/callback`

- [x] Failing tests: login end to end; with 2FA the code page follows; "required for all" leads to the setup; wrong, missing and reused state;
  `error=access_denied`; unknown user refused, or created with `OPENVPN_UI_OIDC_CREATE_USERS=true` as a normal user; group makes and removes an
  administrator, never for user 1; no button and 404 if OpenID is off; every failure ends on `/login` without the code in the address.
- [x] Failing test `TestOpenIDAccountHasNoOtherLogin`: password, LDAP and Google are refused. One check in `passwordAccepted`, which all three use;
  the OpenID callback calls the part behind it.
- [x] Audit log: `login`, `openid.connect`, `user.create`, `user.admin`, and `user.login_method` from task 5. Failing test that log and database contain neither token nor secret.
- [x] Commit `feat: log in with OpenID Connect`, `Closes #48`.

### 5. Managing accounts

**Files:** `controllers/profile.go`, `views/profile.html`, new `views/accountlogin.html` and `views/common/login-method.html`, `conf/locale/de.json`, `routers/router.go`

**Route:** `GET, POST /profile/login/:key`, administrators only

- [x] Failing tests: create with OpenID and no password; switch in both directions; switching to a password needs 12 characters; normal users and user 1
  refused; without OpenID in the settings no choice, but existing OpenID accounts can be switched back; all texts in German.
- [x] The choice is a `fieldset` with `legend`. Without JavaScript the password fields stay visible and are ignored for OpenID.
- [x] Use ui-ux-pro-max. Check with axe in German and English, light and dark, 1280 and 375 px.
- [x] Commit `feat: choose password or OpenID for each account`.

### 6. Trial, documentation and review

- [x] Trial with Dex and with Authelia in throwaway containers: new account, connected account, group, provider stopped, first administrator still gets in.
- [x] Update from 0.13.1 with an existing database, and back again: password accounts work in both.
- [x] README with settings, an example, pictures and the flow; `docs/docker-compose.yml`, DOCKER_HUB, CHANGELOG `[Unreleased]`, ROADMAP, SECURITY if needed.
- [x] All Go tests, stack test, `govulncheck`, Trivy.
- [x] Self-review against spec and review focus, then the pull request.

## Changes during the work

- The search for the address does not use the filter `iexact`: it takes `_` and `%` as wildcards, so another account could match.
- Users of an OpenID account cannot change their address themselves, or they could take one of somebody else before the first login.
- Forms only write the columns they change, so none can restore a deleted password.
