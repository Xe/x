// Package flaghcl maps native HCL attributes to Go flags.
package flaghcl

import (
	"flag"
	"fmt"
	"os"
	"sort"
	"strconv"
	"time"

	"github.com/agext/levenshtein"
	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/hashicorp/hcl/v2/hclwrite"
	"github.com/zclconf/go-cty/cty"
)

func reserved(k string) bool { return k == "config" || k == "license" || k == "manpage" }
func failure(r *hcl.Range, msg string) hcl.Diagnostics {
	return hcl.Diagnostics{&hcl.Diagnostic{Severity: hcl.DiagError, Summary: msg, Subject: r}}
}

// ParseFile reads native HCL and applies the settings to fs.
func ParseFile(path string, fs *flag.FlagSet) hcl.Diagnostics {
	b, e := os.ReadFile(path)
	if e != nil {
		return failure(nil, e.Error())
	}
	return Parse(path, b, fs)
}

func literal(expr hcl.Expression) bool {
	switch e := expr.(type) {
	case *hclsyntax.LiteralValueExpr:
		return true
	case *hclsyntax.TemplateExpr:
		return e.IsStringLiteral()
	case *hclsyntax.UnaryOpExpr:
		return e.Op == hclsyntax.OpNegate && literal(e.Val)
	}
	return false
}

// Parse applies literal attributes. Discard the flag set on errors.
func Parse(path string, b []byte, fs *flag.FlagSet) hcl.Diagnostics {
	file, d := hclsyntax.ParseConfig(b, path, hcl.InitialPos)
	if d.HasErrors() {
		return d
	}
	attrs, d := file.Body.JustAttributes()
	if d.HasErrors() {
		return d
	}
	seen := map[string]bool{}
	apply := func(k string, v cty.Value, r hcl.Range) {
		f := fs.Lookup(k)
		if f == nil || reserved(k) || seen[k] {
			msg := fmt.Sprintf("Unknown, reserved or duplicate flag %q", k)
			if f == nil {
				fs.VisitAll(func(candidate *flag.Flag) {
					if !reserved(candidate.Name) && levenshtein.Distance(candidate.Name, k, nil) <= 2 {
						msg += ". Check " + candidate.Name
					}
				})
			}
			d = append(d, failure(&r, msg)...)
			return
		}
		seen[k] = true
		var s string
		if !v.IsNull() {
			switch v.Type() {
			case cty.String:
				s = v.AsString()
			case cty.Bool:
				s = strconv.FormatBool(v.True())
			case cty.Number:
				s = v.AsBigFloat().Text('f', -1)
			default:
				v = cty.NullVal(cty.String)
			}
		}
		if v.IsNull() || fs.Set(k, s) != nil {
			d = append(d, failure(&r, "Invalid value for "+k)...)
		}
	}
	for k, a := range attrs {
		if k == "flags" {
			items, ds := hcl.ExprMap(a.Expr)
			d = append(d, ds...)
			for _, item := range items {
				if !literal(item.Value) {
					d = append(d, failure(&a.Range, "Expected a literal flag value")...)
					continue
				}
				key, dk := item.Key.Value(nil)
				v, dv := item.Value.Value(nil)
				if dk.HasErrors() || dv.HasErrors() || key.IsNull() || key.Type() != cty.String {
					d = append(d, failure(&a.Range, "Invalid flags map")...)
					continue
				}
				apply(key.AsString(), v, item.Value.Range())
			}
			continue
		}
		if !literal(a.Expr) {
			d = append(d, failure(&a.Range, "Expected a literal flag value")...)
			continue
		}
		v, ds := a.Expr.Value(nil)
		if ds.HasErrors() {
			d = append(d, ds...)
			continue
		}
		apply(k, v, a.Range)
	}
	return d
}

// Encode renders flags visited by fs, excluding startup controls.
func Encode(fs *flag.FlagSet) ([]byte, error) {
	m := map[string]string{}
	fs.Visit(func(f *flag.Flag) {
		if !reserved(f.Name) {
			m[f.Name] = f.Value.String()
		}
	})
	return EncodeValues(m, fs)
}

// EncodeValues encodes only the supplied settings, without reading flag defaults.
func EncodeValues(m map[string]string, fs *flag.FlagSet) ([]byte, error) {
	file := hclwrite.NewEmptyFile()
	extra := map[string]cty.Value{}
	keys := []string{}
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		s := m[k]
		v := cty.StringVal(s)
		f := fs.Lookup(k)
		if f == nil || reserved(k) {
			return nil, fmt.Errorf("unsupported flag %q", k)
		}
		if g, ok := f.Value.(flag.Getter); ok {
			switch g.Get().(type) {
			case time.Duration:
			case bool:
				if b, e := strconv.ParseBool(s); e == nil {
					v = cty.BoolVal(b)
				}
			case int, int64, uint, uint64, float64:
				if n, e := cty.ParseNumberVal(s); e == nil && n.AsBigFloat().Text('f', -1) == s {
					v = n
				}
			}
		}
		if k == "flags" || !hclsyntax.ValidIdentifier(k) {
			extra[k] = v
		} else {
			file.Body().SetAttributeValue(k, v)
		}
	}
	if len(extra) > 0 {
		file.Body().SetAttributeValue("flags", cty.ObjectVal(extra))
	}
	return file.Bytes(), nil
}
