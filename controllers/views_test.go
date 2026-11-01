package controllers

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/OZON08/openvpn-ui/models"
)

var postForm = regexp.MustCompile(`(?is)<form\b[^>]*method="post"[^>]*>.*?</form>`)

// A POST form without the token gets 403 from protectCSRF.
func TestPostFormsCarryTheToken(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "views", "*.html"))
	if err != nil {
		t.Fatal(err)
	}
	more, _ := filepath.Glob(filepath.Join("..", "views", "*", "*.html"))
	files = append(files, more...)
	if len(files) == 0 {
		t.Fatal("no views found")
	}
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, form := range postForm.FindAllString(string(raw), -1) {
			if !strings.Contains(form, "xsrfdata") {
				t.Errorf("%s: form without token: %.100s", file, form)
			}
		}
	}
}

func TestPickSessionToClose(t *testing.T) {
	old := &models.VpnSession{RealIP: "203.0.113.1", ConnectedAt: time.Unix(100, 0)}
	newer := &models.VpnSession{RealIP: "203.0.113.1", ConnectedAt: time.Unix(200, 0)}
	other := &models.VpnSession{RealIP: "203.0.113.2", ConnectedAt: time.Unix(300, 0)}
	for name, tc := range map[string]struct {
		active []*models.VpnSession
		ip     string
		want   *models.VpnSession
	}{
		"newest of the address":        {[]*models.VpnSession{old, newer, other}, "203.0.113.1", newer},
		"never another connection":     {[]*models.VpnSession{old, other}, "203.0.113.9", nil},
		"the only session of the name": {[]*models.VpnSession{other}, "203.0.113.9", other},
		"no session":                   {nil, "203.0.113.1", nil},
	} {
		if got := pickSessionToClose(tc.active, tc.ip); got != tc.want {
			t.Errorf("%s: got %+v, want %+v", name, got, tc.want)
		}
	}
}
