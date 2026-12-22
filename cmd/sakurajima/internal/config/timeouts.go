package config

import (
	"fmt"
	"time"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/gohcl"
)

const (
	InvalidDuration = "Invalid timeout duration"

	DefaultDialTimeout           = 5 * time.Second
	DefaultResponseHeaderTimeout = 10 * time.Second
	DefaultIdleTimeout           = 90 * time.Second
)

var timeoutsSchema = &hcl.BodySchema{
	Attributes: []hcl.AttributeSchema{
		{Name: "dial"},
		{Name: "response_header"},
		{Name: "idle"},
	},
}

func decodeTimeouts(block *hcl.Block) (Timeouts, hcl.Diagnostics) {
	result := DefaultTimeouts()

	content, diags := block.Body.Content(timeoutsSchema)

	decodeDuration := func(name string, def time.Duration) time.Duration {
		attr, ok := content.Attributes[name]
		if !ok {
			return def
		}

		var raw string
		d := gohcl.DecodeExpression(attr.Expr, nil, &raw)
		diags = append(diags, d...)

		if d.HasErrors() {
			return 0
		}
		if raw == "" {
			return def
		}

		dur, err := time.ParseDuration(raw)
		if err != nil || dur <= 0 {
			detail := fmt.Sprintf("%q must be a positive duration, such as \"5s\".", name)
			if err != nil {
				detail = fmt.Sprintf("%q must be a Go time.Duration (see https://pkg.go.dev/time#ParseDuration): %v", name, err)
			}
			diags = append(diags, &hcl.Diagnostic{
				Severity: hcl.DiagError,
				Summary:  InvalidDuration,
				Detail:   detail,
				Subject:  attr.Expr.Range().Ptr(),
				Context:  attr.Range.Ptr(),
			})
			return 0
		}
		return dur
	}

	result.Dial = decodeDuration("dial", DefaultDialTimeout)
	result.ResponseHeader = decodeDuration("response_header", DefaultResponseHeaderTimeout)
	result.Idle = decodeDuration("idle", DefaultIdleTimeout)

	return result, diags
}

// Timeouts defines timeout durations for HTTP connections to a backend.
type Timeouts struct {
	Dial           time.Duration
	ResponseHeader time.Duration
	Idle           time.Duration
}

func DefaultTimeouts() Timeouts {
	return Timeouts{
		Dial:           DefaultDialTimeout,
		ResponseHeader: DefaultResponseHeaderTimeout,
		Idle:           DefaultIdleTimeout,
	}
}
