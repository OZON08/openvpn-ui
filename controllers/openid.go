package controllers

import (
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/OZON08/openvpn-ui/lib"
	"github.com/OZON08/openvpn-ui/models"
	"github.com/beego/beego/v2/core/logs"
	"github.com/beego/beego/v2/server/web"
	"golang.org/x/oauth2"
)

const openIDSession = "openid"

// openIDStart is a login that the user continues at the provider.
type openIDStart struct {
	state, nonce, verifier string
	until                  time.Time
}

func (c *LoginController) NestPrepare() {
	if lib.OpenIDEnabled() {
		c.Data["openIDLabel"] = fmt.Sprintf(c.T("Sign in with %s"), lib.OpenIDName())
	}
}

// OpenIDLogin sends the browser to the provider.
func (c *LoginController) OpenIDLogin() {
	if !lib.OpenIDEnabled() {
		c.Abort("404")
	}
	start := openIDStart{rand.Text(), rand.Text(), oauth2.GenerateVerifier(), time.Now().Add(waitingTime)}
	address, err := lib.OpenIDAuthURL(start.state, start.nonce, start.verifier)
	if err == nil {
		err = c.SetSession(openIDSession, start)
	}
	if err != nil {
		c.refuseOpenID(err, "The provider of the login does not answer. Please try again later, or log in with a password.")
		return
	}
	c.Redirect(address, 302)
}

// OpenIDCallback receives the browser from the provider.
func (c *LoginController) OpenIDCallback() {
	if !lib.OpenIDEnabled() {
		c.Abort("404")
	}
	start, ok := c.GetSession(openIDSession).(openIDStart)
	_ = c.DelSession(openIDSession)
	if !ok || time.Now().After(start.until) || c.GetString("state") != start.state {
		c.refuseOpenID(errors.New("the callback does not belong to a login of this browser"), "Please log in again.")
		return
	}
	if reason := c.GetString("error"); reason != "" {
		c.refuseOpenID(fmt.Errorf("the provider answers %q", reason), "The provider refused the login.")
		return
	}
	id, err := lib.OpenIDIdentity(c.GetString("code"), start.nonce, start.verifier)
	if err != nil {
		c.refuseOpenID(err, "The login failed. See the log for details.")
		return
	}
	user, err := c.openIDUser(id)
	switch {
	case errors.Is(err, models.ErrOpenIDUnconfirmed):
		c.refuseOpenID(err, "The provider does not confirm your email address.")
	case errors.Is(err, models.ErrOpenIDUnknown), errors.Is(err, models.ErrOpenIDTaken):
		c.refuseOpenID(fmt.Errorf("%w: %q", err, id.Email), "Your account is not set up for this login. Please ask an administrator.")
	case err != nil:
		c.refuseOpenID(err, "The login failed. See the log for details.")
	default:
		c.firstFactorAccepted(user, c.T("Successfully logged in"))
	}
}

// openIDUser finds, connects or creates the account, and applies the group of the administrators.
func (c *LoginController) openIDUser(id *lib.Identity) (*models.User, error) {
	user, connected, err := models.FindOpenIDUser(id.ID, id.Email, id.Verified)
	if errors.Is(err, models.ErrOpenIDUnknown) && lib.OpenIDCreatesUsers() {
		if user, err = models.CreateOpenIDUser(id.ID, id.Email); err == nil {
			c.audit("user.create", user.Login, "OpenID")
		}
	}
	if err != nil {
		return nil, err
	}
	if connected {
		c.audit("openid.connect", user.Login)
	}
	if group := lib.OpenIDAdminGroup(); group != "" && user.IsAdmin != slices.Contains(id.Groups, group) {
		user.IsAdmin = !user.IsAdmin
		if err := user.Update("IsAdmin", "Updated"); err != nil {
			return nil, err
		}
		c.audit("user.admin", user.Login, fmt.Sprintf("%v, by the OpenID group", user.IsAdmin))
	}
	return user, nil
}

func (c *LoginController) refuseOpenID(err error, message string) {
	logs.Warn("Login with OpenID refused: %v", err)
	flash := web.NewFlash()
	flash.Error("%s", c.T(message))
	c.redirectWithFlash(flash, c.LoginPath())
}
