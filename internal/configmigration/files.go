// Package configmigration handles one-time imports of legacy application files.
package configmigration

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"

	"github.com/hashicorp/hcl/v2/gohcl"
	"github.com/hashicorp/hcl/v2/hclsimple"
	"github.com/hashicorp/hcl/v2/hclwrite"
	"github.com/joho/godotenv"
)

// Paths returns the native destination and the corresponding legacy source.
func Paths(path, ext string) (string, string) {
	if filepath.Base(path) == ".env" {
		return path + ".hcl", path
	}
	if strings.HasSuffix(path, ".hcl") {
		return path, strings.TrimSuffix(path, ".hcl") + ext
	}
	return strings.TrimSuffix(path, filepath.Ext(path)) + ".hcl", path
}

// Write publishes a private file atomically. Use replace only for explicit saves.
func Write(path string, data []byte, replace bool) error {
	f, e := os.CreateTemp(filepath.Dir(path), ".migration-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(data)
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	if replace {
		return os.Rename(f.Name(), path)
	}
	return os.Link(f.Name(), path)
}

// Publish tolerates read-only mounts and concurrent identical imports.
func Publish(path string, data []byte) error {
	e := Write(path, data, false)
	if errors.Is(e, syscall.EROFS) || errors.Is(e, os.ErrPermission) {
		slog.Warn("using migrated configuration in memory", "path", path)
		return nil
	}
	if errors.Is(e, os.ErrExist) {
		b, err := os.ReadFile(path)
		if err == nil && string(b) == string(data) {
			return nil
		}
		return fmt.Errorf("configuration changed during migration: %s", path)
	}
	if e == nil {
		slog.Warn("created HCL configuration", "path", path)
	}
	return e
}

func Encode(v any) []byte {
	f := hclwrite.NewEmptyFile()
	gohcl.EncodeIntoBody(v, f.Body())
	return f.Bytes()
}

// Load validates a legacy conversion before writing it next to its source.
func Load[T any](path, old string, legacy func(string, *T) error) (T, error) {
	return load(path, old, legacy, true)
}

func load[T any](path, old string, legacy func(string, *T) error, persist bool) (T, error) {
	var v T
	b, e := os.ReadFile(path)
	if errors.Is(e, os.ErrNotExist) && old != "" {
		if _, e = os.Lstat(path); e == nil {
			if _, err := os.Stat(path); err == nil {
				return load(path, "", legacy, false)
			}
			return v, fmt.Errorf("cannot resolve %s", path)
		} else if !errors.Is(e, os.ErrNotExist) {
			return v, fmt.Errorf("cannot resolve %s", path)
		}
		if _, e = os.Stat(old); e != nil {
			return v, e
		}
		var orig T
		if e = legacy(old, &orig); e != nil {
			return v, e
		}
		b = Encode(&orig)
		if e = hclsimple.Decode(path, b, nil, &v); e != nil || !reflect.DeepEqual(v, orig) {
			return v, fmt.Errorf("could not round-trip %s", old)
		}
		if !persist {
			return v, nil
		}
		return v, Publish(path, b)
	}
	if e != nil {
		return v, e
	}
	e = hclsimple.Decode(path, b, nil, &v)
	return v, e
}

type Environment struct {
	Values map[string]string `hcl:"environment"`
}

func Env(path, old string) (map[string]string, error) {
	return ReadEnv(path, old, true)
}

func ReadEnv(path, old string, persist bool) (map[string]string, error) {
	v, e := load(path, old, func(p string, v *Environment) error {
		m, e := godotenv.Read(p)
		if e != nil {
			return fmt.Errorf("invalid environment file %s", p)
		}
		v.Values = m
		return nil
	}, persist)
	return v.Values, e
}
