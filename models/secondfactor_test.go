package models

import (
	"sync"
	"sync/atomic"
	"testing"
)

func countInParallel(use func() (bool, error)) int32 {
	var allowed atomic.Int32
	var group sync.WaitGroup
	for range 10 {
		group.Go(func() {
			if ok, _ := use(); ok {
				allowed.Add(1)
			}
		})
	}
	group.Wait()
	return allowed.Load()
}

func TestSecondFactorIsStoredAndReplaced(t *testing.T) {
	if f, err := GetSecondFactor(501); f != nil || err != nil {
		t.Fatalf("got %+v, %v for a user without one", f, err)
	}
	if err := SaveSecondFactor(&SecondFactor{UserId: 501, Method: FactorApp, Secret: "x", LastStep: 9}, []string{"a", "b"}); err != nil {
		t.Fatal(err)
	}
	if err := SaveSecondFactor(&SecondFactor{UserId: 501, Method: FactorMail, Secret: "a@example.org"}, []string{"c"}); err != nil {
		t.Fatal(err)
	}
	f, err := GetSecondFactor(501)
	if err != nil || f.Method != FactorMail || f.Secret != "a@example.org" {
		t.Errorf("got %+v, %v", f, err)
	}
	if ok, _ := UseRecoveryCode(501, "a"); ok {
		t.Error("the former recovery codes still work")
	}
	if n, err := CountRecoveryCodes(501); n != 1 || err != nil {
		t.Errorf("%d codes, %v", n, err)
	}
	if methods, err := SecondFactorMethods(); err != nil || methods[501] != FactorMail {
		t.Errorf("methods %v, %v", methods, err)
	}
	if ok, err := RemoveSecondFactor(501); !ok || err != nil {
		t.Errorf("remove: %v, %v", ok, err)
	}
	if ok, err := RemoveSecondFactor(501); ok || err != nil {
		t.Errorf("remove again: %v, %v", ok, err)
	}
	if n, _ := CountRecoveryCodes(501); n != 0 {
		t.Errorf("%d recovery codes are left", n)
	}
}

func TestCodesWorkOnceInParallel(t *testing.T) {
	if err := SaveSecondFactor(&SecondFactor{UserId: 502, Method: FactorApp, Secret: "x", LastStep: 5}, []string{"a"}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = RemoveSecondFactor(502) })
	if n := countInParallel(func() (bool, error) { return UseStep(502, 6) }); n != 1 {
		t.Errorf("a step was used %d times", n)
	}
	if ok, _ := UseStep(502, 5); ok {
		t.Error("an older step was used")
	}
	if n := countInParallel(func() (bool, error) { return UseRecoveryCode(502, "a") }); n != 1 {
		t.Errorf("a recovery code was used %d times", n)
	}
	if ok, _ := UseRecoveryCode(503, "a"); ok {
		t.Error("the code of another user works")
	}
}

func TestSecondFactorPolicy(t *testing.T) {
	for _, want := range []bool{false, true, true, false} {
		if err := RequireSecondFactor(want); err != nil {
			t.Fatal(err)
		}
		if got, err := SecondFactorRequired(); got != want || err != nil {
			t.Errorf("got %v, %v, want %v", got, err, want)
		}
	}
}

func TestDeletingAUserDeletesTheSecondFactor(t *testing.T) {
	u := &User{Login: "factor-user", Name: "factor-user", Email: "f@example.org"}
	if err := u.Insert(); err != nil {
		t.Fatal(err)
	}
	if err := SaveSecondFactor(&SecondFactor{UserId: u.Id, Method: FactorApp, Secret: "x"}, []string{"a"}); err != nil {
		t.Fatal(err)
	}
	if err := DeleteUser(u); err != nil {
		t.Fatal(err)
	}
	f, _ := GetSecondFactor(u.Id)
	if n, _ := CountRecoveryCodes(u.Id); f != nil || n != 0 {
		t.Errorf("left: %+v, %d codes", f, n)
	}
}
