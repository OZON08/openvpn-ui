package models

import (
	"context"
	"errors"

	"github.com/beego/beego/v2/client/orm"
)

// Reasons to refuse a login that the provider confirmed.
var (
	ErrOpenIDUnconfirmed = errors.New("the provider does not confirm the email address")
	ErrOpenIDUnknown     = errors.New("no account has this email address")
	ErrOpenIDTaken       = errors.New("the account with this email address does not wait for a connection with OpenID")
)

// OpenIDAccount marks a user who logs in with OpenID only, and has no password.
type OpenIDAccount struct {
	UserId   int64   `orm:"pk"`
	Identity *string `orm:"size(512);null;unique"` // issuer and subject, null until the first login
}

func (*OpenIDAccount) TableName() string { return "openid_account" }

// OpenIDAccounts returns who uses OpenID, and whether the account is connected already.
func OpenIDAccounts() (map[int64]bool, error) {
	var rows []*OpenIDAccount
	_, err := orm.NewOrm().QueryTable(new(OpenIDAccount)).Limit(-1).All(&rows)
	accounts := make(map[int64]bool, len(rows))
	for _, row := range rows {
		accounts[row.UserId] = row.Identity != nil
	}
	return accounts, err
}

func UsesOpenID(userID int64) (bool, error) {
	n, err := orm.NewOrm().QueryTable(new(OpenIDAccount)).Filter("UserId", userID).Count()
	return n > 0, err
}

// SwitchToOpenID deletes the password and a former connection. The next login with the address of the user connects the account.
func SwitchToOpenID(user *User) error {
	if user.Id == 1 {
		return errors.New("the first administrator keeps the password")
	}
	return changeLogin(user, "", &OpenIDAccount{UserId: user.Id})
}

// SwitchToPassword removes the connection.
func SwitchToPassword(user *User, hash string) error { return changeLogin(user, hash, nil) }

func changeLogin(user *User, hash string, account *OpenIDAccount) error {
	user.Password = hash
	return orm.NewOrm().DoTx(func(_ context.Context, tx orm.TxOrmer) error {
		if _, err := tx.QueryTable(new(OpenIDAccount)).Filter("UserId", user.Id).Delete(); err != nil {
			return err
		}
		if account != nil {
			if _, err := tx.Insert(account); err != nil {
				return err
			}
		}
		_, err := tx.Update(user, "Password", "Updated")
		return err
	})
}

// FindOpenIDUser returns the account of an identity. The first time, it connects the account with the confirmed address.
func FindOpenIDUser(id, email string, verified bool) (user *User, connected bool, err error) {
	o := orm.NewOrm()
	account := &OpenIDAccount{Identity: &id}
	if err = o.Read(account, "Identity"); err == nil {
		user = &User{Id: account.UserId}
		return user, false, user.Read()
	} else if !errors.Is(err, orm.ErrNoRows) {
		return nil, false, err
	}
	if email == "" || !verified {
		return nil, false, ErrOpenIDUnconfirmed
	}
	var users []*User
	// Not with the filter "iexact": it takes "_" and "%" in the address as wildcards
	if _, err = o.Raw("SELECT * FROM user WHERE lower(email) = lower(?)", email).QueryRows(&users); err != nil {
		return nil, false, err
	}
	if len(users) == 0 {
		return nil, false, ErrOpenIDUnknown
	}
	if len(users) > 1 {
		return nil, false, ErrOpenIDTaken
	}
	n, err := o.QueryTable(new(OpenIDAccount)).Filter("UserId", users[0].Id).Filter("Identity__isnull", true).Update(orm.Params{"Identity": id})
	if err != nil {
		return nil, false, err
	}
	if n != 1 {
		return nil, false, ErrOpenIDTaken
	}
	return users[0], true, nil
}

// CreateOpenIDUser creates a normal user who is connected already.
func CreateOpenIDUser(id, email string) (*User, error) {
	user := &User{Login: email, Name: email, Email: email}
	return user, orm.NewOrm().DoTx(func(_ context.Context, tx orm.TxOrmer) error {
		if _, err := tx.Insert(user); err != nil {
			return err
		}
		_, err := tx.Insert(&OpenIDAccount{UserId: user.Id, Identity: &id})
		return err
	})
}
