package controllers

import (
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"

	mi "github.com/OZON08/openvpn-server-config/server/mi"
	"github.com/beego/beego/v2/core/logs"
	"github.com/beego/beego/v2/core/validation"
	"github.com/beego/beego/v2/server/web"
	"github.com/OZON08/openvpn-ui/lib"
	"github.com/OZON08/openvpn-ui/models"
)

const flashSessionKey = "flash"

type BaseController struct {
	web.Controller

	Userinfo *models.User
	IsLogin  bool
}

type NestPreparer interface {
	NestPrepare()
}

type NestFinisher interface {
	NestFinish()
}

func (c *BaseController) Prepare() {
	c.Data["Lang"] = lib.PreferredLanguage(c.Ctx.GetCookie("lang"), c.Ctx.Input.Header("Accept-Language"))
	c.protectCSRF()
	c.showRedirectFlash()
	c.SetParams()

	userID := c.GetSession("userinfo")
	if userID != nil {
		var user models.User
		user.Id = userID.(int64)
		err := user.Read("Id")
		if err == nil {
			c.IsLogin = true
			c.Userinfo = &user
		} else {
			c.IsLogin = false
			c.DelSession("userinfo")
		}
	} else {
		c.IsLogin = false
	}

	c.Data["IsLogin"] = c.IsLogin
	c.Data["Userinfo"] = c.Userinfo
	c.Data["AppVersion"] = lib.Version
	grafanaURL := web.AppConfig.DefaultString("GrafanaURL", os.Getenv("OPENVPN_UI_GRAFANA_URL"))
	c.Data["GrafanaEnabled"] = grafanaURL != ""

	c.enforceSecondFactor()
	if app, ok := c.AppController.(NestPreparer); ok {
		app.NestPrepare()
	}
}

func (c *BaseController) Finish() {
	if app, ok := c.AppController.(NestFinisher); ok {
		app.NestFinish()
	}
}

func (c *BaseController) GetLogin() *models.User {
	id, ok := c.GetSession("userinfo").(int64)
	if !ok {
		return nil
	}
	u := &models.User{Id: id}
	if err := u.Read("Id"); err != nil {
		return nil
	}
	return u
}

func (c *BaseController) DelLogin() {
	c.DelSession("userinfo")
	c.IsLogin = false
	c.Userinfo = nil
}

func (c *BaseController) SetLogin(user *models.User) {
	// A session ID known before the login must not become a logged-in session.
	if err := c.SessionRegenerateID(); err != nil {
		panic(err)
	}
	c.forgetSetup() // it may belong to the former user of this browser
	c.SetSession("userinfo", user.Id)
	c.IsLogin = true
	c.Userinfo = user
}

// RequireAdmin ends the request unless an administrator is logged in.
func (c *BaseController) RequireAdmin() {
	if !c.IsLogin {
		c.Ctx.Redirect(302, c.LoginPath())
		c.StopRun()
	}
	if c.Userinfo == nil || !c.Userinfo.IsAdmin {
		c.Ctx.Redirect(302, c.URLFor("MainController.Get"))
		c.StopRun()
	}
}

// T translates a message of a controller into the language of the request.
func (c *BaseController) T(text string) string {
	lang, _ := c.Data["Lang"].(string)
	return lib.Translate(lang, text)
}

// isValid checks a form. The template shows a message at each wrong field.
func (c *BaseController) isValid(form any) bool {
	check := validation.Validation{}
	ok, err := check.Valid(form)
	if err != nil {
		logs.Error(err)
	}
	if !ok {
		lang, _ := c.Data["Lang"].(string)
		c.Data["validation"] = lib.FieldMessages(lang, check.Errors)
	}
	return ok
}

// trustedProxies is read at the first request, when the configuration is loaded.
var trustedProxies = sync.OnceValue(func() lib.TrustedProxies {
	return lib.ParseTrustedProxies(web.AppConfig.DefaultString("TrustedProxies", ""))
})

func (c *BaseController) clientAddress() string {
	return trustedProxies().ClientAddress(c.Ctx.Request)
}

// audit records an action of the logged-in user, or of nobody before the login.
func (c *BaseController) audit(action, target string, detail ...string) {
	var user models.User
	if c.Userinfo != nil {
		user = *c.Userinfo
	}
	models.WriteAuditLog(user.Id, user.Login, action, target, strings.Join(detail, " "), c.clientAddress())
}

// restartFlash stops the process of a container and reports the outcome.
func (c *BaseController) restartFlash(name string) *web.FlashData {
	flash := web.NewFlash()
	if err := lib.RestartContainer(name); err != nil {
		logs.Error("Error restarting container:", err)
		flash.Error("%s", err.Error())
		return flash
	}
	c.audit("container.restart", name)
	flash.Success(c.T(`Container "%s" was stopped. It starts again if it has restart: always.`), name)
	return flash
}

// redirectWithFlash shows the message on the next page, so a reload cannot repeat the action.
func (c *BaseController) redirectWithFlash(flash *web.FlashData, target string) {
	if err := c.SetSession(flashSessionKey, flash.Data); err != nil {
		logs.Error(err)
	}
	c.Redirect(target, http.StatusSeeOther)
}

func (c *BaseController) showRedirectFlash() {
	if strings.HasPrefix(c.Ctx.Input.URL(), "/api/") {
		return
	}
	if data, ok := c.GetSession(flashSessionKey).(map[string]string); ok {
		c.Data["flash"] = data
		if err := c.DelSession(flashSessionKey); err != nil {
			logs.Error(err)
		}
	}
}

// canAccessCert reports whether the logged-in user may act on this certificate.
func (c *BaseController) canAccessCert(name string) bool {
	if c.Userinfo == nil {
		return false
	}
	if c.Userinfo.IsAdmin {
		return true
	}
	allowed, err := models.CertsForUser(c.Userinfo.Id)
	return err == nil && slices.Contains(allowed, name)
}

// scopeStatus limits a VPN status to the sessions the logged-in user may see.
func (c *BaseController) scopeStatus(status *mi.Status) {
	if c.Userinfo != nil && c.Userinfo.IsAdmin {
		return
	}
	var allowed []string
	if c.Userinfo != nil {
		if names, err := models.CertsForUser(c.Userinfo.Id); err == nil {
			allowed = names
		}
	}
	limitStatus(status, allowed)
}

func limitStatus(status *mi.Status, allowed []string) {
	status.ClientList = slices.DeleteFunc(status.ClientList, func(client *mi.OVClient) bool {
		return !slices.Contains(allowed, client.CommonName)
	})
	status.RoutingTable = slices.DeleteFunc(status.RoutingTable, func(route *mi.RoutingPath) bool {
		return !slices.Contains(allowed, route.CommonName)
	})
}

func (c *BaseController) LoginPath() string {
	return c.URLFor("LoginController.Login")
}

func (c *BaseController) SetParams() {
	c.Data["Params"] = make(map[string]string)
	input, err := c.Input()
	if err != nil {
		// handle the error
		// log.Println("Error getting input:", err)
		return
	}
	for k, v := range input {
		if len(v) > 0 {
			c.Data["Params"].(map[string]string)[k] = v[0]
		}
	}
}

type BreadCrumbs struct {
	Title    string
	Subtitle string
}
