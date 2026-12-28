package controllers

import (
	"fmt"
	"time"

	"github.com/beego/beego/v2/core/logs"
	mi "github.com/OZON08/openvpn-server-config/server/mi"
	"github.com/OZON08/openvpn-ui/lib"
	"github.com/OZON08/openvpn-ui/state"
)

type MainController struct {
	BaseController
}

func (c *MainController) NestPrepare() {
	if !c.IsLogin {
		c.Ctx.Redirect(302, c.LoginPath())
		c.StopRun()
	}
	c.Data["breadcrumbs"] = &BreadCrumbs{
		Title: "Status",
	}
}

func (c *MainController) Get() {
	c.Data["sysinfo"] = lib.GetSystemInfo()
	lib.Dump(lib.GetSystemInfo())
	client := mi.NewClient(state.GlobalCfg.MINetwork, state.GlobalCfg.MIAddress)
	status, err := client.GetStatus()
	if err != nil {
		logs.Error(err)
		logs.Warn(fmt.Sprintf("passed client line: %s", client))
		logs.Warn(fmt.Sprintf("error: %s", err))
	} else {
		c.scopeStatus(status)
		c.Data["ovstatus"] = status
	}
	lib.Dump(status)

	version, err := client.GetVersion()
	if err != nil {
		logs.Error(err)
	} else {
		c.Data["ovversion"] = version.OpenVPN
	}
	lib.Dump(version)
	if crl, err := lib.ReadCRL(); err == nil && c.Userinfo.IsAdmin && crl.EndsSoon() {
		c.Data["crl"], c.Data["crlEnd"] = crl, crl.Expires.UTC().Format(time.DateOnly)
	}
	if c.Userinfo.IsAdmin {
		c.Data["signer"] = lib.ReadSigner()
	}
	c.Data["serverversion"] = lib.ServerVersion(state.GlobalCfg.OVConfigPath)

	pid, err := client.GetPid()
	if err != nil {
		logs.Error(err)
	} else {
		c.Data["ovpid"] = pid
	}
	lib.Dump(pid)

	loadStats, err := client.GetLoadStats()
	if err != nil {
		logs.Error(err)
	} else {
		c.Data["ovstats"] = loadStats
	}
	lib.Dump(loadStats)

	c.TplName = "index.html"
}
