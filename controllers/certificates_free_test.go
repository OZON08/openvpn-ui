package controllers

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/OZON08/openvpn-ui/models"
	"github.com/OZON08/openvpn-ui/state"
)

func TestRemovedNameFreesItsAddress(t *testing.T) {
	former := state.GlobalCfg
	state.GlobalCfg = models.Settings{OVConfigPath: t.TempDir()}
	t.Cleanup(func() { state.GlobalCfg = former })
	clients := filepath.Join(state.GlobalCfg.OVConfigPath, "staticclients")
	for path, content := range map[string]string{
		"pki/index.txt":      "V\t350101000000Z\t\tAA01\tunknown\t/CN=kept/name=kept\nR\t350101000000Z\t260101000000Z\tAA02\tunknown\t/CN=gone/name=gone/removed=1\n",
		"staticclients/kept": "ifconfig-push 10.0.70.7 255.255.255.0\n",
		"staticclients/gone": "ifconfig-push 10.0.70.8 255.255.255.0\n",
	} {
		path = filepath.Join(state.GlobalCfg.OVConfigPath, path)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"kept", "gone"} {
		if err := clearFreeCertName(name); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if files, _ := os.ReadDir(clients); len(files) != 1 || files[0].Name() != "kept" {
		t.Errorf("left: %v", files)
	}
}
