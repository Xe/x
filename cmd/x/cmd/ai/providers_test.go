package ai

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestProviders(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	p, e := configPath()
	if e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(strings.TrimSuffix(p, ".hcl")+".json", []byte(`[{"name":"z","api_key":"test","base_url":"url"},{"name":"a"}]`), 0600); e != nil {
		t.Fatal(e)
	}
	v, e := loadProviders()
	if e != nil || len(v) != 2 || v[0].Name != "z" {
		t.Fatal(e)
	}
	if e := saveProviders(v); e != nil {
		t.Fatal(e)
	}
	w, e := loadProviders()
	if e != nil || !reflect.DeepEqual(v, w) {
		t.Fatal(e)
	}
}
