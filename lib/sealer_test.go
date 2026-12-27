package lib

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSealer(t *testing.T) {
	path := filepath.Join(t.TempDir(), "2fa.key")
	sealed, err := Sealer(path).Seal([]byte("secret"), 7)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(sealed, "secret") {
		t.Error("the value is readable")
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("key file: %v %v", info, err)
	}
	if plain, err := Sealer(path).Open(sealed, 7); err != nil || string(plain) != "secret" {
		t.Errorf("got %q, %v", plain, err)
	}
	if _, err := Sealer(path).Open(sealed, 8); err == nil {
		t.Error("the value of one user works for another user")
	}
	other := Sealer(filepath.Join(t.TempDir(), "2fa.key"))
	if _, err := other.Open(sealed, 7); err == nil {
		t.Error("another key opens the value")
	}
	if _, err := os.Stat(string(other)); err == nil {
		t.Error("reading must not create a key, it would hide that the old one is missing")
	}
	if err := os.WriteFile(path, []byte("short"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Sealer(path).Seal([]byte("secret"), 7); err == nil {
		t.Error("a damaged key file is used")
	}
	if _, err := other.Open("x", 7); err == nil {
		t.Error("a damaged value is opened")
	}
}
