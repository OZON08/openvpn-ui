package controllers

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/beego/beego/v2/core/logs"
	"github.com/beego/beego/v2/core/validation"
	"github.com/beego/beego/v2/server/web"
	clientconfig "github.com/OZON08/openvpn-server-config/client/client-config"
	"github.com/OZON08/openvpn-ui/lib"
	"github.com/OZON08/openvpn-ui/models"
	"github.com/OZON08/openvpn-ui/state"
)

type NewCertParams struct {
	Name       string `form:"Name" valid:"Required;"`
	Passphrase string `form:"passphrase"`
	ExpireDays string `form:"EasyRSACertExpire"`
	Email      string `form:"EasyRSAReqEmail"`
	Country    string `form:"EasyRSAReqCountry"`
	Province   string `form:"EasyRSAReqProvince"`
	City       string `form:"EasyRSAReqCity"`
	Org        string `form:"EasyRSAReqOrg"`
	OrgUnit    string `form:"EasyRSAReqOu"`
	TFAName    string `form:"TFAName"`
	TFAIssuer  string `form:"TFAIssuer"`
}

type CertificatesController struct {
	BaseController
	ConfigDir string
}

func (c *CertificatesController) NestPrepare() {
	if !c.IsLogin {
		c.Ctx.Redirect(302, c.LoginPath())
		c.StopRun()
	}
	c.Data["breadcrumbs"] = &BreadCrumbs{
		Title: "Certificates",
	}
}

// @router /certificates/:key [get]
func (c *CertificatesController) Download() {
	name := c.GetString(":key")
	if !lib.SafeNameRegex.MatchString(name) {
		c.Ctx.Output.SetStatus(400)
		return
	}
	if !c.canAccessCert(name) {
		c.Ctx.Output.SetStatus(403)
		return
	}
	filename := fmt.Sprintf("%s.ovpn", name)

	c.Ctx.Output.Header("Content-Type", "application/octet-stream")
	c.Ctx.Output.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", filename))

	keysPath := filepath.Join(state.GlobalCfg.OVConfigPath, "pki/issued")

	cfgPath, err := c.saveClientConfig(keysPath, name)
	if err != nil {
		logs.Error(err)
		return
	}
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		logs.Error(err)
		return
	}
	if _, err = c.Controller.Ctx.ResponseWriter.Write(data); err != nil {
		logs.Error(err)
	}
}

// @router /certificates [get]
func (c *CertificatesController) Get() {
	c.TplName = "certificates.html"
	c.showCerts()
	cfg := models.EasyRSAConfig{Profile: "default"}
	_ = cfg.Read("Profile")
	c.Data["EasyRSA"] = &cfg

	cfg1 := models.OVClientConfig{Profile: "default"}
	_ = cfg1.Read("Profile")
	c.Data["SettingsC"] = &cfg1
}

func (c *CertificatesController) DisplayImage() {
	// Strip any path components — only the bare filename is allowed
	imageName := filepath.Base(c.Ctx.Input.Param(":imageName"))

	// Allowlist: only alphanumeric characters, dots, underscores and hyphens
	if !lib.SafeNameRegex.MatchString(imageName) {
		c.Ctx.Output.SetStatus(400)
		_ = c.Ctx.Output.Body([]byte("Invalid image name"))
		return
	}

	// The image holds the 2FA secret of the certificate
	if !c.canAccessCert(imageName) {
		c.Ctx.Output.SetStatus(403)
		_ = c.Ctx.Output.Body([]byte("Access denied"))
		return
	}

	allowedDir := filepath.Clean(filepath.Join(state.GlobalCfg.OVConfigPath, "clients"))
	imagePath := filepath.Join(allowedDir, imageName+".png")

	// Guard against any remaining path traversal attempts
	if !strings.HasPrefix(filepath.Clean(imagePath), allowedDir+string(filepath.Separator)) {
		c.Ctx.Output.SetStatus(403)
		_ = c.Ctx.Output.Body([]byte("Access denied"))
		return
	}

	logs.Info("Image path: %s", imagePath)

	data, err := os.ReadFile(imagePath)
	if err != nil {
		c.Ctx.Output.SetStatus(404)
		_ = c.Ctx.Output.Body([]byte("Image not found"))
		logs.Error("Error reading image file: %v", err)
		return
	}

	c.Ctx.Output.Header("Content-Type", "image/png")
	c.Ctx.Output.Body(data)
}

func (c *CertificatesController) showCerts() {
	path := filepath.Join(state.GlobalCfg.OVConfigPath, "pki/index.txt")
	certs, err := lib.ReadCerts(path)
	if err != nil {
		logs.Error(err)
	}
	lib.Dump(certs)
	clients := lib.OpenStaticClients()
	clients.ShowIn(certs)

	if !c.Userinfo.IsAdmin {
		allowed, _ := models.CertsForUser(c.Userinfo.Id)
		allowSet := make(map[string]bool, len(allowed))
		for _, n := range allowed {
			allowSet[n] = true
		}
		filtered := certs[:0]
		for _, cert := range certs {
			if cert.Details != nil && allowSet[cert.Details.Name] {
				filtered = append(filtered, cert)
			}
		}
		certs = filtered
	}

	if c.Userinfo.IsAdmin {
		c.Data["withoutGateway"] = clients.WithoutGateway()
		c.showAddresses(clients, "")
	}

	c.Data["certificates"] = &certs
	c.Data["IsAdmin"] = c.Userinfo.IsAdmin
	cfg := models.EasyRSAConfig{Profile: "default"}
	_ = cfg.Read("Profile")
	c.Data["EasyRSA"] = &cfg
	cfg1 := models.OVClientConfig{Profile: "default"}
	_ = cfg1.Read("Profile")
	c.Data["SettingsC"] = &cfg1
}

// @router /certificates [post]
func (c *CertificatesController) Post() {
	c.TplName = "certificates.html"
	flash := web.NewFlash()
	if !c.Userinfo.IsAdmin {
		c.Redirect(c.URLFor("CertificatesController.Get"), 302)
		return
	}

	cParams := NewCertParams{}
	if err := c.ParseForm(&cParams); err != nil {
		logs.Error(err)
		flash.Error("%s", err.Error())
		flash.Store(&c.Controller)
	} else {
		if vMap := validateCertParams(cParams); vMap != nil {
			c.Data["validation"] = vMap
		} else {
			// The name can be free again after a removal. Its former owner must not get this certificate.
			if err := clearFreeCertName(cParams.Name); err != nil {
				logs.Error(err)
				flash.Error("%s", err.Error())
				flash.Store(&c.Controller)
				c.showCerts()
				return
			}
			logs.Info("Controller: Creating certificate %s", cParams.Name)
			address, err := c.chosenAddress()
			if err == nil {
				err = lib.CreateCertificate(cParams.Name, address, connectedAddresses(), cParams.Passphrase, cParams.ExpireDays, cParams.Email, cParams.Country, cParams.Province, cParams.City, cParams.Org, cParams.OrgUnit, cParams.TFAName, cParams.TFAIssuer)
			}
			if err != nil {
				logs.Error(err)
				flash.Error("%s", c.signerError(err, c.addressError(err)))
				flash.Store(&c.Controller)
			} else {
				flash.Success(c.T("Success! Certificate for the name \"%s\" has been created"), cParams.Name)
				flash.Store(&c.Controller)
				c.audit("cert.create", cParams.Name)
			}
		}
	}
	cfg := models.EasyRSAConfig{Profile: "default"}
	_ = cfg.Read("Profile")
	c.Data["EasyRSA"] = &cfg

	c.showCerts()
}

// @router /certificates/revoke/:key/:serial/:tfaname [post]
func (c *CertificatesController) Revoke() {
	flash := web.NewFlash()
	if !c.Userinfo.IsAdmin {
		c.Redirect(c.URLFor("CertificatesController.Get"), 302)
		return
	}
	name := c.GetString(":key")
	serial := c.GetString(":serial")
	tfaname := c.GetString(":tfaname")
	if err := lib.RevokeCertificate(name, serial, tfaname); err != nil {
		logs.Error(err)
		flash.Error("%s", c.signerError(err, fmt.Sprintf(c.T("The certificate \"%s\" could not be revoked. See the log for details."), name)))
	} else {
		flash.Success(c.T("Success! Certificate for the name \"%s\" and serial \"%s\" has been revoked"), name, serial)
		c.audit("cert.revoke", name)
	}
	c.redirectWithFlash(flash, c.URLFor("CertificatesController.Get"))
}

// @router /certificates/restart [post]
func (c *CertificatesController) Restart() {
	c.RequireAdmin()
	c.redirectWithFlash(c.restartFlash(lib.ContainerServer), c.URLFor("CertificatesController.Get"))
}

// @router /certificates/burn/:key/:serial/:tfaname [post]
func (c *CertificatesController) Burn() {
	flash := web.NewFlash()
	if !c.Userinfo.IsAdmin {
		c.Redirect(c.URLFor("CertificatesController.Get"), 302)
		return
	}
	CN := c.GetString(":key")
	serial := c.GetString(":serial")
	tfaname := c.GetString(":tfaname")
	logs.Info("Controller: Burning certificate with parameters: CN=%s, serial=%s, tfaname=%s", CN, serial, tfaname)
	if err := lib.BurnCertificate(CN, serial, tfaname); err != nil {
		logs.Error(err)
		flash.Error(c.T("The certificate \"%s\" could not be removed. See the log for details."), CN)
	} else {
		flash.Success(c.T("Success! Certificate for the name \"%s\" and serial \"%s\" has been removed"), CN, serial)
		c.audit("cert.burn", CN)
		if err := clearFreeCertName(CN); err != nil {
			logs.Error(err)
		}
	}
	c.redirectWithFlash(flash, c.URLFor("CertificatesController.Get"))
}

// @router /certificates/renew/:key/:localip/:serial/:tfaname [post]
func (c *CertificatesController) Renew() {
	flash := web.NewFlash()
	name := c.GetString(":key")
	if !c.canAccessCert(name) {
		c.Redirect(c.URLFor("CertificatesController.Get"), 302)
		return
	}
	localip := c.GetString(":localip")
	serial := c.GetString(":serial")
	tfaname := c.GetString(":tfaname")
	if err := lib.RenewCertificate(name, localip, serial, tfaname); err != nil {
		logs.Error(err)
		flash.Error("%s", c.signerError(err, fmt.Sprintf(c.T("The certificate \"%s\" could not be renewed. See the log for details."), name)))
	} else {
		flash.Success(c.T("Success! Certificate for the name \"%s\" and IP \"%s\" and Serial \"%s\" has been renewed"), name, localip, serial)
		c.audit("cert.renew", name)
	}
	c.redirectWithFlash(flash, c.URLFor("CertificatesController.Get"))
}

func validateCertParams(cert NewCertParams) map[string]map[string]string {
	valid := validation.Validation{}
	b, err := valid.Valid(&cert)
	if err != nil {
		logs.Error(err)
		return nil
	}
	if !b {
		return lib.CreateValidationMap(valid)
	}
	return nil
}

// clearFreeCertName removes the assignments and the address of a name no listed certificate uses.
func clearFreeCertName(name string) error {
	certs, err := lib.ReadCerts(filepath.Join(state.GlobalCfg.OVConfigPath, "pki/index.txt"))
	if err != nil {
		return err
	}
	for _, cert := range certs {
		if cert.Details.Name == name {
			return nil
		}
	}
	_, err = lib.OpenStaticClients().Set(name, "", nil)
	return errors.Join(err, models.RemoveCertAssignments(name))
}

// saveProfile renders a client profile in the TLS mode of the server config.
func saveProfile(tplPath string, cfg clientconfig.Config, destPath string) error {
	tpl, err := os.ReadFile(tplPath)
	if err != nil {
		return err
	}
	serverConf, err := os.ReadFile(filepath.Join(state.GlobalCfg.OVConfigPath, "server.conf"))
	if err != nil {
		return err
	}
	text, err := clientconfig.GetText(lib.ProfileTemplateForServer(string(tpl), string(serverConf)), cfg)
	if err != nil {
		return err
	}
	return lib.WritePrivateFile(destPath, text)
}

func (c *CertificatesController) saveClientConfig(keysPath string, name string) (string, error) {
	cfg := clientconfig.New()
	keysPathCa := filepath.Join(state.GlobalCfg.OVConfigPath, "pki")

	ovClientConfig := &models.OVClientConfig{Profile: "default"}
	if err := ovClientConfig.Read("Profile"); err != nil {
		return "", err
	}
	cfg.ServerAddress = ovClientConfig.ServerAddress
	cfg.OpenVpnServerPort = ovClientConfig.OpenVpnServerPort
	cfg.AuthUserPass = ovClientConfig.AuthUserPass
	cfg.ResolveRetry = ovClientConfig.ResolveRetry
	cfg.OVClientUser = ovClientConfig.OVClientUser
	cfg.OVClientGroup = ovClientConfig.OVClientGroup
	cfg.PersistTun = ovClientConfig.PersistTun
	cfg.PersistKey = ovClientConfig.PersistKey
	cfg.RemoteCertTLS = ovClientConfig.RemoteCertTLS
	cfg.RedirectGateway = ovClientConfig.RedirectGateway
	cfg.Proto = ovClientConfig.Proto   // this will be set from client instead of server config
	cfg.Auth = ovClientConfig.Auth     // this will be set from client instead of server config
	cfg.Cipher = ovClientConfig.Cipher // this will be set from client instead of server config
	cfg.Device = ovClientConfig.Device
	cfg.AuthNoCache = ovClientConfig.AuthNoCache
	cfg.TlsClient = ovClientConfig.TlsClient
	cfg.Verbose = ovClientConfig.Verbose
	cfg.CustomConfOne = ovClientConfig.CustomConfOne
	cfg.CustomConfTwo = ovClientConfig.CustomConfTwo
	cfg.CustomConfThree = ovClientConfig.CustomConfThree

	ca, err := os.ReadFile(filepath.Join(keysPathCa, "ca.crt"))
	if err != nil {
		return "", err
	}
	cfg.Ca = string(ca)

	ta, err := os.ReadFile(filepath.Join(keysPathCa, "ta.key"))
	if err != nil {
		return "", err
	}
	cfg.Ta = string(ta)

	cert, err := os.ReadFile(filepath.Join(keysPath, name+".crt"))
	if err != nil {
		return "", err
	}
	cfg.Cert = string(cert)

	keysPathKey := filepath.Join(state.GlobalCfg.OVConfigPath, "pki/private")
	key, err := os.ReadFile(filepath.Join(keysPathKey, name+".key"))
	if err != nil {
		return "", err
	}
	cfg.Key = string(key)

	serverConfig := models.OVConfig{Profile: "default"}
	_ = serverConfig.Read("Profile")
	cfg.Port = serverConfig.Port
	// cfg.Proto = serverConfig.Proto   //Now getting it from client config
	// cfg.Auth = serverConfig.Auth     //Now getting it from client config
	// cfg.Cipher = serverConfig.Cipher //Now getting it from client config

	destPath := filepath.Join(state.GlobalCfg.OVConfigPath, "clients", name+".ovpn")
	if err := saveProfile(filepath.Join(c.ConfigDir, "openvpn-client-config.tpl"), cfg, destPath); err != nil {
		logs.Error(err)
		return "", err
	}

	return destPath, nil
}
