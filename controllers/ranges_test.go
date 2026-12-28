package controllers_test

import (
	"bufio"
	"html"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/OZON08/openvpn-ui/models"
	"github.com/OZON08/openvpn-ui/state"
	"github.com/beego/beego/v2/client/orm"
	"github.com/beego/beego/v2/server/web"
)

func addRange(t *testing.T, name, first, last string) *models.IPRange {
	t.Helper()
	r := &models.IPRange{Name: name, First: first, Last: last}
	must(r.Save())
	t.Cleanup(func() { _ = r.Delete() })
	return r
}

func (b *browser) post(path string, form url.Values) (page string, code int) {
	b.t.Helper()
	w := b.do(http.MethodPost, path, form)
	return html.UnescapeString(w.Body.String()), w.Code
}

func audited(action, target, detail string) bool {
	return orm.NewOrm().QueryTable(new(models.AuditLog)).Filter("Action", action).Filter("Target", target).Filter("Detail", detail).Exist()
}

func rangeForm(id, name, first, last string) url.Values {
	return url.Values{"id": {id}, "name": {name}, "first": {first}, "last": {last}, "description": {"Tea & more"}}
}

func TestRangePage(t *testing.T) {
	serverFiles(t, map[string]string{"alice": "ifconfig-push 10.0.70.11 255.255.255.0\n"})
	t.Cleanup(func() { _, _ = orm.NewOrm().QueryTable(new(models.IPRange)).Filter("Id__gt", 0).Delete() })
	addUser(t, "range-admin", true)
	admin := loginAs(t, "range-admin")
	if page := admin.page("/ranges"); !strings.Contains(page, "10.0.70.0/24") || !strings.Contains(page, "10.0.71.0/24") {
		t.Error("the page does not show the networks")
	}
	if _, code := admin.post("/ranges", rangeForm("", "Family", "10.0.70.10", "10.0.70.49")); code != http.StatusSeeOther {
		t.Fatalf("save: status %d", code)
	}
	page := admin.page("/ranges")
	for _, want := range []string{"Family", "10.0.70.10 – 10.0.70.49", "1 of 40", "Tea & more", "server 10.0.70.0 255.255.255.0 nopool", "ifconfig-pool 10.0.70.50 10.0.70.254 255.255.255.0"} {
		if !strings.Contains(page, want) {
			t.Errorf("the page does not show %q", want)
		}
	}
	page, code := admin.post("/ranges", rangeForm("", "Devices", "10.0.70.49", "10.0.70.99"))
	if code != http.StatusOK || !strings.Contains(page, `This range overlaps "Family".`) || !strings.Contains(page, `value="10.0.70.99"`) ||
		!strings.Contains(page, `aria-invalid="true"`) {
		t.Errorf("overlap: status %d, no error at the field, or the input is lost", code)
	}

	ranges, err := models.IPRanges()
	if err != nil || len(ranges) != 1 {
		t.Fatalf("ranges %+v, error %v", ranges, err)
	}
	id := strconv.FormatInt(ranges[0].Id, 10)
	if page := admin.page("/ranges?edit=" + id); !strings.Contains(page, `name="id" value="`+id+`"`) || !strings.Contains(page, `value="Family"`) {
		t.Error("the form does not hold the range to edit")
	}
	admin.post("/ranges", rangeForm(id, "Friends", "10.0.70.10", "10.0.70.20"))
	if ranges, _ := models.IPRanges(); len(ranges) != 1 || ranges[0].Name != "Friends" || ranges[0].Last != "10.0.70.20" {
		t.Errorf("after the edit: %+v", ranges)
	}
	if page, code := admin.post("/ranges", rangeForm("999", "Ghost", "10.0.70.60", "10.0.70.61")); code != http.StatusNotFound {
		t.Errorf("unknown range: status %d %.80s", code, page)
	}
	admin.post("/ranges/delete/"+id, nil)
	if ranges, _ := models.IPRanges(); len(ranges) != 0 {
		t.Errorf("after the removal: %+v", ranges)
	}
	if !audited("range.save", "Friends", "10.0.70.10-10.0.70.20") || !audited("range.delete", "Friends", "") {
		t.Error("the audit log misses an entry")
	}
}

func TestRangePageNeedsAnAdministrator(t *testing.T) {
	serverFiles(t, nil)
	r := addRange(t, "Private", "10.0.70.10", "10.0.70.20")
	addUser(t, "range-user", false)
	user := loginAs(t, "range-user")
	if strings.Contains(user.page("/ranges"), "Private") {
		t.Error("the user sees the ranges")
	}
	user.page("/certificates")
	user.post("/ranges", rangeForm("", "Mine", "10.0.70.30", "10.0.70.31"))
	user.post("/ranges/delete/"+strconv.FormatInt(r.Id, 10), nil)
	if ranges, _ := models.IPRanges(); len(ranges) != 1 || ranges[0].Name != "Private" {
		t.Errorf("the user changed the ranges: %+v", ranges)
	}
}

func TestRangeOutsideOfAllNetworks(t *testing.T) {
	addRange(t, "Old", "10.9.0.5", "10.9.0.9")
	addUser(t, "old-admin", true)
	admin := loginAs(t, "old-admin")
	const unknown, outside = `Static addresses need a network and "topology subnet" in server.conf.`, "These ranges are in no network of the server and offer no addresses."
	if page := admin.page("/ranges"); !strings.Contains(page, unknown) || !strings.Contains(page, "Old") {
		t.Error("without server.conf: the reason or the range is missing")
	}
	serverFiles(t, nil)
	if page := admin.page("/ranges"); !strings.Contains(page, outside) || !strings.Contains(page, "Old") {
		t.Error("the range is not marked")
	}
}

func TestAccessLabels(t *testing.T) {
	const full, guest = "Full access", "Guests"
	serverFiles(t, nil)
	addUser(t, "access-admin", true)
	admin := loginAs(t, "access-admin")
	if page := admin.page("/ranges"); strings.Contains(page, full) || strings.Contains(page, guest) {
		t.Error("the page promises rights it does not know")
	}
	must(web.AppConfig.Set("TrustSub", "10.0.70.0/24"))
	must(web.AppConfig.Set("GuestSub", "10.0.71.0/24"))
	t.Cleanup(func() { _ = web.AppConfig.Set("TrustSub", ""); _ = web.AppConfig.Set("GuestSub", "") })
	if page := admin.page("/ranges"); !strings.Contains(page, full) || !strings.Contains(page, guest) {
		t.Error("the page does not show the rights")
	}
	must(web.AppConfig.Set("TrustSub", "10.0.0.0/8"))
	for range 10 {
		if page := admin.page("/ranges"); !strings.Contains(page, full) || !strings.Contains(page, guest) {
			t.Fatal("the rights of the guest network are wrong if both subnets hold it")
		}
	}
}

func TestAddressList(t *testing.T) {
	serverFiles(t, map[string]string{"alice": "ifconfig-push 10.0.71.6 255.255.255.0\n"})
	addRange(t, "Guests", "10.0.71.5", "10.0.71.7")
	addRange(t, "Old", "10.9.0.5", "10.9.0.9")
	addUser(t, "pick-admin", true)
	admin := loginAs(t, "pick-admin")
	for path, current := range map[string]bool{"/certificates": false, "/certificates/address/alice": true} {
		page := admin.page(path)
		if !strings.Contains(page, `<optgroup label="Guests (2 free)">`) || !strings.Contains(page, `<option value="10.0.71.5"`) ||
			strings.Contains(page, `label="Old`) {
			t.Errorf("%s: wrong groups", path)
		}
		if strings.Contains(page, `<option value="10.0.71.6" selected`) != current {
			t.Errorf("%s: the taken address is only offered to its client", path)
		}
	}
}

func TestChangeAddress(t *testing.T) {
	dir := serverFiles(t, map[string]string{"alice": "iroute 192.168.1.0 255.255.255.0\n", "hatter": "ifconfig-push 10.0.71.33 255.255.255.0\n"})
	addRange(t, "Guests", "10.0.71.5", "10.0.71.7")
	addUser(t, "change-admin", true)
	admin := loginAs(t, "change-admin")
	const path = "/certificates/address/alice"
	file := filepath.Join(dir, "alice")
	admin.page(path)

	for _, wrong := range []struct {
		form url.Values
		want string
	}{
		{url.Values{"staticip": {"other"}, "otherip": {"10.0.71.33"}}, `The address is already used by "hatter".`},
		{url.Values{"staticip": {"other"}, "otherip": {" "}}, "Enter the other address."},
		{url.Values{"staticip": {""}, "otherip": {"10.0.71.40"}}, `Choose "Other address" to use this address.`},
	} {
		page, code := admin.post(path, wrong.form)
		if code != http.StatusOK || !strings.Contains(page, wrong.want) || !strings.Contains(page, `aria-invalid="true"`) {
			t.Errorf("%v: status %d, no error %q at the field", wrong.form, code, wrong.want)
		}
	}
	if strings.Contains(fileText(file), "ifconfig-push") {
		t.Error("a refused address was written")
	}

	for _, right := range []struct {
		form          url.Values
		want, message string
	}{
		{url.Values{"staticip": {"10.0.71.5"}, "otherip": {""}}, "ifconfig-push 10.0.71.5 255.255.255.0\npush \"route-gateway 10.0.71.1\"\niroute 192.168.1.0 255.255.255.0\n", "10.0.71.5"},
		{url.Values{"staticip": {"other"}, "otherip": {"10.0.70.40"}}, "ifconfig-push 10.0.70.40 255.255.255.0\niroute 192.168.1.0 255.255.255.0\n", "10.0.70.40"},
		{url.Values{"staticip": {""}}, "iroute 192.168.1.0 255.255.255.0\n", "dynamic"},
	} {
		if _, code := admin.post(path, right.form); code != http.StatusSeeOther || fileText(file) != right.want {
			t.Errorf("%v: status %d, file %q", right.form, code, fileText(file))
		}
		if page := admin.page("/certificates"); !strings.Contains(page, "from the next connection on") {
			t.Errorf("%v: no message", right.form)
		}
		if !audited("cert.address", "alice", right.message) {
			t.Errorf("%v: no audit entry", right.form)
		}
	}
}

func TestChangeAddressIsRefused(t *testing.T) {
	dir := serverFiles(t, nil)
	addUser(t, "refuse-admin", true)
	addUser(t, "refuse-user", false)
	admin, user := loginAs(t, "refuse-admin"), loginAs(t, "refuse-user")
	form := url.Values{"staticip": {"other"}, "otherip": {"10.0.71.5"}}
	admin.page("/certificates")
	for _, name := range []string{"nobody", "server"} {
		if code := admin.do(http.MethodGet, "/certificates/address/"+name, nil).Code; code != http.StatusNotFound {
			t.Errorf("%s: status %d", name, code)
		}
		if _, code := admin.post("/certificates/address/"+name, form); code != http.StatusNotFound {
			t.Errorf("%s: status %d for a change", name, code)
		}
	}
	user.page("/certificates")
	user.post("/certificates/address/alice", form)
	if files, _ := os.ReadDir(dir); len(files) != 0 {
		t.Errorf("written: %v", files)
	}
}

// managementServer answers like OpenVPN and records the commands.
func managementServer(t *testing.T) func() []string {
	t.Helper()
	listener, err := net.Listen("unix", filepath.Join(t.TempDir(), "mi.sock"))
	must(err)
	former := state.GlobalCfg
	state.GlobalCfg.MINetwork, state.GlobalCfg.MIAddress = "unix", listener.Addr().String()
	t.Cleanup(func() { state.GlobalCfg = former; _ = listener.Close() })
	var mu sync.Mutex
	var commands []string
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer func() { _ = conn.Close() }()
				_, _ = conn.Write([]byte(">INFO:OpenVPN Management Interface Version 5 -- type 'help' for more info\r\n"))
				lines := bufio.NewScanner(conn)
				for lines.Scan() {
					command := strings.TrimSpace(lines.Text())
					mu.Lock()
					commands = append(commands, command)
					mu.Unlock()
					if strings.HasPrefix(command, "status") {
						_, _ = conn.Write([]byte("TITLE,OpenVPN 2.7.10\r\n" +
							"CLIENT_LIST,alice,203.0.113.9:4711,10.0.70.2,,100,200,2026-12-28 09:00:00,1798448400,UNDEF,7,0,AES-256-GCM\r\n" +
							"CLIENT_LIST,bob,203.0.113.9:4712,10.0.70.3,,100,200,2026-12-28 09:00:00,1798448400,UNDEF,8,1,AES-256-GCM\r\nEND\r\n"))
					} else {
						_, _ = conn.Write([]byte("SUCCESS: client-kill command succeeded\r\n"))
					}
				}
			}()
		}
	}()
	return func() []string { mu.Lock(); defer mu.Unlock(); return append([]string(nil), commands...) }
}

func TestDisconnectUsesTheClientID(t *testing.T) {
	serverFiles(t, nil)
	commands := managementServer(t)
	addUser(t, "kill-admin", true)
	admin := loginAs(t, "kill-admin")
	const path = "/certificates/address/alice"
	page := admin.page(path)
	if !strings.Contains(page, `name="disconnect"`) || strings.Contains(page, `name="disconnect" value="1" checked`) {
		t.Error("the checkbox is missing or on by default")
	}
	page, _ = admin.post(path, url.Values{"staticip": {"other"}, "otherip": {"10.0.70.3"}})
	if !strings.Contains(page, `The address is already used by "bob".`) {
		t.Error("the address of a connected client was given out")
	}
	admin.post(path, url.Values{"staticip": {"other"}, "otherip": {"10.0.70.40"}})
	if got := strings.Join(commands(), ","); strings.Contains(got, "kill") {
		t.Errorf("disconnected without the checkbox: %s", got)
	}
	admin.post(path, url.Values{"staticip": {"other"}, "otherip": {"10.0.70.41"}, "disconnect": {"1"}})
	if got := strings.Join(commands(), ","); !strings.Contains(got, "client-kill 7") || strings.Contains(got, "client-kill 8") {
		t.Errorf("commands: %s", got)
	}
}

func TestAddressIsSavedWithoutTheServer(t *testing.T) {
	dir := serverFiles(t, nil)
	addUser(t, "offline-admin", true)
	admin := loginAs(t, "offline-admin")
	admin.page("/certificates")
	admin.post("/certificates/address/alice", url.Values{"staticip": {"other"}, "otherip": {"10.0.70.40"}, "disconnect": {"1"}})
	if page := admin.page("/certificates"); !strings.Contains(fileText(filepath.Join(dir, "alice")), "10.0.70.40") ||
		!strings.Contains(page, "but the current connection could not be ended") {
		t.Error("the address is not saved, or the page does not say that the client is still connected")
	}
}
