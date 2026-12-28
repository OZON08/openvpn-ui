package monitor

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/OZON08/openvpn-ui/models"
	"github.com/beego/beego/v2/client/orm"
	_ "github.com/mattn/go-sqlite3"
)

// One connection is one session. It may start before the server lists the address, or hold a wrong one from an earlier version.
func TestScrapeKeepsTheSession(t *testing.T) {
	dir := t.TempDir()
	if err := orm.RegisterDataBase("default", "sqlite3", "file:"+filepath.Join(dir, "data.db")); err != nil {
		t.Fatal(err)
	}
	orm.RegisterModel(new(models.VpnSession), new(models.TrafficSample))
	if err := orm.RunSyncdb("default", false, false); err != nil {
		t.Fatal(err)
	}
	status := filepath.Join(dir, "status.log")
	s := &Scraper{cfg: Config{StatusLogPath: status}}
	for _, route := range []string{"", "10.0.70.7,site,203.0.113.10:50001,2026-12-28 09:59:00\n", ""} {
		text := "OpenVPN CLIENT LIST\nsite,203.0.113.10:50001,100,200,2026-12-28 09:00:00\nROUTING TABLE\n" + route + "END\n"
		if err := os.WriteFile(status, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		s.scrapeOnce()
	}
	sessions, err := models.ListActiveSessions()
	if err != nil || len(sessions) != 1 || sessions[0].VirtualIP != "10.0.70.7" ||
		!sessions[0].ConnectedAt.Equal(time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)) {
		t.Fatalf("error %v, %d sessions: %+v", err, len(sessions), sessions[0])
	}
	if n, err := orm.NewOrm().QueryTable(new(models.VpnSession)).Count(); err != nil || n != 1 {
		t.Errorf("error %v, one connection became %d sessions", err, n)
	}
}
