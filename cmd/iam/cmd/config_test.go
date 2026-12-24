package cmd

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConfigMigration(t *testing.T) {
	p := filepath.Join(t.TempDir(), "iam")
	if err := os.WriteFile(p+".json", []byte(`{"endpoint":"example","region":"yow","access_key_id":"test","secret_access_key":"dummy"}`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, ext := range []string{".json", ".hcl"} {
		v, err := loadConfig(p + ext)
		if err != nil || v.SecretAccessKey != "dummy" {
			t.Fatal(err)
		}
	}
}
