package controllers_test

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/OZON08/openvpn-ui/lib"
)

// checkFieldMessage expects one message that belongs to the field (WCAG 3.3.1). Without a text, the field must be fine.
func checkFieldMessage(t *testing.T, page, id, text string) {
	t.Helper()
	field := regexp.MustCompile(`<input\b[^>]*\sid="` + id + `"[^>]*>`).FindString(page)
	described := regexp.MustCompile(`aria-describedby="([^"]*)"`).FindStringSubmatch(field)
	connected := described != nil && strings.Contains(" "+described[1]+" ", " "+id+"-error ")
	messages := regexp.MustCompile(`<p\b[^>]*\sid="`+id+`-error"[^>]*>([^<]*)</p>`).FindAllStringSubmatch(page, -1)
	if text == "" {
		if field == "" || connected || strings.Contains(field, "aria-invalid") || len(messages) != 0 {
			t.Errorf("%s: field %q has messages %q", id, field, messages)
		}
	} else if !connected || !strings.Contains(field, `aria-invalid="true"`) || len(messages) != 1 || messages[0][1] != text {
		t.Errorf("%s: field %q has messages %q, want %q", id, field, messages, text)
	}
}

func TestFieldMessages(t *testing.T) {
	must(lib.LoadTranslations("../conf/locale"))
	addUser(t, "field-admin", true)
	b := loginAs(t, "field-admin")
	for _, tc := range []struct{ lang, empty, email, short, mismatch string }{
		{"de", "Bitte füllen Sie dieses Feld aus.", "Bitte geben Sie eine gültige E-Mail-Adresse ein, zum Beispiel name@example.org.",
			"Bitte geben Sie mindestens 12 Zeichen ein.", "Die beiden Passwörter stimmen nicht überein."},
		{"en", "Please fill in this field.", "Please enter a valid email address, for example name@example.org.",
			"Please enter at least 12 characters.", "The two passwords do not match."},
	} {
		b.cookies["lang"] = &http.Cookie{Name: "lang", Value: tc.lang}
		send := func(path string, form url.Values) string {
			b.page("/profile")
			return b.do(http.MethodPost, path, form).Body.String()
		}

		// The passwords are checked when the other fields are fine
		own := url.Values{"Name": {""}, "Email": {"wrong"}, "Password": {"short"}, "Repassword": {"other"}}
		page := send("/profile", own)
		for id, text := range map[string]string{"name": tc.empty, "email": tc.email, "newname": "", "newemail": ""} {
			checkFieldMessage(t, page, id, text)
		}
		if !strings.Contains(page, `class="tab-pane active" id="tab_1"`) {
			t.Error("the own profile is hidden")
		}
		own.Set("Name", "Field")
		own.Set("Email", "field-admin@example.org")
		page = send("/profile", own)
		for id, text := range map[string]string{"name": "", "email": "", "password": tc.short, "Repassword": tc.mismatch, "newpassword": ""} {
			checkFieldMessage(t, page, id, text)
		}
		if !strings.Contains(page, `aria-describedby="password-error password-hint"`) {
			t.Error("the field of the password lost its hint")
		}

		account := url.Values{"NewLogin": {""}, "NewName": {"Kept <Name>"}, "NewEmail": {""}, "IsAdmin": {"on"}, "NewPassword": {"tooshort"}, "NewRepassword": {"other"}}
		page = send("/profile/create", account)
		for id, text := range map[string]string{"newlogin": tc.empty, "newname": "", "newemail": tc.empty, "name": ""} {
			checkFieldMessage(t, page, id, text)
		}
		account.Set("NewLogin", "field-new")
		account.Set("NewEmail", "field-new@example.org")
		page = send("/profile/create", account)
		for id, text := range map[string]string{"newlogin": "", "newemail": "", "newpassword": tc.short, "newrepassword": tc.mismatch, "password": ""} {
			checkFieldMessage(t, page, id, text)
		}
		if !strings.Contains(page, `class="tab-pane active" id="tab_2"`) || strings.Contains(page, `class="tab-pane active" id="tab_1"`) {
			t.Error("the messages are on a hidden tab")
		}
		if !strings.Contains(page, `value="Kept &lt;Name&gt;"`) || !regexp.MustCompile(`id="isadmin"[^>]* checked`).MatchString(page) {
			t.Error("the input is lost")
		}
		if strings.Contains(page, "tooshort") {
			t.Error("the page contains the password")
		}

		page = send("/certificates", url.Values{"Name": {""}})
		checkFieldMessage(t, page, "Name", tc.empty)
		if !strings.Contains(page, "$('#modal-default').modal('show')") {
			t.Error("the message is in a closed dialog")
		}
	}
	if page := b.page("/certificates"); strings.Contains(page, "$('#modal-default').modal('show')") {
		t.Error("the dialog opens without a reason")
	}
}
