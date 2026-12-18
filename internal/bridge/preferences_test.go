package bridge

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPreferences(t *testing.T) {
	if !newer("v1.10.0", "1.9.9") || newer("v1.1.0-beta", "1.0.0") || newer("v1.0.0", "1.0.0") || newer("v0.9.0", "1.0.0") {
		t.Fatal("version comparison")
	}
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	t.Setenv("OCI_CONFIG_FILE", "")
	raw := "[DEFAULT]\nuser=ocid1.user.example\ntenancy=ocid1.tenancy.example\nfingerprint=example\nregion=ap-tokyo-1\nkey_file=" + filepath.Join(dir, "key") + "\n[OTHER]\nuser=other"
	if defaultProfile(strings.Replace(raw, "tokyo", "osaka", 1)) != "" {
		t.Fatal("region")
	}
	if err := os.WriteFile("source", []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	p := Preferences{Select: func() (string, error) { return "source", nil }}
	if !strings.HasPrefix(p.Import(false), "已导入") || strings.HasPrefix(p.Import(false), "已导入") {
		t.Fatal("exclusive import")
	}
	data, err := os.ReadFile("config/config")
	if err != nil || strings.Contains(string(data), "other") {
		t.Fatal("unexpected profile")
	}
}
