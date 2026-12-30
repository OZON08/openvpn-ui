package models

import (
	"errors"
	"testing"

	"github.com/beego/beego/v2/client/orm"
)

func openIDUser(t *testing.T, login, email string, useOpenID bool) *User {
	t.Helper()
	if _, _, err := orm.NewOrm().ReadOrCreate(&User{Id: 1, Login: "first", Name: "first", Email: "first"}, "Id"); err != nil {
		t.Fatal(err)
	}
	u := &User{Login: login, Name: login, Email: email, Password: "hash"}
	if err := u.Insert(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = DeleteUser(u) })
	if useOpenID {
		if err := SwitchToOpenID(u); err != nil {
			t.Fatal(err)
		}
	}
	return u
}

func TestSwitchingToOpenIDDeletesThePassword(t *testing.T) {
	u, other := openIDUser(t, "oid-one", "one@example.org", true), openIDUser(t, "oid-two", "two@example.org", true)
	stored := &User{Id: u.Id}
	if err := stored.Read(); err != nil || stored.Password != "" || u.Password != "" {
		t.Errorf("password %q is still stored, %v", stored.Password, err)
	}
	if _, _, err := FindOpenIDUser("idp 1", "one@example.org", true); err != nil {
		t.Fatal(err)
	}
	accounts, err := OpenIDAccounts()
	if connected, uses := accounts[u.Id]; err != nil || !connected || !uses {
		t.Errorf("accounts %v, %v", accounts, err)
	}
	if connected, uses := accounts[other.Id]; connected || !uses {
		t.Errorf("accounts %v", accounts)
	}

	if err := SwitchToOpenID(u); err != nil { // again, for example after a change of the provider
		t.Fatal(err)
	}
	if user, connected, err := FindOpenIDUser("other-idp 7", "one@example.org", true); err != nil || !connected || user.Id != u.Id {
		t.Errorf("not connected to the new provider: %v", err)
	}
	if err := SwitchToPassword(u, "new hash"); err != nil {
		t.Fatal(err)
	}
	if uses, err := UsesOpenID(u.Id); uses || err != nil {
		t.Errorf("still uses OpenID, %v", err)
	}
	if err := stored.Read(); err != nil || stored.Password != "new hash" {
		t.Errorf("password %q, %v", stored.Password, err)
	}
	if err := SwitchToOpenID(&User{Id: 1}); err == nil {
		t.Error("the first administrator lost the password")
	}
}

func TestOpenIDFindsTheRightAccount(t *testing.T) {
	anna := openIDUser(t, "oid-anna", "Anna@example.org", true)
	openIDUser(t, "oid-ben", "ben@example.org", false)
	openIDUser(t, "oid-x1", "same@example.org", true)
	openIDUser(t, "oid-x2", "Same@example.org", true)

	for name, c := range map[string]struct {
		email    string
		verified bool
		want     error
	}{
		"not confirmed":       {"anna@example.org", false, ErrOpenIDUnconfirmed},
		"no address":          {"", true, ErrOpenIDUnconfirmed},
		"unknown":             {"nobody@example.org", true, ErrOpenIDUnknown},
		"account of password": {"ben@example.org", true, ErrOpenIDTaken},
		"two accounts":        {"SAME@example.org", true, ErrOpenIDTaken},
		"wildcard _":          {"_nna@example.org", true, ErrOpenIDUnknown},
		"wildcard %":          {"an%@example.org", true, ErrOpenIDUnknown},
	} {
		if u, _, err := FindOpenIDUser("idp 9", c.email, c.verified); !errors.Is(err, c.want) {
			t.Errorf("%s: got %+v, %v", name, u, err)
		}
	}

	results := countInParallel(func() (bool, error) {
		_, connected, err := FindOpenIDUser("idp anna", "anna@example.org", true)
		return connected, err
	})
	if results != 1 {
		t.Errorf("connected %d times", results)
	}
	if u, connected, err := FindOpenIDUser("idp anna", "new@example.org", false); err != nil || connected || u.Id != anna.Id {
		t.Errorf("the known ID does not find the account: %v", err)
	}
	if _, _, err := FindOpenIDUser("idp somebody-else", "anna@example.org", true); !errors.Is(err, ErrOpenIDTaken) {
		t.Errorf("a second ID got the account: %v", err)
	}
	if _, err := CreateOpenIDUser("idp 10", "ben@example.org"); err == nil {
		t.Error("created an account with an address that is taken")
	}

	created, err := CreateOpenIDUser("idp 11", "new@example.org")
	if err != nil {
		t.Fatal(err)
	}
	if u, connected, err := FindOpenIDUser("idp 11", "", false); err != nil || connected || u.Id != created.Id || u.IsAdmin || u.Password != "" || u.Login != "new@example.org" {
		t.Errorf("got %+v, %v", u, err)
	}
	if err := DeleteUser(created); err != nil {
		t.Fatal(err)
	}
	if n, _ := orm.NewOrm().QueryTable(new(OpenIDAccount)).Filter("UserId", created.Id).Count(); n != 0 {
		t.Error("the connection of the deleted user is left")
	}
}
