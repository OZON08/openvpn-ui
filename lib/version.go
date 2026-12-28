package lib

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const Version = "0.13.0"

var versionFormat = regexp.MustCompile(`^\d+(\.\d+)+$`)

// ServerVersion returns the version of the openvpn-server image, which writes it to the shared
// directory "run" at each start. It is empty for images before 0.6.5.
func ServerVersion(ovConfigPath string) string {
	content, err := os.ReadFile(filepath.Join(ovConfigPath, "run", "version"))
	if version := strings.TrimSpace(string(content)); err == nil && versionFormat.MatchString(version) {
		return version
	}
	return ""
}
