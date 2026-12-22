package config

import (
	"fmt"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/gohcl"

	"within.website/x/cmd/sakurajima/internal/logging/expressions"
)

type Filter struct {
	Name       string
	Expression string
}

var filterSchema = &hcl.BodySchema{
	Attributes: []hcl.AttributeSchema{
		{Name: "expression", Required: true},
	},
}

func decodeFilter(block *hcl.Block) (Filter, hcl.Diagnostics) {
	result := Filter{Name: block.Labels[0]}
	content, diags := block.Body.Content(filterSchema)
	attr := content.Attributes["expression"]
	if attr == nil {
		return result, diags
	}

	d := gohcl.DecodeExpression(attr.Expr, nil, &result.Expression)
	diags = append(diags, d...)
	if d.HasErrors() {
		return result, diags
	}

	if err := expressions.TryCompile(result.Expression); err != nil {
		diags = append(diags, &hcl.Diagnostic{
			Severity: hcl.DiagError,
			Summary:  "Invalid log filter expression",
			Detail:   fmt.Sprintf("Cannot compile filter %q: %v", result.Name, err),
			Subject:  attr.Expr.Range().Ptr(),
			Context:  attr.Range.Ptr(),
		})
	}
	return result, diags
}
