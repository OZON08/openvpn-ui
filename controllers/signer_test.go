package controllers_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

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
