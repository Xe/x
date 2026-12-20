package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/hashicorp/hcl/v2/hclsimple"
	"golang.org/x/net/idna"
)

// Load reads a complete snapshot. Only the main file can set global options.
func Load(filename string) (Toplevel, error) {
	var cfg Toplevel
	if err := hclsimple.DecodeFile(filename, nil, &cfg); err != nil {
		return Toplevel{}, fmt.Errorf("read %s: %w", filename, err)
	}
	dir := strings.TrimSuffix(filename, filepath.Ext(filename)) + ".d"
	files, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Toplevel{}, fmt.Errorf("read domain directory: %w", err)
	}
	for _, file := range files {
		if file.IsDir() || filepath.Ext(file.Name()) != ".hcl" {
			continue
		}
		path := filepath.Join(dir, file.Name())
		var fragment struct {
			Domains []Domain `hcl:"domain,block"`
		}
		if err := hclsimple.DecodeFile(path, nil, &fragment); err != nil {
			return Toplevel{}, fmt.Errorf("read %s: %w", path, err)
		}
		cfg.Domains = append(cfg.Domains, fragment.Domains...)
	}
	for i, d := range cfg.Domains {
		host, err := idna.Lookup.ToASCII(d.Name)
		if err != nil {
			return Toplevel{}, fmt.Errorf("%w %q: %w", ErrInvalidDomainName, d.Name, err)
		}
		cfg.Domains[i].Name = strings.TrimSuffix(host, ".")
	}
	if err := cfg.Valid(); err != nil {
		return Toplevel{}, fmt.Errorf("validate %s: %w", filename, err)
	}
	return cfg, nil
}
