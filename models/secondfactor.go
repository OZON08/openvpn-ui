package models

import (
	"context"
	"errors"
	"time"

	"github.com/beego/beego/v2/client/orm"
)

// Methods of the second factor.
const (
	FactorApp  = "app"
	FactorMail = "email"
)

// SecondFactor is what a user needs besides the password to log in to the UI.
type SecondFactor struct {
	UserId   int64     `orm:"pk"`
	Method   string    `orm:"size(8)"`
	Secret   string    `orm:"size(255)"` // encrypted key of the app, or the address for the codes
	LastStep int64     // of the last code of the app, which must not work again
	Created  time.Time `orm:"auto_now_add;type(datetime)"`
}

// RecoveryCode logs a user in once if the second factor is lost. Only the hash is stored.
type RecoveryCode struct {
	Id     int64
	UserId int64  `orm:"index"`
	Hash   string `orm:"size(64)"`
}

// LoginPolicy is a singleton row (Id = 1).
type LoginPolicy struct {
	Id                  int64 `orm:"pk"`
	RequireSecondFactor bool
}

// GetSecondFactor returns nil if the user has none.
func GetSecondFactor(userID int64) (*SecondFactor, error) {
	f := &SecondFactor{UserId: userID}
	if err := orm.NewOrm().Read(f); errors.Is(err, orm.ErrNoRows) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	return f, nil
}

// SaveSecondFactor replaces the second factor and the recovery codes of the user.
func SaveSecondFactor(f *SecondFactor, recoveryHashes []string) error {
	return orm.NewOrm().DoTx(func(_ context.Context, tx orm.TxOrmer) error {
		if _, err := deleteSecondFactor(tx, f.UserId); err != nil {
			return err
		}
		if _, err := tx.Insert(f); err != nil {
			return err
		}
		return insertRecoveryCodes(tx, f.UserId, recoveryHashes)
	})
}

// ReplaceRecoveryCodes makes the former recovery codes of the user invalid.
func ReplaceRecoveryCodes(userID int64, hashes []string) error {
	return orm.NewOrm().DoTx(func(_ context.Context, tx orm.TxOrmer) error {
		if _, err := tx.QueryTable(new(RecoveryCode)).Filter("UserId", userID).Delete(); err != nil {
			return err
		}
		return insertRecoveryCodes(tx, userID, hashes)
	})
}

func insertRecoveryCodes(tx orm.TxOrmer, userID int64, hashes []string) error {
	for _, hash := range hashes {
		if _, err := tx.Insert(&RecoveryCode{UserId: userID, Hash: hash}); err != nil {
			return err
		}
	}
	return nil
}

// RemoveSecondFactor reports whether the user had one.
func RemoveSecondFactor(userID int64) (removed bool, err error) {
	err = orm.NewOrm().DoTx(func(_ context.Context, tx orm.TxOrmer) error {
		removed, err = deleteSecondFactor(tx, userID)
		return err
	})
	return removed, err
}

func deleteSecondFactor(tx orm.TxOrmer, userID int64) (bool, error) {
	if _, err := tx.QueryTable(new(RecoveryCode)).Filter("UserId", userID).Delete(); err != nil {
		return false, err
	}
	n, err := tx.QueryTable(new(SecondFactor)).Filter("UserId", userID).Delete()
	return n > 0, err
}

// UseStep records the time step of a code of the app. It returns false if this or a later one was used.
func UseStep(userID, step int64) (bool, error) {
	n, err := orm.NewOrm().QueryTable(new(SecondFactor)).Filter("UserId", userID).Filter("LastStep__lt", step).
		Update(orm.Params{"LastStep": step})
	return n == 1, err
}

// UseRecoveryCode deletes the code, so that it works once.
func UseRecoveryCode(userID int64, hash string) (bool, error) {
	result, err := orm.NewOrm().Raw("DELETE FROM recovery_code WHERE user_id = ? AND hash = ?", userID, hash).Exec()
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n > 0, err
}

func CountRecoveryCodes(userID int64) (int64, error) {
	return orm.NewOrm().QueryTable(new(RecoveryCode)).Filter("UserId", userID).Count()
}

// SecondFactorMethods returns the methods by user ID.
func SecondFactorMethods() (map[int64]string, error) {
	var factors []*SecondFactor
	if _, err := orm.NewOrm().QueryTable(new(SecondFactor)).Limit(-1).All(&factors); err != nil {
		return nil, err
	}
	methods := make(map[int64]string, len(factors))
	for _, f := range factors {
		methods[f.UserId] = f.Method
	}
	return methods, nil
}

// SecondFactorRequired reports whether all users need a second factor.
func SecondFactorRequired() (bool, error) {
	policy := &LoginPolicy{Id: 1}
	if err := orm.NewOrm().Read(policy); err != nil && !errors.Is(err, orm.ErrNoRows) {
		return false, err
	}
	return policy.RequireSecondFactor, nil
}

func RequireSecondFactor(required bool) error {
	_, err := orm.NewOrm().Raw("INSERT OR REPLACE INTO login_policy (id, require_second_factor) VALUES (1, ?)", required).Exec()
	return err
}
