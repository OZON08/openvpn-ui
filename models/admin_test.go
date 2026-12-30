package models

import (
	"testing"

	"github.com/beego/beego/v2/client/orm"
	"gopkg.in/hlandau/passlib.v1"
)

func TestFirstAdministratorNeedsAPassword(t *testing.T) {
	if _, err := orm.NewOrm().Raw("DELETE FROM user").Exec(); err != nil {
		t.Fatal(err)
	}
	start := func(login, password string) *User {
		t.Helper()
		t.Setenv("OPENVPN_ADMIN_USERNAME", login)
		t.Setenv("OPENVPN_ADMIN_PASSWORD", password)
		CreateDefaultUsers()
		admin := &User{Id: 1}
		if err := admin.Read(); err != nil {
			t.Fatal(err)
		}
		return admin
	}
	accepts := func(admin *User, password string) bool {
		_, err := passlib.Verify(password, admin.Password)
		return err == nil
	}

	if admin := start("", ""); accepts(admin, "") {
		t.Error("an administrator without a password was created")
	}
	admin := start("root", "correct-horse-battery")
	if admin.Login != "root" || !accepts(admin, "correct-horse-battery") {
		t.Errorf("the next start does not set the login %q and the password", admin.Login)
	}
	if admin = start("other", "another-password"); admin.Login != "root" || !accepts(admin, "correct-horse-battery") {
		t.Error("a later start changed the login or the password")
	}

	// Earlier versions stored the hash of an empty password. The name may have changed since then.
	var err error
	if admin.Password, err = passlib.Hash(""); err != nil {
		t.Fatal(err)
	}
	admin.Name = "Boss"
	if err := admin.Update("Password", "Name"); err != nil {
		t.Fatal(err)
	}
	if admin = start("", ""); accepts(admin, "") {
		t.Error("the empty password of an earlier version still works")
	}
	if admin = start("root", "correct-horse-battery"); admin.Name != "Boss" || !accepts(admin, "correct-horse-battery") {
		t.Error("the administrator cannot get a password again")
	}
}
