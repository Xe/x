package config

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclparse"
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
func Load(filename string) Result {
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
	result := Result{Files: parser.Files(), Diagnostics: diags}
	if !diags.HasErrors() {
		result.Config = decoder.config
	}
	return result
}
