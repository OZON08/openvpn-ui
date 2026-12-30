package controllers_test

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/OZON08/openvpn-ui/lib"
	"github.com/OZON08/openvpn-ui/models"
	"github.com/OZON08/openvpn-ui/state"
	"github.com/beego/beego/v2/client/orm"
)

func etc(name string) string { return filepath.Join(state.GlobalCfg.OVConfigPath, name) }

// replace writes a file in one step, like the server. Otherwise the page could read an empty one.
func replace(name string, content []byte) {
	must(os.WriteFile(etc(name+".new"), content, 0o644))
	must(os.Rename(etc(name+".new"), etc(name)))
}

// answer writes what openvpn-server tells about the rights in config/access.conf.
func answer(version, more string) {
	replace("run/version", []byte(version))
	replace("run/access.state", fmt.Appendf(nil, "version 0.7.0\ntrust 10.0.70.0/24\nguest 10.0.71.0/24\nhome 192.168.0.0/24\nfile %x\n%s",
		sha256.Sum256([]byte(fileText(etc("config/access.conf")))), more))
}

// accessPage prepares a server and logs an administrator in.
func accessPage(t *testing.T, name string) *browser {
	serverFiles(t, nil)
	for _, dir := range []string{"run", "config"} {
		must(os.MkdirAll(etc(dir), 0o755))
	}
	t.Cleanup(func() {
		_ = os.RemoveAll(etc("run"))
		_ = os.Remove(etc("config/access.conf"))
		_, _ = orm.NewOrm().QueryTable(new(models.IPRange)).Filter("Id__gt", 0).Delete()
	})
	must(lib.SyncAccess())
	answer("0.7.0", "")
	addUser(t, name, true)
	return loginAs(t, name)
}

// serve answers like the server until the test ends.
func serve(t *testing.T) {
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-stop:
				return
			case <-time.After(20 * time.Millisecond):
				answer("0.7.0", "")
			}
		}
	}()
	t.Cleanup(func() { close(stop); <-done })
}

func accessForm(id, name, first, last, access string) url.Values {
	form := rangeForm(id, name, first, last)
	form.Set("access", access)
	return form
}

func addRestricted(t *testing.T, name, first, last, access string) *models.IPRange {
	r := addRange(t, name, first, last)
	r.Access = access
	must(r.Save())
	must(lib.SyncAccess())
	return r
}

func TestChooseAccess(t *testing.T) {
	admin := accessPage(t, "rights-admin")
	serve(t)
	if _, code := admin.post("/ranges", accessForm("", "Devices", "10.0.70.50", "10.0.70.99", "home")); code != http.StatusSeeOther {
		t.Fatalf("save: status %d", code)
	}
	if text := fileText(etc("config/access.conf")); !strings.HasSuffix(text, "\n10.0.70.50 10.0.70.99 home\n") {
		t.Errorf("the server does not get the rights:\n%s", text)
	}
	page := admin.page("/ranges")
	if !strings.Contains(page, `The range "Devices" is saved.`) || !regexp.MustCompile(`(?s)Devices</th>.*?Only home network.*?>active<`).MatchString(page) {
		t.Error("the page does not show the active rights")
	}
	ranges, _ := models.IPRanges()
	id := strconv.FormatInt(ranges[0].Id, 10)
	if page := admin.page("/ranges?edit=" + id); !regexp.MustCompile(`value="home"[^>]* checked`).MatchString(page) {
		t.Error("the form does not show the rights")
	}
	// A form without the field, such as one that was open during the update, keeps the restriction
	admin.post("/ranges", rangeForm(id, "Devices", "10.0.70.50", "10.0.70.98"))
	if ranges, _ := models.IPRanges(); ranges[0].Access != "home" || ranges[0].Last != "10.0.70.98" {
		t.Errorf("after a form without rights: %+v", ranges[0])
	}
	if _, code := admin.post("/ranges", accessForm(id, "Devices", "10.0.70.50", "10.0.70.98", "all; id")); code != http.StatusBadRequest {
		t.Errorf("unknown right: status %d", code)
	}
	admin.post("/ranges", accessForm(id, "Devices", "10.0.70.50", "10.0.70.98", "full"))
	if text := fileText(etc("config/access.conf")); strings.Contains(text, "10.0.70") {
		t.Errorf("full access is still restricted:\n%s", text)
	}
	admin.post("/ranges", accessForm(id, "Devices", "10.0.70.50", "10.0.70.98", "internet"))
	admin.post("/ranges/delete/"+id, nil)
	if text := fileText(etc("config/access.conf")); strings.Contains(text, "10.0.70") {
		t.Errorf("a deleted range is still restricted:\n%s", text)
	}
	if !audited("range.save", "Devices", "10.0.70.50-10.0.70.99 home") || !audited("range.save", "Devices", "10.0.70.50-10.0.70.98") {
		t.Error("the audit log does not name the rights")
	}
}

func TestAccessFieldIsAccessible(t *testing.T) {
	page := accessPage(t, "field-admin").page("/ranges")
	if !regexp.MustCompile(`(?s)<fieldset.*<legend[^>]*>Access rights</legend>.*</fieldset>`).MatchString(page) {
		t.Error("the choices have no common name")
	}
	for value, label := range map[string]string{"full": "Home network and internet", "home": "Only home network", "internet": "Only internet"} {
		field := regexp.MustCompile(`<input type="radio"[^>]*id="(\S+)"[^>]*value="` + value + `"[^>]*aria-describedby="(\S+)"[^>]*>`).FindStringSubmatch(page)
		if field == nil {
			t.Errorf("no field for %s", value)
			continue
		}
		if !strings.Contains(page, `for="`+field[1]+`">`+label+`</label>`) || !strings.Contains(page, `id="`+field[2]+`"`) {
			t.Errorf("%s: no label or help text", value)
		}
		if strings.Contains(field[0], " checked") != (value == "full") || strings.Contains(field[0], " disabled") {
			t.Errorf("wrong state of %s", field[0])
		}
	}
}

func TestAccessStates(t *testing.T) {
	admin := accessPage(t, "state-admin")
	devices := addRestricted(t, "Devices", "10.0.70.50", "10.0.70.99", "home")
	const pending = ">not active yet<"
	if page := admin.page("/ranges"); !strings.Contains(page, pending) || strings.Contains(page, ">active<") {
		t.Error("rights without a confirmation are not marked")
	}
	answer("0.7.0", "error line 3\n")
	if page := admin.page("/ranges"); !strings.Contains(page, "The server refused the access rights (line 3).") {
		t.Error("the page does not show the error")
	}
	answer("0.7.0", "")
	if page := admin.page("/ranges"); strings.Contains(page, pending) || !strings.Contains(page, ">active<") {
		t.Error("confirmed rights are not active")
	}

	// After going back to an older server
	answer("0.6.5", "")
	page := admin.page("/ranges")
	if strings.Contains(page, ">active<") || !strings.Contains(page, "openvpn-server 0.7.0") {
		t.Error("an older server applies no rights")
	}
	for _, value := range []string{"home", "internet"} {
		if !regexp.MustCompile(`value="` + value + `"[^>]* disabled`).MatchString(page) {
			t.Errorf("%s can be chosen without a server for it", value)
		}
	}
	page, code := admin.post("/ranges", accessForm("", "Guests", "10.0.71.5", "10.0.71.9", "internet"))
	if ranges, _ := models.IPRanges(); code != http.StatusOK || len(ranges) != 1 || !strings.Contains(page, `id="range-access-error"`) || !strings.Contains(page, `value="10.0.71.9"`) {
		t.Errorf("status %d, %d ranges, no error at the field, or the input is lost", code, len(ranges))
	}
	id := strconv.FormatInt(devices.Id, 10)
	if _, code := admin.post("/ranges", accessForm(id, "Cameras", "10.0.70.50", "10.0.70.99", "home")); code != http.StatusSeeOther {
		t.Errorf("a range with the same rights cannot be renamed: status %d", code)
	}
}

func TestAccessWrittenByHand(t *testing.T) {
	admin := accessPage(t, "hand-admin")
	const own = "10.0.70.50 10.0.70.99 home\n"
	must(os.WriteFile(etc("config/access.conf"), []byte(own), 0o644))
	answer("0.7.0", "")
	page := admin.page("/ranges")
	if !strings.Contains(page, "config/access.conf") || !regexp.MustCompile(`value="home"[^>]* disabled`).MatchString(page) {
		t.Error("the page does not explain why no rights can be chosen")
	}
	if page, _ := admin.post("/ranges", accessForm("", "Guests", "10.0.71.5", "10.0.71.9", "internet")); !strings.Contains(page, `id="range-access-error"`) {
		t.Error("rights are accepted that cannot apply")
	}
	if _, code := admin.post("/ranges", accessForm("", "Guests", "10.0.71.5", "10.0.71.9", "full")); code != http.StatusSeeOther || fileText(etc("config/access.conf")) != own {
		t.Errorf("status %d, or the file is replaced", code)
	}
}

func TestAccessOfTheNetworks(t *testing.T) {
	admin := accessPage(t, "network-admin")
	addRange(t, "Lounge", "10.0.71.5", "10.0.71.9")
	page := admin.page("/ranges")
	if !strings.Contains(page, "Full access") || !strings.Contains(page, "Guests: internet") {
		t.Error("the rights of the networks do not come from the server")
	}
	if !regexp.MustCompile(`(?s)Lounge</th>.*?The network blocks the home network\.`).MatchString(page) {
		t.Error("the page promises guests the home network")
	}
	addRestricted(t, "Printers", "10.0.71.10", "10.0.71.19", "home")
	if page := admin.page("/ranges"); !regexp.MustCompile(`(?s)Printers</th>.*?The network blocks the home network, so these clients only reach the VPN server\.`).MatchString(page) {
		t.Error("the page does not say that nothing is left")
	}
}

func TestAccessHintsOnThePage(t *testing.T) {
	admin := accessPage(t, "hint-admin")
	must(os.WriteFile(etc("server.conf"), []byte("server 10.0.70.0 255.255.255.0\nroute 10.0.71.0 255.255.255.0\nserver-ipv6 fd00::/64\n"+
		"push \"dhcp-option DNS 8.8.8.8\"\npush \"dhcp-option DNS 192.168.0.9\"\n"), 0o600))
	must(os.WriteFile(etc("staticclients/camera"), []byte("ifconfig-push 10.0.70.55 255.255.255.0\niroute 192.168.50.0 255.255.255.0\n"), 0o600))
	hints := []string{"do not reach these DNS servers: 8.8.8.8.", "do not reach these DNS servers: 192.168.0.9.", "only cover IPv4", "networks behind these clients: camera.", "Such a client also gets the access rights of the range."}
	page := admin.page("/ranges")
	for _, hint := range hints {
		if strings.Contains(page, hint) {
			t.Errorf("without restrictions the page shows %q", hint)
		}
	}
	addRestricted(t, "Devices", "10.0.70.50", "10.0.70.99", "home")
	addRestricted(t, "Guests", "10.0.71.5", "10.0.71.9", "internet")
	addRange(t, "Family", "10.0.70.10", "10.0.70.19")
	page = admin.page("/ranges")
	for _, hint := range hints {
		if !strings.Contains(page, hint) {
			t.Errorf("the page does not show %q", hint)
		}
	}
	page = admin.page("/certificates")
	for _, group := range []string{"Devices, only home network (49 free)", "Guests, only internet (5 free)", "Family (10 free)"} {
		if !strings.Contains(page, `<optgroup label="`+group+`">`) {
			t.Errorf("the list of addresses has no group %q", group)
		}
	}
}
