// Package routers defines application routes
// @APIVersion 0.13.1
// @Title OpenVPN API
// @Description REST API allows you to control and monitor your OpenVPN server
// License Apache 2.0
// LicenseUrl http://www.apache.org/licenses/LICENSE-2.0.html
package routers

import (
	"github.com/beego/beego/v2/server/web"
	"github.com/OZON08/openvpn-ui/controllers"
)

func Init(configDir string) {
	web.SetStaticPath("/api/docs", "swagger")
	web.Router("/", &controllers.MainController{})
	web.Router("/login", &controllers.LoginController{}, "get:Login;post:Login")
	web.Router("/login/code", &controllers.LoginController{}, "get:Code;post:Code")
	web.Router("/logout", &controllers.LoginController{}, "post:Logout")
	web.Router("/login/openid", &controllers.LoginController{}, "get:OpenIDLogin")
	web.Router("/login/openid/callback", &controllers.LoginController{}, "get:OpenIDCallback")
	web.Router("/auth/google", &controllers.LoginController{}, "get:GoogleLogin")
	web.Router("/auth/google/callback", &controllers.LoginController{}, "get:GoogleCallback")	
	web.Router("/profile", &controllers.ProfileController{})
	web.Router("/2fa", &controllers.TwoFactorController{})
	web.Router("/2fa/mail", &controllers.TwoFactorController{}, "post:Mail")
	web.Router("/2fa/enable", &controllers.TwoFactorController{}, "post:Enable")
	web.Router("/2fa/change", &controllers.TwoFactorController{}, "post:Change")
	web.Router("/profile/2fa/require", &controllers.ProfileController{}, "post:RequireSecondFactor")
	web.Router("/profile/2fa/reset/:key", &controllers.ProfileController{}, "post:ResetSecondFactor")
	web.Router("/profile/login/:key", &controllers.ProfileController{}, "get,post:LoginMethod")
	web.Router("/profile/cert/assign", &controllers.ProfileController{}, "post:AssignCert")
	web.Router("/profile/cert/remove", &controllers.ProfileController{}, "post:RemoveCert")
	web.Router("/profile/cert/transfer", &controllers.ProfileController{}, "post:TransferCert")
	web.Router("/profile/cert/seed", &controllers.ProfileController{}, "post:SeedCerts")
	web.Router("/settings", &controllers.SettingsController{})
	web.Router("/ov/config", &controllers.OVConfigController{})
	web.Router("/logs", &controllers.LogsController{})
	web.Router("/ov/clientconfig", &controllers.OVClientConfigController{ConfigDir: configDir})
	web.Router("/easyrsa/config", &controllers.EasyRSAConfigController{ConfigDir: configDir})
	web.Router("/dangerzone", &controllers.DangerController{})
	web.Router("/monitor", &controllers.MonitorController{})
	web.Router("/monitor/influx", &controllers.MonitorController{}, "post:SaveInflux")
	web.Router("/grafana", &controllers.GrafanaController{}, "get:Get;*:Proxy")
	web.Router("/grafana/*", &controllers.GrafanaController{}, "*:Proxy")
	web.Router("/api-docs", &controllers.APIDocsController{})
	web.Router("/auditlog", &controllers.AuditLogController{})
	web.Router("/ranges", &controllers.RangesController{})
	web.Router("/ranges/delete/:id:int", &controllers.RangesController{}, "post:Delete")
	web.Router("/certificates/address/:key", &controllers.AddressController{})

	web.Include(&controllers.CertificatesController{ConfigDir: configDir})
	web.Include(&controllers.DangerController{})
	web.Include(&controllers.OVConfigController{ConfigDir: configDir})
	web.Include(&controllers.OVClientConfigController{ConfigDir: configDir})
	web.Include(&controllers.ProfileController{})

	ns := web.NewNamespace("/api/v1",
		web.NSNamespace("/session",
			web.NSInclude(
				&controllers.APISessionController{},
			),
		),
		web.NSNamespace("/sysload",
			web.NSInclude(
				&controllers.APISysloadController{},
			),
		),
		web.NSNamespace("/signal",
			web.NSInclude(
				&controllers.APISignalController{},
			),
		),
		web.NSNamespace("/monitor",
			web.NSRouter("/sessions", &controllers.APIMonitorSessionsController{}, "get:Get"),
			web.NSRouter("/traffic", &controllers.APIMonitorTrafficController{}, "get:Get"),
			web.NSRouter("/disconnect", &controllers.APIMonitorHookController{}, "post:Post"),
			web.NSRouter("/retention", &controllers.APIMonitorRetentionController{}, "get:Get"),
			web.NSRouter("/influx", &controllers.APIMonitorInfluxController{}, "get:Get"),
		),
	)
	web.AddNamespace(ns)
}
