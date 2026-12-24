package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"go.jetpack.io/tyson"

	"within.website/x/internal/configmigration"
)

func TestRepoConfig(t *testing.T) {
	read := func(path string, v *repositoryFile) error { return tyson.Unmarshal(path, &v.Repos) }
	v, e := configmigration.Load("config.hcl", "", read)
	if e != nil || len(v.Repos) != 6 {
		t.Fatal(e)
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "config.ts")
	if e := os.WriteFile(p, []byte(`export default [{kind:"github",domain:"github.com",user:"Xe",repo:"x",description:"example"}];`), 0600); e != nil {
		t.Fatal(e)
	}
	h := filepath.Join(dir, "config.hcl")
	a, e := configmigration.Load(h, p, read)
	if e != nil {
		t.Fatal(e)
	}
	b, e := configmigration.Load(h, "", read)
	if e != nil || !reflect.DeepEqual(a, b) {
		t.Fatal(e)
	}
}
