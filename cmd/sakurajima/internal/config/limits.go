package config

import (
	"fmt"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/gohcl"
)

const (
	InvalidMaxHeaderCount = "Invalid maximum header count"
	InvalidByteSize       = "Invalid byte size"

	DefaultMaxRequestBody int64 = 10 << 20
	DefaultMaxHeaderSize  int64 = 1 << 20
	DefaultMaxHeaderCount       = 100
)

var limitsSchema = &hcl.BodySchema{
	Attributes: []hcl.AttributeSchema{
		{Name: "max_request_body"},
		{Name: "max_header_size"},
		{Name: "max_header_count"},
	},
}

func decodeLimits(block *hcl.Block) (Limits, hcl.Diagnostics) {
	result := DefaultLimits()

	content, diags := block.Body.Content(limitsSchema)

	decodeSize := func(name string, def int64) int64 {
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

		size, err := parseBytes(raw)
		if err != nil {
			diags = append(diags, &hcl.Diagnostic{
				Severity: hcl.DiagError,
				Summary:  InvalidByteSize,
				Detail:   fmt.Sprintf("%s must be a valid byte size: %v", name, err),
				Subject:  attr.Expr.Range().Ptr(),
				Context:  attr.Range.Ptr(),
			})
			return 0
		}

		return size
	}

	result.MaxRequestBody = decodeSize("max_request_body", DefaultMaxRequestBody)
	result.MaxHeaderSize = decodeSize("max_header_size", DefaultMaxHeaderSize)

	if attr, ok := content.Attributes["max_header_count"]; ok {
		d := gohcl.DecodeExpression(attr.Expr, nil, &result.MaxHeaderCount)
		diags = append(diags, d...)

		if !d.HasErrors() && result.MaxHeaderCount < 0 {
			diags = append(diags, &hcl.Diagnostic{
				Severity: hcl.DiagError,
				Summary:  InvalidMaxHeaderCount,
				Detail:   "max_header_count must be non-negative. If not set, max_header_count defaults to 100.",
				Subject:  attr.Expr.Range().Ptr(),
				Context:  attr.Range.Ptr(),
			})
		}

		if result.MaxHeaderCount == 0 {
			result.MaxHeaderCount = DefaultMaxHeaderCount
		}
	}

	return result, diags
}

// Limits holds request size limits for a domain to prevent DoS attacks.
type Limits struct {
	// MaxRequestBody is the maximum request body size (e.g., "10MB", "1GB").
	// If empty, defaults to 10MB.
	MaxRequestBody int64

	// MaxHeaderSize is the maximum size of headers in bytes (e.g., "1MB").
	// If empty, defaults to 1MB.
	MaxHeaderSize int64

	// MaxHeaderCount is the maximum number of headers allowed.
	// If empty or zero, defaults to 100.
	MaxHeaderCount int
}

func (l Limits) Equals(r Limits) bool {
	return l.MaxRequestBody == r.MaxRequestBody && l.MaxHeaderSize == r.MaxHeaderSize && l.MaxHeaderCount == r.MaxHeaderCount
}

func (l Limits) String() string {
	var sb strings.Builder

	fmt.Fprintf(&sb, "limits:\n- max_request_body: %d\n- max_header_size: %d\n- max_header_count: %d", l.MaxRequestBody, l.MaxHeaderSize, l.MaxHeaderCount)

	return sb.String()
}

// DefaultLimits returns the default limits for a domain.
func DefaultLimits() Limits {
	return Limits{
		MaxRequestBody: DefaultMaxRequestBody,
		MaxHeaderSize:  DefaultMaxHeaderSize,
		MaxHeaderCount: DefaultMaxHeaderCount,
	}
}

func must[T any](result T, err error) T {
	if err != nil {
		panic(err)
	}
	return result
}

// parseBytes parses a byte size string like "10MB" into bytes.
func parseBytes(s string) (int64, error) {
	if s == "" {
		return 0, fmt.Errorf("empty string")
	}

	var num int64
	var unit string
	n, err := fmt.Sscanf(s, "%d%s", &num, &unit)

	// Handle the cases:
	// - n=0: nothing was parsed (error)
	// - n=1: only number was parsed, EOF error is expected (valid, no unit)
	// - n=2: both number and unit were parsed (valid)
	// - n=2 with error: error (shouldn't happen but handle it)
	// - n=1 with non-EOF error: error

	if n == 0 {
		return 0, fmt.Errorf("invalid format: %w", err)
	}

	if n == 1 {
		// Check if it's an EOF error (expected when no unit)
		if err != nil && err.Error() != "unexpected EOF" && err.Error() != "EOF" {
			return 0, fmt.Errorf("invalid format: %w", err)
		}
		// No unit provided, treat as bytes
		unit = ""
	}

	if n == 2 && err != nil {
		return 0, fmt.Errorf("invalid format: %w", err)
	}

	if num <= 0 {
		return 0, fmt.Errorf("size must be positive")
	}

	switch unit {
	case "B", "":
		return num, nil
	case "KB":
		return num * 1024, nil
	case "MB":
		return num * 1024 * 1024, nil
	case "GB":
		return num * 1024 * 1024 * 1024, nil
	case "TB":
		return num * 1024 * 1024 * 1024 * 1024, nil
	default:
		return 0, fmt.Errorf("unknown unit: %s (use B, KB, MB, GB, or TB)", unit)
	}
}
