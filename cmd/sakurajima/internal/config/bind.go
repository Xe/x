package config

import (
	"fmt"
	"net"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/gohcl"
)

const InvalidListener = "Invalid listener address"

var bindSchema = &hcl.BodySchema{
	Attributes: []hcl.AttributeSchema{
		{Name: "http", Required: true},
		{Name: "https", Required: true},
		{Name: "metrics", Required: true},
	},
}

func decodeBind(block *hcl.Block) (Bind, hcl.Diagnostics) {
	content, diags := block.Body.Content(bindSchema)

	decodeListener := func(name string) string {
		attr, ok := content.Attributes[name]
		if !ok {
			return ""
		}

		var addr string
		d := gohcl.DecodeExpression(attr.Expr, nil, &addr)
		diags = append(diags, d...)
		if d.HasErrors() {
			return ""
		}

		if _, _, err := net.SplitHostPort(addr); err != nil {
			diags = append(diags, &hcl.Diagnostic{
				Severity: hcl.DiagError,
				Summary:  InvalidListener,
				Detail:   fmt.Sprintf("The %s listener requires a host:port address: %v", name, err),
				Subject:  attr.Expr.Range().Ptr(),
				Context:  attr.Range.Ptr(),
			})
			return ""
		}
		return addr
	}

	result := Bind{
		HTTP:    decodeListener("http"),
		HTTPS:   decodeListener("https"),
		Metrics: decodeListener("metrics"),
	}
	return result, diags
}

type Bind struct {
	HTTP    string
	HTTPS   string
	Metrics string
}
