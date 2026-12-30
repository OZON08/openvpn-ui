# Login with OpenID Connect Design

Issue: [#48](https://github.com/OZON08/openvpn-ui/issues/48)

## Intent

Users log in to the UI with an account they already have, at any provider that supports OpenID Connect, such as
Keycloak, Authentik or Authelia. The UI does not need, ask for or store a password for them.

## Goals

- One set of settings works with every provider that follows the standard.
- **No password is stored for an account that uses OpenID**, neither its own nor one of the provider.
- Nobody gets the account of somebody else because an email address matches.
- If the provider fails, an administrator still gets in.
- Without the new settings, nothing changes.

## Non-goals

- Several providers at the same time, and logging out at the provider.
- Replacing the login with a password, LDAP or Google.
- VPN connections. Clients still connect with their certificate.

## Approaches

| Approach | Trade-off |
|---|---|
| **A: `github.com/coreos/go-oidc/v3` with the existing `golang.org/x/oauth2` (recommended)** | small, Apache 2.0, checks signature, issuer, audience and expiry. We only add the check of the nonce |
| B: `github.com/zitadel/oidc` | also contains a provider and more flows that we do not need |
| C: only read the user info of the provider, as the Google login does | no new module, but no signed proof of who logged in, and no nonce |
| D: an authentication proxy in front of the UI | no code here, but one more service for everybody, and the UI would have to trust a header |

## No stored passwords

An account logs in **either** with a password **or** with OpenID, never with both. LDAP and Google are refused for an
OpenID account too, or they would be a second way in with the same login name or address.

| What | Rule |
|---|---|
| New account for OpenID | the form has no password fields then, and the stored password is empty |
| Existing account changed to OpenID | its stored password is deleted at once |
| Login with a password | always refused for these accounts, since 0.13.1 also with an empty one |
| Profile page | shows no password fields. Today it demands a new password for every change, so it would create one (#77) |
| Tokens of the provider | only used during the login, never stored or logged |
| Password at the provider | is typed in there and never reaches the UI |
| Client secret | only in the environment, not in the database, the page or the log |

Accounts created by the Google login have no password either. The changed profile page applies to them too.

**The first administrator always keeps a password.** This account cannot be changed to OpenID. It is the way in if the provider fails.

## Login

```mermaid
sequenceDiagram
  participant B as Browser
  participant U as OpenVPN UI
  participant P as Provider
  B->>U: Sign in with OpenID
  U->>B: to the provider, with state, nonce and PKCE
  B->>P: log in there
  P->>B: back to the UI with a code
  B->>U: code and state
  U->>P: code, client secret and PKCE verifier
  P->>U: signed ID token
  U->>U: check token and nonce, find the account
  U->>B: second factor if set up, then logged in
```

- If the ID token has no address or groups, the UI asks the user info of the provider and compares the fixed ID.
- State, nonce and PKCE verifier are random, belong to the session, and work once.
- 2FA of the UI works as for every other login: whoever set it up needs it, and "required for all users" includes OpenID.
- The provider is first contacted at the first login, with a limit of 10 seconds. The UI starts without it.
- Failures show a page with a message and the login form, in German or English. Details are only in the log.

## Which account

1. The provider's fixed ID of the user (`iss` and `sub`) is known: this account.
2. Otherwise the email address, only if the provider confirms it (`email_verified`), and only for an account that an
   administrator set to OpenID and that is not connected yet. It is then connected to the fixed ID for good.
3. Otherwise the login is refused. With `OPENVPN_UI_OIDC_CREATE_USERS=true`, a normal user without a password is created instead,
   but never if the address belongs to an existing account.

A later change of the email address on either side changes nothing. An address of a password account is refused with a hint to ask an administrator.

By default, the UI decides who is an administrator, as today. With `OPENVPN_UI_OIDC_ADMIN_GROUP`, membership in this group
decides at every login, in both directions. If the token has no groups, the user is no administrator.

## Settings

Environment and `app.conf`, as for email and InfluxDB:

| Variable | Meaning |
|---|---|
| `OPENVPN_UI_OIDC_ISSUER` | address of the provider. Empty: OpenID is off |
| `OPENVPN_UI_OIDC_CLIENT_ID`, `_CLIENT_SECRET` | from the provider |
| `OPENVPN_UI_OIDC_REDIRECT_URL` | `https://…/login/openid/callback` |
| `OPENVPN_UI_OIDC_NAME` | name on the button, default `OpenID` |
| `OPENVPN_UI_OIDC_SCOPES` | default `openid email profile`. Some providers need `groups` too |
| `OPENVPN_UI_OIDC_CREATE_USERS` | default `false` |
| `OPENVPN_UI_OIDC_ADMIN_GROUP` | default empty |

The issuer must use `https`. `http` is only accepted for `localhost`. Certificates are always checked.
The `GOOGLE_*` settings and the Google login stay as they are.

## Interface

```
Create user                          Managing Profiles
  Login   [ anna            ]          anna   OpenID, connected   [Change login]
  Name    [ Anna            ]          ben    Password            [Change login]
  Email   [ anna@example.org]          admin  Password
  Log in with
   ( ) Password   (x) OpenID         Login of ben
  (password fields are hidden)         ( ) Password   (x) OpenID
                                       The stored password is deleted.
                                       [Save]  [Cancel]
```

- Users with OpenID see their email address, but only an administrator can change it.
- "Change login" opens a page of its own with the same choice. It says that the password is deleted, or asks for a new one.
- The choice only appears if OpenID is set up. Accounts that use OpenID stay visible and can be changed back if it is switched off later.
- German and English, light and dark, labels, keyboard and messages as on the other pages. The form also works without JavaScript.

## Storage

One new table `openid_account`: user, issuer and subject (empty until the first login). A row means "this account uses OpenID".
Issuer and subject together are unique. Deleting a user deletes the row. No existing table changes, so going back to an earlier version works.
Accounts with OpenID cannot log in there.

## If something goes wrong

| Case | Way out |
|---|---|
| Provider does not answer | message after 10 seconds at most, the first administrator logs in with the password |
| Change to another provider | the fixed ID differs. "Change login" with OpenID again removes the old connection |
| User blocked at the provider | no new login. An open session in the UI stays until it ends, so also delete the user in the UI |
| Provider does not confirm addresses | refused, with the reason in the log. The README names the setting for the tested providers |

The audit log records the login, the first connection, changes between password and OpenID, and changes of administrator rights by the group.

## Tests

- HTTP tests with a small provider inside the test: success, wrong state, nonce, signature, audience and issuer, expired token, reused
  callback, unconfirmed address, address of a password account, unknown user, group added and removed, provider without an answer.
- No password: the stored value is empty after creating and changing an account, a login with a password is refused, and the profile page can be saved without one.
- The secret and tokens appear neither in the log nor in the database.
- Trial with real providers in throwaway containers: Dex and Authelia. Only these are named as tested.
- Accessibility and both themes in a browser, as for the other pages.

## Release

Part of a collected feature release, not a patch. Documentation: README with an example and pictures, DOCKER_HUB, compose template, changelog, roadmap.
