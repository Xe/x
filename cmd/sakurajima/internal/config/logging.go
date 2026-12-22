package config

import (
	"fmt"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/gohcl"
)

type Logging struct {
	AccessLog  string
	MaxSizeMB  int
	MaxAgeDays int
	MaxBackups int
	Compress   bool

	Filters []Filter
}

var loggingSchema = &hcl.BodySchema{
	Attributes: []hcl.AttributeSchema{
		{Name: "access_log", Required: true},
		{Name: "max_size_mb"},
		{Name: "max_age_days"},
		{Name: "max_backups"},
		{Name: "compress"},
	},
	Blocks: []hcl.BlockHeaderSchema{
		{Type: "filter", LabelNames: []string{"name"}},
	},
}

func decodeLogging(block *hcl.Block) (Logging, hcl.Diagnostics) {
	var result Logging
	content, diags := block.Body.Content(loggingSchema)

	decode := func(name string, dst any) *hcl.Attribute {
		attr := content.Attributes[name]
		if attr == nil {
			return nil
		}
		d := gohcl.DecodeExpression(attr.Expr, nil, dst)
		diags = append(diags, d...)
		if d.HasErrors() {
			return nil
		}
		return attr
	}
	decode("access_log", &result.AccessLog)

	for _, field := range []struct {
		name string
		dst  *int
	}{
		{"max_size_mb", &result.MaxSizeMB},
		{"max_age_days", &result.MaxAgeDays},
		{"max_backups", &result.MaxBackups},
	} {
		attr := decode(field.name, field.dst)
		if attr == nil {
			continue
		}
		var detail string
		switch {
		case field.name == "max_size_mb" && (*field.dst < 0 || *field.dst > 512):
			detail = "max_size_mb must be between 0 and 512 MB, inclusive."
		case *field.dst < 0:
			detail = fmt.Sprintf("%s must be non-negative.", field.name)
		default:
			continue
		}
		diags = append(diags, &hcl.Diagnostic{
			Severity: hcl.DiagError,
			Summary:  "Invalid log rotation setting",
			Detail:   detail,
			Subject:  attr.Expr.Range().Ptr(),
			Context:  attr.Range.Ptr(),
		})
	}
	decode("compress", &result.Compress)

	for _, child := range content.Blocks {
		filter, d := decodeFilter(child)
		diags = append(diags, d...)
		result.Filters = append(result.Filters, filter)
	}
	return result, diags
}
