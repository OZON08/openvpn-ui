package controllers_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/OZON08/openvpn-ui/state"
)

var (
	control = regexp.MustCompile(`(?s)<(button|a)\b([^>]*)>(.*?)</(?:button|a)>`)
	named   = regexp.MustCompile(`\s(?:aria-label|alt|title)="[^"]+"|\shidden`)
	anyTag  = regexp.MustCompile(`(?s)<[^>]*>`)
	frame   = regexp.MustCompile(`<iframe\b[^>]*>`)
	tabItem = regexp.MustCompile(`<li\b([^>]*)><a\b([^>]*role="tab"[^>]*)>`)
)

// Screen readers need the names, the lists and the main part of a page (WCAG 1.3.1, 2.4.1, 4.1.2).
func TestPagesCanBeReadAloud(t *testing.T) {
	serverFiles(t, nil)
	profile := filepath.Join(state.GlobalCfg.OVConfigPath, "config", "client.conf")
	must(os.MkdirAll(filepath.Dir(profile), 0o755))
	must(os.WriteFile(profile, nil, 0o600))
	t.Cleanup(func() { _ = os.Remove(profile) })
	addUser(t, "reader", true)
	reader := loginAs(t, "reader")
	for _, path := range []string{"/", "/certificates", "/logs", "/monitor", "/auditlog", "/settings", "/ov/config", "/ranges",
		"/ov/clientconfig", "/easyrsa/config", "/dangerzone", "/profile", "/api-docs"} {
		page := reader.page(path)
		if strings.Count(page, "<main ") != 1 || strings.Contains(page, `role="menu"`) || strings.Count(page, "<nav") != strings.Count(page, `<nav aria-label="`) {
			t.Errorf("%s: one main part, named navigation and no list with the role of a menu expected", path)
		}
		for _, tag := range control.FindAllStringSubmatch(page, -1) {
			if !named.MatchString(tag[2]+tag[3]) && strings.TrimSpace(anyTag.ReplaceAllString(tag[3], "")) == "" {
				t.Errorf("%s: no name: %.120s", path, tag[0])
			}
			if strings.Contains(tag[2], `data-card-widget="collapse"`) && !strings.Contains(tag[2], `aria-expanded="true"`) {
				t.Errorf("%s: %.120s does not tell its state", path, tag[0])
			}
		}
		for _, tag := range frame.FindAllString(page, -1) {
			if !strings.Contains(tag, ` title="`) {
				t.Errorf("%s: no title: %s", path, tag)
			}
		}
		for _, tag := range tabItem.FindAllStringSubmatch(page, -1) {
			if !strings.Contains(tag[1], `role="presentation"`) || !strings.Contains(tag[2], "aria-selected=") {
				t.Errorf("%s: tab: %s", path, tag[0])
			}
		}
	}
	for _, label := range []string{`aria-label="DE, Deutsch"`, `aria-label="EN, English"`, `aria-current="page"`} {
		if strings.Count(reader.page("/"), label) != 1 {
			t.Errorf("start page: %s expected once", label)
		}
	}
}
