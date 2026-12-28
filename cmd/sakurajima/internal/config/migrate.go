package config

import (
	"sort"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclwrite"
)

// copyBody uses the block schemas to disambiguate JSON attributes and blocks.
func copyBody(dst *hclwrite.Body, src hcl.Body, schema *hcl.BodySchema) hcl.Diagnostics {
	content, d := src.Content(schema)
	if d.HasErrors() {
		return d
	}
	keys := []string{}
	for k := range content.Attributes {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		v, ds := content.Attributes[k].Expr.Value(nil)
		if ds.HasErrors() {
			return ds
		}
		dst.SetAttributeValue(k, v)
	}
	schemas := map[string]*hcl.BodySchema{
		"bind":     bindSchema,
		"domain":   domainSchema,
		"logging":  loggingSchema,
		"autocert": autocertSchema,
		"filter":   filterSchema,
		"tls":      tlsSchema,
		"timeouts": timeoutsSchema,
		"limits":   limitsSchema,
	}
	for _, block := range content.Blocks {
		child := dst.AppendNewBlock(block.Type, block.Labels)
		d = append(d, copyBody(child.Body(), block.Body, schemas[block.Type])...)
	}
	return d
}
