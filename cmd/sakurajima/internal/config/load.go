package config

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclparse"
	"github.com/hashicorp/hcl/v2/hclwrite"

	"within.website/x/internal/configmigration"
)

type Result struct {
	Config      Toplevel
	Files       map[string]*hcl.File
	Diagnostics hcl.Diagnostics
}

// WriteDiagnostics renders the original source excerpts for this snapshot.
func (r Result) WriteDiagnostics(w io.Writer, color bool) error {
	return hcl.NewDiagnosticTextWriter(w, r.Files, 0, color).WriteDiagnostics(r.Diagnostics)
}

// Load reads the main configuration followed by its .d fragments in lexical order.
// Config is zero on errors. Files remains available for rendering diagnostics.
func Load(filename string) Result        { return load(filename, false) }
func LoadService(filename string) Result { return load(filename, true) }
func load(filename string, persist bool) Result {
	var generated []byte
	native, legacy := configmigration.Paths(filename, ".json")
	if ext := strings.ToLower(filepath.Ext(filename)); ext == ".json" || ext == ".hcl" {
		if _, err := os.Lstat(native); !os.IsNotExist(err) {
			filename = native
		} else if _, err := os.Stat(legacy); err == nil {
			filename = legacy
		}
	}
	parser := hclparse.NewParser()
	var decoder snapshotDecoder
	var diags hcl.Diagnostics

	loadFile := func(path string, main bool) {
		ext := strings.ToLower(filepath.Ext(path))
		if ext != ".hcl" && ext != ".json" {
			diags = append(diags, &hcl.Diagnostic{
				Severity: hcl.DiagError,
				Summary:  "Unsupported configuration file format",
				Detail:   fmt.Sprintf("Expected a .hcl or .json file, got %q.", path),
			})
			return
		}

		// Read once and retain the underlying OS error for diagnostics.
		src, err := os.ReadFile(path)
		if err != nil {
			diags = append(diags, &hcl.Diagnostic{
				Severity: hcl.DiagError, Summary: "Failed to read file", Detail: err.Error(),
			})
			return
		}
		parse := parser.ParseHCL
		if ext == ".json" {
			parse = parser.ParseJSON
		}
		file, d := parse(src, path)
		diags = append(diags, d...)
		if !d.HasErrors() {
			if ext == ".json" {
				out := hclwrite.NewEmptyFile()
				if ds := copyBody(out.Body(), file.Body, toplevelSchema); ds.HasErrors() {
					diags = append(diags, ds...)
					return
				}
				generated = out.Bytes()
				converted, ds := parser.ParseHCL(generated, native)
				if ds.HasErrors() {
					diags = append(diags, ds...)
					return
				}
				var original snapshotDecoder
				if ds := original.decodeToplevel(file.Body, true); ds.HasErrors() {
					diags = append(diags, ds...)
					return
				}
				file = converted
				diags = append(diags, decoder.decodeToplevel(file.Body, true)...)
				if !reflect.DeepEqual(original.config, decoder.config) {
					diags = append(diags, &hcl.Diagnostic{Severity: hcl.DiagError, Summary: "JSON migration changed configuration"})
				}
				return
			}
			diags = append(diags, decoder.decodeToplevel(file.Body, main)...)
		}
	}

	loadFile(filename, true)
	dir := strings.TrimSuffix(filename, filepath.Ext(filename)) + ".d"
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		diags = append(diags, &hcl.Diagnostic{
			Severity: hcl.DiagError, Summary: "Failed to read domain directory", Detail: err.Error(),
		})
	}
	for _, entry := range entries {
		if !entry.IsDir() && filepath.Ext(entry.Name()) == ".hcl" {
			loadFile(filepath.Join(dir, entry.Name()), false)
		}
	}
	diags = append(diags, decoder.validateSnapshot()...)
	if persist && generated != nil && !diags.HasErrors() {
		if err := configmigration.Publish(native, generated); err != nil {
			diags = append(diags, &hcl.Diagnostic{Severity: hcl.DiagError, Summary: "Failed to migrate JSON", Detail: err.Error()})
		}
	}
	result := Result{Files: parser.Files(), Diagnostics: diags}
	if !diags.HasErrors() {
		result.Config = decoder.config
	}
	return result
}
