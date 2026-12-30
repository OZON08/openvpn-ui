package models

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"

	"github.com/beego/beego/v2/client/orm"
	"github.com/beego/beego/v2/core/logs"
	"github.com/beego/beego/v2/server/web"
	clientconfig "github.com/OZON08/openvpn-server-config/client/client-config"
	easyrsaconfig "github.com/OZON08/openvpn-server-config/easyrsa/config"
	"github.com/OZON08/openvpn-server-config/server/config"
	"gopkg.in/hlandau/passlib.v1"
)

func InitDB() {
	err := orm.RegisterDriver("sqlite3", orm.DRSqlite)
	if err != nil {
		panic(err)
	}
	dbPath, err := web.AppConfig.String("dbPath")
	if err != nil {
		panic(err)
	}
	dbSource := "file:" + dbPath

	err = orm.RegisterDataBase("default", "sqlite3", dbSource)
	if err != nil {
		panic(err)
	}
	if os.Getenv("APP_ENV") == "development" {
		orm.Debug = true
	}
	orm.RegisterModel(
		new(User),
		new(Settings),
		new(OVConfig),
		new(OVClientConfig),
		new(EasyRSAConfig),
		new(VpnSession),
		new(TrafficSample),
		new(TrafficHourly),
		new(TrafficDaily),
		new(InfluxSettings),
		new(UserCertificate),
		new(AuditLog),
		new(SecondFactor),
		new(RecoveryCode),
		new(LoginPolicy),
		new(OpenIDAccount),
		new(IPRange),
	)

	err = orm.RunSyncdb("default", false, true)
	if err != nil {
		logs.Error(err)
		return
	}
	if err := removeOrphanedAssignments(); err != nil {
		logs.Error(err)
	}
}

// CreateDefaultUsers creates the first administrator. Without a password in the environment nobody can log in with a
// password, only LDAP or Google can. A later start with a password sets it, but never replaces another one.
func CreateDefaultUsers() {
	login, password := os.Getenv("OPENVPN_ADMIN_USERNAME"), os.Getenv("OPENVPN_ADMIN_PASSWORD")
	admin := User{Id: 1, Login: login, IsAdmin: true, Name: "Administrator", Email: "root@localhost"}
	created, _, err := orm.NewOrm().ReadOrCreate(&admin, "Id")
	if err != nil {
		logs.Error("The administrator cannot be read or created:", err)
		return
	}
	if created {
		logs.Info("Default admin account created")
	}
	// Earlier versions stored the hash of an empty password
	if admin.Password != "" {
		if _, err := passlib.Verify("", admin.Password); err != nil {
			return
		}
	}
	admin.Password = ""
	if password == "" {
		logs.Warning("The administrator has no password, so only a login with LDAP or Google works. To set one, set OPENVPN_ADMIN_USERNAME and OPENVPN_ADMIN_PASSWORD and create the container again.")
	} else if admin.Password, err = passlib.Hash(password); err != nil {
		logs.Error("Unable to hash password", err)
	}
	if admin.Login == "" {
		admin.Login = login
	}
	if err := admin.Update("Login", "Password"); err != nil {
		logs.Error(err)
	}
}

func CreateDefaultSettings() (*Settings, error) {
	miAddress, err := web.AppConfig.String("OpenVpnManagementAddress")
	if err != nil {
		return nil, err
	}
	miNetwork, err := web.AppConfig.String("OpenVpnManagementNetwork")
	if err != nil {
		return nil, err
	}
	ovConfigPath, err := web.AppConfig.String("OpenVpnPath")
	if err != nil {
		return nil, err
	}

	easyRSAPath, err := web.AppConfig.String("EasyRsaPath")
	if err != nil {
		return nil, err
	}

	s := Settings{
		Profile:      "default",
		MIAddress:    miAddress,
		MINetwork:    miNetwork,
		OVConfigPath: ovConfigPath,
		EasyRSAPath:  easyRSAPath,
		//	ServerAddress:     serverAddress,
		//	OpenVpnServerPort: serverPort,
	}

	o := orm.NewOrm()
	if created, _, err := o.ReadOrCreate(&s, "Profile"); err == nil {
		if created {
			logs.Info("New settings profile created")
		} else {
			logs.Debug(s)
			if migrateLegacyManagement(&s, miAddress, miNetwork) {
				if _, err := o.Update(&s, "MIAddress", "MINetwork"); err != nil {
					return nil, err
				}
				logs.Info("Management interface settings moved to %s %s", miNetwork, miAddress)
			}
		}
		return &s, nil
	} else {
		return nil, err
	}
}

// migrateLegacyManagement moves stored settings on the former TCP port to the socket,
// as the server does with its config. Both only happen once the run directory is
// shared, otherwise the server stays on TCP. Other ports are kept.
func migrateLegacyManagement(s *Settings, address, network string) bool {
	_, port, err := net.SplitHostPort(s.MIAddress)
	if err != nil || port != "2080" || !strings.HasPrefix(s.MINetwork, "tcp") {
		return false
	}
	if _, err := os.Stat(filepath.Dir(address)); err != nil {
		return false
	}
	s.MIAddress, s.MINetwork = address, network
	return true
}

func CreateDefaultOVConfig(configDir string, ovConfigPath string, address string, network string) {
	c := OVConfig{
		Profile: "default",
		Config: config.Config{
			FuncMode:                 0, // 0 = standard authentication (cert, cert + password), 1 = 2FA authentication (cert + OTP)
			Management:               fmt.Sprintf("%s %s", address, network),
			ScriptSecurity:           "",
			UserPassVerify:           "",
			Device:                   "tun",
			Port:                     1194,
			Proto:                    "udp",
			OVConfigTopology:         "subnet",
			Keepalive:                "10 120",
			MaxClients:               100,
			OVConfigUser:             "nobody",
			OVConfigGroup:            "nogroup",
			OVConfigClientConfigDir:  "/etc/openvpn/staticclients",
			IfconfigPoolPersist:      "pki/ipp.txt",
			Ca:                       "pki/ca.crt",
			Cert:                     "pki/issued/server.crt",
			Key:                      "pki/private/server.key",
			Crl:                      "pki/crl.pem",
			Dh:                       "pki/dh.pem",
			TLSControlChannel:        "tls-crypt pki/ta.key",
			TLSMinVersion:            "tls-version-min 1.2",
			TLSRemoteCert:            "remote-cert-tls client",
			Cipher:                   "AES-256-GCM",
			OVConfigNcpCiphers:       "AES-256-GCM:AES-192-GCM:AES-128-GCM",
			Auth:                     "SHA512",
			Server:                   "server 10.0.70.0 255.255.255.0",
			Route:                    "route 10.0.71.0 255.255.255.0",
			PushRoute:                "push \"route 10.0.60.0 255.255.255.0\"",
			DNSServer1:               "push \"dhcp-option DNS 8.8.8.8\"",
			DNSServer2:               "push \"dhcp-option DNS 1.0.0.1\"",
			RedirectGW:               "push \"redirect-gateway def1 bypass-dhcp\"",
			OVConfigLogfile:          "/var/log/openvpn/openvpn.log",
			OVConfigLogVerbose:       3,
			OVConfigStatusLog:        "/var/log/openvpn/openvpn-status.log",
			OVConfigStatusLogVersion: 2,
			CustomOptOne:             "# Custom Option One",
			CustomOptTwo:             "# Custom Option Two\n# client-to-client",
			CustomOptThree:           "# Custom Option Three\n# push \"route 0.0.0.0 255.255.255.255 net_gateway\"\n# push block-outside-dns",
		},
	}
	o := orm.NewOrm()
	if created, _, err := o.ReadOrCreate(&c, "Profile"); err == nil {
		if created {
			logs.Info("New settings profile created")
		}
		serverConfig := filepath.Join(ovConfigPath, "server.conf")
		// start.sh prepares an empty file, because the web user cannot create it
		if info, err := os.Stat(serverConfig); os.IsNotExist(err) || (err == nil && info.Size() == 0) {
			// A stored row can still hold the former management value
			management, err := Settings{MIAddress: address, MINetwork: network}.ManagementDirective()
			if err == nil {
				c.Management = management
				err = config.SaveToFile(filepath.Join(configDir, "openvpn-server-config.tpl"), c.Config, serverConfig)
			}
			if err != nil {
				logs.Error(err)
			}
		}
	} else {
		logs.Error(err)
	}
}

func CreateDefaultOVClientConfig(configDir string, ovConfigPath string, address string, network string) {
	c := OVClientConfig{
		Profile: "default",
		Config: clientconfig.Config{
			FuncMode:          0, // 0 = standard authentication (cert, cert + password), 1 = 2FA authentication (cert + OTP)
			Device:            "tun",
			Port:              1194,
			Proto:             "udp",
			ServerAddress:     "127.0.0.1",
			OpenVpnServerPort: "1194",
			ResolveRetry:      "resolv-retry infinite",
			OVClientUser:      "nobody",
			OVClientGroup:     "nogroup",
			PersistTun:        "persist-tun",
			PersistKey:        "persist-key",
			RemoteCertTLS:     "remote-cert-tls server",
			Cipher:            "AES-256-GCM",
			RedirectGateway:   "redirect-gateway def1",
			Auth:              "SHA512",
			AuthNoCache:       "auth-nocache",
			TlsClient:         "tls-client",
			Verbose:           "3",
			AuthUserPass:      "",                 // "auth-user-pass" when 2fa
			TFAIssuer:         "MFA%20OpenVPN-UI", // 2FA issuer
			CustomConfOne:     "#Custom Option One",
			CustomConfTwo:     "#Custom Option Two",
			CustomConfThree:   "#Custom Option Three",
		},
	}
	o := orm.NewOrm()
	if created, _, err := o.ReadOrCreate(&c, "Profile"); err == nil {
		if created {
			logs.Info("New settings profile created")
		}
		clientConfig := filepath.Join(ovConfigPath, "config/client.conf")
		if _, err = os.Stat(clientConfig); os.IsNotExist(err) {
			if err = clientconfig.SaveToFile(filepath.Join(configDir, "openvpn-client-config.tpl"), c.Config, clientConfig); err != nil {
				logs.Error(err)
			}
		}
	} else {
		logs.Error(err)
	}
}

func CreateDefaultEasyRSAConfig(configDir string, easyRSAPath string, address string, network string) {
	c := EasyRSAConfig{
		Profile: "default",
		Config: easyrsaconfig.Config{
			EasyRSADN:          "org",
			EasyRSAReqCountry:  "UA",
			EasyRSAReqProvince: "KY",
			EasyRSAReqCity:     "Kyiv",
			EasyRSAReqOrg:      "SweetHome",
			EasyRSAReqEmail:    "sweet@home.net",
			EasyRSAReqOu:       "MyOrganizationalUnit",
			EasyRSAReqCn:       "server",
			EasyRSAKeySize:     2048,
			EasyRSACaExpire:    3650,
			EasyRSACertExpire:  825,
			EasyRSACertRenew:   30,
			EasyRSACrlDays:     180,
		},
	}
	o := orm.NewOrm()
	if created, _, err := o.ReadOrCreate(&c, "Profile"); err == nil {
		if created {
			logs.Info("New settings profile created")
		}
		easyRSAConfig := filepath.Join(easyRSAPath, "pki/vars")
		if _, err = os.Stat(easyRSAConfig); os.IsNotExist(err) {
			if err = easyrsaconfig.SaveToFile(filepath.Join(configDir, "easyrsa-vars.tpl"), c.Config, easyRSAConfig); err != nil {
				logs.Error(err)
			}
		}
	} else {
		logs.Error(err)
	}
}
