package controllers

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/beego/beego/v2/core/logs"
	"github.com/beego/beego/v2/server/web"
	"github.com/OZON08/openvpn-ui/lib"
	"github.com/OZON08/openvpn-ui/models"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	oauth2api "google.golang.org/api/oauth2/v2"
)

// Initialize OAuth2 configuration
var (
	oauthConf      *oauth2.Config
	allowedDomains []string
)

// generateOAuthState returns a cryptographically random hex string for use as the
// OAuth2 state parameter. A fresh value is generated per request and stored in the
// session, so CSRF attacks against the OAuth flow are not possible.
func generateOAuthState() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func init() {
	clientID := os.Getenv("GOOGLE_CLIENT_ID")
	clientSecret := os.Getenv("GOOGLE_CLIENT_SECRET")
	redirectURL := os.Getenv("GOOGLE_REDIRECT_URL")
	allowedDomainsStr := os.Getenv("ALLOWED_DOMAINS")

	if clientID == "" {
		log.Println("Environment variable GOOGLE_CLIENT_ID not set")
	}
	if clientSecret == "" {
		log.Println("Environment variable GOOGLE_CLIENT_SECRET not set")
	}
	if redirectURL == "" {
		log.Println("Environment variable GOOGLE_REDIRECT_URL not set")
	}
	if allowedDomainsStr == "" {
		log.Println("Environment variable ALLOWED_DOMAINS not set")
	}
	oauthConf = &oauth2.Config{
		ClientID:     clientID,
		ClientSecret: clientSecret,
		RedirectURL:  redirectURL,
		Scopes:       []string{"https://www.googleapis.com/auth/userinfo.email"},
		Endpoint:     google.Endpoint,
	}

	if allowedDomainsStr != "" {
		allowedDomains = strings.Split(allowedDomainsStr, ",")
	} else {
		allowedDomains = []string{}
	}
}

const tooManyLogins = "Too many failed logins. Try again in %d min."

type LoginController struct {
	BaseController
}

// loginLimiter is created at the first login, when the configuration is loaded.
var loginLimiter = sync.OnceValue(func() *lib.LoginLimiter {
	return newLimiter(web.AppConfig.DefaultInt("LoginMaxFailures", 5))
})

func newLimiter(failures int) *lib.LoginLimiter {
	minutes := web.AppConfig.DefaultInt("LoginLockMinutes", 15)
	if minutes < 1 {
		minutes = 15
	}
	return lib.NewLoginLimiter(failures, time.Duration(minutes)*time.Minute)
}

// waitingLogin is a login whose password was correct, but whose second factor is still open.
type waitingLogin struct {
	userID  int64
	until   time.Time
	message string
}

const (
	waitingSession = "waiting"
	waitingTime    = 10 * time.Minute
)

// passwordAccepted continues a login with a password, LDAP or Google. Accounts for OpenID have no other way in.
func (c *LoginController) passwordAccepted(user *models.User, message string) {
	uses, err := models.UsesOpenID(user.Id)
	if err != nil || uses {
		logs.Warn("Login of %s refused, the account uses OpenID: %v, error: %v", user.Login, uses, err)
		flash := web.NewFlash()
		flash.Error("%s", c.T("This account has no other login than OpenID."))
		c.redirectWithFlash(flash, c.LoginPath())
		return
	}
	c.firstFactorAccepted(user, message)
}

// firstFactorAccepted completes the login, or asks for the second factor first.
func (c *LoginController) firstFactorAccepted(user *models.User, message string) {
	flash := web.NewFlash()
	factor, err := models.GetSecondFactor(user.Id)
	if err != nil {
		logs.Error("Second factor of %s: %v", user.Login, err)
		flash.Error("%s", c.T("The login failed. See the log for details."))
		c.redirectWithFlash(flash, c.LoginPath())
		return
	}
	if factor == nil {
		c.completeLogin(user, message)
		return
	}
	if err := c.SessionRegenerateID(); err != nil {
		panic(err)
	}
	if err := c.SetSession(waitingSession, waitingLogin{user.Id, time.Now().Add(waitingTime), message}); err != nil {
		panic(err)
	}
	if factor.Method == models.FactorMail {
		c.sendCode(flash, user.Id, factor.Secret, maskAddress(factor.Secret))
	}
	c.redirectWithFlash(flash, c.URLFor("LoginController.Code"))
}

func (c *LoginController) completeLogin(user *models.User, message string) {
	flash := web.NewFlash()
	user.Lastlogintime = time.Now()
	if err := user.Update("Lastlogintime"); err != nil {
		logs.Error(err)
		flash.Error("%s", c.T("The login failed. See the log for details."))
		c.redirectWithFlash(flash, c.LoginPath())
		return
	}
	loginLimiter().Clear(c.clientAddress(), user.Login)
	c.SetLogin(user)
	c.audit("login", "")
	flash.Success("%s", message)
	c.redirectWithFlash(flash, c.URLFor("MainController.Get"))
}

// waiting returns the user who has to enter a code, or nil.
func (c *LoginController) waiting() (*models.User, *models.SecondFactor, string) {
	login, ok := c.GetSession(waitingSession).(waitingLogin)
	if !ok || time.Now().After(login.until) {
		return nil, nil, ""
	}
	user := &models.User{Id: login.userID}
	if err := user.Read("Id"); err != nil {
		return nil, nil, ""
	}
	factor, err := models.GetSecondFactor(user.Id)
	if err != nil {
		logs.Error("Second factor of %s: %v", user.Login, err)
	}
	if err != nil || factor == nil {
		return nil, nil, ""
	}
	return user, factor, login.message
}

// Code asks for the second factor after the password.
func (c *LoginController) Code() {
	flash := web.NewFlash()
	user, factor, message := c.waiting()
	if user == nil {
		_ = c.DelSession(waitingSession)
		flash.Warning("%s", c.T("Please log in again."))
		c.redirectWithFlash(flash, c.LoginPath())
		return
	}
	c.TplName = "login.html"
	c.Data["factor"] = factor
	if !c.Ctx.Input.IsPost() {
		return
	}
	if c.GetString("action") == "send" {
		if factor.Method == models.FactorMail {
			c.sendCode(flash, user.Id, factor.Secret, maskAddress(factor.Secret))
		}
		c.redirectWithFlash(flash, c.URLFor("LoginController.Code"))
		return
	}
	if !c.checkFactor(user, factor) {
		return
	}
	_ = c.DelSession(waitingSession)
	c.completeLogin(user, message)
}

func (c *LoginController) Login() {
	if c.IsLogin {
		c.Ctx.Redirect(302, c.URLFor("MainController.Get"))
		return
	}

	c.TplName = "login.html"
	if !c.Ctx.Input.IsPost() {
		return
	}

	flash := web.NewFlash()
	login := c.GetString("login")
	password := c.GetString("password")

	authType, err := web.AppConfig.String("AuthType")
	if err != nil {
		flash.Warning("%s", err.Error())
		flash.Store(&c.Controller)
		return
	}
	limiter := loginLimiter()
	address := c.clientAddress()
	if wait := limiter.Begin(address, login); wait > 0 {
		c.showLocked(tooManyLogins, wait)
		return
	}
	user, err := lib.Authenticate(login, password, authType)

	if err != nil {
		if wait := limiter.Remaining(address, login); wait > 0 {
			logs.Warn("Login locked for %s after too many failures. If this is the address of a reverse proxy, set OPENVPN_UI_TRUSTED_PROXIES.", address)
			c.audit("login.locked", login[:min(len(login), 64)])
			c.showLocked(tooManyLogins, wait)
			return
		}
		flash.Warning("%s", c.T(err.Error()))
		flash.Store(&c.Controller)
		return
	}
	limiter.Refund(address, login)
	c.passwordAccepted(user, c.T("Successfully logged in"))
}

func (c *LoginController) Logout() {
	if c.Userinfo != nil {
		c.audit("logout", "")
	}
	c.DelLogin()
	flash := web.NewFlash()
	flash.Success("%s", c.T("Successfully logged out"))
	c.redirectWithFlash(flash, c.URLFor("LoginController.Login"))
}

func (c *LoginController) GoogleLogin() {
	state, err := generateOAuthState()
	if err != nil {
		c.Ctx.WriteString("Failed to generate OAuth state")
		return
	}
	c.SetSession("oauth_state", state)
	url := oauthConf.AuthCodeURL(state)
	c.Redirect(url, 302)
}

func (c *LoginController) GoogleCallback() {
	state := c.GetString("state")
	sessionState, _ := c.GetSession("oauth_state").(string)
	c.DelSession("oauth_state")
	if state == "" || sessionState == "" || state != sessionState {
		c.Ctx.WriteString("Invalid OAuth state")
		return
	}

	code := c.GetString("code")
	token, err := oauthConf.Exchange(context.Background(), code)
	if err != nil {
		logs.Error("OAuth code exchange failed: %v", err)
		c.Ctx.WriteString("Authentication failed")
		return
	}

	client := oauthConf.Client(context.Background(), token)
	service, err := oauth2api.New(client)
	if err != nil {
		logs.Error("OAuth2 service creation failed: %v", err)
		c.Ctx.WriteString("Authentication failed")
		return
	}

	userinfo, err := service.Userinfo.Get().Do()
	if err != nil {
		logs.Error("OAuth2 user info fetch failed: %v", err)
		c.Ctx.WriteString("Authentication failed")
		return
	}

	if !isVerifiedEmail(userinfo.VerifiedEmail) {
		c.Ctx.WriteString("The email address is not verified")
		return
	}

	// Check if the user's email domain is allowed
	emailParts := strings.Split(userinfo.Email, "@")
	if len(emailParts) != 2 {
		c.Ctx.WriteString("Invalid email address from OAuth provider")
		return
	}
	emailDomain := emailParts[1]
	allowed := false
	for _, domain := range allowedDomains {
		if strings.EqualFold(emailDomain, domain) {
			allowed = true
			break
		}
	}

	if !allowed {
		c.Data["error"] = "Your Email is not allowed to login"
		c.TplName = "login.html"
		c.Render()
		return
	}

	user, err := lib.GetUserByEmail(userinfo.Email)
	if err != nil {
		if err.Error() == "user not found" {
			// Create a new user if not found and set the default values
			user = &models.User{
				Email:         userinfo.Email,
				Name:          userinfo.Email, // Set the name to the email address
				Login:         userinfo.Email,
				Lastlogintime: time.Now(),
				Allowed:       true, // Set to true because authenticated with Google
			}
			err = user.Insert()
			if err != nil {
				logs.Error("OAuth2 failed to create new user: %v", err)
				c.Ctx.WriteString("Authentication failed")
				return
			}
		} else {
			logs.Error("OAuth2 error fetching user: %v", err)
			c.Ctx.WriteString("Authentication failed")
			return
		}
	} else {
		// Update existing user's allowed status, last login time, and name
		user.Allowed = true
		user.Lastlogintime = time.Now()
		user.Name = userinfo.Email // Set the name to the email address
		err = user.Update("Allowed", "Lastlogintime", "Name")
		if err != nil {
			logs.Error("OAuth2 failed to update user: %v", err)
			c.Ctx.WriteString("Authentication failed")
			return
		}
	}

	// Check if the user is allowed
	if !user.Allowed {
		c.Data["error"] = "Access denied"
		c.TplName = "login.html"
		c.Render()
		return
	}

	c.passwordAccepted(user, c.T("Successfully logged in with Google"))
}

// isVerifiedEmail reports whether Google confirms that the address belongs to the account.
func isVerifiedEmail(verified *bool) bool {
	return verified != nil && *verified
}
