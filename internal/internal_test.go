package internal

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestStartupPrecedence(t *testing.T) {
	if os.Getenv("X_TEST_STARTUP") == "yes" {
		v := flag.String("sample", "default", "")
		os.Args = append([]string{"example"}, flag.Args()...)
		HandleStartup()
		fmt.Println(*v)
		return
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "sample.hcl")
	if err := os.WriteFile(p, []byte(`sample = "file"`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		want string
		args []string
	}{
		{"env", nil}, {"file", []string{"-config", p}}, {"cli", []string{"-config", p, "-sample", "cli"}},
	} {
		cmd := exec.Command(os.Args[0], append([]string{"-test.run=^TestStartupPrecedence$", "--"}, tc.args...)...)
		cmd.Dir = dir
		cmd.Env = []string{"X_TEST_STARTUP=yes", "XDG_CONFIG_HOME=" + dir, "SAMPLE=env"}
		b, e := cmd.Output()
		if e != nil || string(b) != tc.want+"\nPASS\n" {
			t.Fatalf("%s: %q %v", tc.want, b, e)
		}
	}
}
