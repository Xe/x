package config

import (
	"fmt"

	"github.com/hashicorp/hcl/v2"
)

type Toplevel struct {
	Bind     Bind
	Domains  []Domain
	Logging  Logging
	Autocert *Autocert
}

var domainHeader = hcl.BlockHeaderSchema{Type: "domain", LabelNames: []string{"name"}}

var toplevelSchema = &hcl.BodySchema{
	Blocks: []hcl.BlockHeaderSchema{
		{Type: "bind"},
		{Type: "logging"},
		{Type: "autocert"},
		domainHeader,
	},
}

var fragmentSchema = &hcl.BodySchema{Blocks: []hcl.BlockHeaderSchema{domainHeader}}

// snapshotDecoder retains source locations only until validation completes.
type snapshotDecoder struct {
	config           Toplevel
	mainDecoded      bool
	domainLabels     []hcl.Range
	autocertRequests []hcl.Range
}

func (s *snapshotDecoder) decodeToplevel(body hcl.Body, main bool) hcl.Diagnostics {
	schema := fragmentSchema
	if main {
		s.mainDecoded = true
		schema = toplevelSchema
	}
	content, diags := body.Content(schema)
	seen := make(singletons)
	for _, block := range content.Blocks {
		if block.Type != "domain" && !seen.accept(block, &diags) {
			continue
		}
		switch block.Type {
		case "bind":
			bind, d := decodeBind(block)
			diags = append(diags, d...)
			s.config.Bind = bind
		case "logging":
			logging, d := decodeLogging(block)
			diags = append(diags, d...)
			s.config.Logging = logging
		case "autocert":
			auto, d := decodeAutocert(block)
			diags = append(diags, d...)
			s.config.Autocert = &auto
		case "domain":
			domain, d := s.decodeDomain(block)
			diags = append(diags, d...)
			s.config.Domains = append(s.config.Domains, domain)
			s.domainLabels = append(s.domainLabels, block.LabelRanges[0])
		}
	}
	if main {
		for _, name := range []string{"bind", "logging"} {
			if _, ok := seen[name]; !ok {
				diags = append(diags, &hcl.Diagnostic{
					Severity: hcl.DiagError,
					Summary:  "Missing " + name + " block",
					Detail:   fmt.Sprintf("The main configuration requires a %s block.", name),
					Subject:  body.MissingItemRange().Ptr(),
				})
			}
		}
	}
	return diags
}

type singletons map[string]hcl.Range

func (seen singletons) accept(block *hcl.Block, diags *hcl.Diagnostics) bool {
	if first, ok := seen[block.Type]; ok {
		*diags = append(*diags, &hcl.Diagnostic{
			Severity: hcl.DiagError,
			Summary:  "Duplicate " + block.Type + " block",
			Detail:   fmt.Sprintf("Only one %s block is allowed. The first was defined at %s.", block.Type, first),
			Subject:  block.DefRange.Ptr(),
		})
		return false
	}
	seen[block.Type] = block.DefRange
	return true
}

func (s *snapshotDecoder) validateSnapshot() hcl.Diagnostics {
	var diags hcl.Diagnostics
	seen := make(map[string]hcl.Range)
	for i, domain := range s.config.Domains {
		if domain.Name == "" {
			continue
		}
		label := s.domainLabels[i]
		if first, ok := seen[domain.Name]; ok {
			diags = append(diags, &hcl.Diagnostic{
				Severity: hcl.DiagError,
				Summary:  "Duplicate domain",
				Detail:   fmt.Sprintf("Domain %q was first declared at %s.", domain.Name, first),
				Subject:  label.Ptr(),
			})
			continue
		}
		seen[domain.Name] = label
	}
	if s.mainDecoded && s.config.Autocert == nil {
		for _, request := range s.autocertRequests {
			diags = append(diags, &hcl.Diagnostic{
				Severity: hcl.DiagError,
				Summary:  "Missing global autocert block",
				Detail:   "Add an autocert block to the main configuration to enable automatic certificates.",
				Subject:  request.Ptr(),
			})
		}
	}
	return diags
}
