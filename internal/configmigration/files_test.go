package configmigration

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestFlags(t *testing.T) {
	p := filepath.Join(t.TempDir(), "app.hcl")
	_, old := Paths(p, ".config")
	fs := flag.NewFlagSet("", flag.ContinueOnError)
	v := fs.String("bind", "", "")
	fs.String("token", "secret", "")
	if err := Flags(p, fs, true); err != nil {
		t.Fatal(err)
	}
	if err := Flags(p, fs, false); err == nil {
		t.Fatal("missing explicit file")
	}
	src := "bind first\nbind (\n second value\n)\n"
	if err := os.WriteFile(old, []byte(src), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Flags(p, fs, true); err != nil || *v != "second value" {
		t.Fatal(err, *v)
	}
	b, e := os.ReadFile(p)
	if e != nil || strings.Contains(string(b), "secret") {
		t.Fatal(e)
	}
	info, e := os.Stat(p)
	if e != nil || info.Mode().Perm() != 0600 {
		t.Fatal(e)
	}
	if b, e := os.ReadFile(old); e != nil || string(b) != src {
		t.Fatal("legacy modified")
	}
	if err := os.WriteFile(p, []byte("bind = \"new\""), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Flags(old, fs, false); err != nil || *v != "new" {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("bad"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Flags(old, fs, false); err == nil {
		t.Fatal("invalid HCL ignored")
	}
}

func TestPublish(t *testing.T) {
	p := filepath.Join(t.TempDir(), "app.hcl")
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if e := Publish(p, []byte("same")); e != nil {
				t.Error(e)
			}
		})
	}
	wg.Wait()
	if e := Publish(p, []byte("different")); e == nil {
		t.Fatal("overwritten")
	}
}

func TestEnvironment(t *testing.T) {
	p := filepath.Join(t.TempDir(), ".env")
	if e := os.WriteFile(p, []byte("HELLO=world\n"), 0600); e != nil {
		t.Fatal(e)
	}
	m, e := Env(p+".hcl", p)
	if e != nil || m["HELLO"] != "world" {
		t.Fatal(e)
	}
}

func TestReadOnly(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "app.config")
	if err := os.WriteFile(p, []byte("bind local\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0700)
	if f, err := os.CreateTemp(dir, "probe"); err == nil {
		f.Close()
		t.Skip("privileged user can write")
	}
	fs := flag.NewFlagSet("", flag.ContinueOnError)
	v := fs.String("bind", "", "")
	if err := Flags(p, fs, false); err != nil || *v != "local" {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "app.hcl")); !os.IsNotExist(err) {
		t.Fatal("unexpected HCL file")
	}
}
