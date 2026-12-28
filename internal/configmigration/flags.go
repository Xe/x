package configmigration

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"strings"

	"within.website/x/flaghcl"
	"within.website/x/internal/configmigration/confyg"
)

func Flags(name string, fs *flag.FlagSet, optional bool) error {
	path, old := Paths(name, ".config")
	b, e := os.ReadFile(path)
	migrate := os.IsNotExist(e)
	if migrate {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			if d := flaghcl.ParseFile(path, fs); d.HasErrors() {
				return d
			}
			return nil
		}
		b, e = os.ReadFile(old)
		if optional && os.IsNotExist(e) {
			return nil
		}
		if e != nil {
			return e
		}
		m, err := legacyFlags(old, b)
		if err != nil {
			return err
		}
		b, e = flaghcl.EncodeValues(m, fs)
	}
	if e != nil {
		return e
	}
	if d := flaghcl.Parse(path, b, fs); d.HasErrors() {
		return d
	}
	if migrate {
		return Publish(path, b)
	}
	return nil
}

func legacyFlags(old string, b []byte) (map[string]string, error) {
	m := map[string]string{}
	_, e := confyg.Parse(old, b, confyg.ReaderFunc(func(_ *bytes.Buffer, _ *confyg.FileSyntax, _ *confyg.Line, k string, args []string) {
		m[k] = strings.Join(args, " ")
	}), confyg.AllowerFunc(func(string, bool) bool { return true }))
	if e != nil {
		return nil, fmt.Errorf("invalid legacy configuration %s", old)
	}
	return m, nil
}

// Migrate imports a confyg file without an application schema.
// Keep each value as a string so the application's flag.Value can parse it.
func Migrate(name string) error {
	if strings.HasSuffix(name, ".env") {
		path, old := Paths(name, ".env")
		_, err := Env(path, old)
		return err
	}
	if strings.HasSuffix(name, ".hcl") {
		return fmt.Errorf("expected a legacy configuration")
	}
	b, err := os.ReadFile(name)
	if err != nil {
		return err
	}
	m, err := legacyFlags(name, b)
	if err != nil {
		return err
	}
	fs := flag.NewFlagSet("", flag.ContinueOnError)
	for k := range m {
		if strings.HasPrefix(k, "-") || strings.Contains(k, "=") {
			return fmt.Errorf("invalid flag name")
		}
		fs.String(k, "", "")
	}
	path, _ := Paths(name, ".config")
	b, err = flaghcl.EncodeValues(m, fs)
	if err != nil {
		return err
	}
	if d := flaghcl.Parse(path, b, fs); d.HasErrors() {
		return d
	}
	return Publish(path, b)
}
