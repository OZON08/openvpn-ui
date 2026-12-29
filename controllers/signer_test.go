package controllers_test

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/OZON08/openvpn-ui/lib/signer"
	"github.com/OZON08/openvpn-ui/state"
	"github.com/beego/beego/v2/server/web"
)

func useSigner(t *testing.T, socket string) {
	former, dir := web.AppConfig.DefaultString("SignerSocket", ""), state.GlobalCfg.EasyRSAPath
	t.Cleanup(func() { _ = web.AppConfig.Set("SignerSocket", former); state.GlobalCfg.EasyRSAPath = dir })
	must(web.AppConfig.Set("SignerSocket", socket))
	state.GlobalCfg.EasyRSAPath = t.TempDir()
	must(os.MkdirAll(filepath.Join(state.GlobalCfg.EasyRSAPath, "pki/private"), 0o755))
}

func TestStartPageShowsTheSigner(t *testing.T) {
	serverFiles(t, nil)
	addUser(t, "signer-admin", true)
	addUser(t, "signer-user", false)
	admin, user := loginAs(t, "signer-admin"), loginAs(t, "signer-user")
	const down, left = "The signer does not answer", "is still in the PKI"

	useSigner(t, "")
	if page := admin.page("/"); !strings.Contains(page, "in the PKI of the UI") || strings.Contains(page, down) || strings.Contains(page, left) {
		t.Error("without a signer")
	}
	useSigner(t, "/nowhere/signer.sock")
	page := admin.page("/")
	if !strings.Contains(page, "in the container of the signer") || !strings.Contains(page, down) || strings.Contains(page, left) {
		t.Error("the signer is stopped")
	}
	must(os.WriteFile(filepath.Join(state.GlobalCfg.EasyRSAPath, "pki/private/ca.key"), nil, 0o600))
	if !strings.Contains(admin.page("/"), left) {
		t.Error("no warning about the former key")
	}
	if page := user.page("/"); strings.Contains(page, down) || strings.Contains(page, left) || strings.Contains(page, "CA key") {
		t.Error("users without rights see the state of the signer")
	}
}

func TestMaintenanceWithSigner(t *testing.T) {
	serverFiles(t, nil)
	addUser(t, "signer-maintainer", true)
	admin := loginAs(t, "signer-maintainer")
	blocked := []string{"delete/remove_pki", "delete/remove_all", "init/init-pki", "init/build_ca", "init/gen_req", "init/init_all"}
	button := func(page, action string) string {
		_, after, _ := strings.Cut(page, `formaction="/pki/`+action+`"`)
		tag, _, _ := strings.Cut(after, ">")
		return tag
	}
	useSigner(t, "")
	page := admin.page("/dangerzone")
	for _, action := range append(blocked, "init/gen_crl") {
		if tag := button(page, action); tag == "" || strings.Contains(tag, " disabled") {
			t.Errorf("without a signer, %s: %q", action, tag)
		}
	}
	useSigner(t, "/nowhere/signer.sock")
	page = admin.page("/dangerzone")
	for _, action := range blocked {
		if tag := button(page, action); !strings.Contains(tag, " disabled") || !strings.Contains(tag, `aria-describedby="signer-keeps"`) {
			t.Errorf("%s: %q", action, tag)
		}
	}
	for _, action := range []string{"init/gen_crl", "init/gen_dh", "delete/remove_ovpn"} {
		if tag := button(page, action); tag == "" || strings.Contains(tag, " disabled") {
			t.Errorf("%s: %q", action, tag)
		}
	}
	if strings.Count(page, `id="signer-keeps"`) != 1 {
		t.Error("the reason is missing")
	}
}

// remoteSigner sets the way over the network and starts a gate without a signer behind it.
func remoteSigner(t *testing.T, accepted, expected *signer.Pin) (gate signer.Identity) {
	useSigner(t, "")
	gate = must2(signer.LoadIdentity(filepath.Join(t.TempDir(), "tls.key")))
	if accepted == nil {
		accepted = &signer.Pin{}
	}
	if expected == nil {
		expected = &gate.Pin
	}
	listener := must2(net.Listen("tcp", "127.0.0.1:0"))
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- signer.ServeGate(ctx, listener, "/nowhere/s.sock", gate, []signer.Pin{*accepted}) }()
	t.Cleanup(func() { stop(); <-done })
	for name, value := range map[string]string{"SignerAddress": listener.Addr().String(), "SignerPin": expected.String()} {
		must(web.AppConfig.Set(name, value))
		t.Cleanup(func() { _ = web.AppConfig.Set(name, "") })
	}
	return gate
}

func TestStartPageShowsTheSignerOnAnotherMachine(t *testing.T) {
	serverFiles(t, nil)
	addUser(t, "remote-admin", true)
	addUser(t, "remote-user", false)
	admin, user := loginAs(t, "remote-admin"), loginAs(t, "remote-user")
	const unknown, other, down, wrong = "does not know this OpenVPN UI", "has another fingerprint than SIGNER_PIN", "on the other machine does not answer", "SIGNER_ADDRESS needs a host"
	check := func(name string, page string, want string) {
		t.Helper()
		for _, text := range []string{unknown, other, down, wrong, "The signer does not answer."} {
			if strings.Contains(page, text) != (text == want) {
				t.Errorf("%s: %q is %v", name, text, text != want)
			}
		}
	}
	dbPath := must2(web.AppConfig.String("dbPath"))
	own := must2(signer.LoadIdentity(filepath.Join(filepath.Dir(dbPath), "signer.key"))).Pin

	remoteSigner(t, nil, nil)
	page := admin.page("/")
	check("unknown UI", page, unknown)
	if !strings.Contains(page, "on another machine") || !strings.Contains(page, `data-clipboard-text="`+own.String()+`"`) {
		t.Error("the fingerprint of the UI is missing")
	}
	check("user", user.page("/"), "")
	if strings.Contains(user.page("/"), "sha256:") {
		t.Error("users without rights see fingerprints")
	}

	foreign := signer.Pin{1}
	gate := remoteSigner(t, &own, &foreign)
	page = admin.page("/")
	check("foreign gate", page, other)
	if !strings.Contains(page, gate.Pin.String()) {
		t.Error("the page does not name the fingerprint that it has seen")
	}

	remoteSigner(t, &own, nil)
	check("no signer behind the gate", admin.page("/"), down)

	must(web.AppConfig.Set("SignerAddress", "gate"))
	page = admin.page("/")
	check("wrong setting", page, wrong)
	if !strings.Contains(page, own.String()) {
		t.Error("the fingerprint is needed before the settings are complete")
	}
	if tag := admin.page("/dangerzone"); !strings.Contains(tag, `id="signer-keeps"`) {
		t.Error("the maintenance page offers easyrsa")
	}
}

func TestSignerTextsAreGerman(t *testing.T) {
	texts := string(must2(os.ReadFile("../conf/locale/de.json")))
	source := string(must2(os.ReadFile("../lib/signer_settings.go")))
	found := regexp.MustCompile(`setting\w+ += ("[^\n]+")`).FindAllStringSubmatch(source, -1)
	for _, match := range found {
		if !strings.Contains(texts, match[1]+": ") {
			t.Errorf("not translated: %s", match[1])
		}
	}
	if len(found) != 4 {
		t.Errorf("%d texts", len(found))
	}
}
