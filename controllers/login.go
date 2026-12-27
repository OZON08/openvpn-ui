package controllers

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log"
	"math"
	"net/http"
	"os"
	"strconv"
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

type LoginController struct {
	BaseController
}

// loginLimiter is created at the first login, when the configuration is loaded.
var loginLimiter = sync.OnceValue(func() *lib.LoginLimiter {
	minutes := web.AppConfig.DefaultInt("LoginLockMinutes", 15)
	if minutes < 1 {
		minutes = 15
	}
	return lib.NewLoginLimiter(web.AppConfig.DefaultInt("LoginMaxFailures", 5), time.Duration(minutes)*time.Minute,
		web.AppConfig.DefaultString("TrustedProxies", ""))
})

func (c *LoginController) showLocked(wait time.Duration) {
	c.Ctx.Output.Header("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
	c.Ctx.Output.SetStatus(http.StatusTooManyRequests)
	flash := web.NewFlash()
	flash.Warning(c.T("Too many failed logins. Try again in %d min."), int(math.Ceil(wait.Minutes())))
	flash.Store(&c.Controller)
	if err := c.Render(); err != nil { // Beego does not render the page itself if a status is set
		logs.Error(err)
	}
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
	address := limiter.Address(c.Ctx.Request)
	if wait := limiter.Begin(address, login); wait > 0 {
		c.showLocked(wait)
		return
	}
	user, err := lib.Authenticate(login, password, authType)

	if err != nil {
		if wait := limiter.Remaining(address, login); wait > 0 {
			logs.Warn("Login locked for %s after too many failures. If this is the address of a reverse proxy, set OPENVPN_UI_TRUSTED_PROXIES.", address)
			models.WriteAuditLog(0, "", "login.locked", login[:min(len(login), 64)], "", address)
			c.showLocked(wait)
			return
		}
		flash.Warning("%s", c.T(err.Error()))
		flash.Store(&c.Controller)
		return
	}
	limiter.Succeed(address, login)
	user.Lastlogintime = time.Now()
	err = user.Update("Lastlogintime")
	if err != nil {
		flash.Warning("%s", err.Error())
		flash.Store(&c.Controller)
		return
	}
	flash.Success("%s", c.T("Successfully logged in"))

	c.SetLogin(user)
	models.WriteAuditLog(user.Id, user.Login, "login", "", "", c.Ctx.Input.IP())
	c.redirectWithFlash(flash, c.URLFor("MainController.Get"))
}

func (c *LoginController) Logout() {
	if c.Userinfo != nil {
		models.WriteAuditLog(c.Userinfo.Id, c.Userinfo.Login, "logout", "", "", c.Ctx.Input.IP())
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

	c.SetLogin(user)
	models.WriteAuditLog(user.Id, user.Login, "login", "", "", c.Ctx.Input.IP())

	flash := web.NewFlash()
	flash.Success("%s", c.T("Successfully logged in with Google"))
	c.redirectWithFlash(flash, c.URLFor("MainController.Get"))
}

// isVerifiedEmail reports whether Google confirms that the address belongs to the account.
func isVerifiedEmail(verified *bool) bool {
	return verified != nil && *verified
}
