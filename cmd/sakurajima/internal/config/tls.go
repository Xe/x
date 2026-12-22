package config

import (
	"crypto/tls"
	"fmt"
	"os"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/gohcl"
)

const (
	InvalidFilename          = "Invalid filename"
	InvalidTLSKeypair        = "Invalid TLS keypair"
	InvalidManualAndAutocert = "Conflicting TLS settings"
	MissingTLSConfig         = "Missing TLS configuration"
	MissingTLSAttribute      = "Incomplete TLS keypair"
)

var tlsSchema = &hcl.BodySchema{
	Attributes: []hcl.AttributeSchema{
		{Name: "cert"},
		{Name: "key"},
		{Name: "autocert"},
	},
}

func (s *snapshotDecoder) decodeTLS(block *hcl.Block) (TLS, hcl.Diagnostics) {
	var result TLS

	content, diags := block.Body.Content(tlsSchema)

	decodeFileExists := func(name string) string {
		attr, ok := content.Attributes[name]
		if !ok {
			return ""
		}

		var raw string
		d := gohcl.DecodeExpression(attr.Expr, nil, &raw)
		diags = append(diags, d...)

		if d.HasErrors() {
			return ""
		}

		info, err := os.Stat(raw)
		if err != nil || !info.Mode().IsRegular() {
			detail := fmt.Sprintf("%s must point to a regular file.", name)
			if err != nil {
				detail = fmt.Sprintf("Cannot access %s file: %v", name, err)
			}
			diags = append(diags, &hcl.Diagnostic{
				Severity: hcl.DiagError,
				Summary:  InvalidFilename,
				Detail:   detail,
				Subject:  attr.Expr.Range().Ptr(),
				Context:  attr.Range.Ptr(),
			})
			return ""
		}

		return raw
	}

	result.Cert = decodeFileExists("cert")
	result.Key = decodeFileExists("key")

	if result.Cert != "" && result.Key != "" {
		if _, err := tls.LoadX509KeyPair(result.Cert, result.Key); err != nil {
			cert := content.Attributes["cert"]
			key := content.Attributes["key"]

			diags = append(diags, &hcl.Diagnostic{
				Severity: hcl.DiagError,
				Summary:  InvalidTLSKeypair,
				Detail:   fmt.Sprintf("TLS error: %v", err),
				Subject:  hcl.RangeOver(cert.Range, key.Range).Ptr(),
			})
		}
	}

	autocert := content.Attributes["autocert"]
	if autocert != nil {
		d := gohcl.DecodeExpression(autocert.Expr, nil, &result.Autocert)
		diags = append(diags, d...)
		if d.HasErrors() {
			return result, diags
		}
		if result.Autocert {
			s.autocertRequests = append(s.autocertRequests, autocert.Expr.Range())
		}
	}

	_, hasCert := content.Attributes["cert"]
	_, hasKey := content.Attributes["key"]

	switch {
	case result.Autocert && (hasCert || hasKey):
		diags = append(diags, &hcl.Diagnostic{
			Severity: hcl.DiagError,
			Summary:  InvalidManualAndAutocert,
			Detail:   "Remove cert and key to use autocert, or disable autocert to supply your own certificate.",
			Subject:  autocert.Range.Ptr(),
		})
	case !result.Autocert && !hasCert && !hasKey:
		diags = append(diags, &hcl.Diagnostic{
			Severity: hcl.DiagError,
			Summary:  MissingTLSConfig,
			Detail:   "Set autocert = true or provide both cert and key.",
			Subject:  block.DefRange.Ptr(),
		})
	case !result.Autocert && (!hasCert || !hasKey):
		missing := "key"
		if !hasCert {
			missing = "cert"
		}
		diags = append(diags, &hcl.Diagnostic{
			Severity: hcl.DiagError,
			Summary:  MissingTLSAttribute,
			Detail:   fmt.Sprintf("A manual TLS keypair requires the missing %q attribute.", missing),
			Subject:  block.Body.MissingItemRange().Ptr(),
		})
	}

	return result, diags
}

type TLS struct {
	Cert     string
	Key      string
	Autocert bool
}
