package controllers

import (
	"math"
	"net/http"
	"net/mail"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/OZON08/openvpn-ui/lib"
	"github.com/OZON08/openvpn-ui/models"
	"github.com/beego/beego/v2/core/logs"
	"github.com/beego/beego/v2/server/web"
)

// Session keys of a setup. The session only holds them until it is complete.
const (
	setupKeySession    = "2fa-key"      // of the app
	setupMailSession   = "2fa-mail"     // address
	setupUntilSession  = "2fa-change"   // end of the permission to replace the second factor
	newRecoverySession = "2fa-recovery" // codes to show once
	setupTime          = 10 * time.Minute
)

// They are created at the first use, when the configuration is loaded.
var (
	secondFactors = sync.OnceValue(func() *lib.SecondFactors {
		return lib.NewSecondFactors(filepath.Join(filepath.Dir(web.AppConfig.DefaultString("dbPath", "")), "2fa.key"))
	})
	// codeLimiter counts per account. Unlike the limit for passwords it cannot be switched off, because
	// 6 digits are quickly guessed.
	codeLimiter = sync.OnceValue(func() *lib.LoginLimiter {
		failures := web.AppConfig.DefaultInt("LoginMaxFailures", 5)
		if failures < 1 {
			failures = 5
		}
		return newLimiter(failures)
	})
	mailLimiter = sync.OnceValue(func() *lib.LoginLimiter { return newLimiter(5) })
)

func accountKey(userID int64) string {
	return "user " + strconv.FormatInt(userID, 10)
}

// showLocked renders the page with the remaining time of the lock.
func (c *BaseController) showLocked(text string, wait time.Duration) {
	c.Ctx.Output.Header("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
	c.Ctx.Output.SetStatus(http.StatusTooManyRequests)
	flash := web.NewFlash()
	flash.Warning(c.T(text), int(math.Ceil(wait.Minutes())))
	flash.Store(&c.Controller)
	if err := c.Render(); err != nil { // Beego does not render the page itself if a status is set
		logs.Error(err)
	}
}

// checkCode runs the check within the limit for wrong codes of the user. If it fails, the page shows why.
func (c *BaseController) checkCode(user *models.User, check func(code string) (bool, error)) bool {
	const tooMany = "Too many wrong codes. Try again in %d min."
	limiter, account := codeLimiter(), accountKey(user.Id)
	if wait := limiter.Begin(account, "code"); wait > 0 {
		c.showLocked(tooMany, wait)
		return false
	}
	ok, err := check(strings.Join(strings.Fields(c.GetString("code")), ""))
	if err != nil {
		logs.Error("Second factor of %s: %v", user.Login, err)
	}
	if ok && err == nil {
		limiter.Succeed(account, "code")
		mailLimiter().Clear(account, "mail")
		return true
	}
	if wait := limiter.Remaining(account, "code"); wait > 0 {
		c.audit("2fa.locked", user.Login)
		c.showLocked(tooMany, wait)
		return false
	}
	flash := web.NewFlash()
	flash.Warning("%s", c.T("The code is wrong, too old or already used."))
	flash.Store(&c.Controller)
	return false
}

// checkFactor accepts a code of the second factor, or a recovery code.
func (c *BaseController) checkFactor(user *models.User, factor *models.SecondFactor) bool {
	return c.checkCode(user, func(code string) (bool, error) {
		recovery := c.GetString("recovery")
		if recovery == "" {
			return secondFactors().Verify(factor, code)
		}
		ok, err := models.UseRecoveryCode(user.Id, lib.HashRecoveryCode(recovery))
		if ok {
			c.audit("2fa.recovery", user.Login)
		}
		return ok, err
	})
}

func (c *BaseController) forgetSetup() {
	for _, name := range []string{setupKeySession, setupMailSession, setupUntilSession, newRecoverySession} {
		_ = c.DelSession(name)
	}
}

// sendCode sends a code by email and tells the outcome in the message. The address is shown as given.
func (c *BaseController) sendCode(flash *web.FlashData, userID int64, address, shown string) {
	mailer := lib.NewMailer()
	if mailer == nil {
		flash.Error("%s", c.T("The email could not be sent, no mail server is configured. Use a recovery code."))
		return
	}
	if wait := mailLimiter().Begin(accountKey(userID), "mail"); wait > 0 {
		flash.Warning(c.T("Too many emails. Try again in %d min."), int(math.Ceil(wait.Minutes())))
		return
	}
	sent, err := secondFactors().SendCode(mailer, userID, address, c.T("Your code for OpenVPN UI"),
		c.T("Your code for OpenVPN UI: %s\n\nIt works once and for %d minutes. If you did not request it, somebody knows your password. Change it."))
	switch {
	case err != nil:
		logs.Error("Email with a code: %v", err)
		flash.Error("%s", c.T("The email could not be sent. Try again later or use a recovery code."))
	case !sent:
		flash.Warning("%s", c.T("The last code was sent less than a minute ago. Please look into your mailbox."))
	default:
		flash.Success(c.T("A code was sent to %s."), shown)
	}
}

// maskAddress hides the name, because the page before the code is open to everyone who knows the password.
func maskAddress(address string) string {
	name, domain, _ := strings.Cut(address, "@")
	return name[:min(len(name), 1)] + "***@" + domain
}

// enforceSecondFactor leads users without a second factor to the setup if all users need one.
func (c *BaseController) enforceSecondFactor() {
	if !c.IsLogin {
		return
	}
	switch c.AppController.(type) {
	case *TwoFactorController, *LoginController:
		return
	}
	required, err := models.SecondFactorRequired()
	if err == nil && !required {
		return
	}
	factor, factorErr := models.GetSecondFactor(c.Userinfo.Id)
	if err == nil && factorErr == nil && factor != nil {
		return
	}
	if err != nil || factorErr != nil {
		logs.Error("Second factor of %s: %v %v", c.Userinfo.Login, err, factorErr)
	}
	if strings.HasPrefix(c.Ctx.Input.URL(), "/api/") {
		c.Data["json"] = &JSONResponse{Status: "error", Message: "You are not authorized"}
		_ = c.ServeJSON()
		c.StopRun()
	}
	flash := web.NewFlash()
	flash.Warning("%s", c.T("Two-factor authentication is required for all users. Set it up to continue."))
	c.redirectWithFlash(flash, c.URLFor("TwoFactorController.Get"))
	c.StopRun()
}

// TwoFactorController lets users set up, change and switch off their own second factor.
type TwoFactorController struct {
	BaseController
	factor   *models.SecondFactor
	required bool
}

func (c *TwoFactorController) NestPrepare() {
	if !c.IsLogin {
		c.Ctx.Redirect(http.StatusFound, c.LoginPath())
		c.StopRun()
	}
	c.Ctx.Output.Header("Cache-Control", "no-store") // the page shows keys and recovery codes
	c.Data["breadcrumbs"] = &BreadCrumbs{Title: "Two-factor authentication"}
	var err, policyErr error
	c.factor, err = models.GetSecondFactor(c.Userinfo.Id)
	c.required, policyErr = models.SecondFactorRequired()
	if err != nil || policyErr != nil {
		logs.Error("Second factor of %s: %v %v", c.Userinfo.Login, err, policyErr)
		c.CustomAbort(http.StatusInternalServerError, "Database error")
	}
	c.preparePage()
}

// maySetUp reports whether the user has no second factor, or entered a code to replace it.
func (c *TwoFactorController) maySetUp() bool {
	until, _ := c.GetSession(setupUntilSession).(time.Time)
	return c.factor == nil || time.Now().Before(until)
}

func (c *TwoFactorController) preparePage() {
	c.TplName = "twofactor.html"
	c.Data["factor"] = c.factor
	c.Data["required"] = c.required
	c.Data["maySetUp"] = c.maySetUp()
	c.Data["mailServer"] = lib.NewMailer() != nil
	if c.factor != nil {
		left, err := models.CountRecoveryCodes(c.Userinfo.Id)
		if err != nil {
			logs.Error(err)
		}
		c.Data["recoveryLeft"] = left
	}
	if !c.maySetUp() {
		return
	}
	key, _ := c.GetSession(setupKeySession).([]byte)
	if key == nil {
		key = lib.NewTOTPKey()
		c.keep(setupKeySession, key)
	}
	image, err := lib.QRCode(lib.TOTPURL(key, c.Userinfo.Login+"@"+c.Ctx.Input.Host()))
	if err != nil {
		logs.Error("QR code: %v", err)
	}
	c.Data["qrCode"] = image
	c.Data["key"] = lib.TOTPKeyText(key)
	address, _ := c.GetSession(setupMailSession).(string)
	c.Data["setupMail"] = address
}

func (c *TwoFactorController) keep(name string, value any) {
	if err := c.SetSession(name, value); err != nil {
		logs.Error(err)
	}
}

func (c *TwoFactorController) back(flash *web.FlashData) {
	c.redirectWithFlash(flash, c.URLFor("TwoFactorController.Get"))
}

func (c *TwoFactorController) Get() {
	if codes := c.GetSession(newRecoverySession); codes != nil {
		c.Data["newRecoveryCodes"] = codes
		_ = c.DelSession(newRecoverySession)
	}
}

// Mail sends a code to the address that shall receive the codes.
func (c *TwoFactorController) Mail() {
	flash := web.NewFlash()
	address, err := mail.ParseAddress(strings.TrimSpace(c.GetString("address")))
	if !c.maySetUp() {
		flash.Error("%s", c.T("Enter a current code first."))
	} else if err != nil || len(address.Address) > 255 {
		flash.Error("%s", c.T("Please enter a valid email address."))
	} else {
		c.keep(setupMailSession, address.Address)
		c.sendCode(flash, c.Userinfo.Id, address.Address, address.Address)
	}
	c.back(flash)
}

// Enable switches the second factor on, or replaces it, after a correct code.
func (c *TwoFactorController) Enable() {
	flash := web.NewFlash()
	if !c.maySetUp() {
		flash.Error("%s", c.T("Enter a current code first."))
		c.back(flash)
		return
	}
	var factor *models.SecondFactor
	if !c.checkCode(c.Userinfo, func(code string) (_ bool, err error) {
		if c.GetString("method") == models.FactorMail {
			address, _ := c.GetSession(setupMailSession).(string)
			factor = secondFactors().NewMail(c.Userinfo.Id, address, code)
		} else {
			key, _ := c.GetSession(setupKeySession).([]byte)
			factor, err = secondFactors().NewApp(c.Userinfo.Id, key, code)
		}
		return factor != nil, err
	}) {
		return
	}
	codes, hashes := lib.NewRecoveryCodes()
	if err := models.SaveSecondFactor(factor, hashes); err != nil {
		logs.Error(err)
		flash.Error("%s", c.T("The change could not be saved."))
		c.back(flash)
		return
	}
	c.forgetSetup()
	c.keep(newRecoverySession, codes)
	c.audit("2fa.enable", factor.Method)
	flash.Success("%s", c.T("Two-factor authentication is on."))
	c.back(flash)
}

// Change needs a current code for every action except for sending one.
func (c *TwoFactorController) Change() {
	flash, action := web.NewFlash(), c.GetString("action")
	if c.factor == nil {
		c.back(flash)
		return
	}
	if action == "send" {
		if c.factor.Method == models.FactorMail {
			c.sendCode(flash, c.Userinfo.Id, c.factor.Secret, c.factor.Secret)
		}
		c.back(flash)
		return
	}
	if action == "off" && c.required {
		flash.Error("%s", c.T("Two-factor authentication is required for all users and cannot be switched off."))
		c.back(flash)
		return
	}
	if !c.checkFactor(c.Userinfo, c.factor) {
		return
	}
	var err error
	switch action {
	case "off":
		if _, err = models.RemoveSecondFactor(c.Userinfo.Id); err == nil {
			c.audit("2fa.disable", "")
			flash.Success("%s", c.T("Two-factor authentication is off."))
		}
	case "change":
		c.keep(setupUntilSession, time.Now().Add(setupTime))
		flash.Success("%s", c.T("Set up the new method below. Until then, the current one stays on."))
	case "recovery":
		codes, hashes := lib.NewRecoveryCodes()
		if err = models.ReplaceRecoveryCodes(c.Userinfo.Id, hashes); err == nil {
			c.keep(newRecoverySession, codes)
			c.audit("2fa.recovery.new", "")
			flash.Success("%s", c.T("The former recovery codes no longer work."))
		}
	}
	if err != nil {
		logs.Error(err)
		flash.Error("%s", c.T("The change could not be saved."))
	}
	c.back(flash)
}
