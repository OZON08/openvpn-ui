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

var (
	templateCode = regexp.MustCompile(`(?s)<!--.*?-->|\{\{.*?\}\}`)
	fieldOrLabel = regexp.MustCompile(`(?s)<(input|select|textarea|label|/label)\b[^>]*>`)
	hiddenField  = regexp.MustCompile(`type="(hidden|submit)"`)
	attrID       = regexp.MustCompile(`\sid="([^"]*)"`)
	attrFor      = regexp.MustCompile(`\sfor="([^"]+)"`)
)

// Screen readers name a field by its label (WCAG 1.3.1).
func TestFieldsHaveALabel(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join("..", "views", "*.html"))
	more, _ := filepath.Glob(filepath.Join("..", "views", "*", "*.html"))
	for _, file := range append(files, more...) {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		tags := fieldOrLabel.FindAllStringSubmatch(templateCode.ReplaceAllString(string(raw), "X"), -1)
		labels, seen := map[string]bool{}, map[string]bool{}
		for _, tag := range tags {
			if target := attrFor.FindStringSubmatch(tag[0]); target != nil {
				labels[target[1]] = true
			}
		}
		inLabel := false
		for _, tag := range tags {
			switch tag[1] {
			case "label", "/label":
				inLabel = tag[1] == "label"
				continue
			}
			ids := attrID.FindAllStringSubmatch(tag[0], -1)
			if hiddenField.MatchString(tag[0]) || inLabel || strings.Contains(tag[0], "aria-label") {
				continue
			}
			if len(ids) != 1 || !labels[ids[0][1]] || seen[ids[0][1]] {
				t.Errorf("%s: no label, or no id of its own: %.120s", file, tag[0])
				continue
			}
			seen[ids[0][1]] = true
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

// The page runs with the session of the user, so it must not load a definition from elsewhere.
func TestAPIDocsLoadOnlyTheOwnDefinition(t *testing.T) {
	raw, err := os.ReadFile("../swagger/index.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, source := range []string{"location.search", "input_baseUrl"} {
		if strings.Contains(string(raw), source) {
			t.Errorf("swagger/index.html takes the definition from %s", source)
		}
	}
}

var bodyStart = regexp.MustCompile(`<body class="([^"]*)">\s*<script src="/static/js/theme.js"></script>`)

// Every page follows the setting for light and dark, and applies it before the content is drawn.
func TestPagesFollowTheTheme(t *testing.T) {
	for _, file := range []string{"../views/login.html", "../views/layout/base.html"} {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		body := bodyStart.FindStringSubmatch(string(raw))
		if body == nil || strings.Contains(body[1], "dark-mode") {
			t.Errorf("%s: theme.js must decide between light and dark at the start of the page", file)
		}
		if !strings.Contains(string(raw), `{{template "common/theme-switcher.html" .}}`) {
			t.Errorf("%s has no theme switcher", file)
		}
	}
	// The language buttons share the class .theme-btn, a click on them must not change the theme
	raw, err := os.ReadFile("../static/js/theme.js")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), ".theme-btn") {
		t.Error("theme.js selects the language buttons as well")
	}
}

// Third parties would receive the IP address of every user. Blocked zoom breaks WCAG 1.4.4.
func TestPagesStayLocalAndZoomable(t *testing.T) {
	for _, file := range []string{"../views/login.html", "../views/common/header.html"} {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, bad := range []string{"fonts.googleapis.com", "user-scalable=no", "maximum-scale"} {
			if strings.Contains(string(raw), bad) {
				t.Errorf("%s contains %s", file, bad)
			}
		}
	}
}

var (
	formField  = regexp.MustCompile(`(?is)<(?:input|select|textarea)\b[^>]*>`)
	hiddenType = regexp.MustCompile(`(?i)\btype="(?:hidden|submit|button)"`)
	fieldID    = regexp.MustCompile(`\bid="([^"]+)"`)
)

// Screen readers do not announce a placeholder reliably, so each field needs a label.
func TestFieldsHaveLabels(t *testing.T) {
	for file, want := range map[string]int{"login.html": 4, "monitor.html": 4, "twofactor.html": 5} {
		raw, err := os.ReadFile(filepath.Join("..", "views", file))
		if err != nil {
			t.Fatal(err)
		}
		page, found := string(raw), 0
		for _, field := range formField.FindAllString(page, -1) {
			if hiddenType.MatchString(field) {
				continue
			}
			found++
			id := fieldID.FindStringSubmatch(field)
			if !strings.Contains(field, "aria-label=") && (id == nil || !strings.Contains(page, `<label for="`+id[1]+`"`)) {
				t.Errorf("%s: field without label: %s", file, field)
			}
		}
		if found != want {
			t.Errorf("%s: found %d fields, want %d", file, found, want)
		}
	}
}

// Beego takes the address from a header that anyone can send, clientAddress does not.
func TestNoControllerTrustsTheHeaderOfTheClient(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatal("no controllers found", err)
	}
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(file, "_test.go") && strings.Contains(string(raw), "Input.IP()") {
			t.Errorf("%s uses Input.IP()", file)
		}
	}
}

func TestIsVerifiedEmail(t *testing.T) {
	yes, no := true, false
	if !isVerifiedEmail(&yes) || isVerifiedEmail(&no) || isVerifiedEmail(nil) {
		t.Error("only an address that Google confirms as verified may log in")
	}
}

var (
	editorArea   = regexp.MustCompile(`(?is)<textarea\b[^>]*\bmy-textarea\b[^>]*>`)
	inlineScript = regexp.MustCompile(`(?is)<script>.*?</script>`)
)

// custom.js starts the editors. The footer loads it after the page, so a script in the page cannot.
func TestEditorsStartAfterTheirScript(t *testing.T) {
	for file, readonly := range map[string]bool{"logs.html": true, "easyrsavar.html": true, "ovclient.html": true, "ovconfig.html": false} {
		raw, err := os.ReadFile(filepath.Join("..", "views", file))
		if err != nil {
			t.Fatal(err)
		}
		areas := editorArea.FindAllString(string(raw), -1)
		if len(areas) != 1 {
			t.Fatalf("%s: found %d editors, want 1", file, len(areas))
		}
		if !strings.Contains(areas[0], "data-editor-height=") {
			t.Errorf("%s: custom.js does not start the editor", file)
		}
		if strings.Contains(areas[0], " readonly") != readonly {
			t.Errorf("%s: readonly must be %t", file, readonly)
		}
		for _, script := range inlineScript.FindAllString(string(raw), -1) {
			if strings.Contains(script, "createEditor") {
				t.Errorf("%s calls createEditor before custom.js is loaded", file)
			}
		}
	}
}

// WCAG 1.4.1: a link inside a text needs more than its color.
func TestLinksInTextsAreUnderlined(t *testing.T) {
	css, err := os.ReadFile("../static/css/v097-custom.css")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(css), ".content p > a:not(.btn), .content .text-muted > a:not(.btn) { text-decoration: underline; }") {
		t.Error("links inside a text are not underlined")
	}
	linkInText := regexp.MustCompile(`<(\w+)([^<>]*)>\s*\{\{t [^}]*\}\}\s*<a [^>]*>`)
	files, _ := filepath.Glob(filepath.Join("..", "views", "*.html"))
	more, _ := filepath.Glob(filepath.Join("..", "views", "*", "*.html"))
	found := 0
	for _, file := range append(files, more...) {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, link := range linkInText.FindAllStringSubmatch(string(raw), -1) {
			found++
			if link[1] != "p" && !strings.Contains(link[2], "text-muted") {
				t.Errorf("%s: no underline for %s", file, link[0])
			}
		}
	}
	if found == 0 {
		t.Error("no links found")
	}
}

// The keyboard can only scroll an area that takes the focus, and its name tells screen readers what it is (WCAG 2.1.1, 4.1.2).
func TestScrollableAreasTakeTheFocus(t *testing.T) {
	area := regexp.MustCompile(`<[^<>]*(table-responsive|overflow:\s*auto)[^<>]*>`)
	scrollable := regexp.MustCompile(`<div class="table-responsive"[^>]*>\s*$`)
	name := regexp.MustCompile(`\saria-label(ledby)?="[^"]+"`)
	files, _ := filepath.Glob(filepath.Join("..", "views", "*.html"))
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		page := templateCode.ReplaceAllString(string(raw), "X")
		for _, tag := range area.FindAllString(page, -1) {
			if !strings.Contains(tag, ` tabindex="0"`) || !strings.Contains(tag, ` role="region"`) || !name.MatchString(tag) {
				t.Errorf("%s: no focus, role or name: %s", file, tag)
			}
		}
		for before, rest, found := strings.Cut(page, "<table"); found; before, rest, found = strings.Cut(rest, "<table") {
			if !scrollable.MatchString(before) {
				t.Errorf("%s: a table outside of an area that scrolls: %.60s", file, rest)
			}
		}
	}
}
